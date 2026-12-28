package correctionengine

import "testing"

func TestEventSummaryRetainsOpinionWithoutMaskingRules(t *testing.T) {
	for _, tc := range []struct {
		title, quote string
		want         bool
	}{
		{"交流会圆满落幕", "CRS2.0 进入全面落地倒计时", true},
		{"活动回顾", "政策收紧是大势所趋", true},
		{"政策调整倒计时", "政策即将进入倒计时", false},
		{"讲座回顾", "规则进入倒计时，将自2027年1月1日生效", false},
		{"研讨会", "新趋势是必须在三个月内递件", false},
		{"会议圆满举办", "免签政策加速落地", false},
	} {
		if eventCommentary(tc.title, tc.quote) != tc.want {
			t.Errorf("分类不符 %s", tc.quote)
		}
	}
}
