package seo

import (
	"encoding/json"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
)

func sampleBody(text string) BodyInput {
	return BodyInput{PageType: "news", Subject: "进修受养人", Blocks: []BodyBlock{{ID: "B1", Kind: "paragraph", Text: text}}}
}
func bodyCandidate(kind, before, after string, refs ...string) string {
	f := map[string]any{"kind": kind, "before": before, "after": after, "severity": "advisory", "block_id": "B1", "reason": "核对正文内容", "basis": []BodyBasis{{"B1", before}}}
	if len(refs) > 0 {
		f["evidence_ids"] = refs
	}
	b, _ := json.Marshal(map[string]any{"status": "suggested", "findings": []any{f}, "warnings": []string{}, "reason": "建议调整"})
	return string(b)
}

const emptyAudit = `{"status":"keep","findings":[],"reason":"未发现问题","warnings":[]}`

func TestBodyValidationAndArithmetic(t *testing.T) {
	for _, s := range []string{"FAQ　Q：伴侣随行要准备什么？", "申请条件\nFAQ Q:孩子什么时候申请？"} {
		if Sensitive(s) {
			t.Errorf("FAQ question rejected")
		}
	}
	for _, s := range []string{"FAQ Q：12345678", "FAQ　Q：是否需要在港居住？联系 QQ：1234567", "FAQ　Q：孩子微信：abc_12345", "FAQ　Q：请联系 139 0000 0000"} {
		if !Sensitive(s) {
			t.Error("contact not blocked")
		}
	}
	in := sampleBody("年龄试算 ＝ 20岁4个月 － 15个月 ＝ 19岁3个月。")
	in.Partial = true
	if reason, _ := in.Validate(); reason != "" {
		t.Fatal(reason)
	}
	r, err := ParseBody(in, emptyAudit)
	if err != nil || r.Status != "suggested" || !r.Partial || len(r.Findings) != 1 || !r.Findings[0].Replaceable || r.Findings[0].After != "19岁1个月" || r.Findings[0].Severity != "blocking" {
		t.Fatalf("arithmetic %+v %v", r, err)
	}
	in.Blocks[0].Kind = "table_row"
	r, err = ParseBody(in, emptyAudit)
	if err != nil || r.Status != "needs_review" || r.Findings[0].After != "" {
		t.Fatalf("read-only blocks %+v %v", r, err)
	}
	for _, s := range []string{"20岁4个月减去15个月得到19岁1个月", "2028-04-09", "20岁12个月减去15个月得到19岁3个月", "120岁4个月减去15个月得到19岁3个月"} {
		if len(arithmetic(s)) != 0 {
			t.Errorf("unsafe calculation %s", s)
		}
	}
	for _, s := range []string{"", "<b>HTML</b>", "https://untrusted.example", strings.Repeat("文", 4001), "138 0013 8000"} {
		if reason, _ := sampleBody(s).Validate(); reason == "" {
			t.Fatal("missing input validation")
		}
	}
	in.Blocks = append(in.Blocks, in.Blocks[0])
	if reason, _ := in.Validate(); reason == "" {
		t.Fatal("duplicate block ids")
	}
	in.Blocks = []BodyBlock{{ID: "B1", Kind: "paragraph", Text: "13800"}, {ID: "B2", Kind: "list_item", Text: "130000"}}
	if _, sensitive := in.Validate(); !sensitive {
		t.Fatal("split contact")
	}
}

func TestBodyRestrictsUnsafeEdits(t *testing.T) {
	cases := []struct {
		kind, before, after, content string
		allowed                      bool
	}{
		{"wording", "请提前做好准备", "请提前准备", "请提前做好准备。", true},
		{"duplicate", "再次核实", "核实", "再次核实，再次核实", false},
		{"wording", "不能工作", "可以工作", "不能工作", false},
		{"wording", "申请材料", "保证获批", "申请材料", false},
		{"wording", "可提交申请", "须提交申请", "可提交申请", false},
		{"wording", "专才续签", "优才续签", "专才续签", false},
		{"wording", "一共30天", "一共60天", "一共30天", false},
		{"policy", "申请材料", "免签入境", "申请材料", false},
		{"arithmetic", "总额五万", "总额六万", "总额五万", false},
	}
	for _, tc := range cases {
		out, err := ParseBody(sampleBody(tc.content), bodyCandidate(tc.kind, tc.before, tc.after))
		if err != nil || len(out.Findings) != 1 || out.Findings[0].Replaceable != tc.allowed || (!tc.allowed && out.Findings[0].After != "") {
			t.Errorf("%s %+v %v", tc.before, out, err)
		}
	}
	for _, raw := range []string{
		bodyCandidate("wording", "错误原句", "新表述"),
		bodyCandidate("wording", "请核对", "<html>"),
		strings.Replace(bodyCandidate("wording", "请核对", "请确认"), "B1", "B2", 1),
		strings.Replace(emptyAudit, `"findings":[]`, `"findings":[],"status":"suggested"`, 1),
	} {
		if _, err := ParseBody(sampleBody("请核对"), raw); err == nil {
			t.Fatal("bad evidence or payload accepted")
		}
	}
}

