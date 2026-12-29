//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策适用性和版本影响回归测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"slices"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/snapshot"
)

// TestPolicyMatch 核对文章引用的事项范围、事件和依据可用性。
func TestPolicyMatch(t *testing.T) {
	const today = "2026-12-20"
	r := policytest.Example()
	r.EffectiveOn = r.ValidFrom
	base := versionFixture(1, r)
	query := Query{
		Scope: r.Scope,
		Text:  "保证人来港就读，受养人受雇有何限制？",
	}
	query.Topic = "受雇"
	query.Jurisdiction = "中国香港"
	for _, tc := range []struct {
		name, reason string
		change       func(*Query, *repository.VersionState)
	}{
		{"alias", "", func(*Query, *repository.VersionState) {}},
		{"wrong region", "没有适用", func(q *Query, _ *repository.VersionState) { q.Jurisdiction = "新加坡" }},
		{"wrong person", "没有适用", func(q *Query, _ *repository.VersionState) { q.SubjectType = "保证人" }},
		{"wrong topic", "没有适用", func(q *Query, _ *repository.VersionState) { q.Topic = "就学" }},
		{"wrong event", "没有适用", func(q *Query, _ *repository.VersionState) { q.EventType, q.EventDate = "申请", today }},
		{"missing scope", "明确计划", func(q *Query, _ *repository.VersionState) { q.Program = "" }},
		{"unrelated claim", "原文未明确", func(q *Query, _ *repository.VersionState) { q.Text = "另一项计划的受养人就业" }},
		{"no event date", "办理日期", func(q *Query, _ *repository.VersionState) { q.EventType = "申请" }},
		{"not historical", "办理日期", func(q *Query, _ *repository.VersionState) { q.EventDate = "2026-12-19" }},
		{"history without date", "办理日期", func(q *Query, _ *repository.VersionState) { q.Historical = true }},
		{"invalid day", "办理日期", func(q *Query, _ *repository.VersionState) {
			q.EventDate, q.Historical = "2026-02-29", true
		}},
		{"future as history", "办理日期", func(q *Query, _ *repository.VersionState) {
			q.EventDate, q.Historical = "2027-01-01", true
		}},
		{"withdrawn", "没有适用", func(_ *Query, v *repository.VersionState) { v.Withdrawn = true }},
		{"replaced", "缺少后继版本", func(_ *Query, v *repository.VersionState) { v.Replaced = true }},
		{"unsigned", "官方依据尚未核实", func(_ *Query, v *repository.VersionState) { v.ReviewerID = 0 }},
		{"not published", "官方依据尚未核实", func(_ *Query, v *repository.VersionState) { v.PublishedAt = time.Time{} }},
		{"stale index", "官方依据尚未核实", func(_ *Query, v *repository.VersionState) { v.SubjectType = "子女" }},
		{"untrusted", "核验资料不完整", func(_ *Query, v *repository.VersionState) {
			v.Snapshot.Sources[0].URL = "https://example.org/"
		}},
		{"effective after start", "核验资料不完整", func(_ *Query, v *repository.VersionState) { v.Snapshot.EffectiveOn = today }},
		{"exclusive end", "没有适用", func(_ *Query, v *repository.VersionState) {
			v.ValidUntil, v.Snapshot.ValidUntil = today, today
		}},
		{"review due even for history", "核验资料不完整", func(q *Query, v *repository.VersionState) {
			q.EventDate, q.Historical = "2025-04-01", true
			v.ReviewDueAt, v.Snapshot.ReviewDueAt = today, today
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, v := query, base
			v.Snapshot.Sources = slices.Clone(r.Sources)
			tc.change(&q, &v)
			got, reason := Match([]repository.VersionState{v}, q, today)
			if tc.reason != "" {
				if got != nil || !strings.Contains(reason, tc.reason) {
					t.Fatalf("期望待核原因包含 %q，得到版本 %+v，原因 %q", tc.reason, got, reason)
				}
				return
			}
			if reason != "" || got == nil || got.PolicyID != 7 || got.Version != 1 || got.Snapshot.EffectiveOn != r.EffectiveOn {
				t.Fatal(got, reason)
			}
		})
	}
}

