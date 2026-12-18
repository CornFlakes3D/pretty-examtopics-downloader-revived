//go:build live

package examcademy

import (
	"context"
	"testing"
	"time"
)

// Live checks against the real ExamCademy site. They only read public pages
// (catalog and the first, login-free page of one exam). Run with:
//
//	go test -tags live -run Live -v ./internal/examcademy/

func TestLiveExamCademyCatalog(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c := NewClient("")

	records, err := c.Catalog(ctx)
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	providers := GroupProviders(records)
	t.Logf("catalog: %d exams from %d providers", len(records), len(providers))
	if len(providers) < 10 {
		t.Fatalf("expected at least 10 providers, got %d", len(providers))
	}

	exams, err := c.ProviderExams(ctx, "microsoft")
	if err != nil {
		t.Fatalf("microsoft exams: %v", err)
	}
	t.Logf("microsoft: %d exams", len(exams))
	found := false
	for _, e := range exams {
		if e.Name == "sc-300" {
			found = true
		}
	}
	if !found {
		t.Fatalf("sc-300 missing from the full Microsoft list (%d exams)", len(exams))
	}
}

func TestLiveExamCademyFirstPage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c := NewClient("")

	res, err := Download(ctx, c, DownloadOptions{Provider: "microsoft", Exam: "sc-300", PageLimit: 1})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	t.Logf("page 1: %d questions, %d pages, %d questions in total", len(res.Questions), res.TotalPages, res.TotalQuestions)
	if len(res.Questions) < 10 || res.TotalPages < 2 {
		t.Fatalf("expected a full first page, got %d questions / %d pages", len(res.Questions), res.TotalPages)
	}
	withOptions := 0
	for _, q := range res.Questions {
		if d := ToQuestionData(q, "SC-300"); len(d.Questions) > 0 && d.Answer != "" {
			withOptions++
		}
	}
	t.Logf("%d of %d questions converted to lettered options with an answer", withOptions, len(res.Questions))
	if withOptions == 0 {
		t.Fatal("no multiple-choice question with an answer was converted")
	}
}
