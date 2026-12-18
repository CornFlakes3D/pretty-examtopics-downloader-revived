package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"time"

	"pretty-exam-downloader/internal/examcademy"
	"pretty-exam-downloader/internal/models"
	"pretty-exam-downloader/internal/utils"
)

const (
	sourceExamTopics = "examtopics"
	sourceExamCademy = "examcademy"
)

type examCademyOptions struct {
	Cookie      string
	ForgetLogin bool
	NoCache     bool
	PageLimit   int
}

// normalizeSource maps user input to a known source ("" when unknown).
func normalizeSource(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "et", "examtopics", "examtopics.com":
		return sourceExamTopics
	case "2", "ec", "examcademy", "examcademy.com":
		return sourceExamCademy
	}
	return ""
}

func promptSource(reader *bufio.Reader) (string, error) {
	printSection("Choose a source")
	fmt.Println(style("   1. ExamTopics   public discussion pages with community answers and comments", ansiCyan))
	fmt.Println(style("   2. ExamCademy   practice questions with explanations (login needed after page 1)", ansiCyan))
	fmt.Println()
	for {
		fmt.Print(style("Source> ", ansiBold+ansiCyan))
		raw, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if s := normalizeSource(raw); s != "" {
			return s, nil
		}
		printWarnf("Please enter 1 for ExamTopics or 2 for ExamCademy.\n")
	}
}

// promptPick shows a filterable, numbered list and returns the chosen index.
// Typing text filters, a number selects, "/" or "/clear" resets the filter.
func promptPick(reader *bufio.Reader, title, prompt, example string, labels []string) (int, error) {
	if len(labels) == 0 {
		return -1, fmt.Errorf("no options found for %s", title)
	}
	all := make([]selectionOption, len(labels))
	for i, l := range labels {
		all[i] = selectionOption{RawIndex: i, Label: l}
	}
	filter := ""
	for {
		filtered := filterOptions(all, filter)
		printMenuHeader(title, len(filtered), len(all), filter)
		if len(filtered) == 0 {
			printWarnf("No results for filter %q. Use /clear to show everything.\n", filter)
		} else {
			printOptionsInColumns(filtered)
		}
		fmt.Println(style(" Enter one item, then press Enter:", ansiGray))
		fmt.Println(style(fmt.Sprintf("   %-11s Find entries containing %s", example, example), ansiGray))
		fmt.Println(style("   1           Select displayed item 1", ansiGray))
		fmt.Println(style("   /clear      Show the full list again", ansiGray))

		fmt.Print(style(prompt, ansiBold+ansiCyan))
		raw, err := reader.ReadString('\n')
		if err != nil {
			return -1, err
		}
		raw = strings.TrimSpace(raw)
		switch {
		case raw == "":
			continue
		case raw == "/" || strings.EqualFold(raw, "/clear"):
			filter = ""
			continue
		}
		if n, err := strconv.Atoi(raw); err == nil {
			if n < 1 || n > len(filtered) {
				printWarnf("Invalid selection. Please enter a number between 1 and %d.\n", len(filtered))
				continue
			}
			return filtered[n-1].RawIndex, nil
		}
		filter = strings.TrimPrefix(raw, "/")
		// An exact code match ("sc-300") selects directly.
		if hits := filterOptions(all, filter); len(hits) == 1 {
			printSuccessf("Selected %s\n", hits[0].Label)
			return hits[0].RawIndex, nil
		}
	}
}

func examLabel(r examcademy.ExamRecord) string {
	label := r.Title()
	if r.QuestionCount > 0 {
		label += fmt.Sprintf(" (%d Q)", r.QuestionCount)
	}
	if r.Retired {
		label += " [retired]"
	}
	return label
}

