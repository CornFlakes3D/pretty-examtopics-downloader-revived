# Pretty Exam Downloader

**Two downloaders in one tool: ExamTopics and ExamCademy.** When you start it, you choose where to
download from. Both end up in the same clean study HTML with a built-in exam simulator.

```text
 Choose a source
   1. ExamTopics   public discussion pages with community answers and comments
   2. ExamCademy   practice questions with explanations (login needed after page 1)
Source> 2
```

<p align="center">
  <a href="https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived/releases/latest">
    <img src="https://img.shields.io/github/v/release/CornFlakes3D/pretty-examtopics-downloader-revived?label=Download&style=for-the-badge&color=2ea44f" alt="Download the latest release">
  </a>
</p>

<p align="center">
  <a href="https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived/actions/workflows/live-probe.yml">
    <img src="https://img.shields.io/github/actions/workflow/status/CornFlakes3D/pretty-examtopics-downloader-revived/live-probe.yml?branch=main&label=ExamTopics%20live&style=flat-square" alt="Daily live check: ExamTopics">
  </a>
  <a href="https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived/actions/workflows/live-examcademy.yml">
    <img src="https://img.shields.io/github/actions/workflow/status/CornFlakes3D/pretty-examtopics-downloader-revived/live-examcademy.yml?branch=main&label=ExamCademy%20live&style=flat-square" alt="Daily live check: ExamCademy">
  </a>
  <a href="https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived/actions/workflows/ci.yml">
    <img src="https://img.shields.io/github/actions/workflow/status/CornFlakes3D/pretty-examtopics-downloader-revived/ci.yml?branch=main&label=Tests&style=flat-square" alt="Tests">
  </a>
  <img src="https://img.shields.io/badge/New-ExamCademy%20support-8a5cf6?style=flat-square" alt="New: ExamCademy support">
  <a href="https://go.dev/">
    <img src="https://img.shields.io/badge/Built%20with-Go-blue?style=flat-square" alt="Built with Go">
  </a>
  <a href="https://github.com/thatonecodes/examtopics-downloader">
    <img src="https://img.shields.io/badge/Forked%20from-thatonecodes-blue?style=flat-square" alt="Forked from thatonecodes/examtopics-downloader">
  </a>
</p>

> [!NOTE]
> **Does it still work?** The two *live* badges above answer that automatically. Every day GitHub runs the
> downloader against examtopics.com and examcademy.com: green means the site still looks the way the tool
> expects, red means something changed and needs a fix. Formerly `pretty-examtopics-downloader-revived`.

