package seo

import (
	"strings"
	"testing"
)

// TestCategoryProjectBasis 仅展示本次类目材料中可以定位的项目引文。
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
	missing := expectStatus(t, in, strings.Replace(raw, "P1", "P2", 1), "suggested")
	if len(missing.ContextBasis) != 0 || len(missing.Issues) != 1 {
		t.Fatal("错误的项目编号不应展示为有效引文", missing)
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

// 旧规则会因原稿或候选中的算式错误而丢弃整份建议。
func TestSEOArithmeticDoesNotBlockEditing(t *testing.T) {
	const formula = "10岁2个月减去3个月等于10岁1个月"
	in := Input{PageType: "default", Subject: "年龄计算", Body: "核对示例。\n" + formula + "。"}
	expectStatus(t, in, modelAnswer("核对年龄计算", "请核对示例。", "核对示例"), "suggested")
	in.Body = "核对示例：10岁2个月减去3个月等于9岁11个月。"
	expectStatus(t, in, modelAnswer("核对年龄计算", formula+"。", in.Body), "suggested")
}
