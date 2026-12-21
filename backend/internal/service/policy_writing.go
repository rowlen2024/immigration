package service

import (
	"fmt"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

// 召回分数只能用于发现候选。完整集合还须包含同一范围的冲突项和各编号的
// 后继版本（包括已撤回、改过范围的版本）。分页或截断的搜索结果不能直接作证。
type writingPolicySet struct {
	versions []repository.VersionState
	complete bool
}

// 发布时单独建索引，检索后对照不可变快照，防止错用已失效的索引。
func writingPolicyIndexed(v model.PolicyVersion, today string) bool {
	d := v.Snapshot
	scope := policy.Scope{
		Jurisdiction: v.Jurisdiction, Program: v.Program, Topic: v.Topic,
		SubjectType: v.SubjectType, EventType: v.EventType,
	}
	return v.PolicyID != 0 && v.Version != 0 && policyApproved(v) &&
		!v.PublishedAt.IsZero() && policyDay(v.PublishedAt) <= today &&
		scope == policyScopeIndex(d.Scope) && policyDate(v.ValidFrom) &&
		v.ValidFrom == d.ValidFrom && v.ValidUntil == d.ValidUntil && v.ReviewDueAt == d.ReviewDueAt
}

// 一次只核对原文中已定位的一项范围。matched 仅表明有可用资料，
// 原文结论、条件与例外仍需在独立审校中逐项比对。
func writingPolicyMatch(set writingPolicySet, in policy.MatchRequest, today string) (*model.PolicyVersion, policy.MatchResult) {
	if !set.complete || !policyDate(today) {
		return nil, unavailable("needs_input", "政策检索未完整覆盖，请重新核对。")
	}
	scope := policyScopeIndex(in.Scope)
	if !policyScopeOK(in.Scope, true) {
		return nil, unavailable("needs_input", "请在原文中明确计划，并核对地区、事项、对象与事件。")
	}
	day := in.EventDate
	if day == "" && !in.Historical && scope.EventType == "当前" {
		day = today
	}
	if !policyDate(day) || in.Historical && day > today || !in.Historical && day < today {
		return nil, unavailable("needs_input", "请核对办理日期和历史时点。")
	}

	// 对齐 PolicyRepo.Candidates。先按事件日取各编号已开始的最高版本，
	// 再检查期限、撤回和范围。新版本失效绝不能使旧版本重新生效。
	seen := make(map[[2]uint64]int)
	latest := make(map[uint64]repository.VersionState)
	started := make(map[uint64]uint64)
	for i, v := range set.versions {
		// 结构化、关键词和语义检索可能重复召回同一快照。比较全部版本，
		// 避免旧引用的撤回标记因候选排序不同而被忽略。
		key := [2]uint64{v.PolicyID, v.Version}
		if j, ok := seen[key]; ok {
			if factDigest(v) != factDigest(set.versions[j]) {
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
			policyScopeIndex(v.Snapshot.Scope) != scope {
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
	if !writingTerm(writingTerms(in.Text), scope.Program) && !slices.ContainsFunc(strings.Split(in.Text, "\n"), func(line string) bool {
		return writingNormalize(strings.TrimSpace(line)) == writingNormalize(selected.Snapshot.Title)
	}) {
		return nil, unavailable("needs_input", "原文未明确提及计划或完整政策标题。")
	}
	result := policyChecks([]model.PolicyVersion{*selected}, in, today)
	if result.Status != "matched" {
		return nil, result
	}
	result.Checks[0].EffectiveOn = selected.Snapshot.EffectiveOn
	if day > today {
		result.Reason = "仅适用于指定的未来事件，不能作为当前规定。"
	}
	return selected, result
}

// 仅记录实际保存的内容。当前指南的 eventDate 留空，随核对日重新匹配；
// 历史报道和指定办理事件使用保存的事件日，不能拿发布日替代。
type writingPolicyReference struct {
	policyID, version uint64
	scope             policy.Scope
	eventDate         string
	historical        bool
	savedDigest       [32]byte
}

const (
	writingRevise     = "revise"
	writingHistorical = "historical"
	writingUnchanged  = "unchanged"
	writingReview     = "review"
)

// 只分类一个引用，不自动改稿或改绑版本。text 是此处原句和必要上下文。
func writingPolicyImpact(ref writingPolicyReference, currentDigest [32]byte, text, today string, set writingPolicySet) (string, string, string) {
	if ref.savedDigest == [32]byte{} || ref.savedDigest != currentDigest {
		return writingReview, "保存稿与引用记录不一致，请重新定位原句。", ""
	}
	in := policy.MatchRequest{Scope: ref.scope, Text: text, EventDate: ref.eventDate, Historical: ref.historical}
	next, result := writingPolicyMatch(set, in, today)
	if next == nil {
		return writingReview, result.Reason, ""
	}
	if next.PolicyID != ref.policyID || next.Version < ref.version {
		return writingReview, "适用的政策编号或版本与原引用不一致。", ""
	}
	for _, v := range set.versions {
		if v.PolicyID != ref.policyID || v.Version != ref.version {
			continue
		}
		old, now := v.Snapshot, next.Snapshot
		if v.Withdrawn || policyScopeIndex(old.Scope) != policyScopeIndex(ref.scope) {
			return writingReview, "原引用已撤回或适用范围不一致。", ""
		}
		if reason, suggestion := policyRevisionSuggestion(text, old, now, next.Version); suggestion != "" {
			return writingRevise, reason, suggestion
		}
		if ref.historical {
			return writingHistorical, "原报道的事件日仍适用原有结论，保留历史表述。", ""
		}
		return writingUnchanged, "适用结论与限制条件未变。", ""
	}
	return writingReview, "缺少原引用版本，无法比较。", ""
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
