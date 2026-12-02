//go:build live

package fetch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// Live checks against the real ExamTopics site. Run with:
//
//	go test -tags live -run Live -v ./internal/fetch/
//
// They are excluded from normal test runs because they need network access and
// depend on the current state of the website.

func TestLiveProviders(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	exams, examsErr := getProvidersFromExamsContext(ctx)
	t.Logf("/exams/: %d providers, err=%v", len(exams), examsErr)
	discussions, discussionsErr := getProvidersFromDiscussionsContext(ctx)
	t.Logf("/discussions/: %d providers, err=%v", len(discussions), discussionsErr)

	if len(exams) == 0 && len(discussions) == 0 {
		t.Fatalf("no providers from either source (exams: %v; discussions: %v)", examsErr, discussionsErr)
	}
}

func TestLiveOfficialExams(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	slugs, err := GetOfficialExamSlugs(ctx, "microsoft")
	t.Logf("microsoft official exams: %d, err=%v", len(slugs), err)
	if len(slugs) == 0 {
		t.Fatalf("no official exams for microsoft: %v", err)
	}
}

// Pages that failed for users during discovery and download (December 2026).
var liveProbePages = []string{
	"/discussions/microsoft/",
	"/discussions/microsoft/12/",
	"/discussions/microsoft/40/",
	"/discussions/microsoft/view/51395-exam-sc-300-topic-1-question-6-discussion/",
	"/discussions/microsoft/view/153528-exam-sc-300-topic-1-question-21-discussion/",
	"/discussions/microsoft/view/74097-exam-sc-300-topic-1-question-23-discussion/",
	"/discussions/microsoft/view/83194-exam-sc-300-topic-1-question-29-discussion/",
	"/discussions/microsoft/view/124887-exam-sc-300-topic-1-question-61-discussion/",
}

// logPageDiagnostics prints the bits of a page needed to understand anti-bot
// detection and parser misses, since artifacts are not always downloadable.
func logPageDiagnostics(t *testing.T, path string, body []byte) {
	t.Helper()
	lower := strings.ToLower(string(body))
	for _, m := range challengeMarkers {
		if i := strings.Index(lower, m.marker); i >= 0 {
			start, end := max(0, i-150), min(len(body), i+len(m.marker)+150)
			t.Logf("  marker %q at %d: %q", m.marker, i, string(body[start:end]))
		}
	}
	if i := strings.Index(lower, "<title>"); i >= 0 {
		t.Logf("  title: %q", string(body[i:min(len(body), i+120)]))
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return
	}
	for _, sel := range []string{"li.multi-choice-item", ".question-choices-container", ".card-text", ".correct-answer", ".question-body", ".discussion-container", ".comment-container", ".voted-answers-tally", ".voted-answers-tally script", ".comment-selected-answers", ".vote-bar", ".most-voted-answer-badge"} {
		t.Logf("  selector %-28s count=%d", sel, doc.Find(sel).Length())
	}
	for _, marker := range []string{"selected answer", "suggested answer", "most voted", "voted_answers", "is_most_voted", "correct-hidden", "reveal solution"} {
		if i := strings.Index(lower, marker); i >= 0 {
			t.Logf("  text %q x%d, first: %q", marker, strings.Count(lower, marker), string(body[max(0, i-200):min(len(body), i+200)]))
		} else {
			t.Logf("  text %q not found", marker)
		}
	}
	logged := 0
	doc.Find(".comment-container").EachWithBreak(func(_ int, c *goquery.Selection) bool {
		html, _ := c.Html()
		if !strings.Contains(strings.ToLower(html), "selected answer:") {
			return true
		}
		t.Logf("  comment with selected answer (first 1500): %q", html[:min(len(html), 1500)])
		logged++
		return logged < 2
	})
	if body := doc.Find(".question-body").First(); body.Length() > 0 {
		html, _ := body.Html()
		t.Logf("  question-body html (first 600): %q", html[:min(len(html), 600)])
	}
}

func TestLiveDiscussionPages(t *testing.T) {
	SetCacheEnabled(false)
	failed := 0
	for _, path := range liveProbePages {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		policy := MetadataRequestPolicy
		if strings.Contains(path, "/view/") {
			// Same retry budget the downloader uses for question pages.
			policy = QuestionRequestPolicy
		}
		body, metrics, err := FetchURLContext(ctx, examTopicsBaseURL+path, *client, policy)
		cancel()
		t.Logf("%s -> status=%d retries=%d bytes=%d err=%v", path, metrics.Status, metrics.Retries, len(body), err)
		var blocked *BlockedError
		if errors.As(err, &blocked) && blocked.DumpPath != "" {
			if raw, readErr := os.ReadFile(blocked.DumpPath); readErr == nil {
				logPageDiagnostics(t, path, raw)
			}
		}
		if err != nil {
			failed++
			continue
		}
		dumpResponse("ok", examTopicsBaseURL+path, metrics.Status, nil, body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	data, _, _, err := getDataFromLinkContext(ctx, examTopicsBaseURL+liveProbePages[3], nil)
	if data != nil {
		t.Logf("question parse: title=%q options=%d answer=%q comments=%d", data.Title, len(data.Questions), data.Answer, len(data.Comments))
		if len(data.Questions) == 0 || data.Answer == "" {
			t.Logf("question page is missing options or answer; markup may have changed")
			failed++
		}
	} else {
		t.Logf("question parse: no data, err=%v", err)
		failed++
	}
	if failed > 0 {
		t.Fatalf("%d live discussion checks failed", failed)
	}
}
