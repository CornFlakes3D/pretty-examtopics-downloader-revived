package fetch

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// DumpDirEnv names the environment variable that overrides where diagnostic
// HTML dumps are written. Defaults to "examtopics-debug" in the working dir.
const DumpDirEnv = "EXAMTOPICS_DUMP_DIR"

// BlockedError reports that ExamTopics answered with an anti-bot page
// (Cloudflare challenge, block page, ...) instead of real content.
type BlockedError struct {
	URL      string
	Status   int
	Reason   string
	DumpPath string
}

func (e *BlockedError) Error() string {
	msg := fmt.Sprintf("ExamTopics blocked the request (%s, HTTP %d) for %s", e.Reason, e.Status, e.URL)
	if e.DumpPath != "" {
		msg += "; response saved to " + e.DumpPath
	}
	return msg
}

// challengeMarkers are substrings that only appear on Cloudflare (or similar)
// interstitial pages, never on regular ExamTopics content.
var challengeMarkers = []struct {
	marker string
	reason string
}{
	{"<title>just a moment...</title>", "Cloudflare challenge"},
	{"cf_chl_opt", "Cloudflare challenge"},
	// Only the challenge orchestrator path. Normal pages also load
	// /cdn-cgi/challenge-platform/scripts/jsd/main.js, which is harmless.
	{"/cdn-cgi/challenge-platform/h/", "Cloudflare challenge"},
	{"cf-browser-verification", "Cloudflare browser check"},
	{"enable javascript and cookies to continue", "Cloudflare challenge"},
	{"attention required! | cloudflare", "Cloudflare block page"},
	{"cf-error-details", "Cloudflare error page"},
	{"sorry, you have been blocked", "Cloudflare block page"},
	{"challenges.cloudflare.com/turnstile", "Cloudflare Turnstile"},
}

// DetectChallenge returns a short reason when the response looks like an
// anti-bot interstitial, or "" when it looks like normal content.
func DetectChallenge(status int, header http.Header, body []byte) string {
	if header != nil {
		if strings.EqualFold(strings.TrimSpace(header.Get("Cf-Mitigated")), "challenge") {
			return "Cloudflare challenge (cf-mitigated header)"
		}
	}
	// Only inspect the head of the document; challenge markers sit near the top
	// and this keeps large question pages cheap to check.
	head := body
	if len(head) > 64*1024 {
		head = head[:64*1024]
	}
	lower := bytes.ToLower(head)
	for _, m := range challengeMarkers {
		if bytes.Contains(lower, []byte(m.marker)) {
			return m.reason
		}
	}
	return ""
}

var unsafeFileChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// dumpResponse writes a response body plus a small header summary to the dump
// directory and returns the path of the HTML file ("" on failure).
func dumpResponse(label, url string, status int, header http.Header, body []byte) string {
	dir := strings.TrimSpace(os.Getenv(DumpDirEnv))
	if dir == "" {
		dir = "examtopics-debug"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		debugf("cannot create dump dir %s: %v", dir, err)
		return ""
	}

	name := strings.Trim(unsafeFileChars.ReplaceAllString(strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://"), "_"), "_")
	if len(name) > 80 {
		name = name[:80]
	}
	base := fmt.Sprintf("%s_%s_%s", time.Now().Format("20060102-150405"), label, name)
	htmlPath := filepath.Join(dir, base+".htm")
	if err := os.WriteFile(htmlPath, body, 0o644); err != nil {
		debugf("cannot write dump %s: %v", htmlPath, err)
		return ""
	}

	var meta strings.Builder
	fmt.Fprintf(&meta, "URL: %s\nStatus: %d\nBytes: %d\n\n", url, status, len(body))
	for key, values := range header {
		lk := strings.ToLower(key)
		if lk == "set-cookie" {
			// Cookie values are irrelevant for diagnosis; keep only the names.
			for _, v := range values {
				cookieName, _, _ := strings.Cut(v, "=")
				fmt.Fprintf(&meta, "%s: %s=<redacted>\n", key, cookieName)
			}
			continue
		}
		fmt.Fprintf(&meta, "%s: %s\n", key, strings.Join(values, ", "))
	}
	_ = os.WriteFile(filepath.Join(dir, base+".headers.txt"), []byte(meta.String()), 0o644)

	abs, err := filepath.Abs(htmlPath)
	if err != nil {
		return htmlPath
	}
	return abs
}
