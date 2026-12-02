//go:build live

package fetch

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// TestLiveRateExperiment measures how fast ExamTopics can be read before
// Cloudflare starts answering with 429 challenges, and how long the cooldown
// lasts. Only runs when LIVE_RATE_EXPERIMENT=1.
func TestLiveRateExperiment(t *testing.T) {
	if os.Getenv("LIVE_RATE_EXPERIMENT") != "1" {
		t.Skip("set LIVE_RATE_EXPERIMENT=1 to run")
	}
	SetCacheEnabled(false)
	ctx := context.Background()

	var links []string
	for _, page := range []string{"/discussions/microsoft/", "/discussions/microsoft/2/", "/discussions/microsoft/3/"} {
		body, _, err := FetchURLContext(ctx, examTopicsBaseURL+page, *client, MetadataRequestPolicy)
		if err != nil {
			t.Fatalf("index %s: %v", page, err)
		}
		doc, _ := parseBody(body)
		links = append(links, extractDiscussionLinksFromDoc(doc)...)
		time.Sleep(3 * time.Second)
	}
	t.Logf("collected %d question links", len(links))

	get := func(link string) int {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		policy := RequestPolicy{Timeout: 20 * time.Second, MaxRetries: 0}
		_, m, _ := FetchURLContext(reqCtx, questionPageURL(link), *client, policy)
		return m.Status
	}

	next := 0
	run := func(label string, interval time.Duration, count int) bool {
		start := time.Now()
		for i := 0; i < count && next < len(links); i++ {
			status := get(links[next])
			next++
			if status != 200 {
				t.Logf("[%s] request %d after %s -> %d", label, i+1, time.Since(start).Round(time.Second), status)
				// Measure cooldown with one probe every 15s.
				blockedAt := time.Now()
				for time.Since(blockedAt) < 4*time.Minute {
					time.Sleep(15 * time.Second)
					s := get(links[next])
					if s == 200 {
						next++
						t.Logf("[%s] cleared after %s", label, time.Since(blockedAt).Round(time.Second))
						return false
					}
				}
				t.Logf("[%s] still blocked after 4m", label)
				return false
			}
			time.Sleep(interval)
		}
		t.Logf("[%s] %d requests OK in %s", label, count, time.Since(start).Round(time.Second))
		return true
	}

	for _, step := range []struct {
		label    string
		interval time.Duration
		count    int
	}{
		{"0.5rps", 2 * time.Second, 30},
		{"1rps", time.Second, 30},
		{"2rps", 500 * time.Millisecond, 30},
	} {
		run(step.label, step.interval, step.count)
		time.Sleep(20 * time.Second)
	}

	// Where does the answer live now? Dump context around likely markers.
	body, _, err := FetchURLContext(ctx, questionPageURL(links[0]), *client, RequestPolicy{Timeout: 20 * time.Second})
	if err != nil {
		t.Logf("answer probe fetch failed: %v", err)
		return
	}
	lower := strings.ToLower(string(body))
	for _, marker := range []string{"suggested answer", "correct answer", "selected answer", "most voted", "voted-answers", "vote-bar", "correct-hidden", "reveal-solution", "multi-choice", "answer-description", "data-choice", "community vote"} {
		i := strings.Index(lower, marker)
		if i < 0 {
			t.Logf("marker %q: not found", marker)
			continue
		}
		t.Logf("marker %q (x%d) at %d: %q", marker, strings.Count(lower, marker), i, string(body[max(0, i-250):min(len(body), i+250)]))
	}
}

func parseBody(body []byte) (*goquery.Document, error) {
	return goquery.NewDocumentFromReader(bytes.NewReader(body))
}