> **This project is a fork of [thatonecodes/examtopics-downloader](https://github.com/thatonecodes/examtopics-downloader)**  
> Special thanks to [@thatonecodes](https://github.com/thatonecodes) for creating the original tool that made this possible.

> [!TIP]
> **New: ExamCademy support (December 2026).** Pick *ExamCademy* as the source and get the full question set of
> any exam there, including the ones the website hides behind "Show all": 52 providers, 874 exams at the time of
> writing. Multiple-choice questions keep the interactive quiz, every answer comes with ExamCademy's explanation,
> and Yes/No, drag-and-drop and dropdown questions get a clear answer table. Details in
> [ExamCademy](#examcademy) below.

> [!NOTE]
> **ExamTopics working again (December 2026).** ExamTopics changed its site in early December 2026 and the
> downloader stopped working. The suspected Cloudflare problem was confirmed and fixed, together with several
> layout changes. Details below.

---

## What is this?

**Pretty Exam Downloader** is a command-line tool that saves exam practice
questions as a study-oriented HTML file with a built-in exam simulator. It reads
two sources:

| Source | What you get | Login |
|--------|--------------|-------|
| **ExamTopics** | Public discussion pages: question, options, site answer or community vote, comments | Not needed |
| **ExamCademy** | Practice questions with explanations, all question types | First page free; the rest needs your own (free) account |

The tool only uses access you already have: public pages, and on ExamCademy the
pages your own account can see once you hand over your login cookie. It does not
bypass paywalls, CAPTCHAs, rate limits or other site access controls.

---

## ExamCademy

### What you get

- The **complete exam list** of every provider. The website only shows the first
  30 exams per provider until you click "Show all"; the downloader reads the full
  list from the page data, so e.g. Microsoft SC-300 is there right away.
- **All questions of an exam**, page by page, with ExamCademy's **explanation**
  under every answer (shown only after you answer or reveal, so practice mode
  is not spoiled).
- **Every question type**: multiple choice stays interactive; Yes/No statements,
  dropdowns, drag-and-drop and ordering questions are shown as a "Correct Answer"
  block with the solution per row.

### How to start

Double-click the `.exe` and choose **2. ExamCademy**, or start it directly:

```text
pretty-exam-downloader-windows-amd64.exe -source examcademy
```

Type to filter (`sc-300` selects the exam straight away) or enter a number.

### Logging in (once)

Without an account ExamCademy shows only the first page of an exam (25 questions).
When the downloader reaches page 2 it pauses and explains what to do:

1. Open examcademy.com in your browser and log in (a free account is enough).
2. Press F12, open the **Network** tab and reload the page with F5.
3. Click the first request (the page itself) and copy the complete value of the
   **cookie** request header.
4. Press Enter in the downloader: it reads the cookie from the clipboard
   (or paste it and press Enter).

The cookie is remembered for your user only (encrypted with Windows DPAPI on
Windows, a `0600` file elsewhere), so later runs do not ask again. Remove it with
`-examcademy-forget-login`. You can also pass it with `-examcademy-cookie` or the
`EXAMCADEMY_COOKIE` environment variable.

### Reliability

- One page at a time with random pauses and a longer cool-down every few pages.
- Every request is retried with exponential backoff (honouring `Retry-After`);
  every page gets three attempts, skipped pages get a second chance at the end.
- After four failed pages in a row the run stops on purpose instead of hammering
  the site, and Cloudflare blocks and expired logins are recognised and explained.
- Loaded pages are cached. If a run stops (error, Ctrl+C, no login), whatever was
  collected is saved as `*.partial.html`, and the next run resumes from the cache.

Output: `examcademy_<provider>_<exam>.html` in the current folder.

---

## December 2026: what broke and what was fixed

**Symptom:** The tool started, then stopped with `Found 0 provider(s)` or `no options found for Available Providers`.
Later, question downloads failed one after another.

**Suspicion:** ExamTopics had put Cloudflare protection in front of the site.

**Result:** Confirmed, but it is rate limiting, not a full block. After about a dozen fast requests Cloudflare
answers with HTTP 429 and a "Just a moment" page for a short while. The tool was speeding itself up to more
than 5 requests per second and ran straight into it. On top of that, ExamTopics changed its page layout.

**Fixes:**

| Problem | Fix |
|---------|-----|
| Cloudflare rate limiting (HTTP 429 challenge) | Lower request rate (1 to 2 per second), wait and retry instead of failing |
| Hard Cloudflare block (HTTP 403) | Detected and reported clearly; the received page is saved to `examtopics-debug/` |
| Answer options are now plain text ("A. ... B. ...") | New parser for the inline format |
| Suggested answer and vote tally removed from discussion pages | Community answer is counted from voting comments ("Selected Answer", plus upvotes) |
| New comment date format | Both formats parsed; the "last N days" filter works again |
| Discussion scan stopped after 2 minutes | Downloads may scan up to 60 minutes (`-discovery-minutes`); progress is cached |
| Console closed right after a partial run | Window now waits for Enter after every run |

Daily live checks run against [examtopics.com](https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived/actions/workflows/live-probe.yml)
and [examcademy.com](https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived/actions/workflows/live-examcademy.yml) and turn red as soon as
one of them changes something again.

> [!IMPORTANT]
> Be patient on the first run. Large providers such as Microsoft have about 1,500 discussion pages, which takes
> 15 to 30 minutes at a rate Cloudflare accepts. Later runs reuse the cache and are much faster.
> Please do not try to speed this up; pushing harder only gets your IP blocked.

---

## Features

| Feature | Description |
|---------|-------------|
| **Two Sources** | ExamTopics discussion pages and ExamCademy practice exams, one tool and one output format |
| **Download Public Questions** | Fetch discovered, publicly accessible question pages for a selected exam |
| **Explanations** | ExamCademy explanations and ExamTopics viewer solutions appear after you answer |
| **Clean HTML Output** | Beautiful, readable HTML format that's easy on the eyes |
| **Interactive Selection** | Browse and select exams with an easy-to-use menu |
| **Exam Simulation Mode** | Practice exams interactively with an HTML-based simulation |
| **Ready-to-Use .exe** | No need to install Go - download the pre-built executable and run it |
| **Cross-Platform** | Build from source for Windows, macOS, or Linux |

---

## Quick Start (Windows)

### Option 1: Download the .exe (Easiest)

1. Open the [latest release](https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived/releases/latest).
2. Download `pretty-exam-downloader-windows-amd64.exe` (most PCs) or `pretty-exam-downloader-windows-arm64.exe`
   (Windows on ARM, e.g. Snapdragon laptops). Builds for macOS and Linux are attached as well.
3. Double-click it and choose ExamTopics or ExamCademy. No installation needed.

Windows SmartScreen may warn because the file is not code-signed: click **More info**, then **Run anyway**.
`SHA256SUMS.txt` in the release lets you verify the download.

### Option 2: Build the Current Source

If you have [Go installed](https://go.dev/dl/):

```bash
git clone https://github.com/CornFlakes3D/pretty-examtopics-downloader-revived.git
cd pretty-exam-downloader
go build -o pretty-exam-downloader.exe ./cmd
```

Or use the included build script:

```bash
build.bat
```

---

## How to Use

### Running the Tool

Simply double-click the `.exe` file (or run from terminal):

```
pretty-exam-downloader-windows-amd64.exe
```

### Step-by-Step

0. **Choose a Source**  
   ExamTopics or ExamCademy (or start with `-source examcademy`). The steps below
   describe ExamTopics; see [ExamCademy](#examcademy) for the other source.

1. **Select a Provider**  
   Choose your certification vendor (e.g., AWS, Azure, CompTIA)

2. **Select an Exam**  
   Pick the specific exam or exam series you want to download

3. **Wait for Download**  
   The tool fetches every matching public question page discovered so far. If the
   provider scan is incomplete, the output is clearly named `*.partial.html` and
   the next run resumes the cached scan.

4. **Open the Output**  
   Find the generated `.html` file in the same folder and open it in your browser

### Output Files

- **`provider_examname.html`** - Output produced after complete link discovery
- **`provider_examname.partial.html`** - Recovered output from incomplete discovery or extraction; resume before treating it as complete
- Open the HTML file in any browser to view, print, or study

---

## Sample Workflow

The counts and available exam codes vary as ExamTopics changes. This example
focuses on the inputs you type.

```
============================================================
 ExamTopics Downloader - Interactive Exam Extractor
============================================================

[INFO] Loading providers from ExamTopics...
[OK] Done. Found ... provider(s).

--------------------------------------------------------
 Available Providers
--------------------------------------------------------
 Enter one item, then press Enter:
   microsoft   Find providers containing microsoft
   1           Select displayed item 1
Provider> microsoft

Showing 1 of ...
  1. Microsoft
Provider> 1

Exam> az-305
Showing 1 of ...
  1. az-305
Exam> 1
```

---

## How It Works (Plain English)

This section is for people who just want to **understand what the tool does** without reading any code. If you're a developer, you can skip to *Technical Details*.

### Where the questions come from

The downloader uses two relevant kinds of public ExamTopics pages:

1. **Discussion pages** — when present and publicly accessible, these contain a
   question, its choices, answer markers, and possibly comments.
2. **The exam viewer** — `/exams/<vendor>/<exam>/view/` provides ExamTopics'
   viewer answers for an initial public subset. Later pages may require additional
   site access.

For a specific selected exam, the tool combines both sources when they are
available. `/all` has no single exam code, so that mode uses indexed discussion
pages without a viewer-answer lookup.

### What you see in the output HTML

Every extracted question becomes a **card** in the HTML file. A card has four parts:

1. **The question text and any pictures**  
   This comes from the discussion page.
2. **The answer area**  
   This is the part that's different depending on the question type (see below).
3. **The "Sneak Peek" button**  
   Click it to reveal the best answer signal the downloader recovered, subject to
   the source-confidence limits below.
4. **The "Comments" button**  
   Opens a list of what other users said in the discussion. It can provide useful
   alternative reasoning, but community comments are not authoritative.

### Three kinds of questions

ExamTopics uses three styles. The tool handles each one differently.

**1. Normal multiple-choice (most questions)**  
You see A, B, C, D options. Click one. The Sneak Peek shows which one is right.

> *Example:* "What is Azure? A) A cloud platform. B) A drink. C) A color. D) A car."

**2. HOTSPOT / Drag-and-drop (picture answers)**  
The question shows a picture (like a table or a diagram with dropdown menus). The correct answer is *another* picture showing the right selections filled in.

> *Example:* Question shows an empty table; the answer shows the table with the correct values picked.

If the public viewer supplied an answer for this question, you see a green block
titled **"Correct Answer"** with the solved picture and any explanation the site
provides. This means “site-provided,” not independently verified by the project.

**3. Picture-only options (some questions)**  
The A/B/C/D choices are pictures, not words. The tool keeps them as clickable images.

### Where the displayed answer comes from

The tool uses four signals, in this preference order:

1. **ExamTopics viewer “Reveal Solution”** (preferred)
   This is the answer ExamTopics shows on its viewer page. The output marks this
   with a green **"Correct Answer"** label; the project does not independently
   verify it against the certification provider.
2. **A hidden marker on the discussion page**  
   For normal multi-choice questions, the discussion page tags the correct option with a hidden class. The tool reads that.
3. **Most-voted community answer**, when its tally can be parsed.
   Since December 2026 the tally is no longer on the page, so the tool counts the voting comments itself:
   each "Selected Answer" comment counts once, plus once per upvote. This is the community's view,
   not an official answer, and can be wrong on disputed questions.
4. **Question-side answer-area picture** (not an answer)
   For HOTSPOT questions where no answer is available, the tool shows the
   question's own image as a guide and labels it **"Answer Area (unverified)"** in
   orange. It must not be treated as a solved answer.

### Why some questions show "(unverified)"

ExamTopics typically exposes viewer answers only for an initial public subset. The
tool can use only what the site returns without additional access. For an
image-based question without a viewer answer, the question image may be displayed
as an explicitly *unverified* reference—not as a substitute correct answer.

### What happens behind the scenes

Step by step, when you run the tool:

1. **Pick the vendor** (Microsoft, AWS, etc.) from a menu.
2. The official exam list appears first. Pick an exam immediately, use `/scan` to
   discover discussion-only exams, or use `/all` to include every indexed public
   discussion for the provider.
3. A discussion scan shows real page progress and checkpoints partial results so a later
   scan resumes where it left off. The interactive `/scan` stops after two minutes; a
   download may scan for up to 60 minutes (`-discovery-minutes`).
   A partial scan is not reported as a complete question set.
4. The resulting provider index is reused to find question pages; the same listing
   pages are not downloaded again for extraction.
5. It fetches the exam landing page for the advertised count and the **viewer
   page** once for the site answers currently exposed to an anonymous request.
6. It fetches question pages through a fixed worker pool with adaptive, polite rate
   limiting. Cached pages return immediately.
7. If a request is rate-limited (including Cloudflare's 429 challenge page), the tool slows
   down, honours `Retry-After`, and retries within a bounded policy.
8. Each question is bundled into one card and written to the output HTML.
9. You open the HTML in any browser. Done.

### Question-count and access limits

“Exam codes found” is the number of different certifications discovered across a
provider; it is not the number of question sets for the selected exam. For a
specific exam, the downloader reports three separate figures: provider listing
pages scanned, public discussion-backed question pages found, and the total number
of questions advertised by ExamTopics.

The advertised total can be larger than the downloadable total. ExamTopics may
not provide a public discussion page for every question, and its anonymous exam
viewer exposes only an initial subset before requiring site access. This project
does not bypass login, CAPTCHA, subscription, or other access controls.

Download time depends on exam size and ExamTopics throttling. Repeated runs are
normally much faster because both the provider index and question pages are cached.

### What to do if something looks wrong

- **Picture missing?** Refresh the HTML or check your internet — pictures load from ExamTopics' servers.
- **Wrong answer?** Compare the viewer answer, discussion markers, and comments;
  none is independently certified by this project.
- **Question missing?** Check whether the file name ends in `.partial.html`. Run
  again or use `/scan` until provider discovery completes. `-debug` can identify
  failed URLs, but advertised questions behind site access controls remain unavailable.

---

## Improvements Over the Original

This fork includes several enhancements over the original [examtopics-downloader](https://github.com/thatonecodes/examtopics-downloader):

- **Broader Exam Discovery** - Combines the official exam list with resumable public-discussion discovery
- **Resolved Minor Issues** - Bug fixes and stability improvements
- **Better Usability** - Improved user experience for non-technical users
- **Compiled .exe Release** - No need to install Go; download and run
- **HTML Exam Simulation** - Practice exams in an interactive browser-based format
- **Enhanced Filtering** - Type search text directly (for example `az-305`), or use `/filter az-305`

### Recent fixes (newbie-friendly summary)

- **No silent completeness claim.** Parseable image-heavy pages are retained, and
  incomplete discovery or failed page extraction produces explicit warnings and a
  `.partial.html` filename.
- **Picture-based answers are now visible.** HOTSPOT and drag-and-drop questions used to show a confusing *"no answers found"* message. They now show the picture as the answer area with a clear label.
- **Viewer answers when available.** For questions ExamTopics exposes publicly,
  the tool captures *"Reveal Solution"* content—including solved pictures,
  explanations, and reference links—and identifies it as site-provided data.
- **Honest labels.** When a viewer answer is unavailable, an answer-area picture is
  labelled **"Answer Area (unverified)"** instead of being presented as verified.
- **Bounded retries when the website is busy.** Retryable server responses are
  retried within a fixed policy; exhausted failures are reported rather than hidden.
- **Clearer running output.** Discovery coverage, advertised question count,
  extracted pages, cache hits, retries, failures, and partial status are reported separately.

---

## Architecture

![Architecture diagram](architecture.svg)

For a code-level walkthrough of the packages, request flow, answer trust order,
caches, retry behavior, output renderer, and known constraints, see
[PROJECT_OVERVIEW.md](PROJECT_OVERVIEW.md).

---

## Technical Details

### Requirements

- **Windows**: No additional requirements (pre-built .exe)
- **From Source**: Go 1.24.2+ (as declared in `go.mod`)

### Building

```bash
# Build for Windows (amd64)
go build -o pretty-exam-downloader.exe ./cmd

# Build for other platforms
GOOS=linux GOARCH=amd64 go build -o pretty-exam-downloader ./cmd
GOOS=darwin GOARCH=amd64 go build -o pretty-exam-downloader ./cmd
```

### Command-line flags

```text
-debug                    Enable diagnostic logs
-no-cache                 Bypass both provider-index and question-page caches
-refresh-index            Rebuild the provider discussion index but keep question pages cached
-discovery-minutes N      Max. minutes for the discussion scan during a download (default 60)
-recent-comments-days N   Filter by recent dated comments; unknown dates remain (0 disables)
-source NAME              examtopics or examcademy (asked when omitted)
-examcademy-cookie TEXT   ExamCademy login cookie (or env EXAMCADEMY_COOKIE)
-examcademy-forget-login  Delete the remembered ExamCademy login
-examcademy-page-limit N  Only download ExamCademy pages up to N
-h, --help, /?            Show command-line and interactive-command help
```

When the flag is omitted, the program asks interactively. Leave that prompt blank
to keep all extracted questions. This filter measures comment activity, not the
question's publication date.

### Output Formats

The tool generates a single clean, styled HTML file that works in any modern browser.
Question cards, quiz logic, and comments are stored in the file; exhibit/answer images
and the Google Font remain remote resources and require network access. The HTML includes:
- A light certification-workbook theme with a remembered dark-mode toggle
- A live answered-question progress rail and responsive mobile layout
- Question text with proper formatting
- Multiple choice answers (A, B, C, D...)
- Answer feedback and source-confidence labels
- Explanation sections when supplied by the public viewer
- Clean, modern styling

---

## Disclaimer

This tool is for **educational purposes only**. ExamTopics and ExamCademy content is
copyrighted material and subject to the sites' terms of use. Keep downloads for your
own study, do not share your login cookie, and do not redistribute the output. Use the tool only where you are
authorized to do so; it does not grant rights to copy or redistribute content.

---

## License

See [LICENSE](LICENSE) for details.

---

## Credits

- **Original Author**: [@thatonecodes](https://github.com/thatonecodes) - Thank you for creating this amazing tool!
- **Enhanced Edition**: [@npapatheodorou](https://github.com/npapatheodorou/pretty-examtopics-downloader)
- **December 2026 fixes and ExamCademy support**: [@CornFlakes3D](https://github.com/CornFlakes3D)

---

<p align="center">
  <strong>Good luck with your certification studies!</strong>
</p>
