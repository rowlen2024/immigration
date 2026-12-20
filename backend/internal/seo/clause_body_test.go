package seo

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
)

func clauseExample() (BodyInput, string) {
	intro, employment, study := "持有受养人签证，", "配偶可在港工作", "子女可在港读书"
	detail := "配偶持受养人签证可以在港受雇，无需另行申请工作签证；"
	in := sampleBody(intro + employment + "，" + study + "，细节另行核实。" + detail + "另有材料提醒。")
	mode := policy.Clause
	in.ReviewMode = &mode
	in.Review = &policy.FactMatch{ReviewMode: mode, Complete: true}
	job := pairedFacts().Review.Facts[0].Checks[0]
	job.Title = "受养人就业"
	job.Conclusion = "保证人来港就读时，受养人在香港受雇前须先取得许可。不可借用其他在港人士的就业安排。"
	studyRule := policy.Check{ID: "K3V1", Program: "进修", SubjectType: "受养人", Topic: "就读", Conclusion: "受养人可在香港就读。"}
	for _, row := range []struct {
		ref, quote, target, action string
		p                          policy.Check
	}{
		{"B1.S1.F1", employment, "spouse", "employment", job},
		{"B1.S1.F2", study, "child", "study", studyRule},
		{"B1.S2.F1", detail, "spouse", "employment", job},
	} {
		f := policy.Fact{FactRef: row.ref, BlockID: "B1", Role: "assertion", Quote: row.quote, ContextKind: "claim", Status: "matched",
			Span:  uniqueSpan(in.Blocks[0].Text, row.quote),
			Actor: &policy.Actor{Target: row.target, Related: "sponsor", Action: row.action, Basis: "explicit"},
			Scope: policy.Scope{SubjectType: row.p.SubjectType, Topic: row.p.Topic, Program: row.p.Program}, Checks: []policy.Check{row.p}}
		in.Review.Facts = append(in.Review.Facts, f)
	}
	return in, responseWithFacts(
		strings.Replace(verdict1, "conflict", "missing_condition", 1),
		`{"fact_ref":"B1.S1.F2","verdict":"supported","evidence_id":"K3V1","reason":"可就读。"}`,
		strings.Replace(verdict1, "B1.S1", "B1.S2", 1))
}

func TestClauseBodyBatch(t *testing.T) {
	in, raw := clauseExample()
	system, request := BodyPrompt(in, Rules{}, Rules{})
	if !strings.Contains(system, "actor.target") || !strings.Contains(request, `"target":"spouse"`) || !strings.Contains(request, `"quote":"配偶可在港工作"`) || strings.Contains(request, "secret") {
		t.Fatal(request)
	}
	r, err := ParseBody(in, raw)
	if err != nil || !r.Complete || r.ReadyForSEO() || r.ReviewMode != policy.Clause || len(r.Findings) != 2 || len(r.Groups) != 2 || r.RevisionSets == nil || len(*r.RevisionSets) != 1 || !slices.Equal((*r.RevisionSets)[0].OccurrenceIDs, []string{"O1", "O2"}) {
		t.Fatalf("batch: %+v %+v %v", r, r.FactReview, err)
	}
	bg, main := r.Findings[0], r.Findings[1]
	if !bg.Replaceable || !main.Replaceable || bg.DependsOn != main.OccurrenceID || bg.EditKind != "reminder" || main.EditKind != "full" || main.After != in.Review.Facts[2].Checks[0].Conclusion || !strings.Contains(bg.After, "许可") {
		t.Fatal(r.Findings)
	}
	content := in.Blocks[0].Text
	for _, f := range r.Findings {
		if f.Span.Text(in.Blocks[0].Text) != f.Before || len(f.EvidenceIDs) != 1 || f.Kind != "policy" {
			t.Fatal(f)
		}
		content = strings.Replace(content, f.Before, f.After, 1)
	}
	if !strings.Contains(content, "，子女可在港读书，细节另行核实。") || strings.Count(content, main.After) != 1 {
		t.Fatal(content)
	}
}

