package examcademy

import (
	"encoding/json"
	htmlpkg "html"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Choice is one answer option of a multiple-choice question.
type Choice struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// Statement is one row of a Yes/No (or True/False) question.
type Statement struct {
	Text   string     `json:"text"`
	Answer flexString `json:"answer"`
}

// Blank is one gap of a fill-in or dropdown question.
type Blank struct {
	Label   string       `json:"label"`
	Answer  flexString   `json:"answer"`
	Options []flexString `json:"options"`
}

// Slot is one target of a drag-and-drop or matching question.
type Slot struct {
	Label  string     `json:"label"`
	Answer flexString `json:"answer"`
}

// Definition is the question payload ExamCademy embeds as "definition":{...}.
// Only the fields used here are declared; unknown fields are ignored.
type Definition struct {
	Type        string            `json:"type"`
	StemRaw     string            `json:"stemRaw"`
	Stem        string            `json:"stem"`
	Choices     []Choice          `json:"choices"`
	Answers     []flexString      `json:"answers"`
	Statements  []Statement       `json:"statements"`
	Blanks      []Blank           `json:"blanks"`
	Slots       []Slot            `json:"slots"`
	Items       []json.RawMessage `json:"items"`
	Template    string            `json:"template"`
	AnswerText  string            `json:"answerText"`
	Explanation string            `json:"explanation"`
}

// Question is one parsed question of an exam page.
type Question struct {
	Number  int
	ID      string
	Topic   string
	Retired bool
	PageURL string
	Def     Definition
}

// PageInfo is read from the pagination text "Page 2 of 17 • Questions 26–50 of 421".
type PageInfo struct {
	TotalPages     int
	TotalQuestions int
	From           int
	To             int
}

// Expected returns how many questions the page itself says it shows (0 when unknown).
func (p PageInfo) Expected() int {
	if p.From > 0 && p.To >= p.From {
		return p.To - p.From + 1
	}
	return 0
}

var (
	numberIDPattern   = regexp.MustCompile(`"questionNumber":(\d+),"questionId":"([0-9a-f-]{36})"`)
	definitionPattern = regexp.MustCompile(`"definition":`)
	trackingPattern   = regexp.MustCompile(`"trackingInfo":\{"questionId":"([0-9a-f-]{36})"`)
	articleIDPattern  = regexp.MustCompile(`id="q-(\d+)"`)
	topicPattern      = regexp.MustCompile(`class="topic-badge">([^<]*)</span>`)
	retiredPattern    = regexp.MustCompile(`class="pill sm warning"`)
	pageNavPattern    = regexp.MustCompile(`Page\s*<strong>`)
	commentPattern    = regexp.MustCompile(`(?s)<!--.*?-->`)
	tagPattern        = regexp.MustCompile(`(?s)<[^>]+>`)
	spacePattern      = regexp.MustCompile(`\s+`)
	totalPagesPattern = regexp.MustCompile(`Page\s*\d+\s*of\s*(\d+)`)
	rangePattern      = regexp.MustCompile(`Questions\s*(\d+)\s*\D{1,3}?\s*(\d+)\s*of\s*(\d+)`)
)

// IsLoginWall reports whether the page is the "end of the preview" screen that
// ExamCademy shows to visitors who are not logged in (from page 2 on).
func IsLoginWall(html string) bool {
	return strings.Contains(strings.ToLower(html), "end of the preview")
}

// ParsePageInfo reads the pagination line of an exam page.
func ParsePageInfo(html string) PageInfo {
	var info PageInfo
	loc := pageNavPattern.FindStringIndex(html)
	if loc == nil {
		return info
	}
	end := loc[0] + 600
	if end > len(html) {
		end = len(html)
	}
	chunk := commentPattern.ReplaceAllString(html[loc[0]:end], "")
	text := htmlpkg.UnescapeString(tagPattern.ReplaceAllString(chunk, " "))
	text = strings.TrimSpace(spacePattern.ReplaceAllString(text, " "))
	if m := totalPagesPattern.FindStringSubmatch(text); m != nil {
		info.TotalPages, _ = strconv.Atoi(m[1])
	}
	if m := rangePattern.FindStringSubmatch(text); m != nil {
		info.From, _ = strconv.Atoi(m[1])
		info.To, _ = strconv.Atoi(m[2])
		info.TotalQuestions, _ = strconv.Atoi(m[3])
	}
	return info
}

// ParseQuestions extracts all questions of one exam page, sorted by number.
func ParseQuestions(html, pageURL string) []Question {
	stream := DecodeStream(html)

	numberByID := map[string]int{}
	for _, m := range numberIDPattern.FindAllStringSubmatch(stream, -1) {
		n, err := strconv.Atoi(m[1])
		if err == nil {
			numberByID[m[2]] = n
		}
	}

	type meta struct {
		topic   string
		retired bool
	}
	metaByNumber := map[int]meta{}
	articles := strings.Split(html, `<article class="exam-row"`)
	for _, art := range articles[1:] {
		idm := articleIDPattern.FindStringSubmatch(art)
		if idm == nil {
			continue
		}
		n, _ := strconv.Atoi(idm[1])
		var md meta
		if tm := topicPattern.FindStringSubmatch(art); tm != nil {
			md.topic = strings.TrimSpace(htmlpkg.UnescapeString(tm[1]))
		}
		md.retired = retiredPattern.MatchString(art)
		metaByNumber[n] = md
	}

	seen := map[string]struct{}{}
	var out []Question
	for _, loc := range definitionPattern.FindAllStringIndex(stream, -1) {
		brace := strings.IndexByte(stream[loc[1]:], '{')
		if brace < 0 {
			continue
		}
		raw := balancedObject(stream, loc[1]+brace)
		if raw == "" {
			continue
		}
		var def Definition
		if err := json.Unmarshal([]byte(raw), &def); err != nil {
			continue
		}
		tm := trackingPattern.FindStringSubmatchIndex(stream[loc[0]:])
		if tm == nil {
			continue
		}
		id := stream[loc[0]+tm[2] : loc[0]+tm[3]]
		if _, dup := seen[id]; dup {
			continue
		}
		number, ok := numberByID[id]
		if !ok {
			continue
		}
		seen[id] = struct{}{}
		md := metaByNumber[number]
		out = append(out, Question{
			Number:  number,
			ID:      id,
			Topic:   md.topic,
			Retired: md.retired,
			PageURL: pageURL,
			Def:     def,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

func sortQuestions(qs []Question) {
	sort.SliceStable(qs, func(i, j int) bool { return qs[i].Number < qs[j].Number })
}
