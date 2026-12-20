package seo

import (
	"encoding/json"
	"fmt"
	"mygo-immigration/backend/internal/policy"
	"slices"
	"strings"
	"testing"
)

func oneGuided(text, role string) BodyInput {
	in := sampleBody(text)
	quote := FactSentences(in)[0][0]
	in.Review = &policy.FactMatch{ReviewMode: policy.Guided, Complete: true, Facts: []policy.Fact{{FactRef: "B1.S1.F1", BlockID: "B1", Role: role, Quote: quote, ContextKind: FactContextKind(quote, role), Status: "unavailable"}}}
	return in
}

const contextItem = `{"fact_ref":"B1.S1.F1","verdict":"context","reason":"仅是提问或背景。"}`

// A single question may involve two different matters. Retain both facts
// even when neither one makes a policy assertion.
func TestGuidedBodyContextKinds(t *testing.T) {
	for _, tc := range []struct {
		text, role, kind string
		n                int
	}{
		{"假设尚无雇主。", "assertion", "hypothesis", 1},
		{"孩子今年12岁，打算赴港读两年中学，能否随行？", "question", "question", 2},
		{"子女快到16岁，别拖到最后。", "assertion", "guide", 1},
	} {
		in := oneGuided(tc.text, tc.role)
		entries := []string{contextItem}
		if tc.n == 2 {
			in.Review.Facts[0].Scope.Topic = "随行"
			second := in.Review.Facts[0]
			second.FactRef, second.Scope.Topic = "B1.S1.F2", "中小学入学"
			in.Review.Facts = append(in.Review.Facts, second)
			entries = append(entries, strings.Replace(contextItem, "F1", "F2", 1))
		}
		raw := responseWithFacts(entries...)
		r, err := ParseBody(in, raw)
		if err != nil || !r.ReadyForSEO() || len(r.FactResults) != tc.n || *r.Coverage.AssessedCount != tc.n || len(r.Findings) > 0 {
			t.Fatalf("%s: %+v %v", tc.kind, r, err)
		}
		for _, f := range r.FactResults {
			if f.ContextKind != tc.kind || f.Severity != "advisory" || f.IssueCode != "context_only" {
				t.Errorf("%s: %+v", tc.kind, f)
			}
		}
		for _, unsafe := range []string{strings.Replace(raw, "keep", "needs_review", 1), strings.Replace(raw, "context", "unverified", 1)} {
			rejected, err := ParseBody(in, unsafe)
			if err != nil || rejected.ReadyForSEO() {
				t.Errorf("model disagreement: %+v %v", rejected, err)
			}
		}
		in.Review.ReviewMode = ""
		legacy, err := ParseBody(in, raw)
		serialized, _ := json.Marshal(legacy)
		if err != nil || legacy.ReadyForSEO() || strings.Contains(string(serialized), "context_kind") || strings.Contains(string(serialized), "coverage") || strings.Contains(string(serialized), "occurrence_id") {
			t.Errorf("old protocol changed for %s: %s %v", tc.kind, serialized, err)
		}
	}
}
func TestGuidedPreparatoryActions(t *testing.T) {
	for _, s := range []string{
		"如打算收取薪金或在港生活，请先咨询银行开户流程。",
		"建议先核对银行开户材料。",
		"把出生日期和申请日期摆在一起，请律师按签证公告核对子女年龄。",
		"请律师根据最新签证公告核算CSPA年龄。",
		"核对担保资质——经营记录和雇佣资料——判断材料是否可用于申请。",
		"评估担保资质判断材料是否足以支持申请。",
	} {
		in := oneGuided(s, "assertion")
		r, err := ParseBody(in, responseWithFacts(contextItem))
		if err != nil || !r.ReadyForSEO() || r.FactResults[0].IssueCode != "context_only" {
			t.Errorf("guide %s: %+v %v", s, r, err)
		}
		// The service cannot overrule an unresolved model assessment.
		r, err = ParseBody(in, responseWithFacts(strings.Replace(contextItem, "context", "unverified", 1)))
		if err != nil || r.ReadyForSEO() {
			t.Errorf("unverified %s: %+v %v", s, r, err)
		}
	}
}

