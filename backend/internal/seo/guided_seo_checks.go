package seo

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"mygo-immigration/backend/internal/policy"
)

var (
	implicitClaim     = regexp.MustCompile(`就能|都能|即可|均可|仍可|即享|免签|无条件|不用|不需|必需|也得|强制|一概|必定|必然|只要.{0,12}就|可(?:以|享|免|带|直接|自动)|(?:需要?|应当?)(?:于|先|在|缴|付|出示|提交|下载|提供|申请|办理)`)
	checklistValidity = regexp.MustCompile(`(?:核对|核实|检查|查验|确认)(?:电子)?(?:签证|证件|护照|文件)的?有效期(?:和|及|与|、|,|[?]|$)`)
	guideOutcome      = regexp.MustCompile(`具备资格|符合资格|有资格|有权利|不限条件|轻松|快速获|稳妥获|更容易|优先获|门槛低|永久有效|确保|保障获|有效期为|才能|都可|即能|必备|到期即|自动获|限定为`)
	diagnosticWord    = regexp.MustCompile(`必须|无须|不得|仅限|一定|自动|有效期|须`)
	resultPromise     = regexp.MustCompile(`(?:保证(?:能|会|可|直接|顺利|马上|立即)?|承诺|确保|保障)(?:获批|批签|签发|领证|续签|随行|开户|入学|通过|入境|成功|取得|获得)|百分之百|零失败`)
	eventDecision     = regexp.MustCompile(`为准|起算|适用|开始实施|生效|起计`)
	foreignPlan       = regexp.MustCompile(`美国|英国|加拿大|澳大利亚|新加坡|新西兰|爱尔兰|日本|葡萄牙|西班牙`)
)

// Check the actual pair of cited excerpt and field. A valid quote elsewhere
// on the same page does not, by itself, support this particular field.
func sharesTopic(field, quote string) bool {
	field = strings.ToLower(compact(field))
	q := []rune(strings.ToLower(compact(quote)))
	for i := 1; i < len(q); i++ {
		if !unicode.IsLetter(q[i-1]) || !unicode.IsLetter(q[i]) {
			continue
		}
		part := string(q[i-1 : i+1])
		switch part {
		case "哪些", "核对", "梳理", "如何", "什么", "申请", "材料", "是否", "香港", "怎么", "准备", "可以", "提交":
			continue
		}
		if strings.Contains(field, part) {
			return true
		}
	}
	return false
}

func fieldCitations(basis []Basis, field string) []Basis {
	var out []Basis
	for _, b := range basis {
		if b.field == field || b.field == "both" {
			out = append(out, b)
		}
	}
	return out
}

// An identical phrase in a different paragraph cannot cite this fact.
func locatedFact(excerpt string, basis []Basis, quote string) bool {
	if quote == "" || strings.Count(excerpt, quote) != 1 {
		return false
	}
	for _, p := range fragments(excerpt) {
		if !strings.Contains(p.Text, quote) {
			continue
		}
		for _, b := range basis {
			if b.segment == p.ID && strings.Count(p.Text, b.Quote) == 1 &&
				(strings.Contains(quote, b.Quote) || strings.Contains(b.Quote, quote)) {
				return true
			}
		}
	}
	return false
}

func fieldEvidence(in Input, text string, basis []Basis) ([]policy.Check, []string) {
	var checks []policy.Check
	refs := []string{}
	for _, f := range in.Extra.Facts {
		if f.Status != "matched" || f.Role != "assertion" || f.ContextKind != "claim" || f.TableCell != nil ||
			!locatedFact(in.Excerpt, basis, f.Quote) || in.Extra.ReviewMode == policy.Clause && !clauseSource(f) {
			continue
		}
		for _, c := range f.Checks {
			if !mentionsRule(text, c) {
				continue
			}
			if !slices.Contains(refs, f.FactRef) {
				refs = append(refs, f.FactRef)
			}
			if factContainsConclusion(in.Excerpt, f, c) {
				checks = append(checks, c)
			}
		}
	}
	return checks, refs
}

