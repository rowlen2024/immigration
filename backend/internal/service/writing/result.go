//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  校验并消费写作任务各阶段的模型回复
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/writing/review"
)

// writingJSON 按既有模型输出协议只接收单份限定字段的结果。
func writingJSON(raw string, out any) error {
	if len(raw) > 128<<10 {
		return ai.ErrBadRequest
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
		return ai.ErrBadRequest
	}
	return nil
}

func redactReviewNotes(notes []string, source string) bool {
	changed := false
	for i, note := range notes {
		notes[i] = seo.RedactDocumentNote(note, source)
		changed = changed || notes[i] != note
	}
	return changed
}

// parsePlan 核对提纲和所引用的候选政策编号。
func (w *writingWork) parsePlan(raw string) error {
	var p writingPlan
	if writingJSON(raw, &p) != nil || len(p.Outline) == 0 || len(p.Outline) > 24 || len(p.References) > 8 {
		return ai.ErrBadRequest
	}
	source := w.in.Subject + "\n" + writingText(w.original)
	question := seo.RedactDocumentNote(p.Question, source)
	redacted := redactReviewNotes(p.Outline, source) || question != p.Question
	p.Question = question
	if strings.TrimSpace(p.Question) == "" || !evidence.Text(p.Question, 500) || !review.SafeNotes(p.Outline) {
		return ai.ErrBadRequest
	}
	for i, v := range p.References {
		if v.Key == 0 || slices.Contains(p.References[:i], v) || v.EventDate != "" && !evidence.Date(v.EventDate) {
			return ai.ErrBadRequest
		}
	}
	if redacted {
		slog.Info("审核说明已隐去原文公文号", "stage", "plan", "field", "question_or_outline")
	}
	w.plan = p
	return nil
}

// parseDraft 检查草稿块的结构与只读内容并更新工作副本。
func (w *writingWork) parseDraft(step Step, raw string) error {
	var d writingDraft
	if writingJSON(raw, &d) != nil {
		return ai.ErrBadRequest
	}
	d.ArticleTitle = writingProseTitle(d.ArticleTitle)
	if strings.TrimSpace(d.ArticleTitle) == "" || !evidence.Text(d.ArticleTitle, 255) || strings.ContainsAny(d.ArticleTitle, "\r\n") ||
		!review.SafeNotes(d.Changes) || !review.SafeNotes(d.Issues) || step.Part > 1 && w.title != d.ArticleTitle {
		return ai.ErrBadRequest
	}
	var before []dto.WritingBlock
	if step.Stage == "optimize" {
		before = w.original[step.Part-1]
	}
	if step.Stage == "revise" {
		before = w.candidate[step.Part-1]
	}
	if len(before) > 0 && len(before) != len(d.Blocks) {
		return ai.ErrBadRequest
	}
	for i, b := range d.Blocks {
		if len(before) > 0 {
			orig := before[i]
			if b.ID != orig.ID || b.Kind != orig.Kind || orig.ReadOnly && b.Text != orig.Text {
				return ai.ErrBadRequest
			}
			d.Blocks[i].ReadOnly, d.Blocks[i].TableHeader = orig.ReadOnly, orig.TableHeader
		} else if b.ID != fmt.Sprintf("B%d", i+1) || !slices.Contains([]string{"paragraph", "heading", "list_item"}, b.Kind) || b.ReadOnly {
			return ai.ErrBadRequest
		}
		if !d.Blocks[i].ReadOnly && strings.ContainsAny(b.Text, "\n\r") {
			return ai.ErrBadRequest
		}
		if !d.Blocks[i].ReadOnly {
			d.Blocks[i].Text = writingProseTitle(b.Text)
			if corrected, _ := seo.WritingCalculation(d.Blocks[i].Text); corrected != d.Blocks[i].Text {
				d.Blocks[i].Text = corrected
				d.Changes = append(d.Changes, b.ID+" 已按整月复算并更正算式。")
			}
		}
	}
	if err := validateWritingBlocks(w.candidate[:step.Part-1], d.Blocks); err != nil {
		return err
	}
	if pending := w.preserveOriginal(step, &d); len(pending) > 0 {
		d.Issues = append(d.Issues, pending...)
		if err := validateWritingBlocks(w.candidate[:step.Part-1], d.Blocks); err != nil {
			return err
		}
	}
	if step.Stage == "revise" && step.Part == 1 {
		w.priorIssues = slices.Clone(w.issues)
		w.issues = nil
	}
	w.candidate = slices.Clone(w.candidate)
	w.candidate[step.Part-1] = d.Blocks
	w.title = d.ArticleTitle
	w.changes = append(slices.Clone(w.changes), d.Changes...)
	w.issues = append(slices.Clone(w.issues), d.Issues...)
	candidate := w.title + "\n" + writingText(w.candidate)
	if containsOriginalMask(candidate) || !safeWritingText(candidate) {
		return ai.ErrBlocked
	}
	return nil
}

