package service

import (
	"slices"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func writingVersion(version uint64, r policy.Rule) repository.VersionState {
	scope := policyScopeIndex(r.Scope)
	return repository.VersionState{PolicyVersion: model.PolicyVersion{
		PolicyID: 7, Version: version, ReviewerID: 20, EditorID: 19, Supersedes: version - 1,
		Jurisdiction: scope.Jurisdiction, Program: scope.Program, Topic: scope.Topic,
		SubjectType: scope.SubjectType, EventType: scope.EventType, Snapshot: r,
		ValidFrom: r.ValidFrom, ValidUntil: r.ValidUntil, ReviewDueAt: r.ReviewDueAt,
		PublishedAt: time.Date(2022, 2, 2, 0, 0, 0, 0, time.UTC),
	}}
}

func TestWritingPolicyMatch(t *testing.T) {
	const today = "2026-12-20"
	r := examplePolicy()
	r.EffectiveOn = r.ValidFrom
	base := writingVersion(1, r)
	query := policy.MatchRequest{Scope: r.Scope, Text: "保证人来港就读，受养人受雇有何限制？"}
	query.Topic = "受雇"
	query.Jurisdiction = "中国香港"
	for _, tc := range []struct {
		name, status string
		change       func(*policy.MatchRequest, *repository.VersionState)
	}{
		{"alias", "matched", func(*policy.MatchRequest, *repository.VersionState) {}},
		{"wrong region", "unavailable", func(q *policy.MatchRequest, _ *repository.VersionState) { q.Jurisdiction = "新加坡" }},
		{"wrong person", "unavailable", func(q *policy.MatchRequest, _ *repository.VersionState) { q.SubjectType = "保证人" }},
		{"wrong topic", "unavailable", func(q *policy.MatchRequest, _ *repository.VersionState) { q.Topic = "就学" }},
		{"wrong event", "unavailable", func(q *policy.MatchRequest, _ *repository.VersionState) { q.EventType, q.EventDate = "申请", today }},
		{"missing scope", "needs_input", func(q *policy.MatchRequest, _ *repository.VersionState) { q.Program = "" }},
		{"unrelated claim", "needs_input", func(q *policy.MatchRequest, _ *repository.VersionState) { q.Text = "另一项计划的受养人就业" }},
		{"no event date", "needs_input", func(q *policy.MatchRequest, _ *repository.VersionState) { q.EventType = "申请" }},
		{"not historical", "needs_input", func(q *policy.MatchRequest, _ *repository.VersionState) { q.EventDate = "2026-12-19" }},
		{"history without date", "needs_input", func(q *policy.MatchRequest, _ *repository.VersionState) { q.Historical = true }},
		{"invalid day", "needs_input", func(q *policy.MatchRequest, _ *repository.VersionState) {
			q.EventDate, q.Historical = "2026-02-29", true
		}},
		{"future as history", "needs_input", func(q *policy.MatchRequest, _ *repository.VersionState) {
			q.EventDate, q.Historical = "2027-01-01", true
		}},
		{"withdrawn", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) { v.Withdrawn = true }},
		{"replaced", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) { v.Replaced = true }},
		{"unsigned", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) { v.ReviewerID = 0 }},
		{"not published", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) { v.PublishedAt = time.Time{} }},
		{"stale index", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) { v.SubjectType = "子女" }},
		{"untrusted", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) {
			v.Snapshot.Sources[0].URL = "https://example.org/"
		}},
		{"effective after start", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) { v.Snapshot.EffectiveOn = today }},
		{"exclusive end", "unavailable", func(_ *policy.MatchRequest, v *repository.VersionState) {
			v.ValidUntil, v.Snapshot.ValidUntil = today, today
		}},
		{"review due even for history", "unavailable", func(q *policy.MatchRequest, v *repository.VersionState) {
			q.EventDate, q.Historical = "2025-04-01", true
			v.ReviewDueAt, v.Snapshot.ReviewDueAt = today, today
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, v := query, base
			v.Snapshot.Sources = slices.Clone(r.Sources)
			tc.change(&q, &v)
			got, m := writingPolicyMatch(writingPolicySet{[]repository.VersionState{v}, true}, q, today)
			if m.Status != tc.status || m.Reason == "" {
				t.Fatal(m)
			}
			if tc.status == "matched" {
				if got == nil || len(m.Checks) != 1 || m.Checks[0].ID != "K7V1" || m.Checks[0].EffectiveOn != r.EffectiveOn {
					t.Fatal(m)
				}
			} else if got != nil || len(m.Checks) != 0 {
				t.Fatal("ineligible evidence exposed")
			}
		})
	}
}

