//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策有效事件日期、核验日和建议回归测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/snapshot"
)

// TestPolicyEffectiveEventWindow 核对事件日及生效日对应的不同内容版本。
func TestPolicyEffectiveEventWindow(t *testing.T) {
	const today = "2026-06-01"
	rule := policytest.Example()
	rule.Program, rule.Title = "春山计划", "春山计划的申请要求"
	rule.ValidUntil, rule.ReviewDueAt = "2025-04-01", "2025-04-01"
	old := versionFixture(1, rule)
	rule.ValidFrom, rule.ValidUntil, rule.ReviewDueAt = "2026-07-01", "", "2027-01-01"
	next := versionFixture(2, rule)
	next.ReviewerID, next.EditorID, next.SystemVerified = 0, 0, true
	other := next
	other.PolicyID, other.Blocked, other.Snapshot.Topic, other.Topic = 9, true, "其他事项", "其他事项"
	match := func(day, when string, want uint64) {
		t.Helper()
		in := Query{
			Scope:      rule.Scope,
			Text:       rule.Title,
			EventDate:  day,
			Historical: day != "" && day < when,
		}
		set := Set{
			Versions: []repository.VersionState{old, next, other},
			Complete: true,
		}
		v, out := Match(set, in, when)
		if want == 0 && (v != nil || out.Check.ID != "") || want != 0 && (v == nil || v.Version != want) {
			t.Fatalf("事件 %q，核对日 %s，期望版本 %d，得到 %+v", day, when, want, out)
		}
	}
	match("2025-03-31", today, 1)
	match("2025-04-01", today, 0)
	match("", today, 0)
	match("2026-07-01", today, 2)
	match("", "2026-07-01", 2)
	next.SystemVerified = false
	match("", "2026-07-01", 0)
	next.SystemVerified, next.Blocked = true, true
	old.ValidUntil, old.Snapshot.ValidUntil, old.Replaced = "", "", true
	old.ReviewDueAt, old.Snapshot.ReviewDueAt = "2026-07-01", "2026-07-01"
	match("", "2026-07-01", 0)
	match(today, "2026-07-01", 1)
	old.Blocked = true
	match(today, "2026-07-01", 0)
}

// TestPolicyEffectiveProofDigest 核对复验时间和政策结论对写作凭证的不同影响。
func TestPolicyEffectiveProofDigest(t *testing.T) {
	check := policy.Check{
		ID:         "K3V2",
		CheckedAt:  "2026-03-01",
		Conclusion: "合成结论",
	}
	before := snapshot.Digest(Comparable(check))
	if check.CheckedAt != "2026-03-01" {
		t.Fatal("计算摘要时改动了写作依据")
	}
	check.CheckedAt = "2026-04-01"
	if before != snapshot.Digest(Comparable(check)) {
		t.Fatal("同一版本的核验日变化导致依据失效")
	}
	check.Conclusion = "不同结论"
	if before == snapshot.Digest(Comparable(check)) {
		t.Fatal("结论变化未影响写作依据摘要")
	}
}

// TestPolicyEffectiveSuggestion 检查修订建议定位到正文中的原结论。
func TestPolicyEffectiveSuggestion(t *testing.T) {
	prev := policytest.Example()
	updated := prev
	updated.Conditions = "办理时须提供材料。"
	updated.EffectiveOn = "2026-07-01"
	reason, advice := policyRevisionSuggestion("文章标题\n表头\n"+prev.Conclusion, prev, updated, 3)
	if !strings.Contains(reason, "条件、生效日") || !strings.Contains(advice, prev.Conclusion) ||
		!strings.Contains(advice, updated.Conditions) || !strings.Contains(advice, updated.EffectiveOn) ||
		strings.Contains(advice, "表头") || strings.Contains(advice, "建议改为") {
		t.Fatal(reason, advice)
	}
}
