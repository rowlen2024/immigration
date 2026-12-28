//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策主张位置识别
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"fmt"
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

var applicantAction = regexp.MustCompile(`申请|续签|递交|延期|申报`)
var specificParty = regexp.MustCompile(`雇主|雇员|受聘人|经商者|雇佣方|担保人|保证人|配偶|父母|家属|随行|子女|受养人|家人|雇主方`)

var writingEventDay = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)

// 目录里的字母类别既可能记在事项，也可能记在适用对象。它不能替代
// 人员身份。只有完整结论同时写明身份和该类别，才允许二者并存。
var writingClassCode = regexp.MustCompile(`([A-Z]+[0-9]*)[ \t]*[类類]`)

func writingClasses(terms string) []string {
	var out []string
	for _, m := range writingClassCode.FindAllStringSubmatch(terms, -1) {
		out = appendDistinct(out, m[1]+"类")
	}
	return out
}

// 范围中明确的类别优先，不能用例外中提到的另一类扩大范围。
func proofClasses(scope policy.Scope, conclusion, conditions string) []string {
	if !strings.ContainsAny(scope.SubjectType, "类類") && !strings.ContainsAny(scope.Topic, "类類") && !strings.ContainsAny(conclusion, "类類") {
		return nil
	}
	if named := writingClasses(evidence.Normalize(scope.SubjectType + "\n" + scope.Topic)); len(named) > 0 {
		return named
	}
	terms := evidence.Normalize(conclusion)
	if !evidence.ContainsTerm(terms, scope.SubjectType) {
		return nil
	}
	if named := writingClasses(evidence.Normalize(conditions)); len(named) > 0 && strings.Contains(conclusion, conditions) {
		return named
	}
	return writingClasses(terms)
}

// 与 writingScopeNames 的次序一致。召回与逐句核验共用同一套同名消歧规则。
var writingScopeFields = [...]string{"计划", "适用对象", "地区"}

func writingScopeOverlap(scope policy.Scope, i int, other string, classes []string) bool {
	return other == "" || strings.Contains(writingScopeNames(scope)[i], other) ||
		i == 0 && other == scope.SubjectType ||
		// 通用申请人包含主申请人。反向不能将只适用主申请人的政策扩大到家属。
		i == 1 && scope.SubjectType == "申请人" && other == "主申请人" ||
		i == 1 && (other == scope.Topic || strings.Contains(scope.Program, other) || slices.Contains(classes, other))
}

func classIssue(classes []string, title, local string) string {
	if len(classes) == 0 {
		return ""
	}
	where, mentioned := "章节标题或表头", writingClasses(local)
	if len(mentioned) == 0 {
		where, mentioned = "文章标题", writingClasses(title)
		// 多类别总标题可作导航，由各段的完整结论分别消歧。
		if len(mentioned) > 1 && slices.ContainsFunc(mentioned, func(name string) bool { return slices.Contains(classes, name) }) {
			return ""
		}
	}
	for _, name := range mentioned {
		if !slices.Contains(classes, name) {
			return fmt.Sprintf("%s中的计划类别「%s」与依据中的「%s」不符。", where, name, strings.Join(classes, "、"))
		}
	}
	return ""
}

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
	return locationIssue(scope, otherScopes, eventDate, title, local, claim, proofClasses(scope, claim, "")) == ""
}

