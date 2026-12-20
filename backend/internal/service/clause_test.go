package service

import (
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
)

func clauseSample(subject string, pieces ...string) FactRequest {
	in := factSample(subject, pieces...)
	mode := policy.Clause
	in.ReviewMode = &mode
	return in
}

func clauseProof(t *testing.T, in FactRequest) factProof {
	t.Helper()
	p, e := locateFacts(in, "2026-12-20")
	if e != nil {
		t.Fatal(e)
	}
	for _, a := range p.anchors {
		i := slices.IndexFunc(in.Blocks, func(b seo.BodyBlock) bool { return b.ID == a.block })
		if i < 0 || a.span.Text(in.Blocks[i].Text) != factExcerpt(in.BodyInput)[a.start:a.end] || a.actor.Target == "" || a.actor.Related == "" || a.actor.Action == "" || a.actor.Basis == "" {
			t.Fatalf("invalid anchor %+v", a)
		}
	}
	return p
}

func TestClauseActorAndEventBoundaries(t *testing.T) {
	for _, tc := range []struct {
		subject, text, topic, target, action, missing string
	}{
		{"香港专才", "旧雇主已有审批记录。", "雇主记录", "former_employer", "document", ""},
		{"香港专才", "申请人何时辞职？", "辞职时点", "applicant", "resignation", ""},
		{"香港专才", "离职空档如何计算？", "离职空档", "applicant", "status_gap", ""},
		{"香港受养人", "父母可由保证人担保吗？", "父母", "parent", "sponsorship", ""},
		{"香港受养人", "保证人应负担家属住宿费用。", "生活住宿", "sponsor", "sponsorship", ""},
		{"香港受养人", "保证人能否申领公共援助？", "公共援助", "sponsor", "sponsorship", ""},
		{"新CIES", "提交净资产审查时如何填写指定账户？", "指定账户", "applicant", "submission", "event_date"},
		{"美国EB-5", "子女的CSPA年龄如何复算？", "CSPA", "child", "age_calculation", ""},
	} {
		in := clauseSample(tc.subject, tc.text)
		p := clauseProof(t, in)
		if len(p.anchors) != 1 || p.overflow != "" {
			t.Errorf("%s: unexpected anchors %+v", tc.text, p.anchors)
			continue
		}
		a := p.anchors[0]
		if a.query.scope.Topic != tc.topic || a.actor.Target != tc.target || a.actor.Action != tc.action || a.query.missing != tc.missing {
			t.Errorf("%s: %+v", tc.text, a)
		}
	}
}

func TestClauseIndependentFamilyFacts(t *testing.T) {
	in := clauseSample("香港进修与受养人", "配偶可以工作，子女可以读书。", "孩子随行后怎样申请小学学位？")
	in.Blocks[1].Kind = "faq"
	p := clauseProof(t, in)
	if len(p.anchors) != 4 || p.overflow != "" {
		t.Fatalf("family coverage: %+v", p.anchors)
	}
	work, study, accompanying, school := p.anchors[0], p.anchors[1], p.anchors[2], p.anchors[3]
	if work.actor.Target != "spouse" || work.query.scope.Topic != "就业" || work.span.Text(in.Blocks[0].Text) != "配偶可以工作" ||
		study.actor.Target != "child" || study.query.scope.Topic != "就读" || study.start <= work.end {
		t.Fatal("employment and schooling must have separate spans and actors")
	}
	if accompanying.query.scope.Program != "进修" || accompanying.query.scope.Topic != "随行" ||
		school.query.scope.Topic != "中小学入学" || accompanying.ref == school.ref || school.span != accompanying.span {
		t.Fatal("a shared question must keep separate matters")
	}
}

