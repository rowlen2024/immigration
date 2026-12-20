package seo

import (
	"encoding/json"
	"mygo-immigration/backend/internal/policy"
	"strings"
	"testing"
)

func pairedFacts() BodyInput {
	text := "配偶持受养人签证可在港受雇，无须另行申请工作签证。"
	in := sampleBody(text)
	p := policy.Check{ID: "K2V1", Program: "进修", SubjectType: "受养人", Topic: "就业", Conditions: "保证人来港就读时", Exceptions: "须先取得许可", Conclusion: "保证人来港就读时，受养人在港就业须先取得许可。", CheckedAt: "2026-12-20", ValidFrom: "2026-12-20", Sources: []policy.Source{{Quote: "核实依据", URL: "https://www.immd.gov.hk/secret"}}}
	in.Blocks = append(in.Blocks, BodyBlock{ID: "B2", Kind: "paragraph", Text: text})
	in.Review = &policy.FactMatch{FactRevision: "private-receipt", Complete: true, Facts: []policy.Fact{}}
	for _, b := range in.Blocks {
		in.Review.Facts = append(in.Review.Facts, policy.Fact{FactRef: b.ID + ".S1.F1", BlockID: b.ID, Quote: text, Role: "assertion", Status: "matched", Scope: policy.Scope{Program: p.Program, Topic: p.Topic, SubjectType: p.SubjectType}, Checks: []policy.Check{p}})
	}
	in.Policies = FactChecks(in.Review.Facts)
	return in
}

const verdict1 = `{"fact_ref":"B1.S1.F1","verdict":"conflict","evidence_id":"K2V1","reason":"缺少就业许可。"}`
const verdict2 = `{"fact_ref":"B2.S1.F1","verdict":"conflict","evidence_id":"K2V1","reason":"第二处也缺少就业许可。"}`

func responseWithFacts(vs ...string) string {
	return `{"status":"keep","findings":[],"reason":"逐条复核","warnings":[],"assessments":[` + strings.Join(vs, ",") + `]}`
}
func TestFactGroupingAndReceipts(t *testing.T) {
	in := pairedFacts()
	_, sent := BodyPrompt(in, Rules{}, Rules{})
	if strings.Contains(sent, "secret") || strings.Contains(sent, "2026-12-20") || strings.Contains(sent, "private-receipt") || strings.Count(sent, "核实依据") != 1 {
		t.Fatal(sent)
	}
	out, err := ParseBody(in, responseWithFacts(verdict1, verdict2))
	if err != nil || len(out.Findings) != 2 || !out.Findings[0].Replaceable || out.Findings[1].Replaceable || len(out.Groups) != 1 || len(out.Groups[0].BlockIDs) != 2 || out.ReadyForSEO() {
		t.Fatalf("repeated positions: %+v %v", out, err)
	}
	out, err = ParseBody(in, responseWithFacts(verdict1))
	if err != nil || out.Complete || out.ReadyForSEO() || len(out.FactResults) != 2 || out.FactResults[1].IssueCode != "incomplete" {
		t.Fatal("omission must be visible", err, out)
	}
	for _, v := range []string{verdict1, strings.Replace(verdict2, "K2V1", "K1V2", 1), strings.Replace(verdict2, "B2.", "B3.", 1)} {
		if _, e := ParseBody(in, responseWithFacts(verdict1, v)); e == nil {
			t.Fatal("untrusted reference", v)
		}
	}
	in.Review.Facts[1].Checks = []policy.Check{{ID: "K3V1"}}
	if _, e := ParseBody(in, responseWithFacts(verdict1, verdict2)); e == nil {
		t.Fatal("cross-scope evidence accepted")
	}
	in.Review = nil
	old, e := ParseBody(in, emptyAudit)
	rendered, _ := json.Marshal(old)
	if e != nil || strings.Contains(string(rendered), "fact_results") || strings.Contains(string(rendered), "complete") {
		t.Fatal("legacy drift", e, string(rendered))
	}
}
func TestFactRecheckAvoidsRepeatingExistingConclusion(t *testing.T) {
	in := pairedFacts()
	first := &in.Review.Facts[0]
	first.Quote = first.Checks[0].Conclusion
	in.Blocks[0].Text = first.Quote
	supported := strings.Replace(verdict1, "conflict", "supported", 1)
	out, err := ParseBody(in, responseWithFacts(supported, verdict2))
	if err != nil || out.ReadyForSEO() {
		t.Fatalf("second conflicting position must still block: %+v %v", out, err)
	}
	for _, f := range out.Findings {
		if f.After != "" || f.Replaceable {
			t.Fatalf("duplicate replacement on recheck: %+v", f)
		}
		if f.FactRef == "B2.S1.F1" && f.Severity == "blocking" && strings.Contains(f.Reason, "已有完整政策结论") {
			return
		}
	}
	t.Fatalf("missing unresolved position: %+v", out)
}