// TestPolicySupersession 核对政策替代和撤回后的版本选择。
func TestPolicySupersession(t *testing.T) {
	const today = "2026-12-20"
	r := policytest.Example()
	query := Query{
		Scope: r.Scope,
		Text:  "香港进修受养人就业条件",
	}
	original := versionFixture(1, r)
	r.ValidFrom = today
	current := versionFixture(2, r)
	test := func(want string, version uint64, rows ...repository.VersionState) {
		t.Helper()
		got, reason := Match(rows, query, today)
		if !strings.Contains(reason, want) || version == 0 && got != nil ||
			version > 0 && (reason != "" || got == nil || got.Version != version) {
			t.Fatalf("期望版本 %d、原因包含 %q，得到版本 %+v、原因 %q", version, want, got, reason)
		}
	}
	test("没有适用", 0)
	test("", 2, current, original, current)
	other := current
	other.PolicyID = 8
	test("多份适用依据", 0, current, other)
	other = current
	other.Withdrawn = true
	test("核对结果不一致", 0, current, other)
	test("没有适用", 0, original, other)
	stale := original
	stale.Withdrawn = true
	test("核对结果不一致", 0, current, original, stale)
	test("核对结果不一致", 0, stale, current, original)
	r.Topic = "就读"
	test("没有适用", 0, original, versionFixture(2, r))
	r = policytest.Example()
	r.ValidFrom, r.ValidUntil = "2026-06-01", today
	test("没有适用", 0, versionFixture(2, r), original)
	r.ValidFrom, r.ValidUntil = "2027-01-01", ""
	test("", 1, original, versionFixture(2, r))
	query.EventDate = r.ValidFrom
	test("", 2, original, versionFixture(2, r))
	original.Replaced = true
	query.EventDate, query.Historical = "2026-12-19", true
	test("缺少后继版本", 0, original)
	test("", 1, current, original)
	query.EventDate = today
	test("", 2, current, original)
}

// TestPolicyImpact 核对政策变化对既有引用的影响。
func TestPolicyImpact(t *testing.T) {
	const today = "2026-12-20"
	r := policytest.Example()
	original := versionFixture(1, r)
	digest := snapshot.Digest("已保存原文")
	ref := reference{policyID: 7, version: 1, scope: r.Scope, savedDigest: digest}
	test := func(want string, rows ...repository.VersionState) {
		t.Helper()
		status, why, suggestion := impact(ref, digest, "香港进修受养人就业条件", today, rows)
		if status != want || why == "" || (status == Revise) != (suggestion != "") {
			t.Fatalf("want %s, got %s (%s)", want, status, why)
		}
	}
	test(Unchanged, original)
	r.Title, r.ValidFrom, r.CheckedAt = "更新标题", "2026-01-01", "2026-03-01"
	test(Unchanged, original, versionFixture(2, r))
	for _, change := range []func(*policy.Rule){
		func(r *policy.Rule) { r.Conditions = "适用条件有变。" },
		func(r *policy.Rule) { r.Exceptions = "例外有变。" },
		func(r *policy.Rule) { r.Conclusion = "新结论。" },
		func(r *policy.Rule) { r.EffectiveOn = r.ValidFrom },
	} {
		next := r
		change(&next)
		test(Revise, original, versionFixture(2, next))
	}
	r.Conclusion = "新结论。"
	next := versionFixture(2, r)
	test(Review, next)
	original.Withdrawn = true
	test(Review, original, next)
	original.Withdrawn, original.Replaced = false, true
	ref.eventDate, ref.historical = "2025-03-01", true
	test(Historical, original, next)
	next.ValidFrom, next.Snapshot.ValidFrom = "2025-02-01", "2025-02-01"
	test(Revise, original, next)
	next.Withdrawn = true
	test(Review, original, next)
	ref.savedDigest = snapshot.Digest("不同稿件")
	test(Review, versionFixture(1, policytest.Example()))
}

// versionFixture 使用实际范围别名索引生成测试快照。
func versionFixture(n uint64, r policy.Rule) repository.VersionState {
	return policytest.Version(n, r, ScopeIndex(r.Scope))
}
