package examcademy

import (
	"encoding/json"
	"fmt"
	htmlpkg "html"
	"regexp"
	"strings"

	"pretty-exam-downloader/internal/models"
)

// SourceName marks converted questions so the renderer can label links correctly.
const SourceName = "examcademy"

var (
	markdownImagePattern = regexp.MustCompile(`!\[[^\]]*\]\(\s*(https?://[^)\s]+)\s*(?:"[^"]*")?\)`)
	htmlImagePattern     = regexp.MustCompile(`(?is)<img[^>]*\bsrc\s*=\s*["']([^"']+)["'][^>]*>`)
	breakPattern         = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</div>|</li>|</h[1-6]>|</tr>`)
	listItemPattern      = regexp.MustCompile(`(?i)<li[^>]*>`)
	cellPattern          = regexp.MustCompile(`(?i)</t[dh]>`)
	boldPattern          = regexp.MustCompile(`\*\*(.+?)\*\*`)
	multiNewlinePattern  = regexp.MustCompile(`\n{3,}`)
	lineSpacePattern     = regexp.MustCompile(`[ \t]+`)
	urlPattern           = regexp.MustCompile(`https?://[^\s"'<>\]\)]+`)
	imgMarkerPattern     = regexp.MustCompile(`\[\[IMG:([^\]]+)\]\]`)
	letters              = []string{"A", "B", "C", "D", "E", "F"}
)

// toText turns ExamCademy rich text (markdown or light HTML) into plain text.
// Images are replaced by [[IMG:url]] markers in document order, which the
// renderer turns back into inline images.
func toText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	t := strings.ReplaceAll(raw, "\r\n", "\n")
	t = markdownImagePattern.ReplaceAllString(t, "[[IMG:$1]]")
	t = htmlImagePattern.ReplaceAllString(t, "[[IMG:$1]]")
	t = listItemPattern.ReplaceAllString(t, "\n- ")
	t = cellPattern.ReplaceAllString(t, " | ")
	t = breakPattern.ReplaceAllString(t, "\n")
	t = tagPattern.ReplaceAllString(t, "")
	t = htmlpkg.UnescapeString(t)
	t = boldPattern.ReplaceAllString(t, "$1")

	lines := strings.Split(t, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(lineSpacePattern.ReplaceAllString(line, " "))
	}
	t = strings.Join(lines, "\n")
	t = multiNewlinePattern.ReplaceAllString(t, "\n\n")
	return strings.TrimSpace(t)
}

// splitImages removes [[IMG:url]] markers and returns the text and the URLs.
func splitImages(text string) (string, []string) {
	var urls []string
	cleaned := imgMarkerPattern.ReplaceAllStringFunc(text, func(m string) string {
		urls = append(urls, strings.TrimSuffix(strings.TrimPrefix(m, "[[IMG:"), "]]"))
		return ""
	})
	cleaned = multiNewlinePattern.ReplaceAllString(cleaned, "\n\n")
	return strings.TrimSpace(cleaned), urls
}

