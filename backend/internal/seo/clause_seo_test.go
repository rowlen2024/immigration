package seo

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
)

func TestClauseSEOActorBindings(t *testing.T) {
	in := guidedInput()
	in.Extra.ReviewMode = policy.Clause
	in.Excerpt = "核对配偶受雇的许可要求。\n查看新雇主的获批记录。\n了解子女的入学安排。"
	for i, p := range []struct{ target, action string }{{"spouse", "employment"}, {"new_employer", "document"}, {"child", "admission"}} {
		q := strings.Split(in.Excerpt, "\n")[i]
		in.Extra.Facts = append(in.Extra.Facts, policy.Fact{Quote: q, Span: policy.NewSpan(q, 0, len(q)),
			Actor: &policy.Actor{Target: p.target, Action: p.action, Basis: "explicit", Related: "none"},
			Role:  "assertion", ContextKind: "claim", Status: "matched"})
	}
	basis := []Basis{{Quote: "配偶受雇", segment: "E1"}, {Quote: "新雇主的获批记录", segment: "E2"}, {Quote: "子女的入学安排", segment: "E3"}}
	for _, tc := range []struct {
		field string
		ok    bool
	}{
		{"核对配偶就业、子女入学和新雇主的获批记录", true},
		{"子女及配偶可受雇", false}, {"子女、配偶受雇要求", false}, {"配偶和子女的入学安排", false},
		{"配偶及子女、父母可受雇", false}, {"核对配偶就业、子女的学费", false},
		{"核对配偶的入学安排", false}, {"核对子女在港工作的限制", false}, {"旧雇主获批记录怎么查？", false},
		{"获批之后才离职", false}, {"了解转任审批与辞职的区别", true},
	} {
		if validFieldActors(in, tc.field, basis) != tc.ok {
			t.Errorf("wrong relation: %s", tc.field)
		}
	}
	if validFieldActors(in, "核对配偶就业", basis[1:]) {
		t.Error("borrowed another field's evidence")
	}
	if checkFieldClaims(in, "配偶可受雇。", nil) == "" {
		t.Error("accepted an unverified employment right")
	}
	in.Extra.Facts[0].ContextKind = "quotation"
	if validFieldActors(in, "核对配偶就业", basis) {
		t.Error("quoted claim used as proof")
	}
	in.Extra.Facts[0].ContextKind = "claim"
	reminder := in.Extra.Facts[0]
	reminder.Quote = "配偶受雇前应核对许可要求"
	if clauseSource(reminder) {
		t.Error("a checklist reminder cannot substantiate an employment claim")
	}
	in.Extra.Facts[0].Actor.Basis = "ambiguous"
	if validFieldActors(in, "核对配偶就业", basis) {
		t.Error("ambiguous person used as proof")
	}
}

func TestClauseSEOPrimaryAndCrossSubject(t *testing.T) {
	in := guidedInput()
	in.Extra.ReviewMode = policy.Clause
	ref := guidedRef("both", "E1", guidedQuote)
	guide := guidedAlternative("说明赴港证件和银行开户两项准备。")
	for _, tc := range []struct{ description, variant string }{
		{guidedDescription, "primary"},
		{"香港专才首次赴港的开户费全免。", "guide"},
		{"首次赴港要了解旧雇主的获批记录和银行开户手续。", ""},
	} {
		got, err := Parse(in, guidedRaw(guidedTitle, tc.description, ref, guide))
		if err != nil || got.ReviewMode != policy.Clause || got.Variant != tc.variant ||
			(tc.variant == "") != (got.Status == "needs_review" && got.Suggestion == nil) {
			t.Errorf("expected %q: %+v %v", tc.variant, got, err)
		}
	}
	in.Extra.ReviewMode = "future"
	if _, err := Parse(in, guidedRaw(guidedTitle, guidedDescription, ref, guide)); err == nil {
		t.Fatal("accepted unknown protocol")
	}
}
