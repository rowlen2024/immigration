//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  完整政策证据集的适用性和版本影响判定
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"fmt"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/snapshot"
)

// 召回分数只能用于发现候选。完整集合还须包含同一范围的冲突项和各编号的
// 后继版本（包括已撤回、改过范围的版本）。分页或截断的搜索结果不能直接作证。
type Set struct {
	// Versions 包含选中范围的版本、冲突项和后继版本。
	Versions []repository.VersionState
	// Complete 表示已取全核对所需的集合。
	Complete bool
}

// 发布时单独建索引，检索后对照不可变快照，防止错用已失效的索引。
func Indexed(v model.PolicyVersion, today string) bool {
	d := v.Snapshot
	scope := policy.Scope{
		Jurisdiction: v.Jurisdiction,
		Program:      v.Program,
		Topic:        v.Topic,
		SubjectType:  v.SubjectType,
		EventType:    v.EventType,
	}
	return v.PolicyID != 0 && v.Version != 0 && Approved(v) &&
		!v.PublishedAt.IsZero() && Day(v.PublishedAt) <= today &&
		scope == ScopeIndex(d.Scope) && Date(v.ValidFrom) &&
		v.ValidFrom == d.ValidFrom && v.ValidUntil == d.ValidUntil && v.ReviewDueAt == d.ReviewDueAt
}

// Query 绑定写作任务定位到的范围、原文和事件时点。
type Query struct {
	// Scope 是任务选中的地区、计划、对象、事项和事件。
	policy.Scope
	// Text 是用于定位计划或政策标题的原文。
	Text string
	// EventDate 是需要核对的办理日期。
	EventDate string
	// Historical 指示是否按历史办理日核查。
	Historical bool
}

// Result 每次至多返回一条通过核验的证据。
type Result struct {
	// Status 表示已匹配、缺少信息、不可用或存在冲突。
	Status string
	// Reason 提供此次判断的原因。
	Reason string
	// Check 仅在匹配成功时包含有效证据。
	Check policy.Check
}

// unavailable 返回未通过核验的原因，不附带任何政策依据。
func unavailable(status, reason string) Result {
	return Result{
		Status: status,
		Reason: reason,
	}
}

// 一次只核对原文中已定位的一项范围。matched 仅表明有可用资料，
// 原文结论、条件与例外仍需在独立审校中逐项比对。
func Match(set Set, in Query, today string) (*model.PolicyVersion, Result) {
	if !set.Complete || !Date(today) {
		return nil, unavailable("needs_input", "政策检索未完整覆盖，请重新核对。")
	}
	scope := ScopeIndex(in.Scope)
	if !ScopeOK(in.Scope, true) {
		return nil, unavailable("needs_input", "请在原文中明确计划，并核对地区、事项、对象与事件。")
	}
	day := in.EventDate
	if day == "" && !in.Historical && scope.EventType == "当前" {
		day = today
	}
	if !Date(day) || in.Historical && day > today || !in.Historical && day < today {
		return nil, unavailable("needs_input", "请核对办理日期和历史时点。")
	}

	// 先按事件日取各编号已开始的最高版本，
	// 再检查期限、撤回和范围。新版本失效绝不能使旧版本重新生效。
	seen := make(map[[2]uint64]int)
	latest := make(map[uint64]repository.VersionState)
	started := make(map[uint64]uint64)
	for i, v := range set.Versions {
		// 结构化、关键词和语义检索可能重复召回同一快照。比较全部版本，
		// 避免旧引用的撤回标记因候选排序不同而被忽略。
		key := [2]uint64{v.PolicyID, v.Version}
		if j, ok := seen[key]; ok {
			if snapshot.Digest(v) != snapshot.Digest(set.Versions[j]) {
				return nil, unavailable("conflict", "同一政策版本的核对结果不一致。")
			}
			continue
		}
		seen[key] = i
		if v.ValidFrom <= today {
			started[v.PolicyID] = max(started[v.PolicyID], v.Version)
		}
		if v.ValidFrom > day {
			continue
		}
		if v.Version > latest[v.PolicyID].Version {
			latest[v.PolicyID] = v
		}
	}
	var selected *model.PolicyVersion
	for _, v := range latest {
		if v.Withdrawn || v.ValidUntil != "" && v.ValidUntil <= day ||
			ScopeIndex(v.Snapshot.Scope) != scope {
			continue
		}
		// Replaced 按今日计算。若缺少后继版本，无法判断其起日与历史事件的先后。
		if v.Replaced && started[v.PolicyID] <= v.Version {
			return nil, unavailable("unavailable", "缺少后继版本，无法确认原政策在该时点是否适用。")
		}
		if selected != nil {
			return nil, unavailable("conflict", "同一事项有多份适用依据，请核对冲突。")
		}
		selected = &v.PolicyVersion
	}
	if selected == nil {
		return nil, unavailable("unavailable", "所选范围和时点没有适用的已审核政策。")
	}
	if !ContainsTerm(SearchText(in.Text), scope.Program) && !slices.ContainsFunc(strings.Split(in.Text, "\n"), func(line string) bool {
		return Normalize(strings.TrimSpace(line)) == Normalize(selected.Snapshot.Title)
	}) {
		return nil, unavailable("needs_input", "原文未明确提及计划或完整政策标题。")
	}
	if !Indexed(*selected, today) {
		return nil, unavailable("unavailable", "官方依据尚未核实或正在重新核对，暂不能用于事实改写。")
	}
	// 事件日和版本有效期已在选版时核对。仅归档版本按事件日检查复核期限。
	reviewDay := today
	if in.Historical && day < today && Archived(*selected, today) {
		reviewDay = day
	}
	rule := selected.Snapshot
	if ValidateAt(&rule, true, today, reviewDay) != nil {
		return nil, unavailable("unavailable", "依据已到复核期限或核验资料不完整，暂不能用于事实改写。")
	}
	result := Result{
		Status: "matched",
		Reason: "请逐条确认适用对象、时间和例外。",
		Check: policy.Check{
			ID:           fmt.Sprintf("K%dV%d", selected.PolicyID, selected.Version),
			Version:      selected.Version,
			Title:        rule.Title,
			Jurisdiction: rule.Jurisdiction,
			Program:      rule.Program,
			Topic:        rule.Topic,
			SubjectType:  rule.SubjectType,
			EventType:    rule.EventType,
			ValidFrom:    rule.ValidFrom,
			ValidUntil:   rule.ValidUntil,
			EffectiveOn:  rule.EffectiveOn,
			Conditions:   rule.Conditions,
			Exceptions:   rule.Exceptions,
			Conclusion:   rule.Conclusion,
			CheckedAt:    rule.CheckedAt,
			Sources:      rule.Sources,
		},
	}
	if day > today {
		result.Reason = "仅适用于指定的未来事件，不能作为当前规定。"
	}
	return selected, result
}

