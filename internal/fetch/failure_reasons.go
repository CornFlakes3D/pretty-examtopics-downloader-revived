package fetch

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"sync"
)

// failureReasons groups page errors by cause so a run that fails hundreds of
// pages can say why in one or two lines instead of only counting failures.
type failureReasons struct {
	mu     sync.Mutex
	counts map[string]int
	sample map[string]string
}

var urlInReason = regexp.MustCompile(`https?://\S+`)

func newFailureReasons() *failureReasons {
	return &failureReasons{counts: map[string]int{}, sample: map[string]string{}}
}

func (f *failureReasons) add(err error) {
	full := "page parsed but contained no question data"
	if err != nil {
		full = err.Error()
	}
	key := urlInReason.ReplaceAllString(full, "<url>")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts[key]++
	if _, ok := f.sample[key]; !ok {
		f.sample[key] = full
	}
}

func (f *failureReasons) sorted() []string {
	keys := make([]string, 0, len(f.counts))
	for k := range f.counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if f.counts[keys[i]] != f.counts[keys[j]] {
			return f.counts[keys[i]] > f.counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys
}

// top returns the most frequent reason with one example, or "" if none.
func (f *failureReasons) top() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := f.sorted()
	if len(keys) == 0 {
		return "no reason recorded"
	}
	return fmt.Sprintf("%dx: %s", f.counts[keys[0]], f.sample[keys[0]])
}

func (f *failureReasons) print(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := f.sorted()
	if len(keys) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "[WARN] Why %s failed:\n", what)
	for i, k := range keys {
		if i == 3 {
			fmt.Fprintf(os.Stderr, "  ... and %d other reason(s).\n", len(keys)-i)
			break
		}
		fmt.Fprintf(os.Stderr, "  %dx %s\n", f.counts[k], f.sample[k])
	}
}