func TestFactVerdictDoesNotOverruleGuards(t *testing.T) {
	in := pairedFacts()
	good := strings.ReplaceAll(responseWithFacts(verdict1, verdict2), "conflict", "supported")
	out, err := ParseBody(in, good)
	if err != nil || out.ReadyForSEO() {
		t.Fatal("known employment risk", err, out)
	}
	for _, s := range []string{"签证通过率高达99%。", "包批。", "20岁4个月减15个月等于19岁3个月。", "任何一段断档，会打断七年。"} {
		b := sampleBody(s)
		b.Review = &policy.FactMatch{Complete: true}
		result, e := ParseBody(b, responseWithFacts())
		if e != nil || result.ReadyForSEO() || len(result.Findings) == 0 {
			t.Fatal(s, result, e)
		}
	}
	b := sampleBody("如何核对受养子女的就学资格？")
	b.Review = &policy.FactMatch{Complete: true, Facts: []policy.Fact{{BlockID: "B1", Quote: b.Blocks[0].Text, Role: "question", Status: "unavailable", FactRef: "B1.S1.F1"}}}
	v := responseWithFacts(`{"fact_ref":"B1.S1.F1","verdict":"context","reason":"问题没有预设结论。"}`)
	out, err = ParseBody(b, v)
	if err != nil || !out.ReadyForSEO() || out.FactResults[0].IssueCode != "context_only" {
		t.Fatal("genuine question", out, err)
	}
	b.Review.Complete = false
	out, err = ParseBody(b, v)
	if err != nil || out.ReadyForSEO() {
		t.Fatal("overflow", out, err)
	}
	b.Review.Complete = true
	b.Blocks[0].Text = "子女一定可以入读大学吗？"
	b.Review.Facts[0].Quote = b.Blocks[0].Text
	out, err = ParseBody(b, v)
	if err != nil || out.ReadyForSEO() {
		t.Fatal("loaded question", out, err)
	}
}
func TestFactRiskOutsideMatchedEvidence(t *testing.T) {
	in := sampleBody("高才通续签期限固定为10年。")
	p := policy.Check{ID: "K2V1", Topic: "续签期限", Conclusion: "高才通受聘人士一般可获批不多于三年。"}
	in.Review = &policy.FactMatch{Complete: true, Facts: []policy.Fact{{FactRef: "B1.S1.F1", Role: "assertion", BlockID: "B1", Quote: in.Blocks[0].Text, Checks: []policy.Check{p}, Status: "matched"}}}
	answer := responseWithFacts(strings.Replace(verdict1, "conflict", "supported", 1))
	for _, s := range []string{"高才通续签期限固定为10年。", "高才通续签期限为10年。", "高才通续签期限固定为3年。"} {
		in.Blocks[0].Text = s
		in.Review.Facts[0].Quote = s
		r, e := ParseBody(in, answer)
		if e != nil || r.ReadyForSEO() || len(r.Findings) != 1 || r.Findings[0].Replaceable {
			t.Fatal("unsupported term", r, e)
		}
	}
	in = sampleBody("申请材料由公司提交。")
	in.Review = &policy.FactMatch{Complete: true}
	for _, item := range []string{`{"ref":"B1.S1","kind":"wording","after":"申请材料由本人提交。","reason":"改写主体"}`, `{"ref":"B1.S8","kind":"conflict","reason":"错位"}`, `{"ref":"B1.S1","kind":"unverified","reason":"尚未证明"}`} {
		r, e := ParseBody(in, strings.Replace(responseWithFacts(), `"findings":[]`, `"findings":[`+item+`]`, 1))
		if e != nil || r.ReadyForSEO() || len(r.Findings) > 0 && r.Findings[0].Replaceable {
			t.Fatal("untrusted extra", r, e)
		}
	}
	in = pairedFacts()
	in.Blocks[0].Text = "有人说受养人配偶可在港受雇。"
	in.Review.Facts[0].Quote = in.Blocks[0].Text
	r, e := ParseBody(in, responseWithFacts(verdict1, verdict2))
	if e != nil || r.ReadyForSEO() {
		t.Fatal(e)
	}
	for _, item := range r.Findings {
		if item.BlockID == "B1" && item.Replaceable {
			t.Fatal("reported claim overwritten")
		}
	}
}

func TestFactSEOClaimsArePositionBound(t *testing.T) {
	in := pairedFacts()
	p := in.Policies[0]
	page := Input{Excerpt: p.Conclusion, Extra: &Materials{ReviewRevision: "internal-revision", Rebuild: true, Facts: in.Review.Facts, Policies: in.Policies}}
	if checkOutput(page, p.Conclusion, "") == "" {
		t.Fatal("a conclusion outside the matched sentence was accepted")
	}
	_, user := Prompt(page, "seo-page", Rules{}, Rules{})
	if strings.Contains(user, "internal-revision") || strings.Contains(user, "https://") || strings.Contains(user, "2026-12-20") {
		t.Fatal("private metadata", user)
	}
	page.Extra.Facts[0].Quote = p.Conclusion
	if issue := checkOutput(page, p.Conclusion, ""); issue != "" {
		t.Fatalf("verified text: %s", issue)
	}
	if checkOutput(page, "受养人可以无条件在香港工作。", "") == "" {
		t.Fatal("unsubstantiated claim")
	}
}
