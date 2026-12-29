package seo

import (
	"strings"
	"testing"
)

// 编号、年份、收入、年龄和逗留期限不能仅凭同一句里的“续签”来配对。
func TestOriginalFactDimensions(t *testing.T) {
	for _, c := range []struct {
		title, body, conflict string
	}{
		{"2028年高才通和优才续签指南", "高才通年收入220万，续签核实工作记录。首次逗留15个月，续签另核资料。", ""},
		{"优才续签36个月", "高才通续签24个月。", ""},
		{"首次延期36个月", "进一步延期24个月。", ""},
		{"首次延期36个月", "首次延期24个月。", "36个月"},
		{"甲类续签36个月", "乙类续签24个月。", ""},
		{"甲类续签36个月", "甲类续签24个月。", "甲类"},
		{"甲类正式申请费300港元", "乙类正式申请费200港元。", ""},
		{"父母超过60岁", "父母60岁或以上。", "年龄"},
		{"父母不低于60岁", "父母60岁或以上。", ""},
		{"2026续签安排", "2026年续签安排。", ""},
		{"续签需要30天", "续签费用3000港元。", ""},
		{"2027/28学年居港1年", "2027/28学年，居港1年。2028/29学年，居港2年。", ""},
		{"2027/28学年居港1年", "2027/28学年，居港2年。2028/29学年，居港1年。", "2027/28"},
		{"2027/28学年居港1年", "2028/29学年，居港2年。", ""},
	} {
		got := originalConflict(Input{
			PageType: "news",
			Title:    c.title,
			Body:     c.body,
		})
		if c.conflict == "" && got != "" || c.conflict != "" && !strings.Contains(got, c.conflict) {
			t.Errorf("%s / %s: got %q; want issue containing %q", c.title, c.body, got, c.conflict)
		}
	}
}

func TestFigurePairBoundaries(t *testing.T) {
	for _, c := range []struct {
		source, accepted, rejected string
	}{
		{"2027/28学年，需居港1年。2028/29学年，需居港2年。", "2027/28学年需居港1年，2028/29学年需居港2年。", "2027/28学年需居港2年，2028/29学年需居港1年。"},
		{"首次签发时未满16岁。", "首次获签时未满16岁。", "申请时未满16岁。"},
		{"保证人的父母年龄为60岁或以上。", "父母年龄为60岁及以上。", "父母年龄超过60岁。"},
		{"自2028年4月9日起，递交净资产审查申请时核对账户。", "2028年4月9日或之后递交净资产审查申请时核对账户。", "以交易日为准，2028年4月9日起适用。"},
		{"获准在香港逗留超过180天。", "获准逗留超过180天。", "在香港住满180天。"},
		{"获准逗留超过180天。", "获准逗留超过180天。", "获准逗留180天。"},
		{"年收入超过250万港元。", "年收入超过250万港元。", "年收入250万港元。"},
		{"申请费为1,200港元。", "申请费为1,200港元。", "申请费为200港元。"},
		{"高才通首次逗留36个月。", "高才通首次逗留36个月。", "优才首次逗留36个月。"},
		{"首次延期36个月。进一步延期24个月。", "首次延期36个月。", "进一步延期36个月。"},
	} {
		in := Input{
			PageType: "news",
			Subject:  "事项核对",
			Body:     c.source,
		}
		raw := func(s string) string { return modelAnswer("事项核对提示", s, c.source) }
		t.Run(c.source, func(t *testing.T) {
			expectStatus(t, in, raw(c.accepted), "suggested")
			expectStatus(t, in, raw(c.rejected), "needs_review")
		})
	}
	in := Input{
		PageType: "news",
		Subject:  "优才与高才通",
		Body:     "高才通首次逗留36个月。",
	}
	expectStatus(t, in, modelAnswer("优才", "首次逗留36个月。", in.Body), "needs_review")
	expectStatus(t, in, modelAnswer("高才通", "首次逗留36个月。", in.Body), "suggested")
}
