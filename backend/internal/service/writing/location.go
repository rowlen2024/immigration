//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策主张位置识别
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 位置可继承当前章节与表头，不能继承相邻条目或上一节的计划和时点。
type writingLocation struct {
	heading, table, block string
}

type writingBinding struct {
	proof writingProof
	quote string
}

var writingEventDay = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)

// 同一事项可能分别以获批、提交等事件为准。明确的局部事件优先于总标题。
func writingEventMatches(scope policy.Scope, alternatives []policy.Scope, title, local, claim string) bool {
	here := evidence.ContainsTerm(local, scope.EventType) || evidence.ContainsTerm(claim, scope.EventType)
	if scope.EventType != "" && scope.EventType != "当前" && !here && !evidence.ContainsTerm(title, scope.EventType) {
		return false
	}
	for _, other := range alternatives {
		if other.Program != scope.Program || other.Jurisdiction != scope.Jurisdiction || other.Topic != scope.Topic || other.SubjectType != scope.SubjectType ||
			other.EventType == "" || other.EventType == "当前" || strings.Contains(scope.EventType, other.EventType) {
			continue
		}
		if evidence.ContainsTerm(local, other.EventType) || !here && evidence.ContainsTerm(title, other.EventType) {
			return false
		}
	}
	return true
}

// 区分用作导航的多计划总标题和真正限定当前原句的最近标题。
// 当章节或表头另指一项计划、地区、对象时，不可用全文命中消除歧义。
func locationMatches(scope policy.Scope, otherScopes []policy.Scope, eventDate, title, local, claim string) bool {
	if eventDate == "" && (writingTimeHint.MatchString(title) || writingTimeHint.MatchString(local)) {
		return false
	}
	claimTerms := evidence.SearchText(claim)
	if !writingEventMatches(scope, otherScopes, title, local, claimTerms) {
		return false
	}
	for i, dimension := range []func(policy.Scope) string{
		func(s policy.Scope) string { return s.Program },
		func(s policy.Scope) string { return s.Jurisdiction },
		func(s policy.Scope) string { return s.SubjectType },
	} {
		want := dimension(scope)
		hasLocal := evidence.ContainsTerm(local, want) || evidence.ContainsTerm(claimTerms, want)
		if !hasLocal && !evidence.ContainsTerm(title, want) {
			return false
		}
		for _, alternative := range otherScopes {
			other := dimension(alternative)
			if other == "" || strings.Contains(want, other) || i == 0 && other == scope.SubjectType || i == 2 && (other == scope.Topic || strings.Contains(scope.Program, other)) {
				continue
			}
			if evidence.ContainsTerm(local, other) || !hasLocal && evidence.ContainsTerm(title, other) {
				return false
			}
		}
	}
	if eventDate != "" && !strings.Contains(local, eventDate) && !strings.Contains(claim, eventDate) && !strings.Contains(title, eventDate) {
		return false
	}
	// 日期只可来自该位置。结论中的其他日期可能是政策自身的生效日，
	// 不能把其他章节或表头的办理日借到此处。
	dates := writingEventDay.FindAllString(local, -1)
	if len(dates) == 0 && (eventDate == "" || !strings.Contains(claim, eventDate)) {
		dates = writingEventDay.FindAllString(title, -1)
	}
	for _, day := range dates {
		if day != eventDate {
			return false
		}
	}
	return true
}

// 已按政策版本、撤回、适用期和冲突初筛的证据还要逐处核对。
// 这里与保存时共用同一份原始上下文，避免保存后只剩脱离语境的结论。
func (w *writingWork) bindingsByPosition(part int) map[string][]writingBinding {
	out := map[string][]writingBinding{}
	if part < 1 || part > len(w.candidate) || len(w.proofs) == 0 {
		return out
	}
	var scopes []policy.Scope
	for _, s := range w.scopes {
		scopes = append(scopes, evidence.ScopeIndex(s.Scope))
	}
	for _, p := range w.proofs {
		scopes = append(scopes, evidence.ScopeIndex(p.scope))
	}
	locations := map[string]writingLocation{}
	headers := map[string]string{}
	heading := ""
	for i, batch := range w.candidate[:part] {
		for _, b := range batch {
			if b.Kind == "heading" {
				heading = b.Text
			}
			if b.Kind == "table_row" {
				headers[b.ID] = b.Text
			}
			if i == part-1 {
				l := writingLocation{heading: heading, block: strings.TrimSpace(b.Text)}
				if b.TableHeader != b.ID {
					l.table = headers[b.TableHeader]
				}
				if b.Kind == "heading" {
					l.heading = ""
				}
				locations[b.ID] = l
			}
		}
	}
	title := evidence.SearchText(w.title)
	for _, unit := range coverageUnits(w.body(part)) {
		key, _, _ := strings.Cut(unit.ref, ".S")
		loc := locations[key]
		for _, proof := range w.proofs {
			claim := coverageConclusion(proof.check, unit.text, loc.block)
			if claim == "" {
				continue
			}
			context := strings.TrimSpace(loc.heading + "\n" + loc.table)
			if !locationMatches(evidence.ScopeIndex(proof.scope), scopes, proof.ref.EventDate, title, evidence.SearchText(context), claim) {
				continue
			}
			parts := []string{w.title}
			if context != "" {
				parts = append(parts, context)
			}
			if unit.ref != "H1" {
				parts = append(parts, claim)
			}
			quote := strings.Join(parts, "\n")
			if utf8.RuneCountInString(quote) > 4000 {
				continue
			}
			out[unit.ref] = append(out[unit.ref], writingBinding{proof: proof, quote: quote})
		}
	}
	return out
}

func (w *writingWork) verifiedByPosition(part int) map[string][]policy.Check {
	out := map[string][]policy.Check{}
	for ref, bindings := range w.bindingsByPosition(part) {
		for _, b := range bindings {
			out[ref] = append(out[ref], b.proof.check)
		}
	}
	return out
}

func (w *writingWork) proofQuote(proof writingProof) string {
	var used []string
	for _, c := range w.checks {
		if c.Status == "supported" && slices.Contains(c.EvidenceIDs, proof.check.ID) {
			used = append(used, c.Ref)
		}
	}
	if len(used) == 0 {
		return ""
	}
	for part := range w.candidate {
		bindings := w.bindingsByPosition(part + 1)
		for _, ref := range used {
			for _, b := range bindings[ref] {
				if b.proof.ref == proof.ref && b.proof.check.ID == proof.check.ID {
					return b.quote
				}
			}
		}
	}
	return ""
}
