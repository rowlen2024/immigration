//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策草稿、发布、可见性和并发冲突测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/servicetest"
)

func TestPolicyVerifiedSourceHosts(t *testing.T) {
	for _, host := range []string{
		"www.moj.go.jp", "oif.gov.hu", "www.invest.gov.tr", "residencymalta.gov.mt",
		"icp.gov.ae", "www.hasil.gov.my", "imagrenada.gd", "cip.gov.ag",
		"parliament.gov.vu", "cip.gov.st",
	} {
		if !evidence.OfficialSource("https://" + host + "/rules#page=2") {
			t.Errorf("rejected verified host %s", host)
		}
		for _, raw := range []string{
			"http://" + host, "https://other." + host, "https://" + host + ".example.org",
			"https://" + host + ":443/", "https://" + host + "@example.org/",
			"https://" + host + "/?query=1", "https://" + host + "/#token=test",
		} {
			if evidence.OfficialSource(raw) {
				t.Errorf("unexpected policy source %s", raw)
			}
		}
	}
}

func TestPolicySourceAndValidity(t *testing.T) {
	for _, url := range []string{"https://www.info.gov.hk/gia/general/202507/31/P2025073100288p.htm", "https://image.mfa.go.th/mfa/0/SRBviAC5gs/PPT-TypesofVisa_18.06.2025.pdf#page=78"} {
		if !evidence.OfficialSource(url) {
			t.Errorf("rejected %s", url)
		}
	}
	for _, url := range []string{"http://www.immd.gov.hk/", "https://example.org/", "https://www.gov.hk.invalid.org/", "https://www.gov.hk@127.0.0.1/", "https://127.0.0.1/", "https://www.gov.hk/path?key=credential", "https://www.gov.hk:443/"} {
		if evidence.OfficialSource(url) {
			t.Errorf("accepted %s", url)
		}
	}
	now := "2026-01-10"
	r := examplePolicy()
	if err := evidence.Validate(&r, true, now); err != nil {
		t.Fatal(err)
	}
	for _, invalidate := range []func(*domain.Rule){
		func(r *domain.Rule) { r.Sources[0].IssuedOn = "2026-01-02" },
		func(r *domain.Rule) {
			r.Sources[0].URL = "https://www.info.gov.hk/gia/general/202507/31/P2025073100288p.htm#token=test"
		},
		func(r *domain.Rule) {
			r.Sources[0].URL = "https://www.info.gov.hk/gia/general/202507/31/P1380013800000p.htm"
		},
		func(r *domain.Rule) { r.ValidUntil = r.ValidFrom },
		func(r *domain.Rule) { r.Sources = nil },
		func(r *domain.Rule) { r.SubjectType = "" },
		func(r *domain.Rule) { r.ReviewDueAt = now },
		func(r *domain.Rule) { r.Conditions = "电话：13800138000" },
		func(r *domain.Rule) { r.Conclusion = "<script>" },
		func(r *domain.Rule) { r.CheckedAt = "2026-04-31" },
	} {
		x := examplePolicy()
		invalidate(&x)
		if err := evidence.Validate(&x, true, now); err == nil {
			t.Errorf("accepted invalid rule")
		}
	}
	row := writingVersion(1, r)
	other := row
	other.PolicyID++
	query := evidence.Query{
		Scope: r.Scope,
		Text:  r.Title,
	}
	set := evidence.Set{
		Versions: []repository.VersionState{row, other},
		Complete: true,
	}
	if got, result := evidence.Match(set, query, now); result.Status != "conflict" || got != nil || result.Check.ID != "" {
		t.Fatal(result)
	}
	query.EventType = "首次签发"
	row.EventType, row.Snapshot.EventType = query.EventType, query.EventType
	set.Versions = []repository.VersionState{row}
	if _, result := evidence.Match(set, query, now); result.Status != "needs_input" {
		t.Fatal(result)
	}
	query.EventDate = now
	set.Versions[0].ReviewDueAt = now
	if _, result := evidence.Match(set, query, now); result.Status != "unavailable" {
		t.Fatal(result)
	}
}

// matchPublishedPolicy 通过生产写作路径读取完整版本集合，并核对适用范围与时点。
func matchPublishedPolicy(t *testing.T, repo *repository.PolicyRepo, id uint64, req evidence.Query) evidence.Result {
	t.Helper()
	versions, err := repo.ImpactVersions([]uint64{id})
	if err != nil {
		t.Fatal(err)
	}
	_, result := evidence.Match(evidence.Set{
		Versions: versions,
		Complete: true,
	}, req, evidence.Day(time.Now()))
	return result
}