// references collects non-image links from an explanation, deduplicated.
func references(text string) []string {
	seen := map[string]struct{}{}
	var out []string
	withoutImages, _ := splitImages(text)
	for _, u := range urlPattern.FindAllString(withoutImages, -1) {
		u = strings.TrimRight(u, ".,;:")
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

func itemText(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return toText(s)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		for _, key := range []string{"text", "label", "value", "name"} {
			if v, ok := obj[key]; ok {
				if s := strings.TrimSpace(fmt.Sprint(v)); s != "" {
					return toText(s)
				}
			}
		}
	}
	return strings.TrimSpace(string(raw))
}

// ToQuestionData converts one ExamCademy question into the shared model.
//
// Multiple choice becomes lettered options plus the correct letters; the
// explanation is attached as Solution and shown after answering. Every other
// type (Yes/No statements, dropdowns, drag and drop, ordering, free text) has
// no selectable options and is rendered as a "Correct Answer" block.
func ToQuestionData(q Question, examTitle string) models.QuestionData {
	d := q.Def

	stem := toText(d.StemRaw)
	if stem == "" {
		stem = toText(d.Stem)
	}
	if tpl := toText(d.Template); tpl != "" {
		stem = strings.TrimSpace(stem + "\n\n" + tpl)
	}
	content, exhibits := splitImages(stem)
	if q.Retired {
		content = strings.TrimSpace(content + "\n\n(Marked as retired on ExamCademy.)")
	}

	title := fmt.Sprintf("Question #%d", q.Number)
	if examTitle != "" {
		title = fmt.Sprintf("%s question #%d", examTitle, q.Number)
	}

	data := models.QuestionData{
		Title:        title,
		Header:       q.Topic,
		Content:      content,
		ExhibitURLs:  exhibits,
		QuestionLink: fmt.Sprintf("%s#q-%d", q.PageURL, q.Number),
		QuestionID:   q.ID,
		Source:       SourceName,
	}

	explanation := toText(d.Explanation)

	if len(d.Choices) > 0 {
		correct := map[string]struct{}{}
		for _, a := range d.Answers {
			correct[strings.ToUpper(strings.TrimSpace(a.String()))] = struct{}{}
		}
		var answerLetters strings.Builder
		for i, c := range d.Choices {
			if i >= len(letters) {
				break
			}
			letter := letters[i]
			text := strings.Join(strings.Fields(strings.ReplaceAll(toText(c.Text), "\n", " ")), " ")
			if text == "" {
				text = "(image)"
			}
			data.Questions = append(data.Questions, fmt.Sprintf("%s. %s", letter, text))
			label := strings.ToUpper(strings.TrimSpace(c.Label))
			if _, ok := correct[label]; ok {
				answerLetters.WriteString(letter)
			} else if _, ok := correct[letter]; ok && label == "" {
				answerLetters.WriteString(letter)
			}
		}
		data.Answer = answerLetters.String()
		data.Solution = &models.AnswerSolution{
			Letter:      data.Answer,
			Description: explanation,
			References:  references(explanation),
		}
		return data
	}

	// Non-choice types: build a readable answer block.
	var parts []string
	if len(d.Statements) > 0 {
		var b strings.Builder
		for _, s := range d.Statements {
			fmt.Fprintf(&b, "%s: %s\n", toText(s.Text), strings.TrimSpace(s.Answer.String()))
		}
		parts = append(parts, strings.TrimSpace(b.String()))
	}
	if len(d.Blanks) > 0 {
		var b strings.Builder
		for i, bl := range d.Blanks {
			label := toText(bl.Label)
			if label == "" {
				label = fmt.Sprintf("Box %d", i+1)
			}
			fmt.Fprintf(&b, "%s: %s\n", label, strings.TrimSpace(bl.Answer.String()))
		}
		parts = append(parts, strings.TrimSpace(b.String()))
	}
	if len(d.Slots) > 0 {
		var b strings.Builder
		for _, s := range d.Slots {
			fmt.Fprintf(&b, "%s: %s\n", toText(s.Label), strings.TrimSpace(s.Answer.String()))
		}
		parts = append(parts, strings.TrimSpace(b.String()))
	}
	if len(d.Items) > 0 {
		var b strings.Builder
		for i, it := range d.Items {
			fmt.Fprintf(&b, "%d. %s\n", i+1, itemText(it))
		}
		parts = append(parts, "Correct order:\n"+strings.TrimSpace(b.String()))
	}
	if at := toText(d.AnswerText); at != "" {
		parts = append(parts, at)
	}
	if explanation != "" {
		parts = append(parts, "Explanation:\n"+explanation)
	}

	description := strings.TrimSpace(strings.Join(parts, "\n\n"))
	if description != "" {
		data.Solution = &models.AnswerSolution{
			Description: description,
			References:  references(explanation),
		}
	}
	return data
}
