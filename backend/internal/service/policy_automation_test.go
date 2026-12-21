package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func TestPolicyAutomaticRetry(t *testing.T) {
	now := time.Now()
	run := model.PolicyRun{}
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	cfg := envPolicySettings()
	for _, err := range []error{aiRateLimited, aiDisabled} {
		if !cfg.startOfficialRun(&run, "same", now) || len(run.LeaseToken) != 32 {
			t.Fatal(run)
		}
		retryOfficial(&run, err, now)
		if run.Attempts != 0 || run.Status != "retrying" {
			t.Fatal(run)
		}
	}
	for i := 1; i <= 3; i++ {
		if !cfg.startOfficialRun(&run, "same", now) {
			t.Fatal(run)
		}
		retryOfficial(&run, aiBadRequest, now)
		if run.Attempts != i {
			t.Fatal(run)
		}
	}
	if cfg.startOfficialRun(&run, "same", now) || run.Status != "attention" || !cfg.startOfficialRun(&run, "new", now) || run.Attempts != 0 {
		t.Fatal(run)
	}
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "0")
	cfg = envPolicySettings()
	if !cfg.autoEnabled() || cfg.ModelDailyLimit != 0 {
		t.Fatal("零费用不应关闭无变化核验")
	}
	if cfg.startOfficialRun(&run, "new", now) || run.LeaseToken != "" || run.Attempts != 0 || run.Status != "retrying" {
		t.Fatal("额度为零时不应发起模型核对或消耗重试次数", run)
	}
	t.Setenv("AI_POLICY_AUTO_REVIEW", "false")
	if envPolicySettings().autoEnabled() {
		t.Fatal("关闭开关无效")
	}
}

func automationRepo(t *testing.T) (*repository.PolicyRepo, time.Time) {
	t.Helper()
	tx := openServiceTestDB(t).Begin()
	t.Cleanup(func() { tx.Rollback(); repository.SetDefaultDB(nil) })
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", testPolicyURL+"news/")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	return repository.New(tx).Policies, time.Now().Truncate(time.Second)
}

func addAutomationSource(t *testing.T, r *repository.PolicyRepo, now time.Time, path, body string, directory bool) model.PolicySource {
	t.Helper()
	checked := now.Add(-time.Hour)
	src := model.PolicySource{Title: "独立试验公告", URL: testPolicyURL + path, Enabled: true, Directory: directory, DirectoryChecked: directory, Intake: !directory, Revision: 1, IntervalHours: 168, AttemptedAt: &checked, NextCheckAt: now.AddDate(0, 0, 6)}
	noteSourceCheck(&src, 0, checked, body, nil)
	if err := r.AddSource(&src); err != nil {
		t.Fatal(err)
	}
	return src
}

func TestPolicyAutomationRevisionMySQL(t *testing.T) {
	r, now := automationRepo(t)
	s := NewPolicyService(r)
	ctx := t.Context()
	save := func(in dto.PolicySettings) dto.PolicySettings {
		t.Helper()
		saved, err := s.SaveSettings(ctx, 8, in)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	settings := envPolicySettings().PolicySettings
	settings.ModelDailyLimit = 4
	settings = save(settings)
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "false")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "0")
	first := addAutomationSource(t, r, now, "", "合成测试短引", false)
	if err := s.intakeOne(ctx, now, func(_ context.Context, cfg policySettings, _ *policy.Rule, _ []officialMaterial, _ string) (officialDecision, error) {
		if cfg.Revision != settings.Revision || cfg.ModelDailyLimit != 4 {
			t.Fatal("任务没有读取后台配置")
		}
		return officialDecision{Action: "create", Rule: examplePolicy()}, nil
	}); err != nil {
		t.Fatal(err)
	}
	board, err := s.Knowledge(ctx, "", 1, 20)
	if err != nil || !board.AutoEnabled || board.ModelDailyLimit != 4 || len(board.Items) != 1 {
		t.Fatal(board, err)
	}
	// 配置恢复为原值也不应接受停用之前启动的请求。
	toggle := func() {
		settings.AutoReview = false
		settings = save(settings)
		settings.AutoReview = true
		settings = save(settings)
	}
	second := addAutomationSource(t, r, now, "news/pending.html", "另一份公告", false)
	err = s.intakeOne(ctx, now, func(context.Context, policySettings, *policy.Rule, []officialMaterial, string) (officialDecision, error) {
		toggle()
		return officialDecision{Action: "irrelevant"}, nil
	})
	if !errors.Is(err, aiConflict) {
		t.Fatal("独立入库接受了旧配置的结果", err)
	}
	if row, err := r.Source(second.ID); err != nil || sourceConfirmed(row) {
		t.Fatal("已撤销的任务仍确认了来源基线", err)
	}
	first, err = r.Source(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.checkSource(ctx, 8, first.ID, first.Revision, func(context.Context, string) (string, error) {
		return "合成测试短引\n另有安排", nil
	}); err != nil {
		t.Fatal(err)
	}
	err = s.maintainOne(ctx, time.Now(), func(_ context.Context, _ policySettings, old *policy.Rule, _ []officialMaterial, _ string) (officialDecision, error) {
		toggle()
		return officialDecision{Action: "unchanged", Rule: *old}, nil
	})
	if !errors.Is(err, aiConflict) {
		t.Fatal("自动维护接受了旧配置的结果", err)
	}
	if v, err := r.Version(board.Items[0].PolicyID, 1); err != nil || !v.Blocked {
		t.Fatal("已撤销的任务仍恢复了旧依据", err)
	}
}

