package seo

import (
	"encoding/json"
	"strings"
)

type Result struct {
	RequestID  string      `json:"request_id"`
	Status     string      `json:"status"`
	Reason     string      `json:"reason"`
	Focus      string      `json:"focus"`
	Warnings   []string    `json:"warnings"`
	Basis      []Basis     `json:"basis"`
	Suggestion *Suggestion `json:"suggestion,omitempty"`
	Apply      *Apply      `json:"apply,omitempty"`
}

type Suggestion struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Basis struct {
	Source string `json:"source"`
	Quote  string `json:"quote"`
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
	if decodeObject(raw, map[string]any{
		"source": &b.Source, "quote": &b.Quote, "segment": &segment, "supports": &supports,
	}) != nil || !validText(b.Quote, 120) || !plain(supports, 200) || Sensitive(supports) {
		return Basis{}, false, errFormat
	}
	b.Quote = strings.TrimSpace(b.Quote)
	if b.Source == "excerpt" {
		for _, p := range fragments(in.Excerpt) {
			if (segment == "" || segment == p.ID) && strings.Contains(p.Text, b.Quote) {
				return b, true, nil
			}
		}
		return Basis{}, false, nil
	}
	value, ok := map[string]string{"subject": in.Subject, "title": in.Title, "description": in.Description}[b.Source]
	if !ok || segment != "" {
		return Basis{}, false, errFormat
	}
	return b, strings.Contains(value, b.Quote), nil
}

// checkResult 不采纳模型的 request_id、apply 及任何额外字段。
func checkResult(in Input, raw string) (Result, error) {
	var r Result
	var refs []json.RawMessage
	var recommendation json.RawMessage
	fields := map[string]any{
		"status": &r.Status, "focus": &r.Focus, "reason": &r.Reason, "warnings": &r.Warnings,
		"basis": &refs, "suggestion": &recommendation,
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
		if recommendation != nil {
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
			return review(r.Basis, "建议中的依据无法在当前材料中找到，请核实原文。"), nil
		}
		r.Basis = append(r.Basis, b)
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
	r, err := checkResult(in, raw)
	if err != nil {
		return Result{}, err
	}
	if r.Status == "needs_review" || r.Status == "needs_input" {
		return r, nil
	}
	if issue := originalConflict(in); issue != "" {
		return review(r.Basis, issue), nil
	}
	if r.Status == "keep" {
		return r, nil
	}

	s := r.Suggestion
	if len(r.Basis) == 0 {
		return review(r.Basis, "文案缺少可以核实的原文依据。"), nil
	}
	if issue := checkPair(in, r.Basis, s.Title, s.Description); issue != "" {
		return review(r.Basis, issue), nil
	}
	if in.Title == s.Title && in.Description == s.Description {
		r.Status = "keep"
		r.Suggestion = nil
		r.Reason = "建议与现有文案相同，可保留原文。"
		return r, nil
	}
	oldTitle := strings.TrimSpace(in.Title)
	if oldTitle == "" {
		oldTitle = strings.TrimSpace(in.Subject)
	}
	titleIssue := "原描述留空，无法核实官网回退内容，请全部采用。"
	if strings.TrimSpace(in.Description) != "" {
		titleIssue = checkPair(in, r.Basis, s.Title, in.Description)
	}
	descIssue := "原标题留空，无法核实官网回退内容，请全部采用。"
	if oldTitle != "" {
		descIssue = checkPair(in, r.Basis, oldTitle, s.Description)
	}
	r.Apply = &Apply{
		Title:       decision(s.Title != in.Title, titleIssue),
		Description: decision(s.Description != in.Description, descIssue),
		Both:        Decision{Allowed: true},
	}
	return r, nil
}