func TestPolicyWorkflowMySQL(t *testing.T) {
	db := servicetest.Open(t).Begin()
	defer db.Rollback()
	repo := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := New(repo.Policies)
	ctx := t.Context()
	const uid = uint64(110)
	rule := examplePolicy()
	in := dto.PolicyCreate{
		Key:   "p-" + uuid.NewString(),
		Draft: &rule,
	}
	d, err := svc.Create(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(ctx, uid, in)
	aitest.RequireCode(t, err, 409)
	req := evidence.Query{
		Scope: rule.Scope,
		Text:  "香港进修\n受养人的就业权限",
	}
	match := func(status string) evidence.Result {
		t.Helper()
		m := matchPublishedPolicy(t, repo.Policies, d.ID, req)
		if m.Status != status {
			t.Fatalf("期望 %s 得到 %#v", status, m)
		}
		return m
	}
	match("unavailable")
	edit := func(action string, target uint64, rule *domain.Rule) {
		t.Helper()
		next, err := svc.Edit(ctx, uid, d.ID, action, dto.PolicyEdit{
			BaseVersion:   d.BaseVersion,
			DraftRevision: d.DraftRevision,
			Reviewed:      true,
			Reason:        "复核资料",
			TargetVersion: target,
			Draft:         rule,
		})
		if err != nil {
			t.Fatalf("%s %v", action, err)
		}
		d = next
	}
	edit("submit", 0, nil)
	_, err = svc.Edit(ctx, uid, d.ID, "discard", dto.PolicyEdit{DraftRevision: 1})
	aitest.RequireCode(t, err, 409)
	edit("return", 0, nil)
	edit("submit", 0, nil)
	edit("publish", 0, nil)
	if d.Draft != nil || d.Current == nil || d.Current.Snapshot.Title != rule.Title {
		t.Fatalf("publication %#v", d)
	}
	first := match("matched")
	work := probeWritingPolicy(t, repo, rule.Title, d.ID)
	if len(work.task.Evidence) != 1 || work.task.Evidence[0].ID != first.Check.ID {
		t.Fatal("任务未选用已发布政策", work.task)
	}
	if err = work.revalidate(t); err != nil {
		t.Fatal("已发布证据不可用", err)
	}
	saved := req
	req.SubjectType = "父母"
	match("unavailable")
	req = saved
	req.Program = "来港就读"
	req.Text = "香港高才通的受养人可以就业吗"
	match("needs_input")
	req.Text = "香港在港就读，受养人可以工作吗"
	match("matched")
	req = saved
	req.EventDate = "2024-03-04"
	match("needs_input")
	req.Historical = true
	req.EventDate = "2019-12-31"
	match("unavailable")
	req.EventDate = "2099-01-01"
	match("needs_input")
	req = saved
	alias := rule
	alias.Program = "来港就读"
	duplicate, err := svc.Create(ctx, uid, dto.PolicyCreate{
		Key:   "p-" + uuid.NewString(),
		Draft: &alias,
	})
	if err != nil || len(duplicate.Conflicts) != 1 {
		t.Fatalf("overlap %+v %v", duplicate, err)
	}
	duplicate, err = svc.Edit(ctx, uid, duplicate.ID, "submit", dto.PolicyEdit{DraftRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Edit(ctx, uid, duplicate.ID, "publish", dto.PolicyEdit{
		DraftRevision: duplicate.DraftRevision,
		Reviewed:      true,
		Reason:        "测试重复",
	})
	aitest.RequireCode(t, err, 422)
	newer := examplePolicy()
	newer.Conclusion = "新的说明"
	newer.ValidFrom = "2024-03-04"
	edit("save", 0, &newer)
	if d.Current.Snapshot.Conclusion != rule.Conclusion {
		t.Fatal("draft changed active policy")
	}
	edit("submit", 0, nil)
	edit("publish", 0, nil)
	if err = work.revalidate(t); !errors.Is(err, ai.ErrConflict) {
		t.Fatal("政策更新后仍能使用旧依据", err)
	}
	req.Historical = true
	req.EventDate = "2024-03-03"
	if got := match("matched").Check.Version; got != 1 {
		t.Fatal(got)
	}
	req.EventDate = "2024-03-04"
	if got := match("matched").Check.Version; got != 2 {
		t.Fatal(got)
	}
	req.EventDate = ""
	req.Historical = false
	second := match("matched")
	work = probeWritingPolicy(t, repo, newer.Title, d.ID)
	if len(work.task.Evidence) != 1 || work.task.Evidence[0].ID != second.Check.ID {
		t.Fatal("任务未选用新版本", work.task)
	}
	edit("withdraw", 2, nil)
	match("unavailable")
	if err = work.revalidate(t); !errors.Is(err, ai.ErrConflict) {
		t.Fatal("撤回后仍能使用该版本", err)
	}
	edit("rollback", 1, nil)
	if d.Draft == nil || d.Draft.CheckedAt != "" || d.Draft.ReviewDueAt != "" {
		t.Fatal("must recheck rollback")
	}
	_, err = svc.Edit(ctx, uid, d.ID, "submit", dto.PolicyEdit{
		BaseVersion:   d.CurrentVersion,
		DraftRevision: d.DraftRevision,
	})
	aitest.RequireCode(t, err, 422)
	edit("discard", 0, nil)
	if d.State != "withdrawn" {
		t.Fatal("unexpected state", d.State)
	}
	hist, err := svc.History(ctx, d.ID, 1, 1)
	if err != nil || hist.Total != 2 || len(hist.Items) != 1 || hist.Items[0].State != "withdrawn" || hist.Items[0].Snapshot != nil {
		t.Fatal(hist, err)
	}
	v, err := svc.Version(ctx, d.ID, 1)
	if err != nil || v.Snapshot.Title != rule.Title || len(v.Events) == 0 {
		t.Fatal(v, err)
	}
	rows, err := svc.List(ctx, dto.PolicyQuery{
		Page:    1,
		PerPage: 20,
		Keyword: "进修受养人",
		State:   "withdrawn",
	})
	if err != nil || len(rows.Items) != 1 || rows.Total != 1 || rows.Items[0].ValidFrom != newer.ValidFrom || rows.Items[0].Authority != newer.Sources[0].Authority {
		t.Fatal(rows, err)
	}
}

func TestPolicyConcurrentPublicationMySQL(t *testing.T) {
	db := servicetest.Open(t)
	svc := New(repository.New(db).Policies)
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	ids := []uint64{}
	defer func() {
		if len(ids) > 0 {
			for _, row := range []any{&model.PolicyEvent{}, &model.PolicyVersion{}, &model.Policy{}} {
				key := "policy_id"
				if _, ok := row.(*model.Policy); ok {
					key = "id"
				}
				if err := db.Where(key+" IN ?", ids).Delete(row).Error; err != nil {
					t.Error(err)
				}
			}
		}
	}()
	rule := examplePolicy()
	rule.Topic = "互斥审批演练"
	for range 2 {
		d, err := svc.Create(ctx, 102, dto.PolicyCreate{
			Key:   "test-" + uuid.NewString(),
			Draft: &rule,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
		if _, err := svc.Edit(ctx, 102, d.ID, "submit", dto.PolicyEdit{DraftRevision: d.DraftRevision}); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, id := range ids {
		go func() {
			<-start
			_, err := svc.Edit(ctx, 103, id, "publish", dto.PolicyEdit{
				DraftRevision: 2,
				Reviewed:      true,
				Reason:        "同步审核",
			})
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil {
		t.Fatal(first)
	}
	aitest.RequireCode(t, second, 422)
}

func TestPolicyEventScopeMySQL(t *testing.T) {
	db := servicetest.Open(t).Begin()
	defer db.Rollback()
	svc := New(repository.New(db).Policies)
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	rule := examplePolicy()
	rule.EventType = "首次签发"
	d, err := svc.Create(ctx, 101, dto.PolicyCreate{
		Key:   "p-" + uuid.NewString(),
		Draft: &rule,
	})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(action string, draft *domain.Rule) {
		t.Helper()
		d, err = svc.Edit(ctx, 102, d.ID, action, dto.PolicyEdit{
			DraftRevision: d.DraftRevision,
			BaseVersion:   d.BaseVersion,
			Draft:         draft,
			Reviewed:      true,
			Reason:        "签发日期切换",
		})
		if err != nil {
			t.Fatal(action, err)
		}
	}
	edit("submit", nil)
	edit("publish", nil)
	next := rule
	next.ValidFrom, next.Title = "2023-01-01", "修订后的就业条件"
	edit("save", &next)
	edit("submit", nil)
	edit("publish", nil)

	// 写作已经定位到具体范围，按实际签发日选版，不能用今天代替缺失日期。
	const text = "香港进修期间受养人的就业安排"
	for _, tc := range []struct {
		text, subject, event, date, status, title string
	}{
		{text, rule.SubjectType, rule.EventType, rule.ValidFrom, "matched", rule.Title},
		{text, rule.SubjectType, rule.EventType, "2022-12-31", "matched", rule.Title},
		{text, rule.SubjectType, rule.EventType, next.ValidFrom, "matched", next.Title},
		{text, rule.SubjectType, rule.EventType, "2019-12-31", "unavailable", ""},
		{text, rule.SubjectType, rule.EventType, "", "needs_input", ""},
		{text, rule.SubjectType, "延期", next.ValidFrom, "unavailable", ""},
		{"香港高才通受养人的就业安排", rule.SubjectType, rule.EventType, next.ValidFrom, "needs_input", ""},
		{"香港进修期间申请人的就业安排", "申请人", rule.EventType, next.ValidFrom, "unavailable", ""},
		{"香港进修和就业概览", "", rule.EventType, next.ValidFrom, "needs_input", ""},
	} {
		in := evidence.Query{
			Scope:      rule.Scope,
			Text:       tc.text,
			EventDate:  tc.date,
			Historical: tc.date != "",
		}
		in.EventType, in.SubjectType = tc.event, tc.subject
		m := matchPublishedPolicy(t, svc.repo, d.ID, in)
		if m.Status != tc.status || m.Check.Title != tc.title || (m.Check.ID != "") != (tc.status == "matched") {
			t.Fatalf("%+v: 实际结果 %+v", tc, m)
		}
	}
}
