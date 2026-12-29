package writing

import (
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

func TestReviewOptionalSuggestions(t *testing.T) {
	w := exampleReviewWork()
	step := Step{Stage: "review"}
	_, tag := w.reviewUnits(step)
	raw := `{"batch":"` + tag + `","context":[1,2],"issues":[],"suggestions":["可举例。","可举例。"],"next":"complete"}`
	outcome, err := w.parseReview(step, raw)
	if err != nil || outcome != OK || len(w.issues) != 0 || !slices.Equal(w.suggestions, []string{"可举例。"}) || w.coverage.Status != "no_policy" {
		t.Fatalf("可选建议阻断通过 %v %v %+v", outcome, err, w.suggestions)
	}
	for _, bad := range []string{strings.Replace(raw, `"issues":[]`, `"issues":["关键结论冲突"]`, 1), strings.Replace(raw, `"complete"`, `"evidence"`, 1), strings.Replace(raw, "可举例。", "电话：13800000000", 1), strings.Replace(raw, "[1,2]", "[1]", 1)} {
		trial := exampleReviewWork()
		if got, _ := trial.parseReview(step, bad); got == OK {
			t.Fatal("建议不能掩盖证据缺口、风险信息或遗漏")
		}
	}
}

func TestOnlyQuestionAndAbstractNouns(t *testing.T) {
	for _, tc := range []struct {
		text string
		risk bool
	}{
		{"报名就能获得席位吗？", false},
		{"报名就能获得席位吗？建议先核对日程", false},
		{"报名就能获得席位吗？建议先核对，配偶无需申请", true},
		{"不能因为完成登记，就假设已经获得安排。", false},
		{"不必马上推断面谈结果。", false},
		{"不能因为完成登记，就认定家属可以工作。", true},
		{"将可行性评估放到正式申请之前。", false},
		{"申请人必须年满十八岁就能报名吗？", true},
		{"投资两万元就能获批吗？", true},
		{"配偶不能就业的限制能取消吗？", true},
		{"完成可行性评估即可申请。", true},
		{"报名就能获批。", true},
	} {
		body := coverageSample(tc.text)
		ref, other := "B1.S1", 0
		if _, tail, ok := strings.Cut(tc.text, "？"); ok && tail != "" {
			body = coverageSample("核对记录。")
			body.title = tc.text
			ref, other = "H1", 1
		}
		checks := contextReviews(body)
		checks[other].verdict = "unverified"
		if result := checkWritingCoverage(body, checks, nil); slices.Contains(result.unverified, ref) != tc.risk {
			t.Errorf("风险预期 %v %s %+v", tc.risk, tc.text, result)
		}
	}
}

func TestReviewMixedFactWithOpinion(t *testing.T) {
	w := exampleReviewWork()
	rule := policytest.Example()
	rule.Program = "青岚计划"
	rule.Conditions, rule.Exceptions = "无", "无"
	rule.Conclusion = "受养人须先获得许可方可受雇。"
	rule.Sources[0].Quote = rule.Conclusion
	w.title = "香港青岚计划受养人就业指南"
	w.in.Subject = w.title
	const fact = "受养人须先获得许可方可受雇，"
	w.candidate[0].Text = fact + "因此我们认为应当先做好家庭分工。"
	v := policytest.Version(1, rule, evidence.ScopeIndex(rule.Scope))
	repo := &adoptionStore{version: v}
	row := repository.WritingScope{PolicyID: 7, Version: 1, Scope: evidence.ScopeIndex(rule.Scope)}
	w.scopes = []repository.WritingScope{row}
	w.searchHints = map[repository.WritingScope]writingHint{row: {conclusion: rule.Conclusion}}
	ref := writingReference{Key: 7}
	w.plan.References = []writingReference{ref}
	w.lookup = &writingSearch{
		catalogue: w.scopes,
		allowed:   map[writingReference][]repository.WritingScope{ref: {row}},
	}
	proofs, gaps, err := w.resolvePlanProofs(repo)
	if err != nil || len(proofs) != 1 || len(gaps) > 0 || len(repo.events) != 1 {
		t.Fatalf("应只核对一次 %v %v %d", err, gaps, len(proofs))
	}
	w.proofs = proofs
	step := Step{Stage: "review"}
	units, tag := w.reviewUnits(step)
	if len(units) != 3 || units[1].Text != fact || units[1].Text+units[2].Text != w.candidate[0].Text {
		t.Fatalf("错误切分 %+v", units)
	}
	raw := `{"batch":"` + tag + `","context":[1,3],"supported":[{"n":2,"evidence_ids":["K7V1"]}],"issues":[],"next":"complete"}`
	if outcome, err := w.parseReview(step, raw); err != nil || outcome != OK || w.coverage.Status != "supported" || w.checks[2].Status != "context" {
		t.Fatalf("应核实事实并保留观点 %v %v %+v %v", outcome, err, w.checks, w.issues)
	}
	w.candidate[0].Text = fact + "因此我们认为申请人可以直接受雇。"
	_, next := w.reviewUnits(step)
	if outcome, err := w.parseReview(step, strings.Replace(raw, tag, next, 1)); err != nil || outcome == OK || w.checks[2].Status != "unverified" {
		t.Fatalf("观点不能包装权利 %v %v %+v", outcome, err, w.checks)
	}
	for _, s := range []string{"他说：“想去看展，因此我们认为很有意思”。", "须先登记，未成年人除外。", "行程（周末，因此我们建议早些出发）已确定。"} {
		if len(writingSentences(s)) != 1 {
			t.Fatalf("不应截断原句 %s", s)
		}
	}
}