func locationIssue(scope policy.Scope, otherScopes []policy.Scope, eventDate, title, local, claim string, classes []string) string {
	if eventDate == "" && (writingTitleTimeHint(title) || local != title && writingTimeHint.MatchString(local)) {
		return "文章标题、章节标题或表头指定了时点，请核对该位置的实际办理日期。"
	}
	claimTerms := evidence.SearchText(claim)
	if !writingEventMatches(scope, otherScopes, title, local, claimTerms) {
		return fmt.Sprintf("办理事件缺失或冲突，请核对依据中的「%s」。", scope.EventType)
	}
	if issue := classIssue(classes, title, local); issue != "" {
		return issue
	}
	for i, want := range writingScopeNames(scope) {
		field := writingScopeFields[i]
		hasLocal := evidence.ContainsTerm(local, want) || evidence.ContainsTerm(claimTerms, want)
		// 申请、递交和续签上下文可以省略通用的“申请人”。
		// 具体身份、计划类别、另有办理人和其他地区的限制仍单独核对。
		implicit := i == 1 && want == "申请人" && applicantAction.MatchString(title+local+claimTerms) &&
			!specificParty.MatchString(title+local+claimTerms)
		if !hasLocal && !implicit && !evidence.ContainsTerm(title, want) {
			return fmt.Sprintf("本处及标题未明确依据要求的%s「%s」。", field, want)
		}
		for _, alternative := range otherScopes {
			other := writingScopeNames(alternative)[i]
			if writingScopeOverlap(scope, i, other, classes) {
				continue
			}
			if evidence.ContainsTerm(local, other) && !(i == 0 && writingRegionalLabel(local, scope.Jurisdiction, other, otherScopes)) {
				return fmt.Sprintf("章节标题或表头中的%s「%s」与依据中的「%s」不符。", field, other, want)
			}
			if !hasLocal && evidence.ContainsTerm(title, other) && !(i == 0 && writingRegionalLabel(title, scope.Jurisdiction, other, otherScopes)) {
				return fmt.Sprintf("文章标题还包含%s「%s」，请在本处明确是否适用「%s」。", field, other, want)
			}
		}
	}
	if eventDate != "" && !strings.Contains(local, eventDate) && !strings.Contains(claim, eventDate) && !strings.Contains(title, eventDate) {
		return fmt.Sprintf("本处及标题未注明办理日期 %s。", eventDate)
	}
	// 日期只可来自该位置。结论中的其他日期可能是政策自身的生效日，
	// 不能把其他章节或表头的办理日借到此处。
	dates := writingEventDay.FindAllString(local, -1)
	if len(dates) == 0 && (eventDate == "" || !strings.Contains(claim, eventDate)) {
		dates = writingEventDay.FindAllString(title, -1)
	}
	for _, day := range dates {
		if day != eventDate {
			return fmt.Sprintf("标题或表头中的日期 %s 与依据的办理时点不符。", day)
		}
	}
	return ""
}

// 只在处理审校结果时临时收集拒绝原因。拒绝的编号不进入已核引用和保存凭据。
type positionRejections map[[2]string]string

func (r positionRejections) note(ref, id, reason string) {
	if r != nil {
		r[[2]string{ref, id}] = reason
	}
}

func (r positionRejections) explain(ref string, ids []string, verified []policy.Check) string {
	for _, id := range ids {
		if slices.ContainsFunc(verified, func(c policy.Check) bool { return c.ID == id }) {
			continue
		}
		if reason := r[[2]string{ref, id}]; reason != "" {
			return "依据 " + id + " 未通过核验。" + reason
		}
		// 不回显未选中、无法验证的模型编号。
		return "引用编号不在本次适用依据中，请核对已选条目和版本。"
	}
	return unmatchedEvidenceIssue
}

// 已按政策版本、撤回、适用期和冲突初筛的证据还要逐处核对。
// 这里与保存时共用同一份原始上下文，避免保存后只剩脱离语境的结论。
func (w *writingWork) bindingsByPosition(part int, rejected positionRejections) map[string][]writingBinding {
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
			claim, issue := linkedConclusion(proof.check, unit.text, loc.block, w.links[unit.ref])
			if issue != "" {
				rejected.note(unit.ref, proof.check.ID, issue)
				continue
			}
			if claim == "" {
				if !coverageComplete(proof.check) {
					rejected.note(unit.ref, proof.check.ID, "资料结论未覆盖适用条件和例外，请先补齐资料。")
				} else {
					rejected.note(unit.ref, proof.check.ID, "原句或所在段落与已核结论不一致，请对照完整结论核对数值、条件和例外。")
				}
				continue
			}
			context := strings.TrimSpace(loc.heading + "\n" + loc.table)
			scope := evidence.ScopeIndex(proof.scope)
			classes := proofClasses(scope, proof.check.Conclusion, proof.check.Conditions)
			if len(w.links[unit.ref]) > 0 && !strings.Contains(proof.check.Conclusion, claim) {
				if issue := claimScopeIssue(scope, scopes, claim, classes); issue != "" {
					rejected.note(unit.ref, proof.check.ID, issue)
					continue
				}
			}
			if issue := locationIssue(scope, scopes, proof.ref.EventDate, title, evidence.SearchText(context), claim, classes); issue != "" {
				rejected.note(unit.ref, proof.check.ID, issue)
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
				rejected.note(unit.ref, proof.check.ID, "标题、表头与原句合计超过 4000 字，请拆分后再核对。")
				continue
			}
			out[unit.ref] = append(out[unit.ref], writingBinding{proof: proof, quote: quote})
		}
	}
	return out
}

func (w *writingWork) verifiedByPosition(part int) map[string][]policy.Check {
	return w.verifyPositions(part, nil)
}

func (w *writingWork) verifyPositions(part int, rejected positionRejections) map[string][]policy.Check {
	out := map[string][]policy.Check{}
	for ref, bindings := range w.bindingsByPosition(part, rejected) {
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
		bindings := w.bindingsByPosition(part+1, nil)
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
