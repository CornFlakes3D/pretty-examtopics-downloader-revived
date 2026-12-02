//go:build live

package fetch

import (
	"context"
	"testing"
	"time"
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
}

func TestLiveDiscussionPages(t *testing.T) {
	SetCacheEnabled(false)
	failed := 0
	for _, path := range liveProbePages {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		body, metrics, err := FetchURLContext(ctx, examTopicsBaseURL+path, *client, MetadataRequestPolicy)
		cancel()
		t.Logf("%s -> status=%d retries=%d bytes=%d err=%v", path, metrics.Status, metrics.Retries, len(body), err)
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
		t.Logf("question parse: title=%q options=%d answer=%q", data.Title, len(data.Questions), data.Answer)
	} else {
		t.Logf("question parse: no data, err=%v", err)
		failed++
	}
	if failed > 0 {
		t.Fatalf("%d live discussion checks failed", failed)
	}
}
