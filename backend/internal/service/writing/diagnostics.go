//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  缺证问题与待补材料
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"fmt"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 创作及优化检查选题是否已答。编辑稿复审只检查稿内主张。
// 每问只用该位置和范围的证据。其他问题出现同一数值或同类答案不能抵消缺口。
func (w *writingWork) questionGap(q writingQuestionMatch, review bool) string {
	if !q.retrieved {
		return "未召回相关政策"
	}
	if len(q.applicable) == 0 {
		if q.exclusion != "" {
			return "最相关的候选未通过核对。" + q.exclusion
		}
		return "候选范围、事项或时点不适用"
	}
	var answers []string
	selected := false
	for _, p := range w.proofs {
		if p.ref.EventDate != q.eventDate || !slices.ContainsFunc(q.applicable, func(row repository.WritingScope) bool {
			return row.PolicyID == p.ref.Key && (row.Version == 0 || row.Version == p.check.Version) &&
				evidence.ScopeIndex(row.Scope) == evidence.ScopeIndex(p.scope)
		}) {
			continue
		}
		selected = true
		if !review {
			return ""
		}
		if slices.ContainsFunc(w.checks, func(c dto.WritingCheck) bool {
			return c.Status == "supported" && slices.Contains(c.EvidenceIDs, p.check.ID)
		}) {
			answers = append(answers, coverageText(p.check.Conclusion))
		}
	}
	if !selected {
		return "已召回，未选到适用依据"
	}
	if len(answers) == 0 || len(writingAnswerRequirements(q.question, answers...)) > 0 {
		return "已选依据，正文尚未核实回答"
	}
	return ""
}

func (w *writingWork) questionDiagnostics(review bool) []string {
	var out []string
	if w.overLimit {
		out = append(out, "明确涉及超过 8 项不同政策，本次依据未完整覆盖。请分开核对后再采用。")
	}
	for _, q := range w.questions {
		if reason := w.questionGap(q, review); reason != "" {
			out = appendDistinct(out, fmt.Sprintf("%s「%s」%s。", q.ref, ai.Clip(q.question, 100), reason))
			if len(out) == 12 {
				break
			}
		}
	}
	return out
}

func (w *writingWork) researchQuestions() []string {
	var out []string
	add := func(text string) {
		if len(out) >= 8 {
			return
		}
		text = strings.TrimSpace(text)
		if text != "" && text != w.in.Subject {
			text = w.in.Subject + " " + text
		}
		out = appendDistinct(out, ai.Clip(text, 240))
	}
	for _, q := range w.questions {
		if w.in.Mode != "review" && !w.overLimit && w.questionGap(q, false) != "" {
			add(q.question)
		}
	}
	if w.coverage == nil || w.coverage.Status != "missing_evidence" {
		return out
	}
	for i := range w.candidate {
		for _, u := range coverageUnits(w.body(i + 1)) {
			if !slices.ContainsFunc(w.checks, func(c dto.WritingCheck) bool { return c.Ref == u.ref && c.Status == "unverified" }) ||
				!writingRegulated.MatchString(u.text) || writingIllustration(u.text) || outsidePolicy(coverageText(u.text)) {
				continue
			}
			add(u.text)
		}
	}
	return out
}
