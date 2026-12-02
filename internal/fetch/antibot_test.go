package fetch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const cloudflareChallengeHTML = `<!DOCTYPE html><html lang="en-US"><head><title>Just a moment...</title>
<meta http-equiv="refresh" content="390"></head><body><noscript>Enable JavaScript and cookies to continue</noscript>
<script>(function(){window._cf_chl_opt={cvId:'3',cZone:'www.examtopics.com'};})();</script></body></html>`

const cloudflareBlockHTML = `<!DOCTYPE html><html><head><title>Attention Required! | Cloudflare</title></head>
<body><div id="cf-error-details"><h1>Sorry, you have been blocked</h1></div></body></html>`

const providersPageHTML = `<html><head><title>Vendor Information For Certifications | ExamTopics</title></head><body>
<a href="/exams/amazon/">Amazon</a><a href="https://www.examtopics.com/exams/microsoft/">Microsoft</a></body></html>`

func TestDetectChallenge(t *testing.T) {
	tests := []struct {
		name   string
		header http.Header
		body   string
		want   bool
	}{
		{"challenge page", nil, cloudflareChallengeHTML, true},
		{"block page", nil, cloudflareBlockHTML, true},
		{"cf-mitigated header", http.Header{"Cf-Mitigated": {"challenge"}}, "<html></html>", true},
		{"normal providers page", nil, providersPageHTML, false},
		{"empty body", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectChallenge(200, tt.header, []byte(tt.body)) != ""
			if got != tt.want {
				t.Fatalf("DetectChallenge() detected=%v, want %v", got, tt.want)
			}
		})
	}
}

// withTestServer points the package at a local server and a temp dump dir.
func withTestServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	oldBaseURL, oldClient := examTopicsBaseURL, client
	examTopicsBaseURL, client = server.URL, server.Client()
	t.Cleanup(func() { examTopicsBaseURL, client = oldBaseURL, oldClient })
	dumpDir := t.TempDir()
	t.Setenv(DumpDirEnv, dumpDir)
	return dumpDir
}

func assertDumped(t *testing.T, dumpDir string) {
	t.Helper()
	entries, err := os.ReadDir(dumpDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected a diagnostic dump in %s, got %v (err %v)", dumpDir, entries, err)
	}
}

func TestChallengeWith200IsReportedAsBlocked(t *testing.T) {
	dumpDir := withTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, cloudflareChallengeHTML)
	})

	_, err := getProvidersFromExamsContext(context.Background())
	var blocked *BlockedError
	if !errors.As(err, &blocked) {
		t.Fatalf("expected BlockedError, got %v", err)
	}
	assertDumped(t, dumpDir)
}

func TestChallengeWith403IsNotRetried(t *testing.T) {
	calls := 0
	dumpDir := withTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, cloudflareChallengeHTML)
	})

	_, err := getProvidersFromDiscussionsContext(context.Background())
	var blocked *BlockedError
	if !errors.As(err, &blocked) || blocked.Status != http.StatusForbidden {
		t.Fatalf("expected BlockedError with 403, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("challenge must not be retried, server saw %d calls", calls)
	}
	assertDumped(t, dumpDir)
}

func TestEmptyProviderPageExplainsItself(t *testing.T) {
	dumpDir := withTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>Redesigned ExamTopics</title></head><body><div>nothing here</div></body></html>`)
	})

	_, err := getProvidersFromExamsContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no provider links found") || !strings.Contains(err.Error(), "Redesigned ExamTopics") {
		t.Fatalf("expected descriptive empty-page error, got %v", err)
	}
	assertDumped(t, dumpDir)
}

func TestGetAllProvidersSurfacesBlockedError(t *testing.T) {
	withTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, cloudflareChallengeHTML)
	})

	providers, err := GetAllProvidersContext(context.Background())
	var blocked *BlockedError
	if len(providers) != 0 || !errors.As(err, &blocked) {
		t.Fatalf("expected no providers and BlockedError, got %v / %v", providers, err)
	}
}

func TestNormalProviderPageStillWorks(t *testing.T) {
	withTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, providersPageHTML)
	})

	got, err := getProvidersFromExamsContext(context.Background())
	if err != nil || strings.Join(got, ",") != "amazon,microsoft" {
		t.Fatalf("got %v / %v, want [amazon microsoft]", got, err)
	}
}