// 仅记录实际保存的内容。当前指南的 eventDate 留空，随核对日重新匹配；
// 历史报道和指定办理事件使用保存的事件日，不能拿发布日替代。
type reference struct {
	policyID, version uint64
	scope             policy.Scope
	eventDate         string
	historical        bool
	savedDigest       [32]byte
}

const (
	// Revise 表示原政策事实已变化，需要修订。
	Revise = "revise"
	// Historical 表示原结论仍适用历史事件。
	Historical = "historical"
	// Unchanged 表示引用结论和限制条件未变。
	Unchanged = "unchanged"
	// Review 表示需要人工复核。
	Review = "review"
)

// 只分类一个引用，不自动改稿或改绑版本。text 是此处原句和必要上下文。
func impact(ref reference, currentDigest [32]byte, text, today string, set Set) (string, string, string) {
	if ref.savedDigest == [32]byte{} || ref.savedDigest != currentDigest {
		return Review, "保存稿与引用记录不一致，请重新定位原句。", ""
	}
	in := Query{
		Scope:      ref.scope,
		Text:       text,
		EventDate:  ref.eventDate,
		Historical: ref.historical,
	}
	next, result := Match(set, in, today)
	if next == nil {
		return Review, result.Reason, ""
	}
	if next.PolicyID != ref.policyID || next.Version < ref.version {
		return Review, "适用的政策编号或版本与原引用不一致。", ""
	}
	for _, v := range set.Versions {
		if v.PolicyID != ref.policyID || v.Version != ref.version {
			continue
		}
		old, now := v.Snapshot, next.Snapshot
		if v.Withdrawn || ScopeIndex(old.Scope) != ScopeIndex(ref.scope) {
			return Review, "原引用已撤回或适用范围不一致。", ""
		}
		if reason, suggestion := policyRevisionSuggestion(text, old, now, next.Version); suggestion != "" {
			return Revise, reason, suggestion
		}
		if ref.historical {
			return Historical, "原报道的事件日仍适用原有结论，保留历史表述。", ""
		}
		return Unchanged, "适用结论与限制条件未变。", ""
	}
	return Review, "缺少原引用版本，无法比较。", ""
}

// proofQuote 将标题和上下文保存在原句之前。建议只取该句及已核实的变更，
// 不把整段文章返回给工作台，也不把相同的结论再建议替换一遍。
func policyRevisionSuggestion(text string, old, now policy.Rule, version uint64) (string, string) {
	var changes, advice []string
	if old.Conclusion != now.Conclusion {
		changes = append(changes, "结论")
		advice = append(advice, "建议改为“"+now.Conclusion+"”")
	}
	if old.Conditions != now.Conditions {
		changes = append(changes, "条件")
		advice = append(advice, "将适用条件更新为“"+now.Conditions+"”")
	}
	if old.Exceptions != now.Exceptions {
		changes = append(changes, "例外")
		advice = append(advice, "将例外更新为“"+now.Exceptions+"”")
	}
	if old.EffectiveOn != now.EffectiveOn {
		changes = append(changes, "生效日")
		if now.EffectiveOn == "" {
			advice = append(advice, "新依据未注明生效日，请删除原生效日。")
		} else {
			advice = append(advice, "将生效日更新为 "+now.EffectiveOn+"。")
		}
	}
	if len(changes) == 0 {
		return "", ""
	}
	quote := strings.TrimSpace(text)
	quote = quote[strings.LastIndexByte(quote, '\n')+1:]
	reason := "适用政策的" + strings.Join(changes, "、") + "已变，请修订相关表述。"
	return reason, fmt.Sprintf("原句“%s”\n依据《%s》第 %d 版，%s", quote, now.Title, version, strings.Join(advice, "\n"))
}

// Comparable 排除仅用于展示的续核日期，保留版本、时效、适用条件与原始来源。
func Comparable(c policy.Check) policy.Check {
	c.CheckedAt = ""
	return c
}