// readClipboard returns the clipboard text when a system tool is available.
func readClipboard() string {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "Get-Clipboard -Raw")
	case "darwin":
		cmd = exec.Command("pbpaste")
	default:
		if _, err := exec.LookPath("wl-paste"); err == nil {
			cmd = exec.Command("wl-paste", "-n")
		} else if _, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command("xclip", "-o", "-selection", "clipboard")
		} else {
			return ""
		}
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// askForCookie explains how to copy the login cookie and reads it.
func askForCookie(reader *bufio.Reader, reason string) (string, bool) {
	fmt.Println()
	printWarnf("%s\n", reason)
	fmt.Println(style(" How to hand your login to the downloader (a free ExamCademy account is enough):", ansiGray))
	fmt.Println(style("   1. Open examcademy.com in your browser and log in.", ansiGray))
	fmt.Println(style("   2. Press F12, open the Network tab, reload the page with F5.", ansiGray))
	fmt.Println(style("   3. Click the first request (the page itself). Under Request Headers,", ansiGray))
	fmt.Println(style("      copy the complete value of the \"cookie\" entry.", ansiGray))
	fmt.Println(style("   4. Press Enter here to read it from the clipboard, or paste it and press Enter.", ansiGray))
	fmt.Println(style("   The cookie is stored for your user only (encrypted with DPAPI on Windows).", ansiGray))
	for {
		fmt.Print(style("Cookie (Enter = clipboard, q = continue without login)> ", ansiBold+ansiCyan))
		raw, err := reader.ReadString('\n')
		if err != nil {
			return "", false
		}
		raw = strings.TrimSpace(raw)
		if strings.EqualFold(raw, "q") {
			return "", false
		}
		if raw == "" {
			raw = readClipboard()
			if strings.TrimSpace(raw) == "" {
				printWarnf("The clipboard is empty or cannot be read. Paste the cookie instead.\n")
				continue
			}
		}
		cookie := examcademy.NormalizeCookie(raw)
		if !strings.Contains(cookie, "=") {
			printWarnf("That does not look like a cookie (name=value; name2=value2). Please copy it again.\n")
			continue
		}
		printSuccessf("Cookie accepted (%d characters).\n", len(cookie))
		if path, err := examcademy.SaveCookie(cookie); err != nil {
			printWarnf("Could not remember the cookie for later runs: %v\n", err)
		} else {
			fmt.Println(style("   Saved to "+path+" (use -examcademy-forget-login to remove it).", ansiGray))
		}
		return cookie, true
	}
}

