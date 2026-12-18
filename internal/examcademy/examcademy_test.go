package examcademy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// The fixtures below are synthetic. They reproduce the structure of
// ExamCademy pages (Next.js stream chunks, exam records, question
// definitions, pagination) with invented content.

func pushScript(stream string) string {
	lit, _ := json.Marshal(stream)
	return `<script>self.__next_f.push([1,` + string(lit) + `])</script>`
}

func record(provider, display, name, title string, count int, retired bool) string {
	return fmt.Sprintf(`{"provider":%q,"name":%q,"providerDisplayName":%q,"nameDisplayName":%q,"image":null,"questionCount":%d,"retired":%t,"url":"/exams/%s/%s/1"}`,
		provider, name, display, title, count, retired, provider, name)
}

func catalogPage() string {
	recs := []string{
		record("microsoft", "Microsoft", "sc-300", "SC-300: Identity Admin", 421, false),
		record("microsoft", "Microsoft", "az-500", "AZ-500: Azure Security", 460, true),
		record("microsoft", "Microsoft", "sc-300", "SC-300: Identity Admin", 421, false), // duplicate
		record("palo-alto-networks", "Palo Alto Networks", "pcnse", "PCNSE: Network Engineer", 300, false),
		record("isaca", "Isaca", "cisa", "CISA: Auditor", 556, false),
	}
	stream := `12:["$","$L13",null,{"initialExams":[` + strings.Join(recs, ",") + `]}]`
	// Split into two chunks to prove that chunks are concatenated.
	half := len(stream) / 2
	return "<html><h2>Microsoft</h2>" + pushScript(stream[:half]) + pushScript(stream[half:]) + "</html>"
}

type fakeQuestion struct {
	number int
	def    string
}

func questionID(n int) string { return fmt.Sprintf("%08d-1111-4111-8111-111111111111", n) }

func examPage(page, totalPages, perPage, totalQuestions int, qs []fakeQuestion) string {
	var stream, articles strings.Builder
	for _, q := range qs {
		fmt.Fprintf(&stream, `a:{"questionNumber":%d,"questionId":%q}`, q.number, questionID(q.number))
		fmt.Fprintf(&stream, `b:{"definition":%s,"trackingInfo":{"questionId":%q}}`, q.def, questionID(q.number))
		fmt.Fprintf(&articles, `<article class="exam-row" id="q-%d"><span class="topic-badge">Topic 1</span></article>`, q.number)
	}
	from := (page-1)*perPage + 1
	to := page * perPage
	nav := fmt.Sprintf(`<p>Page <strong>%d</strong> of <!-- -->%d<span>&#8226;</span>Questions <!-- -->%d<!-- -->&#8211;<!-- -->%d<!-- --> of <!-- -->%d</p>`,
		page, totalPages, from, to, totalQuestions)
	return "<html>" + articles.String() + nav + pushScript(stream.String()) + "</html>"
}

func loginWallPage(page, totalPages int) string {
	return fmt.Sprintf(`<html><p>That&#x27;s the end of the preview</p><p>Page <strong>%d</strong> of <!-- -->%d</p></html>`, page, totalPages)
}

const mcqDef = `{"type":"mcq","stemRaw":"Which service stores secrets?\n![diagram](https://cdn.examcademy.com/images/questions/x/1.png)","choices":[{"label":"A","text":"Blob storage"},{"label":"B","text":"Key Vault"},{"label":"C","text":"Queue"}],"answers":["B"],"explanation":"Key Vault keeps secrets. See https://learn.example.com/kv for details. Also \"quoted\" {braces}."}`
const yesNoDef = `{"type":"yesno","stemRaw":"Evaluate each statement.","statements":[{"text":"Rule one applies","answer":"Yes"},{"text":"Rule two applies","answer":false}],"explanation":"Because of the rules."}`