func TestClauseBodyControls(t *testing.T) {
	for _, tc := range []struct {
		name   string
		modify func(*BodyInput)
	}{
		{"clipped", func(in *BodyInput) { in.Review.Complete = false }},
		{"table-like", func(in *BodyInput) { in.Blocks[0].Kind = "faq" }},
		{"second actor", func(in *BodyInput) { in.Review.Facts[2].Actor.Target = "agency" }},
		{"ambiguous", func(in *BodyInput) { in.Review.Facts[2].Actor.Basis = "ambiguous" }},
		{"no source", func(in *BodyInput) { in.Review.Facts[2].Checks[0].Sources = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, raw := clauseExample()
			tc.modify(&in)
			r, e := ParseBody(in, raw)
			if e != nil || r.ReadyForSEO() {
				t.Fatal(e)
			}
			for _, f := range r.Findings {
				if f.Replaceable || f.After != "" || f.EditKind != "manual" || f.DependsOn != "" {
					t.Fatal(f)
				}
			}
		})
	}
	in, raw := clauseExample()
	in.Review.Facts[0].EventDate = "2026-08-01"
	r, e := ParseBody(in, raw)
	if e != nil || len(*r.RevisionSets) != 0 || r.Findings[0].Replaceable {
		t.Fatal(e, r.Findings)
	}
	in, raw = clauseExample()
	in.Review.Facts[1].Quote = in.Review.Facts[0].Quote
	in.Review.Facts[1].Span = in.Review.Facts[0].Span
	r, e = ParseBody(in, raw)
	if e != nil || r.Findings[0].Replaceable {
		t.Fatal(e, r.Findings)
	}
}

func TestClauseBodyOrigin(t *testing.T) {
	in, raw := clauseExample()
	in.Blocks[0].Text += "😀" + in.Review.Facts[0].Quote + "。"
	p := &in.Review.Facts[0]
	off := strings.LastIndex(in.Blocks[0].Text, p.Quote)
	p.Span = policy.NewSpan(in.Blocks[0].Text, off, off+len(p.Quote))
	if _, e := ParseBody(in, raw); e == nil {
		t.Fatal("quote from another sentence")
	}
	in, raw = clauseExample()
	in.Review.Facts[0].Span.StartUTF16++
	if _, e := ParseBody(in, raw); e == nil {
		t.Fatal("stale span")
	}
	in, raw = clauseExample()
	if _, e := ParseBody(in, strings.Replace(raw, `"reason":"可就读。"`, `"reason":"可就读。","edit_kind":"full"`, 1)); e == nil {
		t.Fatal("model-supplied edit kind")
	}
	in = sampleBody("仅介绍办理步骤。")
	in.Review = &policy.FactMatch{Complete: true, ReviewMode: policy.Clause}
	r, e := ParseBody(in, responseWithFacts())
	d, _ := json.Marshal(r)
	if e != nil || !r.ReadyForSEO() || !strings.Contains(string(d), `"revision_sets":[]`) {
		t.Fatal(e, string(d))
	}
	in.Review.ReviewMode = policy.Guided
	r, e = ParseBody(in, responseWithFacts())
	d, _ = json.Marshal(r)
	if e != nil || strings.Contains(string(d), "revision_sets") {
		t.Fatal(e, string(d))
	}
}

func TestClauseBodyScoped(t *testing.T) {
	for _, tc := range []struct {
		tail, expected string
	}{
		{"详情见附录。", "scoped"},
		{"另有例外。", "manual"},
		{"该规定在2028年到期。", "manual"},
		{"获批豁免则无须另办许可。", "manual"},
	} {
		in := pairedFacts()
		in.Review.ReviewMode = policy.Clause
		claim := in.Review.Facts[0].Checks[0].Conclusion
		for i := range in.Review.Facts {
			f := &in.Review.Facts[i]
			f.Actor = &policy.Actor{Target: "spouse", Action: "employment", Related: "sponsor", Basis: "explicit"}
			f.Span = uniqueSpan(in.Blocks[i].Text, f.Quote)
			f.Checks[0].Conclusion = claim + tc.tail
		}
		r, err := ParseBody(in, responseWithFacts(verdict1, verdict2))
		if err != nil || len(r.Findings) != 2 || r.Findings[0].EditKind != "full" || r.Findings[1].EditKind != tc.expected {
			t.Fatalf("%s: %+v %v", tc.tail, r.Findings, err)
		}
		second := r.Findings[1]
		if second.DependsOn != "" || tc.expected == "scoped" && second.After != claim || tc.expected == "manual" && (second.After != "" || second.Replaceable) {
			t.Fatal(second)
		}
	}
}

