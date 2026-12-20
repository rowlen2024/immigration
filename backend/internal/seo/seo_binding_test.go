package seo

import (
	"encoding/json"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
)

func TestClassEnumerationAndColumnLabels(t *testing.T) {
	source := "按条件区分高才通的A、B、C三类。"
	in := Input{PageType: "default", Subject: "高才通分类", Excerpt: source}
	expectStatus(t, in, modelAnswer("高才通 A/B/C 类条件", "对比高才通 A、B、C 三类条件。", source), "suggested")
	expectStatus(t, in, modelAnswer("高才通A类条件", "高才通B类条件。", source), "needs_review")
	expectStatus(t, in, modelAnswer("高才通A/B/D类条件", "对比高才通条件。", source), "needs_review")
	for _, s := range []string{"第三类", "A/B/C四类", "A、A两类"} {
		if expandClasses(s) != s {
			t.Fatalf("unexpected category expansion %s", s)
		}
	}

	source = "高才通首次逗留期限 A类15个月 续签核心要求 核对雇佣资料"
	in.Excerpt = source
	expectStatus(t, in, modelAnswer("高才通A类", "高才通A类首次逗留15个月。", source), "suggested")
	expectStatus(t, in, modelAnswer("高才通A类", "高才通A类续签15个月。", source), "needs_review")
	in.Excerpt = "高才通首次逗留期限 B/C类12个月 15个月 续签核心要求 核对雇佣资料"
	expectStatus(t, in, modelAnswer("高才通B/C类", "高才通B/C类首次逗留15个月。", in.Excerpt), "needs_review")
}

func TestNumericBasisKeepsVerifiedSegment(t *testing.T) {
	in := Input{PageType: "news", Subject: "续签要求", Excerpt: "甲类续签24个月。\n乙类续签24个月。"}
	raw := modelAnswer("续签要求", "乙类续签24个月。", "续签24个月")
	tagged := func(segment string) string {
		return strings.Replace(raw, `"quote":`, `"segment":"`+segment+`","quote":`, 1)
	}
	expectStatus(t, in, raw, "needs_review")
	expectStatus(t, in, tagged("E1"), "needs_review")
	got := expectStatus(t, in, tagged("E2"), "suggested")
	data, _ := json.Marshal(got)
	if strings.Contains(string(data), "segment") {
		t.Fatal("private basis metadata exposed")
	}
	in.Excerpt = strings.ReplaceAll(in.Excerpt, "\n", "")
	expectStatus(t, in, tagged("E1"), "needs_review")
	expectStatus(t, in, modelAnswer("续签要求", "乙类续签24个月。", "乙类续签24个月"), "suggested")
}

func TestAgeEvidencePoint(t *testing.T) {
	source := "子女首次获签时未满16岁。"
	in := Input{PageType: "news", Subject: "子女资格", Excerpt: source}
	expectStatus(t, in, modelAnswer("子女资格", "子女首次受养签证获签未满16岁。", source), "suggested")
	for _, claim := range []string{"子女首次受养签证获签时16岁或以下。", "子女入境时未满16岁。", "子女首次获批时未满16岁。"} {
		expectStatus(t, in, modelAnswer("子女资格", claim, source), "needs_review")
	}
}

func TestPolicyClaimsRequireCompleteSharedEvidence(t *testing.T) {
	rule := policy.Check{Topic: "就业", Conditions: "保证人为学生时", Exceptions: "其他身份另核", Conclusion: "保证人为学生时，受养人就业须事先获许可。其他身份另核。"}
	checks := []policy.Check{rule}
	for _, claim := range []string{
		"受养人就业须事先获许可。", "保证人为学生时，受养人就业须事先获许可。", "受养人可以就业，如何办理？", "受养人可就业。", "受养人可以就业？", "受养人就业须事先获许可。如何办理？",
	} {
		if checkPolicyClaims(rule.Conclusion, claim, checks) == "" {
			t.Errorf("accepted %s", claim)
		}
	}
	for _, claim := range []string{rule.Conclusion, "受养人是否可以就业？", "核对保证人身份与就业限制。"} {
		if why := checkPolicyClaims(rule.Conclusion, claim, checks); why != "" {
			t.Errorf("blocked %s: %s", claim, why)
		}
	}
	if checkPolicyClaims("并非"+rule.Conclusion, rule.Conclusion, checks) == "" {
		t.Fatal("removed negation")
	}
	source := "申请人于2027年5月1日或以后提交申请时，须核对指定账户。"
	checks = []policy.Check{{Topic: "指定账户", Conclusion: source}}
	if checkPolicyClaims(source, strings.Replace(source, "或以后", "或之后", 1), checks) != "" {
		t.Fatal("equivalent inclusive boundary")
	}
	if checkPolicyClaims(source, strings.Replace(source, "或以后", "之后", 1), checks) == "" {
		t.Fatal("excluded boundary day")
	}
}
