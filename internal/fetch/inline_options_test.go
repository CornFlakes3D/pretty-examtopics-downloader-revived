package fetch

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// Markup as served for SC-300 topic 1 question 6 in December 2026.
const inlineOptionsHTML = `<div class="question-body" data-id="51395">
                <p class="card-text">
                  You have an Azure Active Directory (Azure AD) tenant named contoso.com.<br/>
You plan to bulk invite Azure AD business-to-business (B2B) collaboration users.<br/>
Which two parameters must you include when you create the bulk invite? Each correct answer presents part of the solution.<br/>
NOTE: Each correct selection is worth one point.<br/>
<br/>
				  <br/>A.
					email address<br/>
				  <br/>B.
					redirection URL<br/>
				  <br/>C.
					username<br/>
				  <br/>D.
					shared key<br/>
				  <br/>E.
					password<br/>
              </p></div>`

func TestExtractInlineOptions(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(inlineOptionsHTML))
	if err != nil {
		t.Fatal(err)
	}
	options, content, ok := extractInlineOptions(doc)
	if !ok {
		t.Fatal("expected inline options")
	}
	want := []string{"A. email address", "B. redirection URL", "C. username", "D. shared key", "E. password"}
	if strings.Join(options, "|") != strings.Join(want, "|") {
		t.Fatalf("options = %q, want %q", options, want)
	}
	if strings.Contains(content, "email address") || !strings.HasPrefix(content, "You have an Azure Active Directory") || !strings.HasSuffix(content, "worth one point.") {
		t.Fatalf("content not cleaned correctly: %q", content)
	}
}

func TestExtractInlineOptionsIgnoresDragDrop(t *testing.T) {
	html := `<div class="question-body"><p class="card-text">DRAG DROP<br/>You need to resolve the recent security incident issues.<br/>Select and Place:<br/>[sampleXML/xmlfile-51_1.jpg]<br/><br/></p></div>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	if options, _, ok := extractInlineOptions(doc); ok {
		t.Fatalf("drag-drop question must not yield options, got %q", options)
	}
}

func TestExtractInlineOptionsKeepsSentenceStartingWithA(t *testing.T) {
	html := `<div class="question-body"><p class="card-text">A. company uses Azure.<br/>What should you do?<br/></p></div>`
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	if _, _, ok := extractInlineOptions(doc); ok {
		t.Fatal("a single A. line is not an option list")
	}
}