func TestPolicyIntakeMySQL(t *testing.T) {
	r, now := automationRepo(t)
	ctx := t.Context()
	s := NewPolicyService(r)
	parent := addAutomationSource(t, r, now, "", "已发布资料清单", true)
	link := testPolicyURL + "news/first.html"
	if err := envPolicySettings().recordPolicyLinks(r, parent, []string{link}, false, now); err != nil {
		t.Fatal(err)
	}
	links, err := s.Links(ctx, 1, 10)
	if err != nil || len(links.Items) != 1 || links.Items[0].State != "waiting" {
		t.Fatal(links, err)
	}
	id := links.Items[0].TargetID
	if _, err = s.checkSource(ctx, 1, id, 1, func(context.Context, string) (string, error) { return "合成测试短引", nil }); err != nil {
		t.Fatal(err)
	}
	calls := 0
	create := func(ctx context.Context, cfg policySettings, prior *policy.Rule, material []officialMaterial, today string) (officialDecision, error) {
		calls++
		if len(material) != 1 || prior != nil {
			t.Fatal("评估错位")
		}
		d := examplePolicy()
		d.Sources[0].URL = material[0].URL
		d.Conditions = "申请人须满 18 岁"
		return officialDecision{Action: "create", Rule: d}, nil
	}
	if err = s.intakeOne(ctx, time.Now(), create); err != nil {
		t.Fatal(err)
	}
	if err = s.intakeOne(ctx, time.Now(), create); err != nil || calls != 1 {
		t.Fatal("重复调用", calls, err)
	}
	board, err := s.Knowledge(ctx, "updated", 1, 20)
	if err != nil || board.Total != 1 || board.Discovered != 0 || board.Items[0].Version != 1 || !board.Items[0].Automatic {
		t.Fatal(board, err)
	}
	list, err := s.Sources(ctx, 1, 20)
	if err != nil || list.Items[0].IntakeState != "published" || !list.Items[0].Intake {
		t.Fatal(list, err)
	}
	// 同范围新文件只有独立证实替代关系才允许沿用原政策编号。预算不足后从目标版本恢复。
	next := addAutomationSource(t, r, now, "news/second.html", "新的申请安排", false)
	checks := 0
	replace := func(ctx context.Context, cfg policySettings, prior *policy.Rule, documents []officialMaterial, today string) (officialDecision, error) {
		checks++
		d := examplePolicy()
		d.Sources[0].URL, d.Sources[0].Quote = next.URL, "新的申请安排"
		d.ValidFrom = policyWindow(now, 3)
		if prior == nil {
			return officialDecision{Action: "create", Rule: d}, nil
		}
		if checks == 2 {
			return officialDecision{}, aiRateLimited
		}
		if prior.Sources[0].URL != link {
			t.Fatal("替代目标变化")
		}
		return officialDecision{Action: "update", Rule: d}, nil
	}
	if err = s.intakeOne(ctx, time.Now(), replace); err != nil || checks != 2 {
		t.Fatal(err, checks)
	}
	run, err := r.Intake(next.ID)
	if err != nil || run.CandidateID == 0 || run.Attempts > 0 {
		t.Fatal(run, err)
	}
	if err = s.intakeOne(ctx, now.Add(2*time.Hour), replace); err != nil || checks != 3 {
		t.Fatal(err, checks)
	}
	head, err := r.Get(board.Items[0].PolicyID, false)
	if err != nil || head.CurrentVersion != 2 {
		t.Fatal(head, err)
	}
	v, err := r.Version(head.ID, 2)
	if err != nil || !v.SystemVerified || v.ValidFrom != policyWindow(now, 3) {
		t.Fatal(v, err)
	}
	// 输入变动时丢弃迟到的模型结果，禁用后也不能再发布。
	delayed := addAutomationSource(t, r, now, "news/cancel.html", "合成测试短引", false)
	err = s.intakeOne(ctx, now.Add(3*time.Hour), func(ctx context.Context, cfg policySettings, prior *policy.Rule, material []officialMaterial, today string) (officialDecision, error) {
		delayed.Enabled = false
		delayed.Revision++
		if ok, err := r.UpdateSource(&delayed, "enabled"); err != nil || !ok {
			t.Fatal(err)
		}
		return create(ctx, cfg, prior, material, today)
	})
	if !errors.Is(err, aiConflict) {
		t.Fatal("未检测迟到结果", err)
	}
}