func TestClauseBodyLimit(t *testing.T) {
	for _, n := range []int{48, 49} {
		in, raw := clauseExample()
		in.Blocks = append(in.Blocks, BodyBlock{ID: "B2", Kind: "paragraph", Text: strings.Repeat("包批。", n-2)})
		r, err := ParseBody(in, raw)
		if err != nil || r.Complete != (n <= 48) || len(r.Findings) != 48 || *r.Coverage.FindingCount != n || r.Findings[0].Replaceable != r.Complete {
			t.Fatalf("%d: %v %v", n, r.Coverage, err)
		}
		if !r.Complete && (!slices.Contains(r.Coverage.OmittedBlockIDs, "B2") || !slices.Contains(r.Coverage.Reasons, "finding_limit")) {
			t.Fatal(r.Coverage)
		}
		for _, f := range r.Findings {
			if !r.Complete && (f.EditKind != "manual" || f.DependsOn != "" || f.After != "" || f.Replaceable) {
				t.Fatal(f)
			}
		}
	}
}

func TestClauseBodyIdenticalCells(t *testing.T) {
	in := pairedFacts()
	in.Review.ReviewMode = policy.Clause
	in.Blocks[0] = BodyBlock{ID: "B1", Kind: "table_row", Text: "项目 / 甲 / 乙"}
	in.Blocks[1] = BodyBlock{ID: "B2", Kind: "table_row", Text: "就业 / 可就业 / 可就业"}
	f := in.Review.Facts[1]
	f.Quote = "可就业"
	f.Actor = &policy.Actor{Target: "dependant", Related: "sponsor", Action: "employment", Basis: "section"}
	f.TableCell = &policy.TableCell{HeaderBlockID: "B1", Column: 3}
	text := in.Blocks[1].Text
	f.Span = policy.NewSpan(text, strings.LastIndex(text, f.Quote), len(text))
	in.Review.Facts = []policy.Fact{f}
	r, err := ParseBody(in, responseWithFacts(verdict2))
	if err != nil || len(r.Findings) != 1 || r.Findings[0].Span != f.Span || r.Findings[0].EditKind != "manual" {
		t.Fatal(r.Findings, err)
	}
	f.TableCell.Column = 2
	if _, err = ParseBody(in, responseWithFacts(verdict2)); err == nil {
		t.Fatal("same text from another table column")
	}
}

func TestClauseBodyReviewedContext(t *testing.T) {
	for _, tc := range []struct {
		quote    string
		accepted bool
	}{
		{"配偶受雇前应核对许可要求。", true},
		{"配偶受雇前应核对许可要求，即可直接就业。", false},
		{"有人说“审批可以跳过”，这是常见的误读。", true},
		{"有人说“审批可以跳过”，这是常见的误读，但申请人就能免审。", false},
		{"有人说“审批可以跳过”，我们认为此说法是正确的。", false},
		{"审批可以跳过，有人说“手续复杂”，这是误解。", false},
		{"有人说“提前提交”或“审批可以跳过”，这是误解。", false},
	} {
		in := oneGuided(tc.quote, "assertion")
		in.Review.ReviewMode = policy.Clause
		f := &in.Review.Facts[0]
		f.Actor = &policy.Actor{Target: "spouse", Related: "sponsor", Action: "employment", Basis: "explicit"}
		f.Span = uniqueSpan(tc.quote, f.Quote)
		result, err := ParseBody(in, responseWithFacts(contextItem))
		if err != nil || result.ReadyForSEO() != tc.accepted {
			t.Errorf("%s: %+v %v", tc.quote, result.FactReview, err)
		}
	}
}

func TestClauseBodyUnsupportedActor(t *testing.T) {
	for _, a := range []policy.Actor{
		{Target: "sponsor", Related: "spouse", Action: "employment", Basis: "explicit"},
		{Target: "spouse", Related: "sponsor", Action: "study", Basis: "explicit"},
		{Target: "spouse", Related: "former_employer", Action: "employment", Basis: "explicit"},
		{Target: "spouse", Related: "sponsor", Action: "employment", Basis: "ambiguous"},
	} {
		in := pairedFacts()
		in.Review.ReviewMode = policy.Clause
		in.Review.Facts = in.Review.Facts[:1]
		in.Blocks = in.Blocks[:1]
		f := &in.Review.Facts[0]
		f.Actor = &a
		f.Span = uniqueSpan(in.Blocks[0].Text, f.Quote)
		result, err := ParseBody(in, responseWithFacts(strings.Replace(verdict1, "conflict", "supported", 1)))
		if err != nil || result.ReadyForSEO() || result.FactResults[0].Severity != "blocking" || len(result.FactResults[0].EvidenceIDs) != 0 {
			t.Errorf("%+v: %+v %v", a, result.FactReview, err)
		}
	}
}
