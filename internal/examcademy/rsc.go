// Package examcademy reads exams from examcademy.com and converts them into the
// shared models.QuestionData so the existing HTML simulator can render them.
//
// ExamCademy is a Next.js site. The question data is not in the visible HTML
// but in the React Server Components stream that the page embeds as
// self.__next_f.push([1,"..."]) script calls. This file decodes that stream.
package examcademy

import (
	"encoding/json"
	"regexp"
	"strings"
)

var pushPattern = regexp.MustCompile(`self\.__next_f\.push\(\[1,("(?:[^"\\]|\\.)*")\]\)`)

// DecodeStream concatenates every string chunk pushed into self.__next_f.
// Each chunk is a JSON string literal, so encoding/json decodes the escapes.
func DecodeStream(html string) string {
	var b strings.Builder
	for _, m := range pushPattern.FindAllStringSubmatch(html, -1) {
		var chunk string
		if err := json.Unmarshal([]byte(m[1]), &chunk); err != nil {
			continue
		}
		b.WriteString(chunk)
	}
	return b.String()
}

// balancedObject returns the JSON object that starts at text[start] (which must
// be '{'), honouring strings and escapes. It returns "" when the object is not
// closed before the end of the text.
func balancedObject(text string, start int) string {
	if start < 0 || start >= len(text) || text[start] != '{' {
		return ""
	}
	depth := 0
	inString := false
	for i := start; i < len(text); i++ {
		c := text[i]
		if inString {
			switch c {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return text[start : i+1]
			}
		}
	}
	return ""
}

// flexString accepts a JSON string, number, bool or null and keeps it as text.
// ExamCademy answers are usually strings, but statement answers may be booleans.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "null" {
		*f = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*f = flexString(s)
		return nil
	}
	switch raw {
	case "true":
		*f = "Yes"
	case "false":
		*f = "No"
	default:
		*f = flexString(raw)
	}
	return nil
}

func (f flexString) String() string { return string(f) }
