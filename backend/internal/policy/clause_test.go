package policy

import (
	"strings"
	"testing"
)

func TestClauseOffsets(t *testing.T) {
	const text = "🔎甲e\u0301。甲🌿"
	for _, tc := range []struct {
		quote      string
		start, end int
	}{
		{"🔎", 0, 2}, {"甲e\u0301", 2, 5}, {"甲🌿", 6, 9}, {text, 0, 9},
	} {
		at := strings.Index(text, tc.quote)
		got := NewSpan(text, at, at+len(tc.quote))
		if got == nil || got.StartUTF16 != tc.start || got.EndUTF16 != tc.end || got.Text(text) != tc.quote {
			t.Fatalf("bad range for %q: %+v", tc.quote, got)
		}
	}
	for _, s := range []*Span{nil, {1, 2}, {0, 1}, {6, 8}, {-1, 0}, {4, 4}, {4, 3}, {0, 10}} {
		if s.Text(text) != "" {
			t.Errorf("invalid UTF-16 range %+v", s)
		}
	}
	for _, r := range [][2]int{{0, 0}, {0, 2}, {1, 4}, {-1, 4}, {0, len(text) + 1}} {
		if NewSpan(text, r[0], r[1]) != nil {
			t.Errorf("invalid bytes %v", r)
		}
	}
}

func TestModeSelection(t *testing.T) {
	if !(ReviewOptions{}).Valid() {
		t.Fatal("legacy mode disabled")
	}
	for _, m := range []string{"guided", "clause", "", "Clause", "v1.6", "clause "} {
		if (ReviewOptions{ReviewMode: &m}).Valid() != (m == Guided || m == Clause) {
			t.Errorf("invalid mode handling for %q", m)
		}
	}
}
