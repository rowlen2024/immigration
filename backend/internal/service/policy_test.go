package service

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func examplePolicy() policy.Rule {
	return policy.Rule{Scope: policy.Scope{Jurisdiction: "香港", Program: "进修", SubjectType: "受养人", Topic: "就业", EventType: "当前"},
		Title: "进修受养人就业条件", Conditions: "保证人以来港就读身份逗留。", Exceptions: "事先取得许可。", Conclusion: "受养人须先获得许可方可受雇。", ValidFrom: "2020-01-01", CheckedAt: "2021-01-01", ReviewDueAt: "2099-01-01", Example: "就读期间", Counterexample: "雇佣签证",
		Sources: []policy.Source{{Authority: "入境处", Title: "合成测试", Section: "入境指南", Quote: "合成测试短引", URL: "https://www.immd.gov.hk/hks/", Language: "中文"}}}
}

func TestPolicyVerifiedSourceHosts(t *testing.T) {
	for _, host := range []string{
		"www.moj.go.jp", "oif.gov.hu", "www.invest.gov.tr", "residencymalta.gov.mt",
		"icp.gov.ae", "www.hasil.gov.my", "imagrenada.gd", "cip.gov.ag",
		"parliament.gov.vu", "cip.gov.st",
	} {
		if !officialSource("https://" + host + "/rules#page=2") {
			t.Errorf("rejected verified host %s", host)
		}
		for _, raw := range []string{
			"http://" + host, "https://other." + host, "https://" + host + ".example.org",
			"https://" + host + ":443/", "https://" + host + "@example.org/",
			"https://" + host + "/?query=1", "https://" + host + "/#token=test",
		} {
			if officialSource(raw) {
				t.Errorf("unexpected policy source %s", raw)
			}
		}
	}
}

func TestPolicySourceAndValidity(t *testing.T) {
	for _, url := range []string{"https://www.info.gov.hk/gia/general/202507/31/P2025073100288p.htm", "https://image.mfa.go.th/mfa/0/SRBviAC5gs/PPT-TypesofVisa_18.06.2025.pdf#page=78"} {
		if !officialSource(url) {
			t.Errorf("rejected %s", url)
		}
	}
	for _, url := range []string{"http://www.immd.gov.hk/", "https://example.org/", "https://www.gov.hk.invalid.org/", "https://www.gov.hk@127.0.0.1/", "https://127.0.0.1/", "https://www.gov.hk/path?key=credential", "https://www.gov.hk:443/"} {
		if officialSource(url) {
			t.Errorf("accepted %s", url)
		}
	}
	now := "2026-01-10"
	r := examplePolicy()
	if err := validatePolicy(&r, true, now); err != nil {
		t.Fatal(err)
	}
	for _, invalidate := range []func(*policy.Rule){
		func(r *policy.Rule) { r.Sources[0].IssuedOn = "2026-01-02" },
		func(r *policy.Rule) {
			r.Sources[0].URL = "https://www.info.gov.hk/gia/general/202507/31/P2025073100288p.htm#token=test"
		},
		func(r *policy.Rule) {
			r.Sources[0].URL = "https://www.info.gov.hk/gia/general/202507/31/P1380013800000p.htm"
		},
		func(r *policy.Rule) { r.ValidUntil = r.ValidFrom },
		func(r *policy.Rule) { r.Sources = nil },
		func(r *policy.Rule) { r.SubjectType = "" },
		func(r *policy.Rule) { r.ReviewDueAt = now },
		func(r *policy.Rule) { r.Conditions = "电话：13800138000" },
		func(r *policy.Rule) { r.Conclusion = "<script>" },
		func(r *policy.Rule) { r.CheckedAt = "2026-04-31" },
	} {
		x := examplePolicy()
		invalidate(&x)
		if err := validatePolicy(&x, true, now); err == nil {
			t.Errorf("accepted invalid rule")
		}
	}
	row := model.PolicyVersion{Snapshot: r, ReviewDueAt: r.ReviewDueAt}
	if result := policyChecks([]model.PolicyVersion{row, row}, policy.MatchRequest{}, now); result.Status != "conflict" || len(result.Checks) != 0 {
		t.Fatal(result)
	}
	row.Snapshot.EventType = "首次签发"
	if result := policyChecks([]model.PolicyVersion{row}, policy.MatchRequest{}, now); result.Status != "needs_input" {
		t.Fatal(result)
	}
	row.ReviewDueAt = now
	if result := policyChecks([]model.PolicyVersion{row}, policy.MatchRequest{}, now); result.Status != "unavailable" {
		t.Fatal(result)
	}
}