func TestWritingPolicySupersession(t *testing.T) {
	const today = "2026-12-20"
	r := examplePolicy()
	query := policy.MatchRequest{Scope: r.Scope, Text: "香港进修受养人就业条件"}
	original := writingVersion(1, r)
	r.ValidFrom = today
	current := writingVersion(2, r)
	test := func(want string, version uint64, rows ...repository.VersionState) {
		t.Helper()
		got, m := writingPolicyMatch(writingPolicySet{versions: rows, complete: true}, query, today)
		if m.Status != want || version == 0 && (got != nil || len(m.Checks) > 0) ||
			version > 0 && (got == nil || got.Version != version || len(m.Checks) != 1) {
			t.Fatalf("expected %s v%d, got %+v", want, version, m)
		}
	}
	if got, m := writingPolicyMatch(writingPolicySet{versions: []repository.VersionState{current}}, query, today); got != nil || m.Status != "needs_input" {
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
	test("unavailable", 0, original, writingVersion(2, r))
	r = examplePolicy()
	r.ValidFrom, r.ValidUntil = "2026-06-01", today
	test("unavailable", 0, writingVersion(2, r), original)
	r.ValidFrom, r.ValidUntil = "2027-01-01", ""
	test("matched", 1, original, writingVersion(2, r))
	query.EventDate = r.ValidFrom
	test("matched", 2, original, writingVersion(2, r))
	original.Replaced = true
	query.EventDate, query.Historical = "2026-12-19", true
	test("unavailable", 0, original)
	test("matched", 1, current, original)
	query.EventDate = today
	test("matched", 2, current, original)
}

func TestWritingPolicyImpact(t *testing.T) {
	const today = "2026-12-20"
	r := examplePolicy()
	original := writingVersion(1, r)
	digest := factDigest("已保存原文")
	ref := writingPolicyReference{policyID: 7, version: 1, scope: r.Scope, savedDigest: digest}
	test := func(want string, rows ...repository.VersionState) {
		t.Helper()
		set := writingPolicySet{versions: rows, complete: true}
		status, why, suggestion := writingPolicyImpact(ref, digest, "香港进修受养人就业条件", today, set)
		if status != want || why == "" || (status == writingRevise) != (suggestion != "") {
			t.Fatalf("want %s, got %s (%s)", want, status, why)
		}
	}
	test(writingUnchanged, original)
	r.Title, r.ValidFrom, r.CheckedAt = "更新标题", "2026-01-01", "2026-03-01"
	test(writingUnchanged, original, writingVersion(2, r))
	for _, change := range []func(*policy.Rule){
		func(r *policy.Rule) { r.Conditions = "适用条件有变。" },
		func(r *policy.Rule) { r.Exceptions = "例外有变。" },
		func(r *policy.Rule) { r.Conclusion = "新结论。" },
		func(r *policy.Rule) { r.EffectiveOn = r.ValidFrom },
	} {
		next := r
		change(&next)
		test(writingRevise, original, writingVersion(2, next))
	}
	r.Conclusion = "新结论。"
	next := writingVersion(2, r)
	test(writingReview, next)
	original.Withdrawn = true
	test(writingReview, original, next)
	original.Withdrawn, original.Replaced = false, true
	ref.eventDate, ref.historical = "2025-03-01", true
	test(writingHistorical, original, next)
	next.ValidFrom, next.Snapshot.ValidFrom = "2025-02-01", "2025-02-01"
	test(writingRevise, original, next)
	next.Withdrawn = true
	test(writingReview, original, next)
	ref.savedDigest = factDigest("不同稿件")
	test(writingReview, writingVersion(1, examplePolicy()))
}