func TestGuidedBodyContextDoesNotAuthorizeClaims(t *testing.T) {
	for _, s := range []string{
		"核对银行开户材料，开户费全免。", "核对银行开户材料，应提交收入凭证。", "核对担保资质，提交材料即视为已满足要求。",
		"获批就能开户，可以提前了解银行的开户要求。", "自动开户是获批权益，可以提前了解银行开户要求。", "香港专才获批后，可以直接开户。", "如果在港工作就有资格，可以先核对银行开户材料。",
		"必须请律师按当月签证公告估算CSPA年龄。", "请律师按当月签证公告核算CSPA年龄即可锁龄。", "评估担保资质判断材料是否足以支持申请，材料齐全就一定获批。",
		"有香港雇主就一定符合资格。", "12岁半就一定能随行，对吗？", "只要读中学，孩子就自动取得入学资格吗？", "只要及时递件就一定可以锁龄。",
		"假设已经有雇主，就一定符合资格。", "孩子今年12岁半，读中学即可获得资格吗？", "孩子未满18岁能否自动入学？",
		"“所有申请人都能获批”", "有人说“符合资格”，但实际一定能入学。", "有人说“资格不限。", "有人认为：孩子未满18岁就自动符合资格。这一理解在以前基本成立。",
	} {
		in := oneGuided(s, "assertion")
		in.Review.Facts[0].ContextKind = "question"
		r, e := ParseBody(in, responseWithFacts(contextItem))
		if e != nil || r.ReadyForSEO() || len(r.Findings) == 0 {
			t.Errorf("%s: %+v %v", s, r, e)
		}
	}
	for _, q := range []string{"有人认为：孩子未满18岁就自动符合资格。这一理解不成立。", "有人说“所有子女均可入学”，这种说法是错误的。"} {
		r, e := ParseBody(oneGuided(q, "assertion"), responseWithFacts(contextItem))
		if e != nil || !r.ReadyForSEO() || r.FactResults[0].ContextKind != "refutation" {
			t.Errorf("%s: %+v %v", q, r, e)
		}
	}
	cross := oneGuided("有人认为：孩子未满18岁就自动符合资格。", "assertion")
	cross.Blocks = append(cross.Blocks, BodyBlock{ID: "B2", Kind: "paragraph", Text: "这一理解不成立。"})
	if r, e := ParseBody(cross, responseWithFacts(contextItem)); e != nil || r.ReadyForSEO() {
		t.Fatal("cross-block waiver", e, r)
	}
}

func TestGuidedBodyCoverageCaps(t *testing.T) {
	for _, n := range []int{0, 12, 13, 48, 49} {
		// Repeated phrases are distinct occurrences, including the 49th.
		in := sampleBody(strings.Repeat("包批。", n) + "应逐项核对。")
		in.Review = &policy.FactMatch{ReviewMode: policy.Guided, Complete: true}
		r, err := ParseBody(in, responseWithFacts())
		if err != nil || r.Complete != (n <= 48) || r.Partial || r.ReadyForSEO() != (n == 0) || len(r.Findings) != min(n, 48) {
			t.Fatalf("%d: %+v %v", n, r, err)
		}
		c := r.Coverage
		if *c.FindingCount != n || *c.ReturnedCount != len(r.Findings) || *c.AssessedCount != 0 || c.OmittedBlockIDs == nil || c.Reasons == nil {
			t.Errorf("invalid coverage %+v", c)
		}
		if n > 48 && (!slices.Contains(c.Reasons, "finding_limit") || !slices.Contains(c.OmittedBlockIDs, "B1")) {
			t.Fatal("lost overflow", c)
		}
		found := map[string]string{}
		for _, group := range r.Groups {
			for _, id := range group.OccurrenceIDs {
				if found[id] != "" {
					t.Fatal("duplicate occurrence", id)
				}
				found[id] = group.GroupID
			}
		}
		if len(found) != len(r.Findings) {
			t.Fatalf("group mismatch %d %d", len(found), len(r.Findings))
		}
		for i, f := range r.Findings {
			if f.OccurrenceID != fmt.Sprintf("O%d", i+1) || found[f.OccurrenceID] != f.GroupID || f.Replaceable {
				t.Error(f)
			}
		}
	}
}

