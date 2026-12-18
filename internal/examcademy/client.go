package examcademy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BaseURL is the ExamCademy site. Tests point the client at a local server.
const BaseURL = "https://examcademy.com"

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36"

var (
	// ErrNotFound means the page does not exist (HTTP 404/410).
	ErrNotFound = errors.New("page not found")
	// ErrBlocked means Cloudflare answered with a challenge or block page.
	ErrBlocked = errors.New("blocked by Cloudflare")
)

// Pace controls how politely pages are requested. One request at a time,
// a random pause between requests, and a longer cool-down every few pages.
type Pace struct {
	MinDelay      time.Duration
	MaxDelay      time.Duration
	CooldownEvery int
	CooldownMin   time.Duration
	CooldownMax   time.Duration
}

// DefaultPace is deliberately slow: ExamCademy serves one user, not a crawler.
var DefaultPace = Pace{
	MinDelay:      3 * time.Second,
	MaxDelay:      8 * time.Second,
	CooldownEvery: 6,
	CooldownMin:   20 * time.Second,
	CooldownMax:   45 * time.Second,
}

// Client talks to ExamCademy with retries, pacing and an optional login cookie.
type Client struct {
	Base       string
	HTTP       *http.Client
	Pace       Pace
	MaxRetries int
	// Sleep is replaceable in tests. It must honour ctx.
	Sleep func(ctx context.Context, d time.Duration) error

	mu       sync.Mutex
	cookie   string
	requests int
}

// NewClient returns a client with sane defaults and the given cookie header
// (may be empty).
func NewClient(cookie string) *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{
		Base:       BaseURL,
		HTTP:       &http.Client{Timeout: 30 * time.Second, Jar: jar},
		Pace:       DefaultPace,
		MaxRetries: 4,
		Sleep:      sleepContext,
		cookie:     NormalizeCookie(cookie),
	}
}

// SetCookie replaces the login cookie header.
func (c *Client) SetCookie(cookie string) {
	c.mu.Lock()
	c.cookie = NormalizeCookie(cookie)
	c.mu.Unlock()
}

// HasCookie reports whether a login cookie is set.
func (c *Client) HasCookie() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cookie != ""
}

// NormalizeCookie accepts a raw "Cookie:" header value as copied from the
// browser's developer tools and cleans it up.
func NormalizeCookie(raw string) string {
	c := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(raw))
	c = strings.Trim(c, `"'`)
	if len(c) >= 7 && strings.EqualFold(c[:7], "cookie:") {
		c = strings.TrimSpace(c[7:])
	}
	return c
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func randomBetween(min, max time.Duration) time.Duration {
	if max <= min {
		return min
	}
	return min + time.Duration(rand.Int63n(int64(max-min)+1))
}

// waitTurn applies the pause before every request except the first.
func (c *Client) waitTurn(ctx context.Context) error {
	c.mu.Lock()
	n := c.requests
	c.requests++
	c.mu.Unlock()
	if n == 0 {
		return nil
	}
	if c.Pace.CooldownEvery > 0 && n%c.Pace.CooldownEvery == 0 {
		return c.Sleep(ctx, randomBetween(c.Pace.CooldownMin, c.Pace.CooldownMax))
	}
	return c.Sleep(ctx, randomBetween(c.Pace.MinDelay, c.Pace.MaxDelay))
}

// ResetPause lets the next request start without the usual pause, e.g. right
// after the user entered a login cookie.
func (c *Client) ResetPause() {
	c.mu.Lock()
	c.requests = 0
	c.mu.Unlock()
}

var challengeMarkers = []string{
	"<title>just a moment...</title>",
	"cf_chl_opt",
	"/cdn-cgi/challenge-platform/h/",
	"cf-browser-verification",
	"attention required! | cloudflare",
	"sorry, you have been blocked",
	"challenges.cloudflare.com/turnstile",
}

// IsChallenge reports whether a response is a Cloudflare interstitial.
func IsChallenge(header http.Header, body []byte) bool {
	if header != nil && strings.EqualFold(strings.TrimSpace(header.Get("Cf-Mitigated")), "challenge") {
		return true
	}
	head := body
	if len(head) > 64*1024 {
		head = head[:64*1024]
	}
	lower := bytes.ToLower(head)
	for _, m := range challengeMarkers {
		if bytes.Contains(lower, []byte(m)) {
			return true
		}
	}
	return false
}

func retryAfter(h string) time.Duration {
	h = strings.TrimSpace(h)
	if h == "" {
		return 0
	}
	if secs, err := strconv.Atoi(h); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// Get fetches a page with pacing and retries. Transient failures (network
// errors, 403 without challenge, 408, 429, 5xx) are retried with exponential
// backoff that honours Retry-After; 404 returns ErrNotFound; a Cloudflare page
// returns ErrBlocked.
func (c *Client) Get(ctx context.Context, path string) (string, error) {
	target := path
	if !strings.HasPrefix(path, "http") {
		target = strings.TrimRight(c.Base, "/") + path
	}
	if _, err := url.Parse(target); err != nil {
		return "", err
	}
	if err := c.waitTurn(ctx); err != nil {
		return "", err
	}

	var lastErr error
	backoff := 10 * time.Second
	for attempt := 0; attempt <= c.MaxRetries; attempt++ {
		if attempt > 0 {
			if err := c.Sleep(ctx, backoff); err != nil {
				return "", err
			}
			if backoff < 2*time.Minute {
				backoff *= 2
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		c.mu.Lock()
		cookie := c.cookie
		c.mu.Unlock()
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}

		resp, err := c.HTTP.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}

		switch {
		case resp.StatusCode == http.StatusOK:
			if IsChallenge(resp.Header, body) {
				return "", ErrBlocked
			}
			return string(body), nil
		case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
			return "", ErrNotFound
		case (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusServiceUnavailable) && IsChallenge(resp.Header, body):
			return "", ErrBlocked
		case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusRequestTimeout ||
			resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			if d := retryAfter(resp.Header.Get("Retry-After")); d > 0 {
				if d > 10*time.Minute {
					d = 10 * time.Minute
				}
				backoff = d
			}
		default:
			return "", fmt.Errorf("HTTP %d for %s", resp.StatusCode, target)
		}
	}
	return "", fmt.Errorf("giving up on %s after %d attempts: %w", target, c.MaxRetries+1, lastErr)
}

// Catalog loads every exam record from the /exams page.
func (c *Client) Catalog(ctx context.Context) ([]ExamRecord, error) {
	html, err := c.Get(ctx, "/exams")
	if err != nil {
		return nil, err
	}
	records := ParseExamRecords(html)
	if len(records) == 0 {
		return nil, errors.New("no exams found on /exams (page layout may have changed)")
	}
	return records, nil
}

// ProviderExams loads the full exam list of one provider.
func (c *Client) ProviderExams(ctx context.Context, provider string) ([]ExamRecord, error) {
	html, err := c.Get(ctx, "/exams/"+url.PathEscape(provider))
	if err != nil {
		return nil, err
	}
	exams := ExamsForProvider(ParseExamRecords(html), provider)
	if len(exams) == 0 {
		return nil, fmt.Errorf("no exams found for provider %q", provider)
	}
	return exams, nil
}