func fieldRisk(in Input, stage, field, text string, checks []policy.Check) Diagnostic {
	s := compact(text)
	switch {
	case promise.MatchString(s) || resultPromise.MatchString(s) || commercialRate.MatchString(s) || guaranteedOutcome.MatchString(s):
		return diagnose(stage, field, "unsupported_promise")
	case !validFieldActors(in, text, nil):
		return diagnose(stage, field, "pair_conflict")
	case len(additionalRisks(s)) > 0 || len(auditText(in.Subject+"。"+in.Excerpt, field, "", s)) > 0:
		return diagnose(stage, field, "source_conflict")
	}
	// A trading day or approval day must not replace the submission cut-off,
	// even if a date in the same field happens to match a cited figure.
	if e := event(s); e != "" && eventDecision.MatchString(s) {
		for _, fact := range splitFacts(in.Excerpt) {
			if event(fact) == "提交净资产审查申请" && e != "提交净资产审查申请" && strings.Contains(fact, "指定账户") {
				return diagnose(stage, field, "source_conflict")
			}
		}
	}
	if stage == "guide" {
		checks = nil
		if guideOutcome.MatchString(s) || mandatory.MatchString(s) || expandedClaim.MatchString(s) {
			return diagnose(stage, field, "unsupported_claim")
		}
	}
	part := unboundClaim(in, text, checks)
	if part == "" {
		return Diagnostic{}
	}
	if figure.MatchString(part) {
		return diagnose(stage, field, "unverified_number")
	}
	code := "unsupported_claim"
	for _, c := range checks {
		if mentionsRule(part, c) && (c.Conditions != "" || c.Exceptions != "") {
			code = "condition_missing"
			break
		}
	}
	d := diagnose(stage, field, code)
	d.Marker = diagnosticWord.FindString(checklistValidity.ReplaceAllString(part, ""))
	return d
}

func guidedChecks(in Input, r Result, variant string) ([]Diagnostic, *FieldFacts) {
	var ds []Diagnostic
	refs := &FieldFacts{}
	s := r.Suggestion
	if hasDifferentPlan(compact(s.Title), compact(s.Description)) ||
		strings.Count(s.Title, "{site_name}") != strings.Count(in.Title, "{site_name}") {
		ds = append(ds, diagnose(variant, "pair", "pair_conflict"))
	}
	for _, f := range []struct {
		name, text string
		ids        *[]string
	}{
		{"title", s.Title, &refs.Title},
		{"description", s.Description, &refs.Description},
	} {
		basis := fieldCitations(r.Basis, f.name)
		var quotes []string
		for _, b := range basis {
			quotes = append(quotes, b.Quote)
		}
		cited := strings.Join(quotes, "。")
		if !sharesTopic(f.text, cited) || referral.MatchString(cited) {
			ds = append(ds, diagnose(variant, f.name, "basis_mismatch"))
			continue
		}
		if mismatchedScope(in, f.text, cited) || !validFieldActors(in, f.text, basis) {
			ds = append(ds, diagnose(variant, f.name, "pair_conflict"))
			continue
		}
		checks, ids := fieldEvidence(in, f.text, basis)
		*f.ids = ids
		if d := fieldRisk(in, variant, f.name, f.text, checks); d.Code != "" {
			d.FactRefs = ids
			ds = append(ds, d)
			continue
		}
		// Numeric statements require the correct quote on THIS field even
		// when the other half of the pair references the same policy.
		value := reviewedCodes(in, f.text)
		if figure.MatchString(compact(value)) {
			citedNumbers := citedFacts(in, basis)
		figures:
			for _, part := range splitFacts(value) {
				for _, number := range figure.FindAllString(part, -1) {
					if verifyFigure(part, "", number, citedNumbers[number]) != "" {
						ds = append(ds, diagnose(variant, f.name, "unverified_number"))
						break figures
					}
				}
			}
		}
	}
	return ds, refs
}

func mismatchedScope(in Input, text, cited string) bool {
	source := compact(in.Subject + "。" + in.Excerpt)
	target := compact(text)
	if hasDifferentPlan(target, compact(cited)) {
		return true
	}
	for _, re := range []*regexp.Regexp{plan, agePerson, group, foreignPlan} {
		for _, term := range re.FindAllString(target, -1) {
			if !strings.Contains(source, term) {
				return true
			}
		}
	}
	return false
}