func TestPolicyWorkflowMySQL(t *testing.T) {
	db := openServiceTestDB(t).Begin()
	defer db.Rollback()
	repo := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := NewPolicyService(repo.Policies)
	ctx := t.Context()
	const uid = uint64(110)
	rule := examplePolicy()
	in := dto.PolicyCreate{Key: "p-" + uuid.NewString(), Draft: &rule}
	d, err := svc.Create(ctx, uid, in)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(ctx, uid, in)
	aiRequireCode(t, err, 409)
	req := policy.MatchRequest{Scene: "body", Text: "香港进修\n受养人的就业权限"}
	match := func(status string) policy.MatchResult {
		t.Helper()
		m, err := svc.Match(ctx, uid, req)
		if err != nil || m.Status != status {
			t.Fatalf("want %s got %#v err %v", status, m, err)
		}
		return m
	}
	match("unavailable")
	edit := func(action string, target uint64, rule *policy.Rule) {
		t.Helper()
		next, err := svc.Edit(ctx, uid, d.ID, action, dto.PolicyEdit{BaseVersion: d.BaseVersion, DraftRevision: d.DraftRevision, Reviewed: true, Reason: "复核资料", TargetVersion: target, Draft: rule})
		if err != nil {
			t.Fatalf("%s %v", action, err)
		}
		d = next
	}
	edit("submit", 0, nil)
	_, err = svc.Edit(ctx, uid, d.ID, "discard", dto.PolicyEdit{DraftRevision: 1})
	aiRequireCode(t, err, 409)
	edit("return", 0, nil)
	edit("submit", 0, nil)
	edit("publish", 0, nil)
	if d.Draft != nil || d.Current == nil || d.Current.Snapshot.Title != rule.Title {
		t.Fatalf("publication %#v", d)
	}
	m := match("matched")
	receipt := &policy.Context{MatchRevision: m.MatchRevision, EvidenceIDs: checkIDs(m.Checks)}
	for _, tc := range []struct {
		uid         uint64
		scene, text string
		want        bool
	}{
		{uid, "body", req.Text, true}, {uid, "seo-news", req.Text, false}, {uid + 1, "body", req.Text, false}, {uid, "body", req.Text + "新", false},
	} {
		_, err = svc.Verify(ctx, tc.uid, tc.scene, tc.text, receipt)
		if (err == nil) != tc.want {
			t.Fatal(tc, err)
		}
	}
	req.MatchRevision = m.MatchRevision
	match("matched")
	req.SubjectType = "父母"
	_, err = svc.Match(ctx, uid, req)
	aiRequireCode(t, err, 409)
	_, err = svc.Verify(ctx, uid, req.Scene, req.Text, &policy.Context{MatchRevision: m.MatchRevision, EvidenceIDs: []string{"K88V1"}})
	aiRequireCode(t, err, 409)
	req.MatchRevision = ""
	match("unavailable")
	req.SubjectType = ""
	saved := req
	req.Program = "来港就读"
	req.Text = "香港高才通的受养人可以就业吗"
	match("needs_input")
	req.Text = "香港在港就读，受养人可以工作吗"
	match("matched")
	req.Program = ""
	req.Text = "香港保证人持學生簽證，受養人能否在港受僱？"
	match("matched")
	req.Program, req.SubjectType = "進修", "受養人"
	match("matched")
	req.Program, req.SubjectType = "", ""
	req.Text = "香港高才通受养人可以就业，孩子持学生签证"
	match("unavailable")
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
	duplicate, err := svc.Create(ctx, uid, dto.PolicyCreate{Key: "p-" + uuid.NewString(), Draft: &alias})
	if err != nil || len(duplicate.Conflicts) != 1 {
		t.Fatalf("overlap %+v %v", duplicate, err)
	}
	duplicate, err = svc.Edit(ctx, uid, duplicate.ID, "submit", dto.PolicyEdit{DraftRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Edit(ctx, uid, duplicate.ID, "publish", dto.PolicyEdit{DraftRevision: duplicate.DraftRevision, Reviewed: true, Reason: "测试重复"})
	aiRequireCode(t, err, 422)
	newer := examplePolicy()
	newer.Conclusion = "新的说明"
	newer.ValidFrom = "2024-03-04"
	edit("save", 0, &newer)
	if d.Current.Snapshot.Conclusion != rule.Conclusion {
		t.Fatal("draft changed active policy")
	}
	edit("submit", 0, nil)
	edit("publish", 0, nil)
	_, err = svc.Verify(ctx, uid, req.Scene, req.Text, receipt)
	if !errors.Is(err, policyChanged) {
		t.Fatal("stale receipt", err)
	}
	req.Historical = true
	req.EventDate = "2024-03-03"
	if got := match("matched").Checks[0].Version; got != 1 {
		t.Fatal(got)
	}
	req.EventDate = "2024-03-04"
	if got := match("matched").Checks[0].Version; got != 2 {
		t.Fatal(got)
	}
	req.EventDate = ""
	req.Historical = false
	latest := match("matched")
	edit("withdraw", 2, nil)
	match("unavailable")
	_, err = svc.Verify(ctx, uid, req.Scene, req.Text, &policy.Context{MatchRevision: latest.MatchRevision, EvidenceIDs: checkIDs(latest.Checks)})
	aiRequireCode(t, err, 409)
	edit("rollback", 1, nil)
	if d.Draft == nil || d.Draft.CheckedAt != "" || d.Draft.ReviewDueAt != "" {
		t.Fatal("must recheck rollback")
	}
	_, err = svc.Edit(ctx, uid, d.ID, "submit", dto.PolicyEdit{BaseVersion: d.CurrentVersion, DraftRevision: d.DraftRevision})
	aiRequireCode(t, err, 422)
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
	rows, err := svc.List(ctx, dto.PolicyQuery{Page: 1, PerPage: 20, Keyword: "进修受养人", State: "withdrawn"})
	if err != nil || len(rows.Items) != 1 || rows.Total != 1 || rows.Items[0].ValidFrom != newer.ValidFrom || rows.Items[0].Authority != newer.Sources[0].Authority {
		t.Fatal(rows, err)
	}
	s := svc.matches[receipt.MatchRevision]
	s.expires = time.Now().Add(-time.Minute)
	svc.matches[receipt.MatchRevision] = s
	_, err = svc.Verify(ctx, uid, req.Scene, req.Text, receipt)
	if !errors.Is(err, policyChanged) {
		t.Fatal("expired receipt", err)
	}
}

func TestPolicyConcurrentPublicationMySQL(t *testing.T) {
	db := openServiceTestDB(t)
	svc := NewPolicyService(repository.New(db).Policies)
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
		d, err := svc.Create(ctx, 102, dto.PolicyCreate{Key: "test-" + uuid.NewString(), Draft: &rule})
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
			_, err := svc.Edit(ctx, 103, id, "publish", dto.PolicyEdit{DraftRevision: 2, Reviewed: true, Reason: "同步审核"})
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
	aiRequireCode(t, second, 422)
}

func TestPolicyEventScopeMySQL(t *testing.T) {
	db := openServiceTestDB(t).Begin()
	defer db.Rollback()
	svc := NewPolicyService(repository.New(db).Policies)
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	rule := examplePolicy()
	rule.EventType = "首次签发"
	d, err := svc.Create(ctx, 101, dto.PolicyCreate{Key: "p-" + uuid.NewString(), Draft: &rule})
	if err != nil {
		t.Fatal(err)
	}
	edit := func(action string, draft *policy.Rule) {
		t.Helper()
		d, err = svc.Edit(ctx, 102, d.ID, action, dto.PolicyEdit{
			DraftRevision: d.DraftRevision, BaseVersion: d.BaseVersion, Draft: draft, Reviewed: true, Reason: "签发日期切换",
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

	// 仅从短文提取地区、计划、事项和对象。按实际签发日选版，不能用今天代替缺失日期。
	const text = "香港进修期间受养人的就业安排"
	for _, tc := range []struct {
		scene, text, event, date, status, title string
	}{
		{"seo-page", text, rule.EventType, rule.ValidFrom, "matched", rule.Title},
		{"body", text, rule.EventType, "2022-12-31", "matched", rule.Title},
		{"seo-news", text, rule.EventType, next.ValidFrom, "matched", next.Title},
		{"body", text, rule.EventType, "2019-12-31", "unavailable", ""},
		{"body", text, rule.EventType, "", "needs_input", ""},
		{"body", text, "延期", next.ValidFrom, "unavailable", ""},
		{"body", "香港高才通受养人的就业安排", rule.EventType, next.ValidFrom, "unavailable", ""},
		{"body", "香港进修期间申请人的就业安排", rule.EventType, next.ValidFrom, "unavailable", ""},
		{"seo-category", "香港进修和就业概览", rule.EventType, next.ValidFrom, "unavailable", ""},
	} {
		in := policy.MatchRequest{Scene: tc.scene, Text: tc.text, EventDate: tc.date, Historical: tc.date != ""}
		in.EventType = tc.event
		m, err := svc.Match(ctx, 110, in)
		if err != nil || m.Status != tc.status {
			t.Fatalf("%+v: got %s, %v", tc, m.Status, err)
		}
		if tc.status == "matched" {
			if len(m.Checks) != 1 || m.Checks[0].Title != tc.title || m.MatchRevision == "" {
				t.Fatalf("%+v: missing or incorrect evidence", tc)
			}
		} else if len(m.Checks) != 0 || m.MatchRevision != "" {
			t.Fatalf("%+v: unexpected evidence", tc)
		}
	}
}
