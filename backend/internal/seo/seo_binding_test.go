package seo

import (
	"encoding/json"
	"strings"
	"testing"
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

// TestSEOUnrelatedPolicyText 验证正文其他段落中的政策措辞不会阻止采用有依据的 SEO 建议。
func TestSEOUnrelatedPolicyText(t *testing.T) {
	in := Input{
		PageType: "default",
		Subject:  "澳洲留学材料",
		Body:     "澳洲留学材料包括成绩单和课程说明。",
	}
	answer := modelAnswer("澳洲留学申请材料", "了解成绩单和课程说明。", in.Body)
	expectStatus(t, in, answer, "suggested")
	for _, paragraph := range []string{
		"甲校本课程学费为10万澳元。",
		"学生签证咨询中有人询问配偶是否无需工作许可。",
		"父母询问只有永居家庭才能申请校内宿舍的说法是否属实。",
		"另有读者咨询换雇主时是否必须先离职。",
	} {
		draft := in
		draft.Body += "\n" + paragraph
		expectStatus(t, draft, answer, "suggested")
	}
}

// TestSEOQuestionInSuggestion 验证建议可以概述原文的问题，但不能凭空补充原文没有的期限。
func TestSEOQuestionInSuggestion(t *testing.T) {
	in := Input{
		PageType: "default",
		Subject:  "换雇主手续",
		Body:     "办理换雇主手续前，是否必须先离职？",
	}
	expectStatus(t, in, modelAnswer("换雇主手续", "核对换雇主时是否必须先离职。", in.Body), "suggested")
	expectStatus(t, in, modelAnswer("换雇主手续", "核对换雇主时是否必须提前30天离职。", in.Body), "needs_review")
}

// TestSEOArithmeticIssue 核对算式冲突保留原文位置，禁止采用未经核实的 SEO 建议。
func TestSEOArithmeticIssue(t *testing.T) {
	// formula 是第二段包含错误整月计算的原句。
	const formula = "10岁2个月减去3个月等于10岁1个月"
	in := Input{
		PageType: "default",
		Subject:  "年龄计算",
		Body:     "核对示例。\n" + formula + "。",
	}
	got := expectStatus(t, in, modelAnswer("核对年龄计算", "请核对示例。", "核对示例"), "needs_review")
	if len(got.Issues) != 1 || got.Apply != nil {
		t.Fatal("算式冲突未阻止采用", got)
	}
	issue := got.Issues[0]
	if issue.Code != "arithmetic" || issue.Field != "body" || issue.Segment != "E2" || issue.Quote != formula || !issue.Blocking || !strings.Contains(issue.Reason, "9岁11个月") {
		t.Fatal("算式、原文位置或理由不符", issue)
	}

	// 原稿无误时，建议中新增的错误算式仍须指出正确结果。
	in.Body = "核对示例：10岁2个月减去3个月等于9岁11个月。"
	got = expectStatus(t, in, modelAnswer("核对年龄计算", formula+"。", in.Body), "needs_review")
	if !strings.Contains(got.Reason, "应为9岁11个月") {
		t.Fatal("未定位建议中的错误算式", got)
	}
}
