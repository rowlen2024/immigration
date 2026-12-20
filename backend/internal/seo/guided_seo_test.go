package seo

import (
	"encoding/json"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
)

const guidedTitle = "香港专才首次赴港，出发前要核对哪些证件？"
const guidedDescription = "按出发前和抵港后的顺序，梳理电子签证、赴港签注、身份证登记和银行开户的准备事项。"
const guidedQuote = "首次赴港可分步核对电子签证、赴港签注、身份证登记和银行开户事项。"

func guidedInput() Input {
	return Input{
		PageType: "default", Subject: "香港专才赴港前的证件准备",
		Title: "首次赴港准备", Description: "赴港30天内必须登记身份证。",
		Excerpt: "出行准备分为两个阶段。" + guidedQuote + "\n出发前查看赴港签注和通行证。",
		Extra:   &Materials{Rebuild: true, ReviewMode: policy.Guided, ReviewRevision: "private-ticket"},
	}
}

func guidedRef(field, segment, quote string) string {
	return `{"source":"excerpt","field":"` + field + `","segment":"` + segment + `","quote":"` + quote + `"}`
}

func guidedRaw(title, description, refs, guide string) string {
	if guide != "" {
		guide = `,"guide":` + guide
	}
	return `{"status":"suggested","focus":"私有焦点","reason":"私有分析","warnings":["私有提示"],"basis":[` + refs + `],"suggestion":{"title":"` + title + `","description":"` + description + `"}` + guide + `}`
}

func guidedAlternative(text string) string {
	return `{"title":"首次赴港前如何核对证件？","description":"` + text + `","basis":[` + guidedRef("both", "E1", guidedQuote) + `]}`
}

func parseGuidedStatus(t *testing.T, in Input, raw, status, variant string) Result {
	t.Helper()
	got, err := Parse(in, raw)
	if err != nil || got.Status != status || got.ReviewMode != policy.Guided || got.Variant != variant || len(got.Diagnostics) > 6 {
		t.Fatalf("want %s/%s, got %+v, %v", status, variant, got, err)
	}
	if status == "suggested" {
		if got.Suggestion == nil || got.Apply == nil || !got.Apply.Both.Allowed || got.FactRefs == nil {
			t.Fatalf("invalid suggested response: %+v", got)
		}
	} else if got.Suggestion != nil || got.Apply != nil || got.FactRefs != nil {
		t.Fatalf("unsafe result: %+v", got)
	}
	b, _ := json.Marshal(got)
	for _, secret := range []string{"私有", "private-ticket", "被拒", "99999"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("unverified result material leaked: %s", b)
		}
	}
	return got
}

func TestGuidedSEOChecklistAndPartialApply(t *testing.T) {
	in := guidedInput()
	titleRef := guidedRef("title", "E1", guidedQuote)
	descriptionRef := guidedRef("description", "E2", "查看赴港签注和通行证")
	raw := guidedRaw(guidedTitle, guidedDescription, titleRef+","+descriptionRef, guidedAlternative("说明赴港证件和银行开户两项准备。"))
	got := parseGuidedStatus(t, in, raw, "suggested", "primary")
	if got.Suggestion.Title != guidedTitle || got.Suggestion.Description != guidedDescription || len(got.Basis) != 2 ||
		got.Apply.Title.Allowed || !got.Apply.Description.Allowed || len(got.Diagnostics) != 1 ||
		got.Diagnostics[0].Stage != "apply_title" || got.Diagnostics[0].Field != "description" ||
		got.Diagnostics[0].Code != "unverified_number" {
		t.Fatalf("primary and old field checks: %+v", got)
	}
	system, payload := Prompt(in, "seo-page", Rules{}, Rules{})
	if strings.Contains(system+payload, "private-ticket") || !strings.Contains(system, `"guide"`) || !strings.Contains(system, `"field":"title"`) {
		t.Fatal(system, payload)
	}
	in.Extra.ReviewMode = ""
	if _, err := Parse(in, raw); err == nil {
		t.Fatal("new format accepted outside guided mode")
	}
	system, _ = Prompt(in, "seo-page", Rules{}, Rules{})
	if strings.Contains(system, `"guide"`) || strings.Contains(system, `"field":"title"`) {
		t.Fatal("legacy prompt drift")
	}
	legacy, err := Parse(in, modelAnswer(guidedTitle, guidedDescription, guidedQuote))
	if err != nil || legacy.Status != "suggested" || legacy.ReviewMode != "" || legacy.Variant != "" || legacy.Diagnostics != nil {
		t.Fatal(legacy, err)
	}
}