func TestDecodeStreamAndCatalog(t *testing.T) {
	records := ParseExamRecords(catalogPage())
	if len(records) != 4 {
		t.Fatalf("expected 4 unique records, got %d: %+v", len(records), records)
	}
	providers := GroupProviders(records)
	if len(providers) != 3 || providers[0].Name != "Isaca" || providers[1].Name != "Microsoft" || providers[1].Exams != 2 {
		t.Fatalf("unexpected providers: %+v", providers)
	}
	exams := ExamsForProvider(records, "Microsoft")
	if len(exams) != 2 || exams[0].Name != "az-500" || !exams[0].Retired || exams[1].QuestionCount != 421 {
		t.Fatalf("unexpected exams: %+v", exams)
	}
	if exams[1].Title() != "SC-300: Identity Admin" {
		t.Fatalf("unexpected title %q", exams[1].Title())
	}
}

func TestParseQuestionsAndPageInfo(t *testing.T) {
	html := examPage(1, 3, 2, 6, []fakeQuestion{{2, yesNoDef}, {1, mcqDef}})
	qs := ParseQuestions(html, "https://examcademy.com/exams/microsoft/sc-300/1")
	if len(qs) != 2 || qs[0].Number != 1 || qs[1].Number != 2 {
		t.Fatalf("expected questions 1 and 2 in order, got %+v", qs)
	}
	if qs[0].Topic != "Topic 1" || len(qs[0].Def.Choices) != 3 {
		t.Fatalf("unexpected first question: %+v", qs[0])
	}
	info := ParsePageInfo(html)
	if info.TotalPages != 3 || info.TotalQuestions != 6 || info.From != 1 || info.To != 2 || info.Expected() != 2 {
		t.Fatalf("unexpected page info: %+v", info)
	}
	if IsLoginWall(html) {
		t.Fatal("normal page detected as login wall")
	}
	if !IsLoginWall(loginWallPage(2, 3)) {
		t.Fatal("login wall not detected")
	}
}

func TestToQuestionDataMultipleChoice(t *testing.T) {
	q := ParseQuestions(examPage(1, 1, 1, 1, []fakeQuestion{{1, mcqDef}}), "https://examcademy.com/exams/microsoft/sc-300/1")[0]
	d := ToQuestionData(q, "SC-300")
	if d.Source != SourceName || d.Answer != "B" || d.Solution == nil || d.Solution.Letter != "B" {
		t.Fatalf("unexpected answer data: %+v", d)
	}
	if len(d.Questions) != 3 || d.Questions[1] != "B. Key Vault" {
		t.Fatalf("unexpected options: %#v", d.Questions)
	}
	if len(d.ExhibitURLs) != 1 || !strings.HasSuffix(d.ExhibitURLs[0], "/1.png") || strings.Contains(d.Content, "IMG") {
		t.Fatalf("image should become an exhibit: %#v / %q", d.ExhibitURLs, d.Content)
	}
	if !strings.Contains(d.Solution.Description, "Key Vault keeps secrets") || len(d.Solution.References) != 1 {
		t.Fatalf("unexpected explanation: %+v", d.Solution)
	}
	if !strings.HasSuffix(d.QuestionLink, "/sc-300/1#q-1") {
		t.Fatalf("unexpected link %q", d.QuestionLink)
	}
}

func TestToQuestionDataStatements(t *testing.T) {
	q := ParseQuestions(examPage(1, 1, 1, 1, []fakeQuestion{{1, yesNoDef}}), "u")[0]
	d := ToQuestionData(q, "")
	if len(d.Questions) != 0 || d.Solution == nil {
		t.Fatalf("statements should render as an answer block: %+v", d)
	}
	for _, want := range []string{"Rule one applies: Yes", "Rule two applies: No", "Explanation:"} {
		if !strings.Contains(d.Solution.Description, want) {
			t.Fatalf("description misses %q: %q", want, d.Solution.Description)
		}
	}
}

func TestNormalizeCookie(t *testing.T) {
	if got := NormalizeCookie("Cookie: a=1; b=2\r\n"); got != "a=1; b=2" {
		t.Fatalf("got %q", got)
	}
}

// fakeSite serves an exam of 4 pages with 2 questions each. Page 2+ needs the
// cookie "session=ok"; page 3 fails twice before it works.
type fakeSite struct {
	mu   sync.Mutex
	hits map[string]int
}