func TestVerifiedCorrectionAndRebuild(t *testing.T) {
	before := "受养人配偶可以在香港工作"
	after := "保证人来港就读时，受养人就业须事先获许可"
	in := sampleBody(before)
	p := policy.Check{ID: "K1V1", Topic: "就业", SubjectType: "受养人", Conditions: "保证人来港就读时", Conclusion: after, Sources: []policy.Source{{URL: "https://official.example/", Quote: "受养人就业须事先获许可"}}}
	in.Policies = []policy.Check{p}
	for _, tc := range []struct {
		ref, after string
		allowed    bool
	}{
		{"K1V1", after, true}, {"wrong", after, false}, {"K1V1", "配偶不得就业", false},
	} {
		out, err := ParseBody(in, bodyCandidate("policy", before, tc.after, tc.ref))
		if err != nil || len(out.Findings) < 1 || out.Findings[0].Replaceable != tc.allowed {
			t.Errorf("source check %+v %v", out, err)
		}
	}
	system, user := BodyPrompt(in, Rules{}, Rules{})
	if strings.Contains(system, before) || strings.Contains(user, "official.example") || !strings.Contains(user, p.ID) {
		t.Fatalf("rules and evidence were mixed")
	}
	page := Input{PageType: "news", Subject: in.Subject, Title: "香港进修", Description: before, Excerpt: after}
	answer := modelAnswer("进修受养人就业有何限制？", after, after)
	expectStatus(t, page, answer, "needs_review")
	page.Extra = &Materials{Rebuild: true, Policies: []policy.Check{p}}
	result := expectStatus(t, page, answer, "suggested")
	if result.Apply.Title.Allowed {
		t.Fatal("partial application must not retain old false claim")
	}
	if !result.Apply.Description.Allowed {
		t.Fatal("safe combination with unchanged title was blocked")
	}
	if policySentence("受养人须提交学费证明", "受养人须提交学费证明", p) {
		t.Fatal("same applicant but unrelated topic")
	}
	for _, sentence := range []string{"主申请人可以就业", "高才通受养人可以就业"} {
		if policySentence(sentence, sentence, p) {
			t.Fatalf("unrelated applicant or program: %s", sentence)
		}
	}
	expectStatus(t, page, `{"status":"suggested","focus":"就业","reason":"旧文案","warnings":[],"basis":[{"source":"title","quote":"香港进修"}],"suggestion":{"title":"香港进修常见问题","description":"受养人就业有何限制？"}}`, "needs_review")
	expectStatus(t, page, modelAnswer("进修受养人就业有何限制？", "受养人可以直接就业", after), "needs_review")
}

func TestCategoryProjectBasis(t *testing.T) {
	p := ProjectMaterial{Ref: "P1", Name: "希腊25万欧购房移民", Country: "希腊"}
	in := Input{Subject: "购房移民", Excerpt: "比较房产要求和申请条件", Extra: &Materials{Projects: []ProjectMaterial{p}}}
	raw := `{"status":"suggested","focus":"房产要求","reason":"提供地区","warnings":[],"basis":[{"source":"project","segment":"P1","quote":"希腊"}],"suggestion":{"title":"购房移民｜希腊","description":"比较希腊购房移民的房产要求。"}}`
	withoutProject := in
	withoutProject.Extra = nil
	if _, err := Parse(withoutProject, raw); err == nil {
		t.Fatal("未提供项目材料时不应接受项目来源")
	}
	out := expectStatus(t, in, raw, "suggested")
	if len(out.ContextBasis) != 1 || out.ContextBasis[0].Ref != p.Ref || len(out.Basis) != 0 {
		t.Fatal("source attribution")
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
