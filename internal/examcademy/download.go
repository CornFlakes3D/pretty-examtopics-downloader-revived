package examcademy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// LogKind classifies progress messages for the CLI.
type LogKind int

const (
	LogInfo LogKind = iota
	LogDetail
	LogSuccess
	LogWarn
)

// DownloadOptions configures a full exam download.
type DownloadOptions struct {
	Provider string
	Exam     string
	// CacheDir keeps every good page as raw HTML so an interrupted run can
	// resume without fetching those pages again. Empty disables the cache.
	CacheDir string
	// PageLimit stops after this page (0 = all pages).
	PageLimit int
	// PageRetries is how often one page is tried before it is skipped and
	// queued for the catch-up pass at the end.
	PageRetries int
	// MaxPageFailures aborts after this many failed pages in a row so a
	// blocked session does not keep hammering the site.
	MaxPageFailures int
	// OnLoginRequired is asked for a (new) login cookie when ExamCademy shows
	// its preview wall or Cloudflare blocks. Return ok=false to stop.
	OnLoginRequired func(reason string) (cookie string, ok bool)
	// MaxLoginPrompts bounds how often OnLoginRequired is called.
	MaxLoginPrompts int
	Log             func(kind LogKind, msg string)
}

// DownloadResult is returned even when the run stops early, so callers can
// always save what was collected.
type DownloadResult struct {
	Questions      []Question
	TotalPages     int
	TotalQuestions int
	Missing        []int
	StopReason     string
}

// Complete reports whether every page was loaded.
func (r DownloadResult) Complete() bool {
	return r.StopReason == "" && len(r.Missing) == 0
}

type pageStatus int

const (
	pageOK pageStatus = iota
	pageGone
	pageLogin
	pageBlocked
	pageEmpty
	pageFailed
)

type pageResult struct {
	status    pageStatus
	questions []Question
	info      PageInfo
	err       error
}

var unsafeName = regexp.MustCompile(`[^a-z0-9._-]+`)

// CacheDirFor returns the default cache folder for one exam.
func CacheDirFor(provider, exam string) string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	name := unsafeName.ReplaceAllString(strings.ToLower(provider+"_"+exam), "-")
	return filepath.Join(base, "pretty-exam-downloader", "examcademy", name)
}

func (o *DownloadOptions) logf(kind LogKind, format string, args ...any) {
	if o.Log != nil {
		o.Log(kind, fmt.Sprintf(format, args...))
	}
}

func (o *DownloadOptions) cachePath(page int) string {
	if o.CacheDir == "" {
		return ""
	}
	return filepath.Join(o.CacheDir, fmt.Sprintf("page_%d.html", page))
}

// fetchPage loads one exam page, preferring a valid cached copy, and retries
// empty or failed responses before giving up on the page.
func fetchPage(ctx context.Context, c *Client, o *DownloadOptions, page int, label string, useCache bool) pageResult {
	pageURL := fmt.Sprintf("%s/exams/%s/%s/%d", strings.TrimRight(c.Base, "/"), o.Provider, o.Exam, page)
	cache := o.cachePath(page)

	if useCache && cache != "" {
		if raw, err := os.ReadFile(cache); err == nil {
			html := string(raw)
			if !IsLoginWall(html) && !IsChallenge(nil, raw) {
				if qs := ParseQuestions(html, pageURL); len(qs) > 0 {
					o.logf(LogDetail, "%s (cache)", label)
					return pageResult{status: pageOK, questions: qs, info: ParsePageInfo(html)}
				}
			}
		}
	}

	last := pageResult{status: pageFailed}
	for try := 1; try <= o.PageRetries; try++ {
		if try > 1 {
			o.logf(LogDetail, "%s (attempt %d/%d)", label, try, o.PageRetries)
		} else {
			o.logf(LogInfo, "%s", label)
		}
		html, err := c.Get(ctx, pageURL)
		switch {
		case ctx.Err() != nil:
			return pageResult{status: pageFailed, err: ctx.Err()}
		case errors.Is(err, ErrNotFound):
			return pageResult{status: pageGone}
		case errors.Is(err, ErrBlocked):
			return pageResult{status: pageBlocked}
		case err != nil:
			o.logf(LogWarn, "%s failed: %v", label, err)
			last = pageResult{status: pageFailed, err: err}
		default:
			info := ParsePageInfo(html)
			if qs := ParseQuestions(html, pageURL); len(qs) > 0 {
				if cache != "" {
					if err := os.MkdirAll(filepath.Dir(cache), 0o755); err == nil {
						_ = os.WriteFile(cache, []byte(html), 0o644)
					}
				}
				return pageResult{status: pageOK, questions: qs, info: info}
			}
			if IsLoginWall(html) {
				return pageResult{status: pageLogin, info: info}
			}
			if info.TotalPages > 0 && page > info.TotalPages {
				return pageResult{status: pageGone, info: info}
			}
			o.logf(LogWarn, "%s contains no recognisable questions", label)
			last = pageResult{status: pageEmpty, info: info}
		}
		if try < o.PageRetries {
			if err := c.Sleep(ctx, randomBetween(c.Pace.CooldownMin, c.Pace.CooldownMax)); err != nil {
				return pageResult{status: pageFailed, err: err}
			}
		}
	}
	return last
}