func TestGuidedBodyEditsRespectContext(t *testing.T) {
	const calc = "20岁4个月 － 15个月 ＝ 19岁3个月"
	for _, tc := range []struct {
		text string
		edit bool
	}{
		{"年龄试算 ＝ " + calc + "。", true},
		{"有人说“" + calc + "”。", false},
		{"这是错误示例：“" + calc + "”。", false},
		{"“" + calc + "”", false},
	} {
		in := sampleBody(tc.text)
		in.Review = &policy.FactMatch{ReviewMode: policy.Guided, Complete: true}
		r, e := ParseBody(in, responseWithFacts())
		if e != nil || r.ReadyForSEO() || len(r.Findings) != 1 || r.Findings[0].Replaceable != tc.edit || tc.edit && r.Findings[0].After != "19岁1个月" {
			t.Errorf("%s: %+v %v", tc.text, r, e)
		}
	}
	in := pairedFacts()
	in.Review.ReviewMode = policy.Guided
	in.Blocks[0].Text = "“" + in.Blocks[0].Text + "”"
	in.Review.Facts[0].Quote = in.Blocks[0].Text
	r, e := ParseBody(in, responseWithFacts(verdict1, verdict2))
	if e != nil || len(r.Findings) != 2 || r.Findings[0].Replaceable || !r.Findings[1].Replaceable || len(r.Groups) != 2 {
		t.Fatal("quoted view handled as editable claim", r, e)
	}
}
func TestGuidedBodyGroupingAndOmissions(t *testing.T) {
	in := pairedFacts()
	in.Review.ReviewMode = policy.Guided
	in.Partial = true
	r, e := ParseBody(in, responseWithFacts(verdict1, verdict2))
	if e != nil || !r.Complete || !r.Partial || len(r.Groups) != 1 || len(r.Findings) != 2 || !r.Findings[0].Replaceable || r.Findings[1].Replaceable || r.ReadyForSEO() {
		t.Fatal("duplicated risk or unsafe write", r, e)
	}
	in.Review.Facts[1].EventDate = "2026-11-01"
	r, e = ParseBody(in, responseWithFacts(verdict1, verdict2))
	if e != nil || len(r.Groups) != 2 {
		t.Fatal("mixed dates", r, e)
	}
	in.Review.Coverage = &policy.Coverage{Reasons: []string{"position_limit"}, OmittedBlockIDs: []string{"B1"}}
	in.Review.Complete = false
	r, e = ParseBody(in, responseWithFacts(verdict1))
	if e != nil || r.Complete || !r.Partial || *r.Coverage.AssessedCount != 1 || !slices.Equal(r.Coverage.Reasons, []string{"position_limit", "missing_assessment"}) || !slices.Equal(r.Coverage.OmittedBlockIDs, []string{"B1", "B2"}) {
		t.Fatal("omissions", r, e)
	}
	if len(in.Review.Coverage.Reasons) != 1 || len(in.Review.Coverage.OmittedBlockIDs) != 1 {
		t.Fatal("modified preview")
	}
}
func TestGuidedBodyCellAnchorAndProtocol(t *testing.T) {
	in := pairedFacts()
	in.Review.ReviewMode = policy.Guided
	in.Blocks[0] = BodyBlock{ID: "B1", Kind: "table_row", Text: "项目 / 甲 / 乙"}
	in.Blocks[1] = BodyBlock{ID: "B2", Kind: "table_row", Text: "就业 / 可就业 / 需先取得许可"}
	f := in.Review.Facts[1]
	f.Quote = "可就业"
	f.TableCell = &policy.TableCell{HeaderBlockID: "B1", Column: 2}
	in.Review.Facts = []policy.Fact{f}
	system, user := BodyPrompt(in, Rules{}, Rules{})
	if !strings.Contains(system, "context_kind") || !strings.Contains(user, `"column":2`) || strings.Contains(user, "secret") || strings.Contains(user, "private-receipt") {
		t.Fatal("bad prompt", system, user)
	}
	r, e := ParseBody(in, responseWithFacts(verdict2))
	if e != nil || len(r.Findings) != 1 || r.Findings[0].Replaceable || r.Findings[0].Before != f.Quote || r.ReadyForSEO() {
		t.Fatal("wrong cell", r, e)
	}
	f.TableCell.Column++
	if _, e := ParseBody(in, responseWithFacts(verdict2)); e == nil {
		t.Fatal("wrong column accepted")
	}
	in = oneGuided("哪项需要核对？", "question")
	raw := responseWithFacts(contextItem)
	for _, item := range []string{`{"ref":"B2.S3","kind":"conflict","reason":"未知"}`, `{"ref":"B1.S1","kind":"wording","after":"任意","reason":"未授权"}`, `{"ref":"B1.S1","kind":"conflict","reason":"重复"},{"ref":"B1.S1","kind":"conflict","reason":"重复"}`} {
		if _, e := ParseBody(in, strings.Replace(raw, `"findings":[]`, `"findings":[`+item+`]`, 1)); e == nil {
			t.Fatal("invalid model item", item)
		}
	}
}
