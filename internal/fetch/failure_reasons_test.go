package fetch

import (
	"errors"
	"strings"
	"testing"
)

func TestFailureReasonsGroupsByCause(t *testing.T) {
	f := newFailureReasons()
	f.add(errors.New("HTTP 403 for https://www.examtopics.com/a/"))
	f.add(errors.New("HTTP 403 for https://www.examtopics.com/b/"))
	f.add(nil)

	top := f.top()
	if !strings.HasPrefix(top, "2x: HTTP 403 for https://www.examtopics.com/a/") {
		t.Fatalf("top() = %q", top)
	}
	if len(f.counts) != 2 {
		t.Fatalf("expected 2 distinct reasons, got %v", f.counts)
	}
}