func TestClauseUnlabelledTable(t *testing.T) {
	in := clauseSample("续签比较", "优才 高才通 续签期限")
	in.Blocks[0].Kind = "table_row"
	p := clauseProof(t, in)
	if !slices.Equal(p.reasons, []string{"ambiguous_table"}) || p.overflow != "B1" ||
		len(p.anchors) != 1 || p.anchors[0].query.missing == "" || p.anchors[0].query.scope.Program != "" {
		t.Fatal("ambiguous columns cannot identify a programme", p)
	}
}

func TestClauseRevocationAndLayout(t *testing.T) {
	ctx := t.Context()
	svc := NewPolicyService(nil)
	in := clauseSample("新CIES", "😀  指定账户。指定账户。")
	m, err := svc.MatchFacts(ctx, 11, in)
	if err != nil || len(m.Facts) != 2 || m.ReviewMode != policy.Clause {
		t.Fatal(m, err)
	}
	original := *m.Facts[0].Span
	m.Facts[0].Span.EndUTF16 = 0
	m.Facts[0].Actor.Target = "child"
	fc := &policy.FactContext{FactRevision: m.FactRevision, Bindings: []policy.FactBinding{}}
	verified, err := svc.VerifyFacts(ctx, 11, in.BodyInput, fc)
	if err != nil || *verified.Facts[0].Span != original || verified.Facts[0].Actor.Target != "applicant" {
		t.Fatal(verified, err)
	}
	legacy := in.BodyInput
	mode := policy.Guided
	legacy.ReviewMode = &mode
	_, err = svc.VerifyFacts(ctx, 11, legacy, fc)
	aiRequireCode(t, err, 409)
	key, _, err := svc.IssueReview(ctx, 11, in.BodyInput, fc)
	if err != nil {
		t.Fatal(err)
	}
	verify := func(mode string) ([]policy.Fact, error) {
		return svc.VerifyReviewMode(ctx, 11, key, in.PageType, in.Subject, factExcerpt(in.BodyInput), false, mode)
	}
	v, err := verify(policy.Clause)
	if err != nil || v[1].Span.StartUTF16 != original.EndUTF16 || v[1].Actor.Action != "transaction" {
		t.Fatal(v, err)
	}
	_, err = verify(policy.Guided)
	aiRequireCode(t, err, 409)
	svc.matches[key].facts.rules++
	_, err = verify(policy.Clause)
	aiRequireCode(t, err, 409)

	in = guidedTable()
	mode = policy.Clause
	in.ReviewMode = &mode
	p := clauseProof(t, in)
	if len(p.anchors) != 4 || p.anchors[0].span.StartUTF16 >= p.anchors[1].span.StartUTF16 || p.anchors[0].actor.Action != "renewal" || p.anchors[1].cell.Column != 3 {
		t.Fatal("table address drift")
	}
}

func TestClausePreservesScopeAndBoundaries(t *testing.T) {
	for _, s := range []string{
		"有人说“配偶可工作，子女可以读书”，这一说法不成立。",
		"总计为128,500港元（含学费，费用随学年调整）。",
		"CSPA年龄=20岁4个月－15个月=19岁1个月。",
		"申请人提交护照、电子签证、通行证和赴港签注。",
		"如果保证人以就读身份获准来港，配偶可以工作。",
		"“子女可以入学，配偶可以工作。",
	} {
		if len(splitClauseParts(s)) != 1 {
			t.Errorf("unsafe split: %s", s)
		}
	}
	for n := 24; n <= 25; n++ {
		in := clauseSample("新CIES", strings.Repeat("指定账户。", n))
		p := clauseProof(t, in)
		if len(p.anchors) != 24 || (p.overflow != "") != (n > 24) {
			t.Fatal(n, p.reasons)
		}
	}
	in := clauseSample("香港进修", "😀配偶可以工作，子女可以读书。配偶可以工作，子女可以读书。")
	p := clauseProof(t, in)
	if len(p.anchors) != 4 || p.anchors[0].span.StartUTF16 != 0 || p.anchors[1].span.StartUTF16 != 9 || p.anchors[3].start <= p.anchors[1].start {
		t.Fatalf("repeated text: %+v", p.anchors)
	}
}