func TestPolicyMaintenanceSharedMySQL(t *testing.T) {
	r, now := automationRepo(t)
	s := NewPolicyService(r)
	ctx := t.Context()
	row := addAutomationSource(t, r, now, "", "合成测试短引", false)
	// 两条不同事项引用同一份首次取得、没有历史比较点的材料。
	var ids []uint64
	for _, topic := range []string{"申请年龄", "收费安排"} {
		d := examplePolicy()
		d.Topic, d.EventType = topic, "递交日期"
		d.ValidUntil = policyWindow(now, 70)
		d.CheckedAt, d.ReviewDueAt = policyWindow(now, -45), policyWindow(now, -2)
		head := model.Policy{PolicyKey: "scope-" + string(rune('a'+len(ids))), State: "published", CurrentVersion: 1, BaseVersion: 1, DraftRevision: 1, OwnerID: 8, UpdatedAt: now}
		indexPolicy(&head, &d)
		if err := r.Save(&head); err != nil {
			t.Fatal(err)
		}
		v := model.PolicyVersion{PolicyID: head.ID, Version: 1, Jurisdiction: d.Jurisdiction, Program: d.Program, Topic: d.Topic, SubjectType: d.SubjectType, EventType: d.EventType, ValidFrom: d.ValidFrom, ValidUntil: d.ValidUntil, ReviewDueAt: d.ReviewDueAt, Snapshot: d, EditorID: 8, ReviewerID: 9, PublishedAt: now.AddDate(0, 0, -45)}
		if err := r.Publish(&v); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, head.ID)
	}
	calls := 0
	check := func(_ context.Context, _ policySettings, old *policy.Rule, docs []officialMaterial, _ string) (officialDecision, error) {
		calls++
		return officialDecision{Action: "unchanged", Rule: *old}, nil
	}
	for range ids {
		if err := s.maintainOne(ctx, time.Now(), check); err != nil {
			t.Fatal(err)
		}
	}
	if calls != len(ids) {
		t.Fatal("同一材料不能共用事实授权", calls)
	}
	// 新版本仍需逐项核对，暂停工作的管理员不会被覆盖。
	row, err := r.Source(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.checkSource(ctx, 9, row.ID, row.Revision, func(context.Context, string) (string, error) { return "合成测试短引\n另有安排", nil }); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		v, err := r.Version(id, 1)
		if err != nil || !v.Blocked || v.ReviewDueAt <= policyDay(now) {
			t.Fatal(id, err, v)
		}
	}
	if err = s.maintainOne(ctx, time.Now(), check); err != nil {
		t.Fatal(err)
	}
	v, err := r.Version(ids[1], 1)
	if err != nil || !v.Blocked {
		t.Fatal("首条通过不得解锁其他事实", err)
	}
	err = s.maintainOne(ctx, time.Now(), func(ctx context.Context, cfg policySettings, old *policy.Rule, docs []officialMaterial, today string) (officialDecision, error) {
		if err := s.Maintenance(ctx, 8, ids[1], dto.PolicyMaintenanceInput{Version: 1, Revision: 1, Paused: true}); err != nil {
			t.Fatal(err)
		}
		return check(ctx, cfg, old, docs, today)
	})
	if !errors.Is(err, aiConflict) {
		t.Fatal("暂停后错误接受旧响应", err)
	}
	if err = s.Maintenance(ctx, 8, ids[1], dto.PolicyMaintenanceInput{Version: 1, Revision: 2}); err != nil {
		t.Fatal(err)
	}
	if err = s.maintainOne(ctx, time.Now(), check); err != nil || calls != 5 {
		t.Fatal(calls, err)
	}
	if err = s.maintainOne(ctx, time.Now(), check); err != nil || calls != 5 {
		t.Fatal("重复评估", err)
	}
}