// Download fetches every page of an exam. It never discards collected
// questions: on errors, a stop or a cancelled context the partial result is
// returned together with the reason.
func Download(ctx context.Context, c *Client, o DownloadOptions) (DownloadResult, error) {
	if o.PageRetries <= 0 {
		o.PageRetries = 3
	}
	if o.MaxPageFailures <= 0 {
		o.MaxPageFailures = 4
	}
	if o.MaxLoginPrompts <= 0 {
		o.MaxLoginPrompts = 3
	}
	useCache := o.CacheDir != ""

	var res DownloadResult
	byID := map[string]Question{}
	order := []string{}
	add := func(page int, pr pageResult) {
		added := 0
		for _, q := range pr.questions {
			if _, ok := byID[q.ID]; ok {
				continue
			}
			byID[q.ID] = q
			order = append(order, q.ID)
			added++
		}
		total := ""
		if res.TotalQuestions > 0 {
			total = fmt.Sprintf(" of %d", res.TotalQuestions)
		}
		o.logf(LogDetail, "  %d question(s), %d%s collected", added, len(byID), total)
		if exp := pr.info.Expected(); exp > 0 && len(pr.questions) < exp {
			o.logf(LogWarn, "  page %d: only %d of %d questions recognised (unknown question type?)", page, len(pr.questions), exp)
		}
	}
	finish := func() DownloadResult {
		res.Questions = make([]Question, 0, len(order))
		for _, id := range order {
			res.Questions = append(res.Questions, byID[id])
		}
		sortQuestions(res.Questions)
		return res
	}

	loginPrompts := 0
	// gate handles the preview wall and Cloudflare; true means "try again".
	gate := func(status pageStatus, page int) bool {
		var reason string
		if status == pageLogin {
			if loginPrompts == 0 && !c.HasCookie() {
				reason = fmt.Sprintf("From page %d on, ExamCademy shows questions only to logged-in users (a free account is enough).", page)
			} else {
				reason = fmt.Sprintf("Page %d still asks for a login. The cookie has expired or does not belong to a logged-in session.", page)
			}
			res.StopReason = fmt.Sprintf("login required from page %d; provide a cookie and run again to resume", page)
		} else {
			reason = fmt.Sprintf("Cloudflare blocks the requests at page %d. A cookie from your browser (including cf_clearance) can help.", page)
			res.StopReason = fmt.Sprintf("blocked by Cloudflare at page %d; wait a while and run again to resume", page)
		}
		if o.OnLoginRequired == nil || loginPrompts >= o.MaxLoginPrompts {
			return false
		}
		loginPrompts++
		cookie, ok := o.OnLoginRequired(reason)
		if !ok || strings.TrimSpace(cookie) == "" {
			return false
		}
		c.SetCookie(cookie)
		c.ResetPause()
		res.StopReason = ""
		return true
	}

	consecutiveFails := 0
	page := 1
	for {
		if ctx.Err() != nil {
			res.StopReason = "interrupted"
			return finish(), ctx.Err()
		}
		if o.PageLimit > 0 && page > o.PageLimit {
			break
		}
		if res.TotalPages > 0 && page > res.TotalPages {
			break
		}
		label := fmt.Sprintf("Page %d", page)
		if res.TotalPages > 0 {
			label = fmt.Sprintf("Page %d of %d", page, res.TotalPages)
		}
		pr := fetchPage(ctx, c, &o, page, label, useCache)
		if res.TotalPages == 0 && pr.info.TotalPages > 0 {
			res.TotalPages = pr.info.TotalPages
			res.TotalQuestions = pr.info.TotalQuestions
			o.logf(LogSuccess, "%d page(s), %d question(s) according to ExamCademy", res.TotalPages, res.TotalQuestions)
		}

		switch pr.status {
		case pageOK:
			consecutiveFails = 0
			add(page, pr)
			page++
			continue
		case pageGone:
			o.logf(LogDetail, "Page %d does not exist; end of list.", page)
		case pageLogin, pageBlocked:
			if gate(pr.status, page) {
				continue
			}
		default:
			if pr.err != nil && ctx.Err() != nil {
				res.StopReason = "interrupted"
				return finish(), ctx.Err()
			}
			if res.TotalPages == 0 && pr.status == pageEmpty {
				o.logf(LogWarn, "Page %d has no questions and the page count is unknown; stopping.", page)
				break
			}
			consecutiveFails++
			res.Missing = append(res.Missing, page)
			o.logf(LogWarn, "Page %d skipped; it will be retried at the end.", page)
			if consecutiveFails >= o.MaxPageFailures {
				res.StopReason = fmt.Sprintf("%d pages in a row failed; stopped to avoid a block. Run again later to resume", consecutiveFails)
				break
			}
			page++
			continue
		}
		break
	}

	// Catch-up pass for skipped pages.
	if res.StopReason == "" && len(res.Missing) > 0 {
		o.logf(LogInfo, "Catch-up pass for %d skipped page(s)...", len(res.Missing))
		if err := c.Sleep(ctx, 2*randomBetween(c.Pace.CooldownMin, c.Pace.CooldownMax)); err != nil {
			res.StopReason = "interrupted"
			return finish(), err
		}
		still := []int{}
		for i, p := range res.Missing {
			pr := fetchPage(ctx, c, &o, p, fmt.Sprintf("Page %d (catch-up)", p), false)
			if (pr.status == pageLogin || pr.status == pageBlocked) && gate(pr.status, p) {
				pr = fetchPage(ctx, c, &o, p, fmt.Sprintf("Page %d (catch-up)", p), false)
			}
			if pr.status == pageOK {
				add(p, pr)
				continue
			}
			if ctx.Err() != nil {
				res.Missing = append(still, res.Missing[i:]...)
				res.StopReason = "interrupted"
				return finish(), ctx.Err()
			}
			still = append(still, p)
		}
		res.Missing = still
	}

	return finish(), nil
}
