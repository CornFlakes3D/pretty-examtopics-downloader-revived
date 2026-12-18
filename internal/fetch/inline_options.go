package fetch

import (
	"regexp"
	"strings"

	"pretty-exam-downloader/internal/utils"

	"github.com/PuerkitoBio/goquery"
)

var (
	brSplitPattern     = regexp.MustCompile(`(?i)<br\s*/?>`)
	inlineOptionPrefix = regexp.MustCompile(`^([A-H])\.(?:\s+|$)`)
)

// extractInlineOptions handles the December 2026 markup, where answer choices
// are no longer <li class="multi-choice-item"> elements but plain lines inside
// the question text:
//
//	<p class="card-text">Question...<br/>A.\n  email address<br/>B.\n  redirection URL<br/></p>
//
// It returns the options as "A. text" lines and the question text without
// them. ok is false when the text does not contain a clean A, B, C... run.
func extractInlineOptions(doc *goquery.Document) (options []string, content string, ok bool) {
	cardText := doc.Find(".question-body .card-text").First()
	if cardText.Length() == 0 {
		return nil, "", false
	}
	html, err := cardText.Html()
	if err != nil {
		return nil, "", false
	}

	var contentParts []string
	for _, segment := range brSplitPattern.Split(html, -1) {
		segDoc, err := goquery.NewDocumentFromReader(strings.NewReader("<div>" + segment + "</div>"))
		if err != nil {
			continue
		}
		node := segDoc.Find("div").First()
		text := utils.CleanText(node.Text())
		hasImage := node.Find("img").Length() > 0
		if text == "" && !hasImage {
			continue
		}

		if m := inlineOptionPrefix.FindStringSubmatch(text); m != nil {
			wantLetter := string(rune('A' + len(options)))
			if m[1] == wantLetter {
				line := extractOptionLine(node)
				if strings.TrimSpace(strings.TrimPrefix(line, m[0])) == "" && !hasImage {
					// "A." without any text: not a usable option.
					return nil, "", false
				}
				options = append(options, line)
				continue
			}
		}
		if len(options) > 0 {
			// Text after the options (rare) stays part of the question.
			contentParts = append(contentParts, text)
			continue
		}
		contentParts = append(contentParts, text)
	}

	if len(options) < 2 {
		return nil, "", false
	}
	return options, strings.Join(contentParts, " "), true
}
