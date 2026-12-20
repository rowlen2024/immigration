package seo

import (
	"encoding/json"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

// Diagnostic contains only server-selected labels and verified reference IDs.
// Candidate text, model explanations and user-specific values never enter it.
type Diagnostic struct {
	Stage    string   `json:"stage"`
	Field    string   `json:"field"`
	Code     string   `json:"code"`
	Marker   string   `json:"marker,omitempty"`
	FactRefs []string `json:"fact_refs,omitempty"`
	Reason   string   `json:"reason"`
}

var diagnosticReasons = map[string]string{
	"source_conflict":     "当前正文或主题仍有风险，请先核对原句。",
	"unsupported_claim":   "当前字段含未获正文及已审政策支持的断言，请核实义务或改为介绍核对事项。",
	"unverified_number":   "数值、期限或单位未在本字段的适用依据中核实。",
	"condition_missing":   "政策条件或例外未在同一字段完整保留，请逐项核对。",
	"basis_mismatch":      "该字段的原文引文缺失、无法定位或未能支持对应内容。",
	"unsupported_promise": "含未经证实的承诺或结果，请核实表述。",
	"pair_conflict":       "这组标题和描述的对象、依据或站点模板不一致，请整组核对。",
	"unresolved":          "尚无法定位具体触发点，请核对选段及证据。",
}

func diagnose(stage, field, code string) Diagnostic {
	return Diagnostic{Stage: stage, Field: field, Code: code, Reason: diagnosticReasons[code]}
}

// Each alternative must carry its own citations. Never borrow the primary's
// basis, even if both alternatives use identical words.
func readGuide(in Input, raw json.RawMessage) (Result, error) {
	var s Suggestion
	var refs []json.RawMessage
	if decodeObject(raw, map[string]any{"title": &s.Title, "description": &s.Description, "basis": &refs}) != nil ||
		!validText(s.Title, 128) || !validText(s.Description, 512) || refs == nil || len(refs) > 3 {
		return Result{}, errFormat
	}
	s.Title, s.Description = strings.TrimSpace(s.Title), strings.TrimSpace(s.Description)
	g := Result{Status: "suggested", Suggestion: &s}
	for _, ref := range refs {
		b, ok, err := verifyBasis(in, ref)
		if err != nil {
			return Result{}, err
		}
		if !ok {
			g.Diagnostics = []Diagnostic{diagnose("guide", "pair", "basis_mismatch")}
			continue
		}
		g.Basis = append(g.Basis, b)
	}
	if len(fieldCitations(g.Basis, "title")) == 0 || len(fieldCitations(g.Basis, "description")) == 0 {
		g.Diagnostics = []Diagnostic{diagnose("guide", "pair", "basis_mismatch")}
	}
	return g, nil
}

func guidedReview(in Input, ds ...Diagnostic) Result {
	r := review([]Basis{}, ds[0].Reason)
	r.ReviewMode = in.Extra.ReviewMode
	r.Diagnostics = ds[:min(len(ds), 6)]
	return r
}

func parseGuided(in Input, raw string) (Result, error) {
	if !policy.IsGuided(in.Extra.ReviewMode) || !in.Extra.Rebuild || in.Extra.ReviewRevision == "" ||
		in.Excerpt == "" || (in.PageType != "default" && in.PageType != "news") {
		return Result{}, errFormat
	}
	var alt json.RawMessage
	primary, err := checkResult(in, raw, &alt)
	if err != nil {
		return Result{}, err
	}
	var guide Result
	if alt != nil {
		guide, err = readGuide(in, alt)
		if err != nil {
			return Result{}, err
		}
	}
	if found := draftIssues(in); len(found) > 0 {
		out := guidedReview(in, diagnose("source", "excerpt", "source_conflict"))
		out.Issues = found
		return out, nil
	}
	if len(additionalRisks(in.Subject)) > 0 || guaranteedOutcome.MatchString(in.Subject) {
		return guidedReview(in, diagnose("source", "excerpt", "source_conflict")), nil
	}
	if len(primary.Diagnostics) != 0 || len(guide.Diagnostics) != 0 {
		return guidedReview(in, append(primary.Diagnostics, guide.Diagnostics...)...), nil
	}
	if primary.Suggestion == nil {
		if primary.Status == "keep" {
			checks := boundChecks(in.Excerpt, in.Extra.Facts)
			if d := fieldRisk(in, "source", "title", in.Title, checks); d.Code != "" {
				return guidedReview(in, d), nil
			}
			if d := fieldRisk(in, "source", "description", in.Description, checks); d.Code != "" {
				return guidedReview(in, d), nil
			}
		}
		out := validateResult(in, primary)
		if out.Status == "needs_review" || out.Status == "needs_input" {
			d := diagnose("source", "excerpt", "unresolved")
			out = guidedReview(in, d)
			if primary.Status == "needs_input" {
				out.Status = "needs_input"
			}
		}
		out.ReviewMode = in.Extra.ReviewMode
		return out, nil
	}

	// Check both fields before deciding whether a fallback is permitted.
	// An unsupported figure must not mask a promise in the other field.
	ds, refs := guidedChecks(in, primary, "primary")
	if len(ds) == 0 {
		return finishGuided(in, primary, "primary", refs, nil), nil
	}
	if guide.Suggestion == nil {
		return guidedReview(in, ds...), nil
	}
	for _, d := range ds {
		switch d.Code {
		case "unsupported_claim", "unverified_number", "condition_missing":
		default:
			return guidedReview(in, ds...), nil
		}
	}
	other, refs := guidedChecks(in, guide, "guide")
	if len(other) != 0 {
		return guidedReview(in, append(ds, other...)...), nil
	}
	return finishGuided(in, guide, "guide", refs, ds), nil
}

// The common pair checks remain authoritative. A failure at this point is not
// eligible for a fallback; in particular, no title/description splicing.
func finishGuided(in Input, r Result, variant string, refs *FieldFacts, ds []Diagnostic) Result {
	out := validateResult(in, r)
	if out.Status == "needs_review" {
		return guidedReview(in, append(ds, diagnose(variant, "pair", "pair_conflict"))...)
	}
	out.ReviewMode = in.Extra.ReviewMode
	out.Diagnostics = ds
	out.Focus, out.Warnings = "", []string{}
	if out.Suggestion == nil {
		return out
	}
	out.FactRefs, out.Variant = refs, variant
	out.Reason = "标题和描述均已关联到所选正文，请核对后采用。"
	if variant == "guide" {
		out.Reason = "主稿有未通过的断言，已分别核对本次请求中的导读及其原文依据。"
	}
	for _, action := range []struct {
		stage, retained, old string
		changed              bool
		decision             *Decision
	}{
		{"apply_title", "description", in.Description, in.Title != r.Suggestion.Title, &out.Apply.Title},
		{"apply_description", "title", in.Title, in.Description != r.Suggestion.Description, &out.Apply.Description},
	} {
		if !action.changed {
			continue
		}
		// The unchanged field can still contain an obsolete obligation or
		// number. Only the server decides whether a single change is safe.
		old := action.old
		if action.retained == "title" && strings.TrimSpace(old) == "" {
			old = in.Subject
		}
		d := fieldRisk(in, action.stage, action.retained, old, boundChecks(in.Excerpt, in.Extra.Facts))
		if d.Code == "" {
			if action.decision.Allowed {
				continue
			}
			d = diagnose(action.stage, "pair", "pair_conflict")
			if strings.TrimSpace(old) == "" {
				d.Reason = action.decision.Reason
			}
		}
		*action.decision = Decision{Reason: d.Reason}
		out.Diagnostics = append(out.Diagnostics, d)
	}
	return out
}
