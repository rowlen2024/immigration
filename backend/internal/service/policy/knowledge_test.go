//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  知识库核验、来源漂移及重试测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/service/policy/evidence"
	"mygo-immigration/backend/internal/service/policy/knowledge"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// TestPolicyDirectoryBoundaries 检查栏目授权不会扩展到未核准路径。
func TestPolicyDirectoryBoundaries(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "https://www.immd.gov.hk/news/ https://www.gov.hk/")
	cfg := envPolicySettings()
	for _, v := range []string{"https://www.gov.hk/a", "https://www.immd.gov.hk/newsletter/a", "https://www.immd.gov.hk/news/../b", "https://www.immd.gov.hk/news/a%2fb", "https://www.immd.gov.hk/news/b?q=x"} {
		if cfg.trustedURL(v) {
			t.Errorf("目录授权越界 %s", v)
		}
	}
	if !cfg.trustedURL("https://www.immd.gov.hk/news/a.pdf") {
		t.Fatal("受控栏目无法展开")
	}
}

func TestPolicyImportantChangesBelowHeader(t *testing.T) {
	common := strings.Repeat("相同的公开说明。", 80)
	before := "旧页首\n" + common + "\n现行费用为 200 元。"
	after := "新页首\n" + common + "\n新费用为 500 元。\n不得以旧标准递交。"
	diff := source.Difference(before, after)
	if !strings.Contains(diff, "200 元") || !strings.Contains(diff, "500 元") || len([]rune(diff)) > 600 {
		t.Fatal(diff)
	}
	if leak := source.Difference(before, "新页首\n"+common+"\n变更费用请联系 staff@example.org 2028"); strings.Contains(leak, "@") {
		t.Fatal("返回联系方式")
	}
}

func TestPolicySourceDriftAndRetry(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	row := model.PolicySource{
		ID:            5,
		IntervalHours: 24,
	}
	source.RecordCheck(&row, 3, now, "第 1 条：尚未生效", nil)
	row.ConfirmedDigest, row.ConfirmedAt, row.ConfirmedMaterial = row.Digest, &now, row.Material
	source.RecordCheck(&row, 0, now, "第 1 条：已生效", nil)
	source.RecordCheck(&row, 0, now, "第 1 条：已生效", nil)
	if row.Difference == "" || source.Confirmed(row) || row.SuccessCount != 2 {
		t.Fatal(row)
	}
	source.RecordCheck(&row, 0, now, "", policyfetch.Unapproved)
	if row.Difference == "" || row.FailureCount != 1 || row.SuccessCount != 0 || row.NextCheckAt.Sub(now) != 24*time.Hour || row.LastError == "" {
		t.Fatal(row)
	}
	source.RecordCheck(&row, 0, now, "第 1 条：尚未生效", nil)
	if source.Confirmed(row) {
		t.Fatal("恢复旧内容时不应丢弃待审核事项")
	}
}

func TestPolicyKnowledgeMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", testPolicyURL+"news/")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	ctx := t.Context()
	r := repository.New(tx).Policies
	s := New(r)
	user := model.User{
		Username:     "auto-" + uuid.NewString(),
		PasswordHash: "unused",
		Role:         "admin",
		Status:       1,
	}
	if err := tx.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	before := now.Add(-time.Hour)
	src := model.PolicySource{
		Title:            "核对材料",
		URL:              testPolicyURL,
		Enabled:          true,
		Directory:        true,
		DirectoryChecked: true,
		Revision:         1,
		IntervalHours:    24,
		AttemptedAt:      &before,
		NextCheckAt:      now,
	}
	text := "材料的第一章\n合成测试短引\n未成年人除外。"
	source.RecordCheck(&src, 0, before, text, nil)
	if err := r.AddSource(&src); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmSource(ctx, 8, src.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmSource(ctx, 8, src.ID, 1); err == nil {
		t.Fatal("重复基线")
	}
	d := examplePolicy()
	d.CheckedAt, d.ReviewDueAt = evidence.Day(before), policyWindow(now, 3)
	d.Conditions = "须年满 18 岁，费用 100 元，申请期限 30 天"
	d.ValidUntil = policyWindow(now, 85)
	head := model.Policy{
		PolicyKey:      "fictional-knowledge-check",
		State:          "published",
		CurrentVersion: 1,
		BaseVersion:    1,
		DraftRevision:  1,
		OwnerID:        4,
		UpdatedAt:      before,
	}
	indexPolicy(&head, &d)
	if err := r.Save(&head); err != nil {
		t.Fatal(err)
	}
	v := model.PolicyVersion{
		PolicyID:     head.ID,
		Version:      1,
		Jurisdiction: d.Jurisdiction,
		Program:      d.Program,
		Topic:        d.Topic,
		SubjectType:  d.SubjectType,
		EventType:    d.EventType,
		ValidFrom:    d.ValidFrom,
		ValidUntil:   d.ValidUntil,
		ReviewDueAt:  d.ReviewDueAt,
		Snapshot:     d,
		EditorID:     4,
		ReviewerID:   5,
		PublishedAt:  time.Now(),
	}
	if err := r.Publish(&v); err != nil {
		t.Fatal(err)
	}
	read := func() dto.PolicyKnowledgeItem {
		t.Helper()
		data, err := s.Knowledge(ctx, "", 1, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range data.Items {
			if row.PolicyID == head.ID {
				return row
			}
		}
		t.Fatalf("遗漏当前政策 %d", head.ID)
		return dto.PolicyKnowledgeItem{}
	}
	first := read()
	if !first.Eligible || !first.CanAutomate || first.Token == "" {
		t.Fatalf("意外阻断 %+v", first)
	}
	in := dto.PolicyVerifyInput{
		Items:    []dto.PolicyVerifyKey{first.PolicyVerifyKey},
		Reviewed: true,
	}
	// 授权已撤回时，列表和最终核验都必须重新判断来源。
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	if stale := read(); stale.Eligible || stale.Token != "" || stale.Status != "attention" || stale.Evidence[0].Excerpt != "" {
		t.Fatalf("撤权后仍可用 %+v", stale)
	}
	aitest.RequireCode(t, s.VerifyKnowledge(ctx, user.ID, in), 409)
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	if restored := read(); !restored.Eligible || restored.Token != first.Token {
		t.Fatalf("恢复授权后证据与原始状态不一致 %+v", restored)
	}
	link := testPolicyURL + "news/notice.html"
	if err := envPolicySettings().recordPolicyLinks(r, src, []string{testPolicyURL + "old.html"}, true, now); err != nil {
		t.Fatal(err)
	}
	if err := envPolicySettings().recordPolicyLinks(r, src, []string{testPolicyURL + "old.html", link, link, "https://www.gov.hk/other"}, false, now); err != nil {
		t.Fatal(err)
	}
	links, err := s.Links(ctx, 1, 20)
	if err != nil || links.Total != 1 || links.Items[0].URL != link {
		t.Fatal(links, err)
	}
	if err = s.VerifyKnowledge(ctx, user.ID, in); err == nil {
		t.Fatal("存在新公告仍可批量核验")
	}
	if links.Items[0].TargetID == 0 {
		t.Fatal("经核准的栏目应自动登记新增文件")
	}
	if err = s.DecideLink(ctx, 8, links.Items[0].ID, "ignore", ""); err != nil {
		t.Fatal(err)
	}
	if err = s.DecideLink(ctx, 8, links.Items[0].ID, "ignore", ""); err == nil {
		t.Fatal("重复确认链接")
	}
	// 同一批的后一个条目在执行前失效，前一个条目也不能留下新版本。
	batch := in
	batch.Items = []dto.PolicyVerifyKey{first.PolicyVerifyKey, {
		PolicyID: head.ID + 999,
		Version:  1,
		Revision: 1,
		Token:    "stale",
	}}
	if err = s.VerifyKnowledge(ctx, user.ID, batch); err == nil || read().Version != 1 {
		t.Fatal("批量复核部分提交", err)
	}
	if err = s.VerifyKnowledge(ctx, user.ID, in); err != nil {
		t.Fatal(err)
	}
	current := read()
	if current.Version != 1 || current.Automatic || current.ReviewDueAt != policyWindow(before, 30) {
		t.Fatalf("核验不应发布内容版本 %+v", current)
	}
	if err = s.VerifyKnowledge(ctx, user.ID, in); err == nil {
		t.Fatal("过时凭证不可重用")
	}
	pause := dto.PolicyMaintenanceInput{
		Version:  1,
		Revision: current.Revision,
		Paused:   true,
	}
	if err = s.Maintenance(ctx, user.ID, head.ID, pause); err != nil || read().Status != "paused" {
		t.Fatal(err)
	}
	if err = s.Maintenance(ctx, user.ID, head.ID, pause); err == nil {
		t.Fatal("忽略修订号")
	}
	pause.Revision, pause.Paused = read().Revision, false
	if err = s.Maintenance(ctx, user.ID, head.ID, pause); err != nil {
		t.Fatal(err)
	}
	noCall := func(context.Context, maintenance.Authorization, *domain.Rule, []maintenance.Material, string) (maintenance.Decision, error) {
		t.Fatal("原文未变不应调用模型")
		return maintenance.Decision{}, nil
	}
	if err = s.maintenance.MaintainOne(ctx, time.Now(), noCall); err != nil {
		t.Fatal(err)
	}
	if read().Version != 1 {
		t.Fatal("无依据变化新增版本")
	}
	// 同一条已审核材料更新后，采集事务提交时应立即暂停旧版引用。
	item, err := s.checkSource(ctx, user.ID, src.ID, 2, func(context.Context, string) (string, error) {
		return "第二章 新核验短引 费用降为 80 元。", nil
	})
	if err != nil || item.Status != "changed" {
		t.Fatal(item, err)
	}
	old, err := r.Version(head.ID, 1)
	if err != nil || !old.Blocked {
		t.Fatal("未及时拦截变更", err)
	}
	calls := 0
	assessment := func(ctx context.Context, cfg maintenance.Authorization, prev *domain.Rule, docs []maintenance.Material, today string) (maintenance.Decision, error) {
		calls++
		if prev == nil || len(docs) != 1 || docs[0].URL != testPolicyURL || !strings.Contains(docs[0].Text, "80 元") {
			t.Fatal("材料未正确绑定")
		}
		next := *prev
		next.Conditions = "须年满 18 岁，费用 80 元，申请期限 30 天"
		next.Sources = append([]domain.Source(nil), prev.Sources...)
		next.Sources[0].Quote = "新核验短引"
		next.ValidFrom = today
		return maintenance.Decision{
			Action: "update",
			Rule:   next,
		}, nil
	}
	if err = s.maintenance.MaintainOne(ctx, time.Now(), assessment); err != nil {
		t.Fatal(err)
	}
	updated, err := r.Version(head.ID, 2)
	if err != nil || calls != 1 || !updated.SystemVerified || updated.Blocked || updated.EditorID != 0 || updated.ReviewerID != 0 || updated.Supersedes != 1 || updated.Snapshot.Sources[0].Quote != "新核验短引" {
		t.Fatal(updated, calls, err)
	}
	board, err := s.Knowledge(ctx, "updated", 1, 20)
	if err != nil || board.Updated != 1 || board.Total != 1 || board.Items[0].Version != 2 || board.Items[0].Status != "normal" {
		t.Fatal(board, err)
	}
	var original model.PolicyVersion
	if err = tx.First(&original, "policy_id=? AND version=1", head.ID).Error; err != nil || original.Snapshot.ReviewDueAt != d.ReviewDueAt || original.Snapshot.Sources[0].Quote != d.Sources[0].Quote {
		t.Fatal("发布快照被修改", err)
	}
	if err = s.maintenance.IntakeOne(ctx, time.Now(), noCall); err != nil {
		t.Fatal(err)
	}
	// 当前版撤回后，不得重新展示原来的历史版本或沿用撤回前的核验凭证。
	in.Items[0] = board.Items[0].PolicyVerifyKey
	if !board.Items[0].Eligible || in.Items[0].Token == "" {
		t.Fatal("撤回前未取得有效核验凭证")
	}
	if err := r.Record(&model.PolicyEvent{
		PolicyID: head.ID,
		Version:  2,
		ActorID:  user.ID,
		Action:   "withdraw",
		Reason:   "隔离库撤回回放",
		EventAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if out, err := s.Knowledge(ctx, "", 1, 20); err != nil || out.Published != 0 || out.Total != 0 {
		t.Fatalf("撤回后仍有政策可见，发布 %d，总数 %d，错误 %v", out.Published, out.Total, err)
	}
	if err := s.VerifyKnowledge(ctx, user.ID, in); err == nil {
		t.Fatal("已撤回的版本仍可核验")
	}
}

// TestPolicyKnowledgeMidnight 仅推进北京时间，核对同一份原文对应的政策跨日状态。
func TestPolicyKnowledgeMidnight(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	now := time.Date(2026, 12, 22, 15, 59, 59, 0, time.UTC)
	row := model.PolicySource{
		ID:            1,
		Enabled:       true,
		URL:           testPolicyURL,
		IntervalHours: 24,
		AttemptedAt:   &now,
	}
	d := examplePolicy()
	d.ValidFrom = evidence.Day(now.Add(time.Second))
	d.ValidUntil = policyWindow(now, 2)
	d.ReviewDueAt = policyWindow(now, 3)
	source.RecordCheck(&row, 4, now, d.Sources[0].Quote, nil)
	row.ConfirmedDigest, row.ConfirmedAt = row.Digest, &now
	lib := knowledge.Single(envPolicySettings().knowledgeAccess(), &row, now)
	p := repository.KnowledgePolicy{
		State:         "published",
		PolicyVersion: indexedPolicyVersion(1, d).PolicyVersion,
	}
	p.PublishedAt = now
	if item := lib.Check(p).Item; item.Status != "future" {
		t.Fatalf("跨日前状态错误 %+v", item)
	}
	lib = knowledge.Single(envPolicySettings().knowledgeAccess(), &row, now.Add(time.Second))
	if item := lib.Check(p).Item; item.Status != "normal" {
		t.Fatalf("跨日后状态错误 %+v", item)
	}
}

func TestKnowledgeCoverageRequiresEverySource(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	now := time.Now().Truncate(time.Second)
	row := model.PolicySource{
		ID:            1,
		Enabled:       true,
		URL:           testPolicyURL,
		IntervalHours: 24,
		AttemptedAt:   &now,
	}
	for i := 0; i < 2; i++ {
		source.RecordCheck(&row, 0, now, "测试依据", nil)
	}
	row.ConfirmedDigest, row.ConfirmedAt = row.Digest, &now
	lib := knowledge.Single(envPolicySettings().knowledgeAccess(), &row, now)
	d := examplePolicy()
	d.Sources = []domain.Source{{
		URL:   testPolicyURL,
		Quote: "测试依据",
	}, {
		URL:   testPolicyURL + "other",
		Quote: "完整条件",
	}}
	info := lib.Check(repository.KnowledgePolicy{PolicyVersion: model.PolicyVersion{Snapshot: d}}).Item
	if info.Eligible || info.Status != "attention" || info.Evidence[0].Status != "ok" {
		t.Fatal(info)
	}
}

// policyWindow 按政策业务日推算测试夹具的日期。
func policyWindow(now time.Time, days int) string { return evidence.Day(now.AddDate(0, 0, days)) }

// readPolicyLibrary 为回放和对照测试逐次读取未缓存的真实资料。
func readPolicyLibrary(r *repository.PolicyRepo, now time.Time) (maintenance.Library, error) {
	cfg, err := loadKnowledgeAccess(r, false)
	if err != nil {
		return maintenance.Library{}, err
	}
	return knowledge.Read(r, cfg, now, false, nil)
}

// replayKnowledge 测试逐个走实时版本读取，与线上列表投影和引文复用相互独立。
func replayKnowledge(r *repository.PolicyRepo) ([]repository.KnowledgePolicy, error) {
	positions, err := r.KnowledgePositions()
	if err != nil {
		return nil, err
	}
	rows := make([]repository.KnowledgePolicy, 0, len(positions))
	for _, pos := range positions {
		head, err := r.Get(pos.PolicyID, false)
		if err != nil {
			return nil, err
		}
		p, err := r.KnowledgeVersion(head.ID, head.CurrentVersion)
		if err != nil {
			return nil, err
		}
		rows = append(rows, p)
	}
	return rows, nil
}
