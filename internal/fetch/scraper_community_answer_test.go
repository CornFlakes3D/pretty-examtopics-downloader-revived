package fetch

import (
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// Comment markup as served in December 2026 (trimmed).
func newStyleComment(user, date, selected string, upvotes string) string {
	badge := ""
	if selected != "" {
		badge = `<div class="badge badge-warning mt-0.5">Selected Answer: <span><strong>` + selected + `</strong></span></div>`
	}
	upvote := ""
	if upvotes != "" {
		upvote = `<span class="ml-2 upvote-text" style="font-size:92%">upvoted <span class="upvote-count" id="upvote1">` + upvotes + `</span></span>`
	}
	return `<div class="media comment-container"><i class="fa fa-solid fa-check mr-2 mt-1 check-icon"></i>
<div class="media-body"><div><h5 class="mt-0 mb-0 align-middle d-inline-block comment-username">` + user + `</h5>
<span class="comment-date align-middle" title="` + date + `">8 months ago</span></div>
<div class="comment-body">` + badge + `<div class="comment-content">some reasoning</div>
<div class="comment-control">` + upvote + `</div></div></div></div>`
}

func communityDoc(t *testing.T, comments ...string) *goquery.Document {
	t.Helper()
	html := `<div class="discussion-container">` + strings.Join(comments, "\n") + `</div>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestNewStyleCommentsAreParsed(t *testing.T) {
	doc := communityDoc(t,
		newStyleComment("DULU1", "March 05, 2026 01:07 pm", "AB", "1 time"),
		newStyleComment("Chwist", "January 15, 2025 01:29 pm", "ab", "3 times"),
		newStyleComment("Silent", "January 15, 2025 01:29 pm", "", ""),
	)
	comments := extractDiscussionComments(doc)
	if len(comments) != 3 {
		t.Fatalf("expected 3 comments, got %d", len(comments))
	}
	if comments[0].Answer != "AB" || comments[0].Upvotes != 1 {
		t.Fatalf("first comment = %+v", comments[0])
	}
	if comments[1].Answer != "AB" || comments[1].Upvotes != 3 {
		t.Fatalf("second comment = %+v", comments[1])
	}
	if comments[2].Answer != "" || comments[2].Upvotes != 0 {
		t.Fatalf("non-voting comment = %+v", comments[2])
	}
	want := time.Date(2026, 3, 5, 13, 7, 0, 0, time.UTC)
	if !comments[0].Date.Equal(want) {
		t.Fatalf("date = %v, want %v", comments[0].Date, want)
	}
}

func TestCommunityAnswerUsesVotesAndUpvotes(t *testing.T) {
	doc := communityDoc(t,
		newStyleComment("u1", "March 05, 2026 01:07 pm", "C", ""),
		newStyleComment("u2", "March 05, 2026 01:07 pm", "C", ""),
		newStyleComment("u3", "March 05, 2026 01:07 pm", "AB", "4 times"),
	)
	if got := extractCommunityAnswer(extractDiscussionComments(doc)); got != "AB" {
		t.Fatalf("community answer = %q, want AB (1+4 votes beat 2)", got)
	}
}

func TestCommunityAnswerEmptyWithoutVotes(t *testing.T) {
	doc := communityDoc(t, newStyleComment("u1", "March 05, 2026 01:07 pm", "", "2 times"))
	if got := extractCommunityAnswer(extractDiscussionComments(doc)); got != "" {
		t.Fatalf("expected no community answer, got %q", got)
	}
}

func TestQuestionPageFallsBackToCommunityAnswer(t *testing.T) {
	page := `<html><body><h1>Exam SC-300 topic 1 question 6 discussion</h1>` + inlineOptionsHTML +
		`<div class="discussion-container">` +
		newStyleComment("u1", "March 05, 2026 01:07 pm", "AB", "3 times") +
		newStyleComment("u2", "March 05, 2026 01:07 pm", "AC", "") +
		`</div></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	options, _, ok := extractInlineOptions(doc)
	if !ok || len(options) != 5 {
		t.Fatalf("options = %v", options)
	}
	if got := extractCommunityAnswer(extractDiscussionComments(doc)); got != "AB" {
		t.Fatalf("community answer = %q", got)
	}
}
