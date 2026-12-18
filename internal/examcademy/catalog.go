package examcademy

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// ExamRecord is one exam as listed in the page data of /exams and
// /exams/{provider}. The visible HTML only renders part of the list
// ("Show all 62 exams"); the data stream always carries every exam.
type ExamRecord struct {
	Provider            string `json:"provider"`
	Name                string `json:"name"`
	ProviderDisplayName string `json:"providerDisplayName"`
	NameDisplayName     string `json:"nameDisplayName"`
	DisplayName         string `json:"displayName"`
	QuestionCount       int    `json:"questionCount"`
	Retired             bool   `json:"retired"`
}

// Title is the human readable exam name, e.g. "SC-300: Microsoft Identity and Access Administrator".
func (r ExamRecord) Title() string {
	for _, s := range []string{r.NameDisplayName, r.DisplayName, r.Name} {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// Provider is one certification vendor with the number of exams ExamCademy lists for it.
type Provider struct {
	Slug  string
	Name  string
	Exams int
}

var examRecordStart = regexp.MustCompile(`\{"provider":"[^"]+","name":"`)

// ParseExamRecords extracts every exam record from a catalog page.
func ParseExamRecords(html string) []ExamRecord {
	stream := DecodeStream(html)
	seen := map[string]struct{}{}
	var out []ExamRecord
	for _, loc := range examRecordStart.FindAllStringIndex(stream, -1) {
		raw := balancedObject(stream, loc[0])
		if raw == "" {
			continue
		}
		var rec ExamRecord
		if err := json.Unmarshal([]byte(raw), &rec); err != nil {
			continue
		}
		if rec.Provider == "" || rec.Name == "" {
			continue
		}
		key := strings.ToLower(rec.Provider + "/" + rec.Name)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, rec)
	}
	return out
}

// GroupProviders turns exam records into a provider list sorted by name.
func GroupProviders(records []ExamRecord) []Provider {
	byslug := map[string]*Provider{}
	for _, r := range records {
		slug := strings.ToLower(r.Provider)
		p, ok := byslug[slug]
		if !ok {
			name := strings.TrimSpace(r.ProviderDisplayName)
			if name == "" {
				name = titleFromSlug(slug)
			}
			p = &Provider{Slug: slug, Name: name}
			byslug[slug] = p
		}
		p.Exams++
	}
	out := make([]Provider, 0, len(byslug))
	for _, p := range byslug {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// ExamsForProvider keeps the records of one provider, sorted by title.
func ExamsForProvider(records []ExamRecord, provider string) []ExamRecord {
	provider = strings.ToLower(strings.TrimSpace(provider))
	var out []ExamRecord
	for _, r := range records {
		if strings.EqualFold(r.Provider, provider) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Title()) < strings.ToLower(out[j].Title())
	})
	return out
}

func titleFromSlug(slug string) string {
	parts := strings.Fields(strings.ReplaceAll(slug, "-", " "))
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}
