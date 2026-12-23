//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策适用区间与生效版本测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/servicetest"
)

func TestPolicyApprovedUniversityPages(t *testing.T) {
	for _, page := range []string{
		"https://calendar.ar.hkbu.edu.hk/2026-2027/fees-and-charges/tuition-fees/undergraduate-studies",
		"https://www.arch.hku.hk/programmes/arch/master-of-architecture/admissions/",
	} {
		if !evidence.OfficialSource(page) {
			t.Fatal(page)
		}
		for _, bad := range []string{
			page + "other", page + "#", page + "#table", page + "?key=test",
			strings.Replace(page, "https:", "http:", 1),
			strings.Replace(page, "https://", "https://sub.", 1),
			strings.Replace(page, "https://", "https://user@", 1),
			strings.Replace(page, ".hk/", ".hk:443/", 1),
			strings.Replace(page, ".hk/", ".hk.example.org/", 1),
			strings.Replace(page, ".hk/", ".hk/./", 1),
			strings.Replace(page, ".hk/", ".hk/%2e/", 1),
			strings.Replace(page, ".hk/", ".hk%2F", 1),
			strings.Replace(page, ".hk/", ".hk//", 1),
		} {
			if evidence.OfficialSource(bad) {
				t.Errorf("unexpected policy page: %s", bad)
			}
		}
	}
}

func TestPolicyEffectiveOn(t *testing.T) {
	for _, bad := range []string{`{"unknown":true}`, `{"sources":[{"untrusted":0}]}`, `{"effective_on":null}`, `{"effective_on":8}`} {
		if json.Unmarshal([]byte(bad), &domain.Rule{}) == nil {
			t.Errorf("invalid input: %s", bad)
		}
	}
	for _, tc := range []struct {
		input, day string
		inherit    bool
	}{
		{`{"title":"旧稿"}`, "", true},
		{`{"title":"旧稿","effective_on":""}`, "", false},
		{`{"title":"旧稿","effective_on":"2020-01-01"}`, "2020-01-01", false},
	} {
		var r domain.Rule
		if err := json.Unmarshal([]byte(tc.input), &r); err != nil || r.Title != "旧稿" || r.InheritsEffectiveOn() != tc.inherit || r.EffectiveOn != tc.day {
			t.Fatalf("date decode %s: %+v, %v", tc.input, r, err)
		}
		raw, err := json.Marshal(&r)
		if err != nil || bytes.Contains(raw, []byte("effective_on")) != (tc.day != "") {
			t.Fatalf("date encode: %s, %v", raw, err)
		}
	}
	r := examplePolicy()
	for _, tc := range []struct {
		date string
		ok   bool
	}{
		{"", true}, {"2019-12-31", true}, {r.ValidFrom, true},
		{"2019-02-29", false}, {"2020-01-02", false},
	} {
		r.EffectiveOn = tc.date
		for _, ready := range []bool{false, true} {
			if err := evidence.Validate(&r, ready, "2026-12-20"); (err == nil) != tc.ok {
				t.Errorf("effective %s, valid %s, ready %v: %v", tc.date, r.ValidFrom, ready, err)
			}
		}
	}
}

func TestPolicyEffectiveOnWorkflowMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	svc := New(repository.New(tx).Policies)
	ctx := t.Context()
	const uid = 601
	rule := examplePolicy()
	rule.EffectiveOn = "2019-12-12"
	d, err := svc.Create(ctx, uid, dto.PolicyCreate{
		Key:   "p-" + uuid.NewString(),
		Draft: &rule,
	})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(action string, draft *domain.Rule, target uint64) {
		t.Helper()
		d, err = svc.Edit(ctx, uid, d.ID, action, dto.PolicyEdit{
			BaseVersion:   d.BaseVersion,
			DraftRevision: d.DraftRevision,
			Draft:         draft,
			Reason:        "复核资料",
			Reviewed:      true,
			TargetVersion: target,
		})
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	legacy := examplePolicy()
	edit("save", &legacy, 0)
	if d.Draft.EffectiveOn != rule.EffectiveOn {
		t.Fatal("legacy save lost draft date")
	}
	edit("submit", nil, 0)
	edit("publish", nil, 0)
	legacy = examplePolicy()
	edit("save", &legacy, 0)
	if d.Draft.EffectiveOn != rule.EffectiveOn {
		t.Fatal("legacy save lost current date")
	}
	var clear domain.Rule
	if err := json.Unmarshal([]byte(`{"title":"确认清除","effective_on":""}`), &clear); err != nil {
		t.Fatal(err)
	}
	edit("save", &clear, 0)
	legacy = examplePolicy()
	edit("save", &legacy, 0)
	if d.Draft.EffectiveOn != "" || d.Current.Snapshot.EffectiveOn != rule.EffectiveOn {
		t.Fatal("explicit clear should affect draft alone")
	}
	edit("discard", nil, 0)
	edit("rollback", nil, 1)
	if d.Draft.EffectiveOn != rule.EffectiveOn || d.Draft.CheckedAt != "" || d.Draft.ReviewDueAt != "" {
		t.Fatal("restored draft must retain its effective date and require review")
	}
}