func TestClauseNoEvidenceFromOtherActors(t *testing.T) {
	guide := "参考资料：入境处：模拟转职指南（ID999），转换工作条款，"
	if len(clauseProof(t, clauseSample("香港专才", guide)).anchors) != 0 || len(clauseProof(t, clauseSample("香港专才", guide+"申请人必须等到获批后才能辞职。")).anchors) == 0 {
		t.Fatal("source title or source assertion misidentified", searchFact(guide))
	}
	tests := []struct{ subject, text, want, forbid string }{
		{"香港专才", "旧雇主曾获批，因此可以豁免文件。", "雇主记录", "文件豁免"},
		{"香港专才", "新雇主豁免文件。", "文件豁免", "雇主记录"},
		{"香港专才", "离职空档超过两个月，通常居住就会中断。", "离职空档", "暂时离港"},
		{"香港进修", "签证断档会令通常居住中断。", "签证断档", "暂时离港"},
		{"香港进修", "保证人以就读身份获准来港时，其受养人在香港受雇前须先取得入境处处长许可。", "就业", "就读"},
		{"香港专才", "申请人必须等到获批之后才能辞职。", "辞职时点", "换工作"},
	}
	for _, tc := range tests {
		p := clauseProof(t, clauseSample(tc.subject, tc.text))
		var topics []string
		for _, a := range p.anchors {
			topics = append(topics, a.query.scope.Topic)
		}
		if !slices.Contains(topics, tc.want) || slices.Contains(topics, tc.forbid) {
			t.Errorf("%s: %v", tc.text, topics)
		}
	}
	in := clauseSample("新CIES", "指定账户规则以资产交易日为界。")
	in.Hints = []policy.FactHint{{FactRef: "B1.S1.F1", EventDate: "2026-11-01", Historical: true}}
	p := clauseProof(t, in)
	if len(p.anchors) != 1 || p.anchors[0].query.missing == "" || p.anchors[0].actor.Action != "transaction" {
		t.Fatal("hint converted transaction to submission")
	}
}

func TestClauseAttribution(t *testing.T) {
	for _, text := range []string{
		"如果保证人以就读身份来港，配偶可以受雇，子女可以读书。",
		"主申请人以就读身份来港，配偶可以工作，子女可以读书。",
		"只有保证人来港就读，配偶才可在港受雇，子女才可读书。",
	} {
		p := clauseProof(t, clauseSample("香港进修", text))
		if len(p.anchors) != 2 || p.anchors[0].actor.Target != "spouse" || p.anchors[1].actor.Target != "child" {
			t.Errorf("shared condition changed roles: %s", text)
		}
	}
	for _, text := range []string{
		"他的配偶和子女可以留港，他可以工作。",
		"配偶和孩子均在香港。他们是否可以工作？",
	} {
		p := clauseProof(t, clauseSample("香港进修", text))
		if len(p.anchors) != 1 || p.anchors[0].actor.Target != "unknown" || p.anchors[0].query.missing == "" {
			t.Errorf("ambiguous worker received evidence: %s", text)
		}
	}
	sponsor := clauseProof(t, clauseSample("香港受养人", "保证人就读，配偶可在香港受雇，子女可以读书。"))
	if len(sponsor.anchors) != 3 || sponsor.anchors[0].actor.Target != "sponsor" || sponsor.anchors[1].query.missing == "" || sponsor.anchors[2].query.missing == "" {
		t.Error("missing sponsor programme must stay unresolved")
	}
	doc := clauseProof(t, clauseSample("香港专才", "旧雇主已通过审核，新雇主须递交材料。"))
	if len(doc.anchors) != 2 || doc.anchors[0].actor.Target != "former_employer" || doc.anchors[1].actor.Target != "new_employer" || doc.anchors[1].actor.Action != "document" {
		t.Error("mixed employers")
	}
}
