package seo

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
)

func anchoredAudit(ref, kind, fields string) string {
	return `{"status":"suggested","reason":"提示","warnings":[],"findings":[{"ref":"` + ref + `","kind":"` + kind + `","reason":"核对上下文"` + fields + `}]}`
}

func TestReviewSentenceBoundaries(t *testing.T) {
	in := sampleBody("第一句含有“他说：多少钱？1.5万元”及括号（例外；保留）。 请提前做好准备；其他事项。")
	blocks := reviewBlocks(in)
	if len(blocks) != 1 || len(blocks[0].Sentences) != 3 {
		t.Fatalf("split %+v", blocks)
	}
	raw := anchoredAudit("B1.S2", "wording", `,"after":"请提前准备；"`)
	out, err := ParseBody(in, raw)
	if err != nil || len(out.Findings) != 1 || !out.Findings[0].Replaceable || out.Findings[0].Before != "请提前做好准备；" || out.Findings[0].Basis[0].Quote != out.Findings[0].Before {
		t.Fatalf("anchor %+v %v", out, err)
	}
	for _, invalid := range []string{strings.Replace(raw, "B1.S2", "B2.S1", 1), strings.Replace(raw, "B1.S2", "B1.S20", 1), strings.Replace(raw, `"ref"`, `"ref":"B1.S1","ref"`, 1), anchoredAudit("B1.S2", "policy", `,"after":"擅自填入"`)} {
		if _, err := ParseBody(in, invalid); err == nil {
			t.Error("invalid ref or forged result accepted")
		}
	}
	in.Blocks[0].Text += "请提前做好准备；"
	r, err := ParseBody(in, raw)
	if err != nil || r.Findings[0].Replaceable {
		t.Fatal("ambiguous text")
	}
}

func TestReviewPolicyScopeAndRefs(t *testing.T) {
	p := policy.Check{ID: "K2V1", Program: "进修", SubjectType: "受养人", Topic: "就业", Conditions: "保证人来港就读时", Exceptions: "须先取得许可", Conclusion: "保证人来港就读时，受养人在港就业须先取得许可。", Sources: []policy.Source{{Quote: "核实依据"}}}
	review := func(text, heading, id string) BodyResult {
		t.Helper()
		in := sampleBody(text)
		in.Blocks[0].Heading = heading
		in.Policies = []policy.Check{p}
		out, err := ParseBody(in, anchoredAudit("B1.S1", "policy", `,"evidence_id":"`+id+`"`))
		if err != nil || len(out.Findings) == 0 {
			t.Fatalf("invalid %+v %v", out, err)
		}
		return out
	}
	valid := "配偶持受养人签证可在港受雇，无须另行申请工作签证；"
	out := review(valid+"子女另行申请入学。", "进修家庭", p.ID)
	if !out.Findings[0].Replaceable || out.Findings[0].Before != valid || out.Findings[0].After != p.Conclusion {
		t.Fatalf("valid policy %+v", out)
	}
	for _, r := range []BodyResult{
		review(valid, "专才配偶", p.ID), review(valid, "", "K2V2"), review("受养人配偶可以在港工作，子女可以读书。", "", p.ID),
		review("TTPS受养人配偶可以在香港工作。", "", p.ID), review("有人说受养人可以在香港工作。", "", p.ID),
		review("非受养人可以在香港工作。", "", p.ID), review("配偶可以在香港工作。", "", p.ID),
	} {
		for _, f := range r.Findings {
			if f.Replaceable || f.After != "" {
				t.Errorf("unsafe %+v", r)
			}
		}
	}
	for _, tc := range []struct {
		topic, subject, text string
		ok                   bool
	}{
		{"换工作", "雇主", "换雇主必须等批复。", true}, {"换工作", "雇主", "雇主应提供工作证明。", false},
		{"CSPA", "子女", "孩子的CSPA年龄须符合要求。", true}, {"CSPA", "子女", "孩子只有十八岁。", false},
	} {
		q := policy.Check{Topic: tc.topic, SubjectType: tc.subject}
		if policySentence(tc.text, tc.text, q) != tc.ok {
			t.Errorf("wrong scope %q", tc.text)
		}
	}
}

func TestReviewDoesNotPromoteBadParaphrases(t *testing.T) {
	for _, pair := range [][2]string{{"子女低于18岁可申请。", "子女高于18岁可申请。"}, {"在入境前提交。", "在入境后提交。"}, {"需在10天内申请。", "需在20天内申请。"}} {
		r, err := ParseBody(sampleBody(pair[0]), bodyCandidate("wording", pair[0], pair[1]))
		if err != nil || len(r.Findings) != 1 || r.Findings[0].Replaceable || r.Findings[0].After != "" || r.Findings[0].Severity != "advisory" || r.Status != "keep" {
			t.Errorf("unsafe wording %+v %v", r, err)
		}
	}
}

func TestPolicyChecksKeepConditionsAndDate(t *testing.T) {
	p := policy.Check{Topic: "指定账户", SubjectType: "申请人", EventType: "净资产审查申请提交", Conditions: "净资产审查申请提交于2028年4月9日或之后", Conclusion: "申请人须使用指定账户。", Exceptions: "个别情形另核"}
	if checkPolicyClaims(p.Conclusion, p.Conclusion, []policy.Check{p}) == "" {
		t.Fatal("incomplete evidence")
	}
	for _, date := range []string{"2028-04-08", "4月9日前", "2028年4月9日之后"} {
		s := "申请人的净资产审查申请提交于" + date + "，须使用指定账户。"
		if policySentence(s, s, p) {
			t.Errorf("wrong event date accepted: %s", date)
		}
	}
	if checkPolicyClaims("", "核对签证有效期、入境安排和相关文件。", []policy.Check{p}) != "" {
		t.Fatal("neutral checklist")
	}
	if checkPolicyClaims("", "核对签证有效期为三年。", []policy.Check{p}) == "" {
		t.Fatal("specific validity claim")
	}
}

func TestReviewedSentenceDoesNotCoverRepeatedClaim(t *testing.T) {
	in := sampleBody("配偶持受养人签证可以在香港工作。配偶持受养人签证可以在香港工作，无须另行申请。")
	in.Policies = []policy.Check{{ID: "K1V1", Program: "进修", SubjectType: "受养人", Topic: "就业", Conclusion: "保证人来港就读时，受养人须获许可后就业。", Sources: []policy.Source{{Quote: "核实依据"}}}}
	r, err := ParseBody(in, anchoredAudit("B1.S1", "policy", `,"evidence_id":"K1V1"`))
	if err != nil || r.Status != "needs_review" {
		t.Fatalf("second claim was ignored %+v %v", r, err)
	}
}