func TestGuidedSEOOneIndependentAlternative(t *testing.T) {
	in := guidedInput()
	primaryBasis := guidedRef("both", "E1", "核对电子签证、赴港签注")
	guide := guidedAlternative(guidedDescription)
	for _, tc := range []struct{ description, code, marker string }{
		{"被拒，首次赴港前必须下载电子签证。", "unsupported_claim", "必须"},
		{"被拒，首次赴港费用为99999港元。", "unverified_number", ""},
		{"被拒，首次赴港前无须下载电子签证。", "unsupported_claim", "无须"},
	} {
		original := guidedRaw(guidedTitle, tc.description, primaryBasis, "")
		denied := parseGuidedStatus(t, in, original, "needs_review", "")
		if len(denied.Diagnostics) != 1 || denied.Diagnostics[0].Marker != tc.marker || denied.Diagnostics[0].Code != tc.code ||
			denied.Diagnostics[0].Stage != "primary" || denied.Diagnostics[0].Field != "description" || len(denied.Issues) > 0 {
			t.Fatalf("incorrect trigger: %+v", denied)
		}
		got := parseGuidedStatus(t, in, guidedRaw(guidedTitle, tc.description, primaryBasis, guide), "suggested", "guide")
		if got.Suggestion.Title == guidedTitle || got.Suggestion.Description != guidedDescription || len(got.Basis) != 1 ||
			got.Basis[0].Quote != guidedQuote || got.Diagnostics[0].Code != tc.code {
			t.Fatalf("spliced candidates: %+v", got)
		}
	}
}

func TestGuidedSEORefuseInvalidFallback(t *testing.T) {
	in := guidedInput()
	both := guidedRef("both", "E1", guidedQuote)
	guide := guidedAlternative(guidedDescription)
	blocked := "被拒，首次赴港必须下载电子签证。"
	for _, invalid := range []string{
		"被拒，首次赴港费用为99999港元。",
		"被拒，首次赴港是否一定可以开户？",
		"被拒，赴港资料齐全就能获批吗？",
		"被拒，赴港签证包过。",
		"被拒，赴港可自动获得入境批准。",
		"被拒，首次赴港可免签。",
	} {
		r := parseGuidedStatus(t, in, guidedRaw(guidedTitle, blocked, both, guidedAlternative(invalid)), "needs_review", "")
		if len(r.Diagnostics) < 2 || r.Diagnostics[1].Stage != "guide" {
			t.Fatal(invalid, r)
		}
	}
	for _, test := range []string{
		guidedRaw("赴港包批", blocked, both, guide),
		guidedRaw("首次赴港保证能获批", blocked, both, guide),
		guidedRaw(guidedTitle, "高才通获批后赴港需缴99999港元。", both, guide),
		guidedRaw(guidedTitle, "受养人赴港自动获批。", both, guide),
		guidedRaw(guidedTitle, blocked, guidedRef("both", "E2", guidedQuote), guide),
		guidedRaw(guidedTitle, blocked, guidedRef("title", "E1", guidedQuote), guide),
		guidedRaw(guidedTitle, blocked, guidedRef("both", "E1", "伪造依据"), guide),
		guidedRaw(guidedTitle, blocked, both, strings.Replace(guide, `"E1"`, `"E2"`, 1)),
		guidedRaw(guidedTitle, blocked, both, strings.Replace(guide, `"both"`, `"title"`, 1)),
		guidedRaw(guidedTitle, blocked, both, strings.Replace(guide, `"excerpt"`, `"description"`, 1)),
		guidedRaw(guidedTitle, blocked, guidedRef("both", "E1", "两个阶段"), guide),
	} {
		parseGuidedStatus(t, in, test, "needs_review", "")
	}
	in.Excerpt += "\n20岁4个月减15个月等于19岁3个月。"
	r := parseGuidedStatus(t, in, guidedRaw(guidedTitle, blocked, both, guide), "needs_review", "")
	if len(r.Issues) == 0 || r.Diagnostics[0].Stage != "source" {
		t.Fatal("missing original issue", r)
	}
}

func TestGuidedSEOStrictShape(t *testing.T) {
	in := guidedInput()
	both := guidedRef("both", "E1", guidedQuote)
	raw := guidedRaw(guidedTitle, guidedDescription, both, guidedAlternative(guidedDescription))
	for _, bad := range []string{
		strings.Replace(raw, `"guide":`, `"guide":null,"guide":`, 1),
		strings.Replace(raw, `"guide":`, `"variant":"guide","guide":`, 1),
		strings.Replace(raw, `"both"`, `"field"`, 1),
		strings.Replace(raw, `"both"`, `"both","field":"description"`, 1),
		strings.Replace(raw, `"field":"both",`, "", 1),
		strings.Replace(raw, `"guide":{`, `"guide":{"raw":"secret",`, 1),
		strings.Replace(raw, `"guide":{`, `"guide":{"basis":null,`, 1),
		strings.Replace(raw, `"guide":{`, `"guide":{"title":"错误",`, 1),
		strings.Replace(raw, "首次赴港前如何核对证件？", "电话13812345678", 1),
		strings.Replace(raw, `"suggested"`, `"keep"`, 1),
	} {
		if _, err := Parse(in, bad); err == nil {
			t.Fatal("invalid response accepted", bad)
		}
	}
	for _, status := range []string{"needs_input", "needs_review"} {
		r := parseGuidedStatus(t, in, `{"status":"`+status+`","focus":"","reason":"私有分析","warnings":[],"basis":[]}`, status, "")
		if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "unresolved" || len(r.Issues) > 0 {
			t.Fatal(status, r)
		}
	}
	for _, m := range []Materials{
		{ReviewMode: policy.Guided, Rebuild: true},
		{ReviewMode: policy.Guided, ReviewRevision: "x"},
		{ReviewMode: "unknown", ReviewRevision: "x", Rebuild: true},
	} {
		in.Extra = &m
		if _, err := Parse(in, raw); err == nil {
			t.Fatal("mode mismatch")
		}
	}
}

