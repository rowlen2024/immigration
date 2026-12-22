package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

// TestPolicyExcerptContext 核对多字节字符边界、排版空白和敏感上下文的摘录规则。
func TestPolicyExcerptContext(t *testing.T) {
	quote := "费用 10.50 元"
	body := strings.Repeat("前", 3000) + "费用\t　10.50\u00a0元" + strings.Repeat("𠮷", 3000)
	want := strings.Repeat("前", 95) + quote + strings.Repeat("𠮷", 110)
	if status, excerpt := evidenceExcerpt(body, quote); status != "ok" || excerpt != want {
		t.Fatalf("截取窗口不符，状态 %s，摘录 %q", status, excerpt)
	}
	if status, excerpt := evidenceExcerpt("联系 contact@example.org，"+quote, quote); status != "ok" || excerpt != quote {
		t.Fatalf("包含联系方式的上下文应仅保留短引，状态 %s，摘录 %q", status, excerpt)
	}
}

func TestPolicyEvidenceBoundaries(t *testing.T) {
	rule := examplePolicy()
	raw := "请联系 contact@example.org\n" + strings.Repeat("官方联系方式 https://www.gov.hk\n", 500) + "第一章\n申请人年龄须满 18 岁。\n未成年人除外。"
	part := policyModelExcerpt(raw, "申请人年龄", rule.Scope)
	if !strings.Contains(part, "未成年人除外") || strings.Contains(part, "@") || !policyText(part, sourceCharacters) {
		t.Fatalf("模型材料越界 %q", part)
	}
	if policyModelExcerpt(raw, "第二章", rule.Scope) != "" {
		t.Fatal("未命中定位仍然入模")
	}
	for _, tc := range []struct{ document, quote, want string }{
		{"表一\n18  岁", "18 岁", "ok"},
		{"不低于 10.50 万元", "10.5 万元", "missing"},
		{"表一免收；表二免收", "免收", "ambiguous"},
		{"AAA", "AA", "ambiguous"},
		{"文件未下载完成", "", "missing"},
	} {
		state, _ := evidenceExcerpt(tc.document, tc.quote)
		if state != tc.want {
			t.Fatal(state, tc)
		}
	}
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
	diff := policyDifference(before, after)
	if !strings.Contains(diff, "200 元") || !strings.Contains(diff, "500 元") || len([]rune(diff)) > 600 {
		t.Fatal(diff)
	}
	if leak := policyDifference(before, "新页首\n"+common+"\n变更费用请联系 staff@example.org 2028"); strings.Contains(leak, "@") {
		t.Fatal("返回联系方式")
	}
}

func TestPolicySourceDriftAndRetry(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	row := model.PolicySource{ID: 5, IntervalHours: 24}
	noteSourceCheck(&row, 3, now, "第 1 条：尚未生效", nil)
	row.ConfirmedDigest, row.ConfirmedAt, row.ConfirmedMaterial = row.Digest, &now, row.Material
	noteSourceCheck(&row, 0, now, "第 1 条：已生效", nil)
	noteSourceCheck(&row, 0, now, "第 1 条：已生效", nil)
	if row.Difference == "" || sourceConfirmed(row) || row.SuccessCount != 2 {
		t.Fatal(row)
	}
	noteSourceCheck(&row, 0, now, "", errPolicyFetch)
	if row.Difference == "" || row.FailureCount != 1 || row.SuccessCount != 0 || row.NextCheckAt.Sub(now) != 24*time.Hour || row.LastError == "" {
		t.Fatal(row)
	}
	noteSourceCheck(&row, 0, now, "第 1 条：尚未生效", nil)
	if sourceConfirmed(row) {
		t.Fatal("恢复旧内容时不应丢弃待审核事项")
	}
}

func TestPolicyKnowledgeMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", testPolicyURL+"news/")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	ctx := t.Context()
	r := repository.New(tx).Policies
	s := NewPolicyService(r)
	user := model.User{Username: "auto-" + uuid.NewString(), PasswordHash: "unused", Role: "admin", Status: 1}
	if err := tx.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	before := now.Add(-time.Hour)
	src := model.PolicySource{Title: "核对材料", URL: testPolicyURL, Enabled: true, Directory: true, DirectoryChecked: true, Revision: 1, IntervalHours: 24, AttemptedAt: &before, NextCheckAt: now}
	text := "材料的第一章\n合成测试短引\n未成年人除外。"
	noteSourceCheck(&src, 0, before, text, nil)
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
	d.CheckedAt, d.ReviewDueAt = policyDay(before), policyWindow(now, 3)
	d.Conditions = "须年满 18 岁，费用 100 元，申请期限 30 天"
	d.ValidUntil = policyWindow(now, 85)
	head := model.Policy{PolicyKey: "fictional-knowledge-check", State: "published", CurrentVersion: 1, BaseVersion: 1, DraftRevision: 1, OwnerID: 4, UpdatedAt: before}
	indexPolicy(&head, &d)
	if err := r.Save(&head); err != nil {
		t.Fatal(err)
	}
	v := model.PolicyVersion{PolicyID: head.ID, Version: 1, Jurisdiction: d.Jurisdiction, Program: d.Program, Topic: d.Topic, SubjectType: d.SubjectType, EventType: d.EventType, ValidFrom: d.ValidFrom, ValidUntil: d.ValidUntil, ReviewDueAt: d.ReviewDueAt, Snapshot: d, EditorID: 4, ReviewerID: 5, PublishedAt: time.Now()}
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
	aiRequireCode(t, s.VerifyKnowledge(ctx, user.ID, in), 409)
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
	batch.Items = []dto.PolicyVerifyKey{first.PolicyVerifyKey, {PolicyID: head.ID + 999, Version: 1, Revision: 1, Token: "stale"}}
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
	pause := dto.PolicyMaintenanceInput{Version: 1, Revision: current.Revision, Paused: true}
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
	noCall := func(context.Context, policySettings, *policy.Rule, []officialMaterial, string) (officialDecision, error) {
		t.Fatal("原文未变不应调用模型")
		return officialDecision{}, nil
	}
	if err = s.maintainOne(ctx, time.Now(), noCall); err != nil {
		t.Fatal(err)
	}
	if read().Version != 1 {
		t.Fatal("无依据变化新增版本")
	}
	// 同一条已审核材料更新后，写作应在采集事务提交时立即停用旧事实。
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
	assessment := func(ctx context.Context, cfg policySettings, prev *policy.Rule, docs []officialMaterial, today string) (officialDecision, error) {
		calls++
		if prev == nil || len(docs) != 1 || docs[0].URL != testPolicyURL || !strings.Contains(docs[0].Text, "80 元") {
			t.Fatal("材料未正确绑定")
		}
		next := *prev
		next.Conditions = "须年满 18 岁，费用 80 元，申请期限 30 天"
		next.Sources = append([]policy.Source(nil), prev.Sources...)
		next.Sources[0].Quote = "新核验短引"
		next.ValidFrom = today
		return officialDecision{Action: "update", Rule: next}, nil
	}
	if err = s.maintainOne(ctx, time.Now(), assessment); err != nil {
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
	if err = s.intakeOne(ctx, time.Now(), noCall); err != nil {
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
	d.ValidFrom = policyDay(now.Add(time.Second))
	d.ValidUntil = policyWindow(now, 2)
	d.ReviewDueAt = policyWindow(now, 3)
	noteSourceCheck(&row, 4, now, d.Sources[0].Quote, nil)
	row.ConfirmedDigest, row.ConfirmedAt = row.Digest, &now
	lib := policyLibrary{
		cfg: envPolicySettings(),
		now: now,
		byURL: map[string]*model.PolicySource{
			testPolicyURL: &row,
		},
		byID: map[uint64]*model.PolicySource{
			row.ID: &row,
		},
	}
	p := repository.KnowledgePolicy{
		State:         "published",
		PolicyVersion: writingVersion(1, d).PolicyVersion,
	}
	p.PublishedAt = now
	if item, _ := lib.inspect(p); item.Status != "future" {
		t.Fatalf("跨日前状态错误 %+v", item)
	}
	lib.now = now.Add(time.Second)
	if item, _ := lib.inspect(p); item.Status != "normal" {
		t.Fatalf("跨日后状态错误 %+v", item)
	}
}

func TestKnowledgeCoverageRequiresEverySource(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	now := time.Now().Truncate(time.Second)
	row := model.PolicySource{ID: 1, Enabled: true, URL: testPolicyURL, IntervalHours: 24, AttemptedAt: &now}
	for i := 0; i < 2; i++ {
		noteSourceCheck(&row, 0, now, "测试依据", nil)
	}
	row.ConfirmedDigest, row.ConfirmedAt = row.Digest, &now
	lib := policyLibrary{cfg: envPolicySettings(), now: now, byURL: map[string]*model.PolicySource{testPolicyURL: &row}, byID: map[uint64]*model.PolicySource{1: &row}}
	d := examplePolicy()
	d.Sources = []policy.Source{{URL: testPolicyURL, Quote: "测试依据"}, {URL: testPolicyURL + "other", Quote: "完整条件"}}
	info, _ := lib.inspect(repository.KnowledgePolicy{PolicyVersion: model.PolicyVersion{Snapshot: d}})
	if info.Eligible || info.Status != "attention" || info.Evidence[0].Status != "ok" {
		t.Fatal(info)
	}
}

func TestPolicyProposalPageFromLatestDocument(t *testing.T) {
	body := "【第 1 页】\n指南目录\n【第 2 页】\n第二章\n【第 3 页】\n申请人须提交有效证件"
	src := policy.Source{URL: testPolicyURL + "manual.pdf", Quote: "申请人须提交有效证件"}
	if !locateProposalQuote(body, &src) || !strings.HasSuffix(src.URL, "#page=3") {
		t.Fatal(src)
	}
	src.URL = testPolicyURL + "manual.pdf"
	if locateProposalQuote(body+"\n【第 4 页】\n"+src.Quote, &src) {
		t.Fatal("重复短引不能推断页码")
	}
}
