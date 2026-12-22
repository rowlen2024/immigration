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
	"testing"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/snapshot"
)

func TestWritingPolicyMatch(t *testing.T) {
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
		name, status string
		change       func(*Query, *repository.VersionState)
	}{
		{"alias", "matched", func(*Query, *repository.VersionState) {}},
		{"wrong region", "unavailable", func(q *Query, _ *repository.VersionState) { q.Jurisdiction = "新加坡" }},
		{"wrong person", "unavailable", func(q *Query, _ *repository.VersionState) { q.SubjectType = "保证人" }},
		{"wrong topic", "unavailable", func(q *Query, _ *repository.VersionState) { q.Topic = "就学" }},
		{"wrong event", "unavailable", func(q *Query, _ *repository.VersionState) { q.EventType, q.EventDate = "申请", today }},
		{"missing scope", "needs_input", func(q *Query, _ *repository.VersionState) { q.Program = "" }},
		{"unrelated claim", "needs_input", func(q *Query, _ *repository.VersionState) { q.Text = "另一项计划的受养人就业" }},
		{"no event date", "needs_input", func(q *Query, _ *repository.VersionState) { q.EventType = "申请" }},
		{"not historical", "needs_input", func(q *Query, _ *repository.VersionState) { q.EventDate = "2026-12-19" }},
		{"history without date", "needs_input", func(q *Query, _ *repository.VersionState) { q.Historical = true }},
		{"invalid day", "needs_input", func(q *Query, _ *repository.VersionState) {
			q.EventDate, q.Historical = "2026-02-29", true
		}},
		{"future as history", "needs_input", func(q *Query, _ *repository.VersionState) {
			q.EventDate, q.Historical = "2027-01-01", true
		}},
		{"withdrawn", "unavailable", func(_ *Query, v *repository.VersionState) { v.Withdrawn = true }},
		{"replaced", "unavailable", func(_ *Query, v *repository.VersionState) { v.Replaced = true }},
		{"unsigned", "unavailable", func(_ *Query, v *repository.VersionState) { v.ReviewerID = 0 }},
		{"not published", "unavailable", func(_ *Query, v *repository.VersionState) { v.PublishedAt = time.Time{} }},
		{"stale index", "unavailable", func(_ *Query, v *repository.VersionState) { v.SubjectType = "子女" }},
		{"untrusted", "unavailable", func(_ *Query, v *repository.VersionState) {
			v.Snapshot.Sources[0].URL = "https://example.org/"
		}},
		{"effective after start", "unavailable", func(_ *Query, v *repository.VersionState) { v.Snapshot.EffectiveOn = today }},
		{"exclusive end", "unavailable", func(_ *Query, v *repository.VersionState) {
			v.ValidUntil, v.Snapshot.ValidUntil = today, today
		}},
		{"review due even for history", "unavailable", func(q *Query, v *repository.VersionState) {
			q.EventDate, q.Historical = "2025-04-01", true
			v.ReviewDueAt, v.Snapshot.ReviewDueAt = today, today
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, v := query, base
			v.Snapshot.Sources = slices.Clone(r.Sources)
			tc.change(&q, &v)
			got, m := Match(Set{
				Versions: []repository.VersionState{v},
				Complete: true,
			}, q, today)
			if m.Status != tc.status || m.Reason == "" {
				t.Fatal(m)
			}
			if tc.status == "matched" {
				if got == nil || m.Check.ID != "K7V1" || m.Check.EffectiveOn != r.EffectiveOn {
					t.Fatal(m)
				}
			} else if got != nil || m.Check.ID != "" {
				t.Fatal("ineligible evidence exposed")
			}
		})
	}
}

func TestWritingPolicySupersession(t *testing.T) {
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
		got, m := Match(Set{Versions: rows, Complete: true}, query, today)
		if m.Status != want || version == 0 && (got != nil || m.Check.ID != "") ||
			version > 0 && (got == nil || got.Version != version || m.Check.ID == "") {
			t.Fatalf("expected %s v%d, got %+v", want, version, m)
		}
	}
	if got, m := Match(Set{Versions: []repository.VersionState{current}}, query, today); got != nil || m.Status != "needs_input" {
		t.Fatal("truncated search treated as authoritative")
	}
	test("unavailable", 0)
	test("matched", 2, current, original, current)
	other := current
	other.PolicyID = 8
	test("conflict", 0, current, other)
	other = current
	other.Withdrawn = true
	test("conflict", 0, current, other)
	test("unavailable", 0, original, other)
	stale := original
	stale.Withdrawn = true
	test("conflict", 0, current, original, stale)
	test("conflict", 0, stale, current, original)
	r.Topic = "就读"
	test("unavailable", 0, original, versionFixture(2, r))
	r = policytest.Example()
	r.ValidFrom, r.ValidUntil = "2026-06-01", today
	test("unavailable", 0, versionFixture(2, r), original)
	r.ValidFrom, r.ValidUntil = "2027-01-01", ""
	test("matched", 1, original, versionFixture(2, r))
	query.EventDate = r.ValidFrom
	test("matched", 2, original, versionFixture(2, r))
	original.Replaced = true
	query.EventDate, query.Historical = "2026-12-19", true
	test("unavailable", 0, original)
	test("matched", 1, current, original)
	query.EventDate = today
	test("matched", 2, current, original)
}

func TestWritingPolicyImpact(t *testing.T) {
	const today = "2026-12-20"
	r := policytest.Example()
	original := versionFixture(1, r)
	digest := snapshot.Digest("已保存原文")
	ref := reference{policyID: 7, version: 1, scope: r.Scope, savedDigest: digest}
	test := func(want string, rows ...repository.VersionState) {
		t.Helper()
		set := Set{Versions: rows, Complete: true}
		status, why, suggestion := impact(ref, digest, "香港进修受养人就业条件", today, set)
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
