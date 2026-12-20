package seo

import (
	"encoding/json"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

type Result struct {
	ReviewMode   string         `json:"review_mode,omitempty"`
	Variant      string         `json:"variant,omitempty"`
	Diagnostics  []Diagnostic   `json:"diagnostics,omitempty"`
	FactRefs     *FieldFacts    `json:"fact_refs,omitempty"`
	RequestID    string         `json:"request_id"`
	Status       string         `json:"status"`
	Reason       string         `json:"reason"`
	Focus        string         `json:"focus"`
	Warnings     []string       `json:"warnings"`
	Basis        []Basis        `json:"basis"`
	Suggestion   *Suggestion    `json:"suggestion,omitempty"`
	Apply        *Apply         `json:"apply,omitempty"`
	Issues       []Issue        `json:"issues,omitempty"`
	ContextBasis []ContextBasis `json:"context_basis,omitempty"`
}

type Suggestion struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Basis struct {
	Source string `json:"source"`
	Quote  string `json:"quote"`
	// 段号仅供服务端回查原句，不能让另一段的同名数字替换本段证据。
	segment string
	field   string
}

type Apply struct {
	Title       Decision `json:"title"`
	Description Decision `json:"description"`
	Both        Decision `json:"both"`
}

type Decision struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

func validText(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && plain(text, limit) && !Sensitive(text)
}

// 验证短引确实来自对应字段，模型给出的段号和解释不直接透传给页面。
func verifyBasis(in Input, raw json.RawMessage) (Basis, bool, error) {
	var b Basis
	var segment, supports string
	fields := map[string]any{
		"source": &b.Source, "quote": &b.Quote, "segment": &segment, "supports": &supports,
	}
	if in.Extra != nil && policy.IsGuided(in.Extra.ReviewMode) {
		fields["field"] = &b.field
	}
	if decodeObject(raw, fields) != nil || !validText(b.Quote, 120) || !plain(supports, 200) || Sensitive(supports) {
		return Basis{}, false, errFormat
	}
	if in.Extra != nil && policy.IsGuided(in.Extra.ReviewMode) {
		if b.field != "title" && b.field != "description" && b.field != "both" {
			return Basis{}, false, errFormat
		}
		if b.Source != "excerpt" || segment == "" {
			return Basis{}, false, nil
		}
	}
	b.Quote = strings.TrimSpace(b.Quote)
	if b.Source == "project" && in.Extra != nil {
		for _, p := range in.Extra.Projects {
			if segment == p.Ref && (strings.Contains(p.Name, b.Quote) || strings.Contains(p.Country, b.Quote) || strings.Contains(p.Tagline, b.Quote) || strings.Contains(p.TargetCrowd, b.Quote)) {
				// 内部保留项目编号，响应时与正文引文分别返回。
				b.Source = p.Ref
				return b, true, nil
			}
		}
		return Basis{}, false, nil
	}
	if b.Source == "excerpt" {
		for _, p := range fragments(in.Excerpt) {
			if (segment == "" || segment == p.ID) && strings.Contains(p.Text, b.Quote) {
				if b.segment != "" {
					// 旧格式未标段号且有多个同文片段，只可证明引文存在。
					b.segment = ""
					return b, true, nil
				}
				b.segment = p.ID
			}
		}
		return b, b.segment != "", nil
	}
	value, ok := map[string]string{"subject": in.Subject, "title": in.Title, "description": in.Description}[b.Source]
	if !ok || segment != "" {
		return Basis{}, false, errFormat
	}
	return b, strings.Contains(value, b.Quote), nil
}

// checkResult 不采纳模型的 request_id、apply 及任何额外字段。
func checkResult(in Input, raw string, guide *json.RawMessage) (Result, error) {
	var r Result
	var refs []json.RawMessage
	var recommendation json.RawMessage
	fields := map[string]any{
		"status": &r.Status, "focus": &r.Focus, "reason": &r.Reason, "warnings": &r.Warnings,
		"basis": &refs, "suggestion": &recommendation,
	}
	if guide != nil {
		fields["guide"] = guide
	}
	if len(raw) > 32<<10 || decodeObject([]byte(raw), fields) != nil ||
		fields["focus"] != nil || !plain(r.Focus, 200) || Sensitive(r.Focus) || !validText(r.Reason, 200) ||
		r.Warnings == nil || len(r.Warnings) > 3 || refs == nil || len(refs) > 3 {
		return Result{}, errFormat
	}
	for _, w := range r.Warnings {
		if !validText(w, 200) {
			return Result{}, errFormat
		}
	}
	switch r.Status {
	case "suggested":
		var s Suggestion
		if decodeObject(recommendation, map[string]any{"title": &s.Title, "description": &s.Description}) != nil ||
			!validText(s.Title, 128) || !validText(s.Description, 512) || strings.TrimSpace(r.Focus) == "" {
			return Result{}, errFormat
		}
		s.Title, s.Description = strings.TrimSpace(s.Title), strings.TrimSpace(s.Description)
		r.Suggestion = &s
	case "keep", "needs_input", "needs_review":
		if recommendation != nil || guide != nil && *guide != nil {
			return Result{}, errFormat
		}
	default:
		return Result{}, errFormat
	}
	r.Basis = []Basis{}
	for _, rawRef := range refs {
		b, verified, err := verifyBasis(in, rawRef)
		if err != nil {
			return Result{}, err
		}
		if !verified {
			r = review(r.Basis, "建议中的依据无法在当前材料中找到，请核实原文。")
			if guide != nil {
				r.Diagnostics = []Diagnostic{diagnose("primary", "pair", "basis_mismatch")}
			}
			return r, nil
		}
		if strings.HasPrefix(b.Source, "P") {
			r.ContextBasis = append(r.ContextBasis, ContextBasis{b.Source, b.Quote})
		} else {
			r.Basis = append(r.Basis, b)
		}
	}
	return r, nil
}

// 复核未通过时只反馈安全提示及已经匹配的原文，丢弃不安全文案和相关说明。
func review(basis []Basis, reason string) Result {
	return Result{Status: "needs_review", Reason: reason, Warnings: []string{}, Basis: basis}
}

func decision(changed bool, issue string) Decision {
	if !changed {
		return Decision{Reason: "该字段没有变化。"}
	}
	return Decision{Allowed: issue == "", Reason: issue}
}

// Parse 先严格解析一份模型响应，再独立核对整组和两种单项采用后的最终文案。
func Parse(in Input, raw string) (Result, error) {
	if in.Extra != nil && in.Extra.ReviewMode != "" {
		return parseGuided(in, raw)
	}
	r, err := checkResult(in, raw, nil)
	if err != nil {
		return Result{}, err
	}
	if found := draftIssues(in); len(found) > 0 {
		r = review(r.Basis, found[0].Reason)
		r.Issues = found
		return r, nil
	}
	out := validateResult(in, r)
	if in.Extra != nil && in.Extra.ReviewRevision != "" && out.Suggestion != nil {
		out.FactRefs = fieldFacts(out, in.Excerpt, in.Extra.Facts)
	}
	if out.Status == "needs_review" && len(out.Issues) == 0 {
		item := Issue{Code: "verify", Reason: out.Reason, Blocking: true}
		if len(out.Basis) > 0 {
			item.Field = out.Basis[0].Source
			item.Quote = out.Basis[0].Quote
			item.Segment = out.Basis[0].segment
		}
		out.Issues = []Issue{item}
	}
	return out, nil
}

func validateResult(in Input, r Result) Result {
	if r.Status == "needs_review" || r.Status == "needs_input" {
		return r
	}
	currentFields := in
	currentFields.Title, currentFields.Description = reviewedCodes(in, in.Title), reviewedCodes(in, in.Description)
	if issue := originalConflict(currentFields); issue != "" && (in.Extra == nil || !in.Extra.Rebuild || r.Status == "keep") {
		return review(r.Basis, issue)
	}
	if r.Status == "keep" {
		if issue := checkOutput(in, in.Title, in.Description); issue != "" {
			return review(r.Basis, issue)
		}
		if in.Extra != nil && in.Extra.Rebuild {
			original := in
			original.Extra = nil
			if found := draftIssues(original); len(found) != 0 {
				return review(r.Basis, found[0].Reason)
			}
		}
		return r
	}

	s := r.Suggestion
	if in.Extra != nil && in.Extra.Rebuild {
		hasExcerpt := false
		for _, b := range r.Basis {
			if b.Source == "excerpt" {
				hasExcerpt = true
				break
			}
		}
		if !hasExcerpt {
			return review(r.Basis, "重写 SEO 必须引用当前正文，不能只依据原有标题或描述。")
		}
	}
	if len(r.Basis)+len(r.ContextBasis) == 0 {
		return review(r.Basis, "文案缺少可以核实的原文依据。")
	}
	check := func(title, description string) string {
		if issue := checkOutput(in, title, description); issue != "" {
			return issue
		}
		title, description = reviewedCodes(in, title), reviewedCodes(in, description)
		current := in
		if in.Extra != nil && in.Extra.Rebuild {
			pair := in
			pair.Title, pair.Description = title, description
			if issue := originalConflict(pair); issue != "" {
				return issue
			}
		}
		if in.Extra != nil && len(r.ContextBasis) > 0 {
			for _, b := range r.ContextBasis {
				// 类目补充资料仅支持举例，不能证明金额、期限或门槛。
				current.Excerpt += "\n" + figure.ReplaceAllString(b.Quote, "")
				for _, p := range in.Extra.Projects {
					if p.Ref == b.Ref && p.Name == b.Quote {
						title = maskProgramCode(title, p.Name)
						description = maskProgramCode(description, p.Name)
					}
				}
			}
		}
		return checkPair(current, r.Basis, title, description)
	}
	if issue := check(s.Title, s.Description); issue != "" {
		return review(r.Basis, issue)
	}
	if in.Title == s.Title && in.Description == s.Description {
		r.Status = "keep"
		r.Suggestion = nil
		r.Reason = "建议与现有文案相同，可保留原文。"
		return r
	}
	oldTitle := strings.TrimSpace(in.Title)
	if oldTitle == "" {
		oldTitle = strings.TrimSpace(in.Subject)
	}
	titleIssue := "原描述留空，无法核实官网回退内容，请全部采用。"
	if strings.TrimSpace(in.Description) != "" {
		titleIssue = check(s.Title, in.Description)
	}
	descIssue := "原标题留空，无法核实官网回退内容，请全部采用。"
	if oldTitle != "" {
		descIssue = check(oldTitle, s.Description)
	}
	r.Apply = &Apply{
		Title:       decision(s.Title != in.Title, titleIssue),
		Description: decision(s.Description != in.Description, descIssue),
		Both:        Decision{Allowed: true},
	}
	return r
}
