package seo

import (
	"encoding/json"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
)

func TestClassEnumerationAndColumnLabels(t *testing.T) {
	source := "按条件区分高才通的A、B、C三类。"
	in := Input{
		PageType: "default",
		Subject:  "高才通分类",
		Body:     source,
	}
	expectStatus(t, in, modelAnswer("高才通 A/B/C 类条件", "对比高才通 A、B、C 三类条件。", source), "suggested")
	expectStatus(t, in, modelAnswer("高才通A类条件", "高才通B类条件。", source), "needs_review")
	expectStatus(t, in, modelAnswer("高才通A/B/D类条件", "对比高才通条件。", source), "needs_review")
	for _, s := range []string{"第三类", "A/B/C四类", "A、A两类"} {
		if expandClasses(s) != s {
			t.Fatalf("unexpected category expansion %s", s)
		}
	}

	source = "高才通首次逗留期限 A类15个月 续签核心要求 核对雇佣资料"
	in.Body = source
	expectStatus(t, in, modelAnswer("高才通A类", "高才通A类首次逗留15个月。", source), "suggested")
	expectStatus(t, in, modelAnswer("高才通A类", "高才通A类续签15个月。", source), "needs_review")
	in.Body = "高才通首次逗留期限 B/C类12个月 15个月 续签核心要求 核对雇佣资料"
	expectStatus(t, in, modelAnswer("高才通B/C类", "高才通B/C类首次逗留15个月。", in.Body), "needs_review")
}

func TestNumericBasisKeepsVerifiedSegment(t *testing.T) {
	in := Input{
		PageType: "news",
		Subject:  "续签要求",
		Body:     "甲类续签24个月。\n乙类续签24个月。",
	}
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
	in.Body = strings.ReplaceAll(in.Body, "\n", "")
	expectStatus(t, in, tagged("E1"), "needs_review")
	expectStatus(t, in, modelAnswer("续签要求", "乙类续签24个月。", "乙类续签24个月"), "suggested")
}

func TestAgeEvidencePoint(t *testing.T) {
	source := "子女首次获签时未满16岁。"
	in := Input{
		PageType: "news",
		Subject:  "子女资格",
		Body:     source,
	}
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

// TestCategoryProjectBasis 验证类目引用只能指向当前项目，不能从名称推导金额或修改项目编号。
func TestCategoryProjectBasis(t *testing.T) {
	p := ProjectMaterial{
		Ref:     "P1",
		Name:    "希腊25万欧购房移民",
		Country: "希腊",
	}
	in := Input{
		Subject: "购房移民",
		Body:    "比较房产要求和申请条件",
		Extra: &Materials{
			Projects: []ProjectMaterial{p},
		},
	}
	raw := `{"status":"suggested","focus":"房产要求","reason":"提供地区","warnings":[],"basis":[{"source":"project","segment":"P1","quote":"希腊"}],"suggestion":{"title":"购房移民｜希腊","description":"比较希腊购房移民的房产要求。"}}`
	withoutProject := in
	withoutProject.Extra = nil
	if _, err := Parse(withoutProject, raw); err == nil {
		t.Fatal("未提供项目材料时不应接受项目来源")
	}
	out := expectStatus(t, in, raw, "suggested")
	if len(out.ContextBasis) != 1 || out.ContextBasis[0].Ref != p.Ref || len(out.Basis) != 0 {
		t.Fatal("项目来源标记不一致")
	}
	expectStatus(t, in, strings.Replace(raw, "P1", "P2", 1), "needs_review")
	expectStatus(t, in, strings.Replace(raw, "购房移民｜希腊", "购房移民｜希腊25万欧", 1), "needs_review")
	for _, name := range []string{"美国L-1签证", "美国O1杰出人才"} {
		in.Extra.Projects[0].Name = name
		answer := strings.ReplaceAll(raw, "希腊", name)
		expectStatus(t, in, answer, "suggested")
		expectStatus(t, in, strings.Replace(answer, "购房移民｜"+name, "购房移民｜"+name+"25万欧", 1), "needs_review")
		expectStatus(t, in, strings.Replace(answer, "购房移民｜"+name, "购房移民｜美国L-2签证", 1), "needs_review")
	}
}

// TestPolicyChecksKeepConditionsAndDate 验证适用日期、条件和例外必须完整出现在结论及原文中。
func TestPolicyChecksKeepConditionsAndDate(t *testing.T) {
	p := policy.Check{
		Topic:       "指定账户",
		SubjectType: "申请人",
		EventType:   "净资产审查申请提交",
		Conditions:  "净资产审查申请提交于2028年4月9日或之后",
		Conclusion:  "申请人须使用指定账户。",
		Exceptions:  "个别情形另核",
	}
	if checkPolicyClaims(p.Conclusion, p.Conclusion, []policy.Check{p}) == "" {
		t.Fatal("缺少条件和例外却通过了核验")
	}
	p.Conclusion = p.Conditions + "，" + p.Conclusion + p.Exceptions + "。"
	if why := checkPolicyClaims(p.Conclusion, p.Conclusion, []policy.Check{p}); why != "" {
		t.Fatal("完整条件和例外不应被拒绝", why)
	}
	for _, date := range []string{"2028-04-08", "4月9日前", "2028年4月9日之后"} {
		claim := strings.Replace(p.Conclusion, "2028年4月9日或之后", date, 1)
		if checkPolicyClaims(p.Conclusion, claim, []policy.Check{p}) == "" {
			t.Errorf("放行错误的事件日期 %s", date)
		}
	}
	if checkPolicyClaims("", "核对签证有效期、入境安排和相关文件。", []policy.Check{p}) != "" {
		t.Fatal("中性核对清单不应被拒绝")
	}
	if checkPolicyClaims("", "核对签证有效期为三年。", []policy.Check{p}) == "" {
		t.Fatal("无依据的具体期限不应通过")
	}
}
