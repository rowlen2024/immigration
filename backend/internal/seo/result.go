package seo

import (
	"encoding/json"
	"strings"
)

type Result struct {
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
	if decodeObject(raw, fields) != nil || !validText(b.Quote, 120) || !plain(supports, 200) || Sensitive(supports) {
		return Basis{}, false, errFormat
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
	if b.Source == "body" {
		for _, p := range fragments(in.Body) {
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

// Parse 只核对输出格式和敏感内容。模型不能指定采用权限，候选文案由编辑决定是否采用。
func Parse(in Input, raw string) (Result, error) {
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
	// 兼容旧提示词。模型在说明疑点的同时给出完整候选时，仍供编辑选择。
	if r.Status == "needs_review" && recommendation != nil {
		r.Status = "suggested"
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
			// 只展示能在本次材料中定位的原文。丢弃不匹配的引文，继续检查其余字段。
			if len(r.Issues) == 0 {
				r.Issues = []Issue{{Code: "reference", Reason: "部分引文与本次材料不符，已省略。"}}
			}
			continue
		}
		if strings.HasPrefix(b.Source, "P") {
			r.ContextBasis = append(r.ContextBasis, ContextBasis{b.Source, b.Quote})
		} else {
			r.Basis = append(r.Basis, b)
		}
	}
	s := r.Suggestion
	if s == nil {
		return r, nil
	}
	titleChanged := s.Title != in.Title
	descriptionChanged := s.Description != in.Description
	if !titleChanged && !descriptionChanged {
		r.Status = "keep"
		r.Suggestion = nil
		r.Reason = "建议与现有文案相同，可保留原文。"
		return r, nil
	}
	r.Apply = &Apply{
		Title:       decision(titleChanged),
		Description: decision(descriptionChanged),
		Both:        Decision{Allowed: true},
	}
	// 站名模板属于标题格式。模板有误时仍可单独采用描述。
	if n := strings.Count(s.Title, "{site_name}"); n > 1 || n != strings.Count(in.Title, "{site_name}") {
		r.Apply.Title = Decision{Reason: "请保留原有的站点名模板并避免重复品牌。"}
		r.Apply.Both = r.Apply.Title
	}
	return r, nil
}

func decision(changed bool) Decision {
	if !changed {
		return Decision{Reason: "该字段没有变化。"}
	}
	return Decision{Allowed: true}
}