func runExamCademy(reader *bufio.Reader, opts examCademyOptions) error {
	if opts.ForgetLogin {
		if err := examcademy.ForgetCookie(); err != nil {
			printWarnf("Could not remove the saved login: %v\n", err)
		} else {
			printSuccessf("Saved ExamCademy login removed.\n")
		}
	}

	cookie, loginSource := examcademy.NormalizeCookie(opts.Cookie), "-examcademy-cookie"
	if cookie == "" {
		cookie, loginSource = examcademy.NormalizeCookie(os.Getenv(examcademy.CookieEnv)), examcademy.CookieEnv
	}
	if cookie == "" && !opts.ForgetLogin {
		saved, err := examcademy.LoadCookie()
		if err != nil {
			printWarnf("The saved login could not be read and is ignored: %v\n", err)
		}
		cookie, loginSource = saved, "saved login"
	}
	if cookie == "" {
		loginSource = "none (you will be asked when it is needed)"
	}

	client := examcademy.NewClient(cookie)

	printInfof("Loading the ExamCademy catalog...\n")
	catCtx, stopCat := signal.NotifyContext(context.Background(), os.Interrupt)
	records, err := client.Catalog(catCtx)
	stopCat()
	if err != nil {
		return fmt.Errorf("could not load the ExamCademy catalog: %w", err)
	}
	providers := examcademy.GroupProviders(records)
	printSuccessf("Found %d provider(s) and %d exam(s).\n", len(providers), len(records))

	providerLabels := make([]string, len(providers))
	for i, p := range providers {
		providerLabels[i] = fmt.Sprintf("%s (%d)", p.Name, p.Exams)
	}
	pi, err := promptPick(reader, "ExamCademy Providers", "Provider> ", "microsoft", providerLabels)
	if err != nil {
		return fmt.Errorf("failed reading provider selection: %w", err)
	}
	provider := providers[pi]

	exCtx, stopEx := signal.NotifyContext(context.Background(), os.Interrupt)
	exams, err := client.ProviderExams(exCtx, provider.Slug)
	stopEx()
	if err != nil {
		printWarnf("Full exam list of %s could not be loaded (%v); using the overview list.\n", provider.Name, err)
		exams = examcademy.ExamsForProvider(records, provider.Slug)
	}
	examLabels := make([]string, len(exams))
	for i, e := range exams {
		examLabels[i] = examLabel(e)
	}
	ei, err := promptPick(reader, "Exams: "+provider.Name, "Exam> ", "sc-300", examLabels)
	if err != nil {
		return fmt.Errorf("failed reading exam selection: %w", err)
	}
	exam := exams[ei]

	cacheDir := examcademy.CacheDirFor(provider.Slug, exam.Name)
	if opts.NoCache {
		cacheDir = ""
	}

	printSection("Download: " + exam.Title())
	fmt.Println(style(fmt.Sprintf(" Login: %s", loginSource), ansiGray))
	fmt.Println(style(" One page at a time with pauses and automatic retries. Ctrl+C stops and keeps what was loaded.", ansiGray))
	if cacheDir != "" {
		fmt.Println(style(" Loaded pages are cached, so running again resumes where it stopped: "+cacheDir, ansiGray))
	}
	fmt.Println()

	start := time.Now()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	res, dlErr := examcademy.Download(ctx, client, examcademy.DownloadOptions{
		Provider:  provider.Slug,
		Exam:      exam.Name,
		CacheDir:  cacheDir,
		PageLimit: opts.PageLimit,
		OnLoginRequired: func(reason string) (string, bool) {
			return askForCookie(reader, reason)
		},
		Log: func(kind examcademy.LogKind, msg string) {
			switch kind {
			case examcademy.LogWarn:
				printWarnf("%s\n", msg)
			case examcademy.LogSuccess:
				printSuccessf("%s\n", msg)
			case examcademy.LogDetail:
				fmt.Println(style(msg, ansiGray))
			default:
				printInfof("%s\n", msg)
			}
		},
	})
	stop()
	if dlErr != nil && !errors.Is(dlErr, context.Canceled) {
		printWarnf("Download stopped: %v\n", dlErr)
	}
	if len(res.Questions) == 0 {
		if res.StopReason != "" {
			return fmt.Errorf("no questions were downloaded: %s", res.StopReason)
		}
		return errors.New("no questions were downloaded")
	}

	data := make([]models.QuestionData, 0, len(res.Questions))
	for _, q := range res.Questions {
		data = append(data, examcademy.ToQuestionData(q, strings.ToUpper(exam.Name)))
	}

	outputPath := defaultOutputPath("examcademy_"+provider.Slug, exam.Name)
	complete := res.Complete() && dlErr == nil && (opts.PageLimit > 0 || res.TotalQuestions == 0 || len(res.Questions) >= res.TotalQuestions)
	if !complete {
		outputPath = strings.TrimSuffix(outputPath, ".html") + ".partial.html"
	}
	saved, err := utils.WriteDataWithSelection(data, outputPath, false, provider.Slug, exam.Name)
	if err != nil {
		return fmt.Errorf("failed writing output: %w", err)
	}

	fmt.Println()
	if complete {
		printSuccessf("Downloaded %d question(s) in %s.\n", len(res.Questions), time.Since(start).Round(time.Second))
	} else {
		printWarnf("The question set is PARTIAL: %d of %d question(s).\n", len(res.Questions), res.TotalQuestions)
		if len(res.Missing) > 0 {
			printWarnf("Missing pages: %v\n", res.Missing)
		}
		if res.StopReason != "" {
			printWarnf("Reason: %s\n", res.StopReason)
		}
		printWarnf("Run the downloader again and pick the same exam; cached pages are reused.\n")
	}
	printSuccessf("Successfully saved output: %s\n", strings.Join(saved, ", "))
	return nil
}