func TestGuidedSEOClaimNeedsItsOwnBoundQuote(t *testing.T) {
	f := pairedFacts().Review.Facts[0]
	c := &f.Checks[0]
	f.ContextKind = "claim"
	f.Quote = c.Conclusion
	c.Exceptions = "其他身份另行核对"
	c.Conclusion += "其他身份另行核对。"
	in := Input{PageType: "news", Subject: "进修受养人就业", Excerpt: c.Conclusion + "\n受养人就业有哪些注意事项？",
		Extra: &Materials{Rebuild: true, ReviewMode: policy.Guided, ReviewRevision: "private-ticket", Facts: []policy.Fact{f}}}
	const title = "受养人就业有哪些注意事项？"
	refTitle := guidedRef("title", "E2", title)
	refDesc := guidedRef("description", "E1", f.Quote)
	refs := refTitle + "," + refDesc
	raw := guidedRaw(title, c.Conclusion, refs, "")
	got := parseGuidedStatus(t, in, raw, "suggested", "primary")
	if len(got.FactRefs.Title) != 0 || len(got.FactRefs.Description) != 1 || got.FactRefs.Description[0] != f.FactRef {
		t.Fatal("incorrect per-field references", got.FactRefs)
	}
	for _, tc := range []struct{ desc, basis, code string }{
		{f.Quote, refs, "condition_missing"},
		{c.Conclusion, refTitle + "," + guidedRef("description", "E2", "受养人就业"), "unsupported_claim"},
		{c.Conclusion, guidedRef("title", "E1", f.Quote) + "," + guidedRef("description", "E2", title), "unsupported_claim"},
		{c.Conclusion, refTitle, "basis_mismatch"},
	} {
		r := parseGuidedStatus(t, in, guidedRaw(title, tc.desc, tc.basis, ""), "needs_review", "")
		if r.Diagnostics[0].Code != tc.code || r.Diagnostics[0].Field != "description" {
			t.Fatal(tc, r)
		}
	}
	for _, kind := range []string{"question", "hypothesis", "quotation", "refutation", "mixed", "guide", "uncertain"} {
		in.Extra.Facts[0].ContextKind = kind
		parseGuidedStatus(t, in, raw, "needs_review", "")
	}
	in.Extra.Facts[0].ContextKind = "claim"
	in.Extra.Facts[0].TableCell = &policy.TableCell{HeaderBlockID: "B2", Column: 2}
	parseGuidedStatus(t, in, raw, "needs_review", "")
}

func TestGuidedSEONeutralChecklistVersusObligation(t *testing.T) {
	in := guidedInput()
	in.Excerpt += "\n出发前核对电子签证有效期及逗留条件。"
	ref := guidedRef("both", "E1", guidedQuote)
	for _, desc := range []string{"核对电子签证的有效期及逗留条件。", "出发前如何核对电子签证有效期？"} {
		parseGuidedStatus(t, in, guidedRaw(guidedTitle, desc, ref, ""), "suggested", "primary")
	}
	for _, desc := range []string{"电子签证有效期为三年。", "首次赴港需要下载电子签证。", "赴港自动取得入境资格吗？", "首次赴港手续可免签。"} {
		parseGuidedStatus(t, in, guidedRaw(guidedTitle, desc, ref, ""), "needs_review", "")
	}
	keep := `{"status":"keep","focus":"","reason":"保留","warnings":[],"basis":[]}`
	parseGuidedStatus(t, in, keep, "needs_review", "")
	in.Title, in.Description = guidedTitle, guidedDescription
	parseGuidedStatus(t, in, keep, "keep", "")
}

func TestGuidedSEONoEventSwapViaGuide(t *testing.T) {
	in := guidedInput()
	in.Subject = "新CIES指定账户"
	in.Excerpt = "提交净资产审查申请时核对指定账户交易安排。"
	guide := `{"title":"新CIES指定账户","description":"核对指定账户交易安排。","basis":[` + guidedRef("both", "E1", in.Excerpt) + `]}`
	for _, desc := range []string{"指定账户以交易日为准。", "以批准日为准，2028年4月9日起适用指定账户规则。"} {
		got := parseGuidedStatus(t, in, guidedRaw(in.Subject, desc, guidedRef("both", "E1", in.Excerpt), guide), "needs_review", "")
		if got.Diagnostics[0].Code != "source_conflict" {
			t.Fatal(got)
		}
	}
}
