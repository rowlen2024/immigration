package ai

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestReviewFailureMessages(t *testing.T) {
	seen := map[string]bool{}
	for f := ReviewSize; f <= ReviewEvidence; f++ {
		raw := fmt.Errorf("不可信的字段名: %w", f)
		code, reason := callFailure(raw, true)
		if !strings.HasPrefix(code, "review_") || seen[code] || reason == "" ||
			strings.Contains(code+reason, "不可信") || reason != f.Error() {
			t.Fatalf("错误分类需固定且不能含模型文字 %q %q", code, reason)
		}
		seen[code] = true
	}
	if !errors.Is(ReviewIssueRisk, ErrBlocked) || !errors.Is(ReviewBatch, ErrBadRequest) {
		t.Fatal("安全与结构错误分类混淆")
	}
	for _, tc := range []struct {
		err  error
		want string
	}{{ReviewFailure(254), "output_invalid"}, {ErrBadRequest, "output_invalid"}, {ErrBlocked, "output_blocked"}} {
		if code, _ := callFailure(tc.err, true); code != tc.want {
			t.Fatalf("原有错误分类变化 %q", code)
		}
	}
}