func (f *fakeSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.hits[r.URL.Path]++
	hit := f.hits[r.URL.Path]
	f.mu.Unlock()

	var page int
	if _, err := fmt.Sscanf(r.URL.Path, "/exams/microsoft/sc-300/%d", &page); err != nil || page < 1 || page > 4 {
		http.NotFound(w, r)
		return
	}
	if page == 3 && hit <= 2 {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if page > 1 && !strings.Contains(r.Header.Get("Cookie"), "session=ok") {
		fmt.Fprint(w, loginWallPage(page, 4))
		return
	}
	qs := []fakeQuestion{{page*2 - 1, mcqDef}, {page * 2, yesNoDef}}
	fmt.Fprint(w, examPage(page, 4, 2, 8, qs))
}

func testClient(base string) *Client {
	c := NewClient("")
	c.Base = base
	c.MaxRetries = 0
	c.Sleep = func(ctx context.Context, d time.Duration) error { return ctx.Err() }
	return c
}

func TestDownloadWithLoginRetriesAndResume(t *testing.T) {
	site := &fakeSite{hits: map[string]int{}}
	srv := httptest.NewServer(site)
	defer srv.Close()

	cache := t.TempDir()
	prompts := 0
	opts := DownloadOptions{
		Provider:    "microsoft",
		Exam:        "sc-300",
		CacheDir:    cache,
		PageRetries: 3,
		OnLoginRequired: func(reason string) (string, bool) {
			prompts++
			return "Cookie: session=ok", true
		},
	}
	res, err := Download(context.Background(), testClient(srv.URL), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Complete() || len(res.Questions) != 8 || res.TotalPages != 4 || res.TotalQuestions != 8 {
		t.Fatalf("expected a complete download of 8 questions, got %+v (missing %v, stop %q)", len(res.Questions), res.Missing, res.StopReason)
	}
	if prompts != 1 {
		t.Fatalf("expected one login prompt, got %d", prompts)
	}

	// A second run reuses the cache and makes no page request at all.
	site.mu.Lock()
	before := len(site.hits)
	for k := range site.hits {
		site.hits[k] = 100
	}
	site.mu.Unlock()
	res2, err := Download(context.Background(), testClient(srv.URL), opts)
	if err != nil || len(res2.Questions) != 8 {
		t.Fatalf("resume failed: %v, %d questions", err, len(res2.Questions))
	}
	site.mu.Lock()
	defer site.mu.Unlock()
	for k, v := range site.hits {
		if v != 100 {
			t.Fatalf("cached page %s was fetched again", k)
		}
	}
	if len(site.hits) != before {
		t.Fatalf("resume requested new pages")
	}
}

func TestDownloadWithoutLoginKeepsPartialResult(t *testing.T) {
	srv := httptest.NewServer(&fakeSite{hits: map[string]int{}})
	defer srv.Close()

	res, err := Download(context.Background(), testClient(srv.URL), DownloadOptions{Provider: "microsoft", Exam: "sc-300"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Complete() || len(res.Questions) != 2 || !strings.Contains(res.StopReason, "login required from page 2") {
		t.Fatalf("expected a partial result with a login stop reason, got %d questions, %q", len(res.Questions), res.StopReason)
	}
}

func TestDownloadStopsAfterConsecutiveFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/1") {
			fmt.Fprint(w, examPage(1, 9, 2, 18, []fakeQuestion{{1, mcqDef}}))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	res, err := Download(context.Background(), testClient(srv.URL), DownloadOptions{
		Provider: "microsoft", Exam: "sc-300", PageRetries: 1, MaxPageFailures: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Questions) != 1 || len(res.Missing) != 3 || res.StopReason == "" {
		t.Fatalf("expected stop after 3 failed pages, got %d questions, missing %v, %q", len(res.Questions), res.Missing, res.StopReason)
	}
}

func TestClientDetectsChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, "<html><head><title>Just a moment...</title></head></html>")
	}))
	defer srv.Close()
	if _, err := testClient(srv.URL).Get(context.Background(), "/exams"); err != ErrBlocked {
		t.Fatalf("expected ErrBlocked, got %v", err)
	}
}

func TestSessionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("HOME", dir)
	if _, err := SaveCookie("Cookie: session=ok"); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCookie()
	if err != nil || got != "session=ok" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := ForgetCookie(); err != nil {
		t.Fatal(err)
	}
	if got, _ := LoadCookie(); got != "" {
		t.Fatalf("cookie should be gone, got %q", got)
	}
	_ = os.Remove(dir)
}