// parseReview 合并模型结论与逐句证据校验，决定继续、修订或待核。
func (w *writingWork) parseReview(step Step, raw string) (Outcome, error) {
	report, next, err := w.decodeReview(step, raw)
	if err != nil {
		return Failed, err
	}
	if !review.SafeNotes(report.Issues) || !review.SafeNotes(report.Suggestions) {
		return Failed, ai.ReviewIssues
	}
	if len(report.Checks) == 0 || len(report.Checks) > 512 {
		return Failed, ai.ReviewCount
	}
	body := w.body(step.Part)
	rejected := positionRejections{}
	if step.Part == 1 {
		w.links = make(map[string][]claimLink)
	} else {
		w.links = maps.Clone(w.links)
		if w.links == nil {
			w.links = make(map[string][]claimLink)
		}
	}
	var reviews []coverageReview
	unresolved, skipped := false, false
	for i := range report.Checks {
		c := &report.Checks[i]
		if !evidence.Text(c.Reason, 500) {
			return Failed, ai.ReviewReasonRisk
		}
		if !evidence.Text(c.Ref, 48) || !evidence.Text(c.Text, 4000) {
			return Failed, ai.ReviewTextRisk
		}
		if len(c.EvidenceIDs) > 8 || !review.SafeNotes(c.EvidenceIDs) {
			return Failed, ai.ReviewEvidence
		}
		text := coverageText(c.Text)
		if strings.Contains(c.Text, originalDamageMask) {
			c.Verdict, c.Reason, c.Claims, c.EvidenceIDs = "unverified", "原稿此处有损坏字符，请核对原始材料并修复，尤其留意相邻数字。", nil, nil
		} else if c.Verdict == "unverified" && outsidePolicy(text) && (serviceProcess.MatchString(text) || operatorStatement.MatchString(text)) {
			c.Verdict, c.Reason = "context", "机构服务或推广内容，无需政策依据。"
			skipped = true
		}
		unresolved = unresolved || c.Verdict == "unverified"
		if len(c.Claims) > 0 && (step.Part == 1 || c.Ref != "H1") {
			w.links[c.Ref] = c.Claims
		}
		reviews = append(reviews, coverageReview{
			c.Ref,
			c.Text,
			c.Verdict,
			c.EvidenceIDs, c.Claims,
		})
	}
	verified := w.verifyPositions(step.Part, rejected)
	result := checkWritingCoverage(body, reviews, verified)
	if step.Part == 1 {
		w.checks = nil
		w.suggestions = nil
		w.coverage = nil
		w.needsEvidence = false
	}
	w.needsEvidence = w.needsEvidence || next == "evidence" && (!skipped || unresolved || len(report.Issues) > 0)
	w.checks = slices.Clone(w.checks)
	for _, u := range coverageUnits(body) {
		if u.ref == "H1" && step.Part > 1 && !slices.Contains(result.missing, u.ref) {
			// 全文标题只计一个位置；任何一批发现的问题均保留。
			if slices.Contains(result.unverified, u.ref) && len(w.checks) > 0 && w.checks[0].Ref == "H1" {
				h := &w.checks[0]
				h.Status, h.EvidenceIDs = "unverified", nil
				h.Reason = result.reasons[u.ref]
				if h.Reason == "" {
					for _, item := range report.Checks {
						if item.Ref == u.ref {
							h.Reason = item.Reason
							break
						}
					}
				}
			}
			result.total--
			result.assessed--
			continue
		}
		check := dto.WritingCheck{
			Ref:    u.ref,
			Quote:  u.text,
			Status: "incomplete",
			Reason: "该处未完整审核。",
		}
		for _, v := range report.Checks {
			if v.Ref == u.ref && !slices.Contains(result.missing, u.ref) {
				check.Status, check.Reason, check.EvidenceIDs = v.Verdict, v.Reason, v.EvidenceIDs
				if v.Verdict == "supported" && len(v.Claims) > 0 {
					var reasons []string
					for _, l := range v.Claims {
						reasons = appendDistinct(reasons, l.ID+" · "+l.Anchor)
					}
					check.Reason = ai.Clip(strings.Join(reasons, "；"), 480)
				}
				if slices.Contains(result.unverified, u.ref) {
					check.Status = "unverified"
					if step.Stage == "review" && writingEssential(w.in.Subject, w.plan.Question, u) {
						w.essential = appendDistinct(slices.Clone(w.essential), u.ref+" "+u.text)
					}
					check.EvidenceIDs = nil
					if reason := result.reasons[u.ref]; reason == unmatchedEvidenceIssue {
						check.Reason = rejected.explain(u.ref, v.EvidenceIDs, verified[u.ref])
					} else if reason != "" {
						check.Reason = reason
					} else if strings.TrimSpace(v.Reason) == "" {
						check.Reason = "原句尚未核实，请补充对应依据和适用条件。"
					}
				}
				break
			}
		}
		w.checks = append(w.checks, check)
	}
	w.issues = slices.Clone(w.issues)
	for _, issue := range report.Issues {
		w.issues = appendDistinct(w.issues, issue)
	}
	w.suggestions = slices.Clone(w.suggestions)
	for _, suggestion := range report.Suggestions {
		w.suggestions = appendDistinct(w.suggestions, suggestion)
	}
	status := result.status
	levels := []string{"no_policy", "supported", "missing_evidence", "incomplete"}
	if old := w.coverage; old != nil {
		result.total += old.Total
		result.assessed += old.Assessed
		if slices.Index(levels, old.Status) > slices.Index(levels, status) {
			status = old.Status
		}
	}
	if step.Part == w.in.PartCount && status != "incomplete" && w.in.Mode != "review" {
		// 原选题本身要求政策答案时，删去核心断言改成普通导读不能通过。
		for _, requirement := range writingAnswerRequirements(w.in.Subject, w.verifiedAnswers()...) {
			status = "missing_evidence"
			w.issues = appendDistinct(w.issues, "选题尚无已核实的回答。"+requirement)
		}
		for _, issue := range w.questionDiagnostics(true) {
			status = "missing_evidence"
			w.issues = appendDistinct(w.issues, issue)
		}
		if step.Stage == "recheck" {
			for _, claim := range w.essential {
				if !w.resolvedClaim(claim) {
					status = "missing_evidence"
					w.issues = appendDistinct(w.issues, "首审问题未解决，请补齐对应段落的适用依据。"+claim)
				}
			}
		}
	}
	if w.needsEvidence && status != "incomplete" {
		status = "missing_evidence"
	}
	w.coverage = &dto.WritingCoverage{
		Status:   status,
		Total:    result.total,
		Assessed: result.assessed,
	}
	if status == "incomplete" {
		return Blocked, nil
	}
	// 必须补证的核心缺口无法靠复述补足。等各批均审完，再停在可检查的候选稿。
	if step.Part == w.in.PartCount && (w.needsEvidence || w.in.Mode != "review" && len(w.questionDiagnostics(false)) > 0) {
		if len(w.issues) == 0 && !slices.ContainsFunc(w.checks, func(c dto.WritingCheck) bool { return c.Status == "unverified" }) {
			w.issues = append(w.issues, "核心答案缺少适用依据，已保留候选稿。")
		}
		return Blocked, nil
	}
	if status == "missing_evidence" || len(w.issues) > 0 || len(w.gaps) > 0 {
		return Fixable, nil
	}
	return OK, nil
}
