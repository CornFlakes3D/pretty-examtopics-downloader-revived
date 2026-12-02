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