func TestPolicyMaintenanceFutureMySQL(t *testing.T) {
	r, now := automationRepo(t)
	s := NewPolicyService(r)
	ctx := t.Context()
	row := addAutomationSource(t, r, now, "", "合成测试短引", false)
	rule := examplePolicy()
	rule.ValidFrom = policyWindow(now, -14)
	rule.ValidUntil = policyWindow(now, 60)
	if err := s.intakeOne(ctx, now, func(context.Context, policySettings, *policy.Rule, []officialMaterial, string) (officialDecision, error) {
		return officialDecision{Action: "create", Rule: rule}, nil
	}); err != nil {
		t.Fatal(err)
	}
	board, err := s.Knowledge(ctx, "normal", 1, 20)
	if err != nil || board.Total != 1 {
		t.Fatal(board, err)
	}
	id := board.Items[0].PolicyID
	row, err = r.Source(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.checkSource(ctx, 8, row.ID, row.Revision, func(context.Context, string) (string, error) { return "新的未来收费规则", nil }); err != nil {
		t.Fatal(err)
	}
	if err = s.maintainOne(ctx, time.Now(), func(_ context.Context, _ policySettings, prior *policy.Rule, docs []officialMaterial, today string) (officialDecision, error) {
		d := *prior
		d.Sources = append([]policy.Source(nil), d.Sources...)
		d.ValidFrom, d.Conditions, d.Sources[0].Quote = policyWindow(now, 5), "申请费用发生变化", "新的未来收费规则"
		return officialDecision{Action: "update", Rule: d}, nil
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.maintainOne(ctx, now.Add(25*time.Hour), func(context.Context, policySettings, *policy.Rule, []officialMaterial, string) (officialDecision, error) {
			t.Fatal("已验证的后继公告不应为旧版重复执行付费任务")
			return officialDecision{}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i, offset := range []int{1, 5} {
		selected, err := r.Candidates(policyWindow(now, offset), policyScopeIndex(rule.Scope), "")
		if err != nil || len(selected) != 1 || selected[0].PolicyID != id || selected[0].Version != uint64(i+1) || !policyApproved(selected[0]) {
			t.Fatal(i, selected, err)
		}
	}
}

func TestPolicyMaintenanceDatesAndIdentity(t *testing.T) {
	now := time.Now()
	d := examplePolicy()
	r := &model.PolicySource{CheckedAt: &now, IntervalHours: 720}
	lib := policyLibrary{cfg: envPolicySettings(), byURL: map[string]*model.PolicySource{testPolicyURL: r}}
	evidenceDates(&d, now, lib)
	if d.ReviewDueAt <= policyDay(now.Add(720*time.Hour)) {
		t.Fatal("月检日期出现空窗")
	}
	d.ValidUntil = policyWindow(now, 6)
	evidenceDates(&d, now, lib)
	if d.ReviewDueAt != d.ValidUntil {
		t.Fatal("核验越过法定时限")
	}
	b := d
	b.CheckedAt, b.ReviewDueAt, b.Example = "", "", "换一种写法"
	if !sameOfficialFacts(d, b) || !policyKeyPattern.MatchString(officialPolicyKey(d)) || !policyText(officialPolicyKey(d), 64) {
		t.Fatal("编号或事实判定错误")
	}
	b.Exceptions = "只适用于获批申请人"
	if sameOfficialFacts(d, b) {
		t.Fatal("例外发生变化")
	}
}

func TestPolicyIntakeAfterWithdrawalMySQL(t *testing.T) {
	r, now := automationRepo(t)
	ctx := t.Context()
	s := NewPolicyService(r)
	register := func(path string) model.PolicySource {
		row := addAutomationSource(t, r, now, path, "合成测试短引", false)
		if err := s.intakeOne(ctx, now, func(context.Context, policySettings, *policy.Rule, []officialMaterial, string) (officialDecision, error) {
			d := examplePolicy()
			d.Sources[0].URL = row.URL
			return officialDecision{Action: "create", Rule: d}, nil
		}); err != nil {
			t.Fatal(err)
		}
		return row
	}
	register("news/earlier.html")
	published, err := r.KnowledgePolicies(0)
	if err != nil || len(published) != 1 {
		t.Fatal(err)
	}
	v := published[0]
	if err = r.Record(&model.PolicyEvent{PolicyID: v.PolicyID, Version: v.Version, ActorID: 9, Action: "withdraw", Reason: "不再使用该结论", EventAt: now}); err != nil {
		t.Fatal(err)
	}
	incoming := register("news/duplicate.html")
	run, err := r.Intake(incoming.ID)
	if err != nil || run.Status != "attention" {
		t.Fatal(run, err)
	}
	if rows, err := r.KnowledgePolicies(0); err != nil || len(rows) != 0 {
		t.Fatal("自动恢复了同范围的撤回资料", rows, err)
	}
}
