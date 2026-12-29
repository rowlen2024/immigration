package policy

import (
	"strings"
	"sync"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/service/internal/automationtest"
	"mygo-immigration/backend/internal/service/policy/maintenance"
	"mygo-immigration/backend/internal/servicetest"
)

func diagnosisPolicy(t *testing.T, r *repository.PolicyRepo, key string, d domain.Rule) uint64 {
	t.Helper()
	head := model.Policy{PolicyKey: key, CurrentVersion: 1, BaseVersion: 1, DraftRevision: 1, State: "published", OwnerID: 8}
	indexPolicy(&head, &d)
	if err := r.Save(&head); err != nil {
		t.Fatal(err)
	}
	v := indexedPolicyVersion(1, d).PolicyVersion
	v.PolicyID = head.ID
	if err := r.Publish(&v); err != nil {
		t.Fatal(err)
	}
	return head.ID
}

func TestPolicyManualInputs(t *testing.T) {
	s := &Service{}
	in := dto.PolicyConfirmation{PolicyRetry: dto.PolicyRetry{Version: 1, Revision: 1}, Token: "diagnosis", Reason: "已核对"}
	aitest.RequireCode(t, s.ConfirmPolicy(t.Context(), 8, 2, in), 400)
	in.Reviewed = true
	aitest.RequireCode(t, s.ConfirmPolicy(t.Context(), 0, 2, in), 400)
	for _, reason := range []string{"  ", strings.Repeat("文", 401), "电话：13800138000"} {
		in.Reason = reason
		aitest.RequireCode(t, s.ConfirmPolicy(t.Context(), 8, 2, in), 422)
	}
	aitest.RequireCode(t, s.RetryPolicy(t.Context(), 8, 2, dto.PolicyRetry{Version: 1}), 400)
	aitest.RequireCode(t, s.ReanalyzeSource(t.Context(), 8, 1, 0), 400)
}

func TestPolicyDiagnosisAndConfirmationMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s := New(r)
	ctx := t.Context()
	src := automationtest.AddSource(t, r, now, "", "原文第一章\n合成测试短引\n适用条件见原文。", false)
	id := diagnosisPolicy(t, r, "diagnosis", examplePolicy())
	m := model.PolicyMaintenance{PolicyID: id, Version: 1, Blocked: true,
		PolicyRun: model.PolicyRun{Status: "retrying", Reason: "独立核对未通过", Attempts: 2}}
	if err := r.SaveMaintenance(&m); err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{"首份原文发生变化", "第二份原文发生变化"} {
		if err := r.Record(&model.PolicyEvent{PolicyID: id, Version: 1, DraftRevision: 1, Action: "auto_block", EventAt: now, Reason: reason}); err != nil {
			t.Fatal(err)
		}
	}
	get := func() dto.PolicyDiagnosis {
		t.Helper()
		v, err := s.Diagnosis(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	info := get()
	if !info.Blocked || !info.CanRetry || !info.CanConfirm || info.Token == "" || info.Eligible || info.BlockReason != "首份原文发生变化" || info.BlockedAt == nil ||
		info.Reason != m.Reason || info.Attempts != 2 || len(info.Evidence) != 1 || info.Evidence[0].Excerpt == "" {
		t.Fatalf("阻断信息缺失 %+v", info)
	}
	list, err := s.List(ctx, dto.PolicyQuery{Page: 1, PerPage: 20, SourceID: src.ID})
	if err != nil || len(list.Items) != 1 || list.Items[0].BlockReason != m.Reason || !list.Items[0].Blocked {
		t.Fatal(list, err)
	}
	if detail, err := s.Detail(ctx, id); err != nil || !detail.Blocked {
		t.Fatal(detail, err)
	}
	retry := dto.PolicyRetry{Version: info.Version, Revision: info.Revision}
	in := dto.PolicyConfirmation{PolicyRetry: retry, Token: info.Token, Reviewed: true, Reason: "人工核对原文，事实及条件未变"}
	aitest.RequireCode(t, s.VerifyKnowledge(ctx, 8, dto.PolicyVerifyInput{Reviewed: true, Items: []dto.PolicyVerifyKey{info.PolicyVerifyKey}}), 409)
	aitest.RequireCode(t, s.RetryPolicy(ctx, 8, id, dto.PolicyRetry{Version: 2, Revision: 1}), 409)
	if err := s.RetryPolicy(ctx, 8, id, retry); err != nil {
		t.Fatal(err)
	}
	aitest.RequireCode(t, s.RetryPolicy(ctx, 8, id, retry), 422)
	afterRetry := get()
	if !afterRetry.Blocked || afterRetry.CanRetry || afterRetry.Attempts != 0 || afterRetry.Token == in.Token {
		t.Fatal(afterRetry)
	}
	aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
	in.Token = afterRetry.Token
	src.Revision++
	if ok, err := r.UpdateSource(&src); err != nil || !ok {
		t.Fatal(ok, err)
	}
	aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
	in.Token = get().Token
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	if revoked := get(); revoked.CanConfirm || revoked.Token != "" || revoked.CanRetry {
		t.Fatal("撤权未阻止核验")
	}
	aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
	t.Setenv("AI_POLICY_SOURCE_URLS", automationtest.URL)
	in.Token = get().Token
	if err := s.ConfirmPolicy(ctx, 8, id, in); err != nil {
		t.Fatal(err)
	}
	if current := get(); current.Blocked || current.CanConfirm || current.Token != "" || current.Version != 1 || current.Status != "normal" {
		t.Fatal(current)
	}
	aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
	events, err := r.Events(id, 1)
	if err != nil || len(events) != 4 || events[0].ActorID != 8 || events[0].Reason != in.Reason || events[0].Action != "verify" || events[1].Action != "retry" {
		t.Fatal(events, err)
	}
}

func TestPolicyManualEvidenceGuardsMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s := New(r)
	ctx := t.Context()
	src := automationtest.AddSource(t, r, now, "", "合成测试短引", false)
	id := diagnosisPolicy(t, r, "guards", examplePolicy())
	m := model.PolicyMaintenance{PolicyID: id, Version: 1, Blocked: true}
	if err := r.SaveMaintenance(&m); err != nil {
		t.Fatal(err)
	}
	info, err := s.Diagnosis(ctx, id)
	if err != nil || !info.CanConfirm {
		t.Fatal(info, err)
	}
	in := dto.PolicyConfirmation{PolicyRetry: dto.PolicyRetry{Version: 1, Revision: 1}, Token: info.Token, Reviewed: true, Reason: "原文未变"}
	end := now.Add(10 * time.Minute)
	m.LeaseToken, m.NextAttemptAt = "busy", &end
	if err := r.SaveMaintenance(&m); err != nil {
		t.Fatal(err)
	}
	aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
	aitest.RequireCode(t, s.RetryPolicy(ctx, 8, id, in.PolicyRetry), 409)
	m.LeaseToken, m.NextAttemptAt = "", nil
	if err := r.SaveMaintenance(&m); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"新的依据", "合成测试短引\n合成测试短引"} {
		src.Material = text
		src.Revision++
		if ok, err := r.UpdateSource(&src, "material"); err != nil || !ok {
			t.Fatal(ok, err)
		}
		if current, err := s.Diagnosis(ctx, id); err != nil || current.CanConfirm || current.Token != "" || current.ConfirmHint == "" {
			t.Fatal(current, err)
		}
		aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
	}
	if err := s.Maintenance(ctx, 8, id, dto.PolicyMaintenanceInput{Version: 1, Revision: 1, Paused: true}); err != nil {
		t.Fatal(err)
	}
	if current, err := s.Diagnosis(ctx, id); err != nil || !current.Paused || current.CanConfirm || current.CanRetry {
		t.Fatal(current, err)
	}
}

func TestPolicySourceLinksAndReanalysisMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	s := New(r)
	ctx := t.Context()
	src := automationtest.AddSource(t, r, now, "news/rules.pdf", "【第 1 页】\n合成测试短引\n【第 2 页】\n另一项规则", false)
	src.Intake = false
	src.Revision++
	if ok, err := r.UpdateSource(&src, "intake"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	d := examplePolicy()
	d.Sources[0].URL = src.URL + "#page=1"
	ref := d.Sources[0]
	ref.Quote, ref.URL = "另一项规则", src.URL+"#page=2"
	d.Sources = append(d.Sources, ref)
	id := diagnosisPolicy(t, r, "first-item", d)
	d.Topic = "其他事项"
	d.Sources = d.Sources[1:]
	other := diagnosisPolicy(t, r, "next-item", d)
	withdrawn := diagnosisPolicy(t, r, "withdrawn-item", d)
	stale := model.PolicyMaintenance{PolicyID: withdrawn, Version: 1, Blocked: true, PolicyRun: model.PolicyRun{Reason: "旧阻断"}}
	if err := r.SaveMaintenance(&stale); err != nil {
		t.Fatal(err)
	}
	if err := r.Record(&model.PolicyEvent{PolicyID: withdrawn, Version: 1, Action: "withdraw", EventAt: now}); err != nil {
		t.Fatal(err)
	}
	archived, err := s.List(ctx, dto.PolicyQuery{Page: 1, PerPage: 20, Keyword: "withdrawn-item"})
	if err != nil || len(archived.Items) != 1 || archived.Items[0].Blocked || archived.Items[0].BlockReason != "" {
		t.Fatal(archived, err)
	}
	if detail, err := s.Detail(ctx, withdrawn); err != nil || detail.Blocked || detail.Current.State != "withdrawn" {
		t.Fatal(detail, err)
	}
	d.Sources[0].URL = automationtest.URL + "news/RULES.pdf"
	diagnosisPolicy(t, r, "different-path", d)
	page, err := s.Sources(ctx, 1, 20)
	if err != nil || len(page.Items) != 1 || page.Items[0].LinkedCount != 2 || !page.Items[0].CanReanalyze {
		t.Fatal(page, err)
	}
	q := dto.PolicyQuery{Page: 1, PerPage: 1, SourceID: src.ID}
	first, err := s.List(ctx, q)
	if err != nil || first.Total != 2 || len(first.Items) != 1 {
		t.Fatal(first, err)
	}
	q.Page = 2
	second, err := s.List(ctx, q)
	if err != nil || second.Total != 2 || len(second.Items) != 1 || first.Items[0].ID == second.Items[0].ID || first.Items[0].ID+second.Items[0].ID != id+other {
		t.Fatal(second, err)
	}
	q.Page, q.Keyword = 1, "first-item"
	filtered, err := s.List(ctx, q)
	if err != nil || filtered.Total != 1 || filtered.Items[0].ID != id {
		t.Fatal(filtered, err)
	}
	t.Setenv("AI_POLICY_AUTO_REVIEW", "false")
	aitest.RequireCode(t, s.ReanalyzeSource(ctx, 8, src.ID, src.Revision), 422)
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	if err = s.ReanalyzeSource(ctx, 8, src.ID, src.Revision); err != nil {
		t.Fatal(err)
	}
	aitest.RequireCode(t, s.ReanalyzeSource(ctx, 8, src.ID, src.Revision), 409)
	done, err := s.Sources(ctx, 1, 20)
	if err != nil || len(done.Items) != 1 || done.Items[0].CanReanalyze || done.Items[0].IntakeState != "waiting" || done.Items[0].Intake || done.Items[0].Revision != src.Revision+1 {
		t.Fatal(done, err)
	}
	aitest.RequireCode(t, s.ReanalyzeSource(ctx, 8, src.ID, done.Items[0].Revision), 422)
}

func TestPolicyDiagnosisParentChangesMySQL(t *testing.T) {
	r, now := automationtest.Repo(t)
	ctx := t.Context()
	s := New(r)
	parent := automationtest.AddSource(t, r, now, "", "公告栏目", true)
	src := automationtest.AddSource(t, r, now, "news/child.html", "合成测试短引", false)
	src.ParentID = parent.ID
	src.Revision++
	if ok, err := r.UpdateSource(&src, "parent_id"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	d := examplePolicy()
	d.Sources[0].URL = src.URL
	id := diagnosisPolicy(t, r, "child-item", d)
	if err := r.SaveMaintenance(&model.PolicyMaintenance{PolicyID: id, Version: 1, Blocked: true}); err != nil {
		t.Fatal(err)
	}
	v, err := s.Diagnosis(ctx, id)
	if err != nil || !v.CanConfirm {
		t.Fatal(v, err)
	}
	in := dto.PolicyConfirmation{PolicyRetry: dto.PolicyRetry{Version: 1, Revision: 1}, Token: v.Token, Reviewed: true, Reason: "已核对上级栏目与原引文"}
	parent.Revision++
	if ok, err := r.UpdateSource(&parent); err != nil || !ok {
		t.Fatal(ok, err)
	}
	aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
	v, err = s.Diagnosis(ctx, id)
	if err != nil || v.Token == in.Token || v.Token == "" {
		t.Fatal(v, err)
	}
	in.Token = v.Token
	if err := r.RecordLinks(parent.ID, false, []string{automationtest.URL + "news/new.html"}, now); err != nil {
		t.Fatal(err)
	}
	if v, err = s.Diagnosis(ctx, id); err != nil || v.CanConfirm || v.Token != "" || v.CanRetry {
		t.Fatal(v, err)
	}
	aitest.RequireCode(t, s.ConfirmPolicy(ctx, 8, id, in), 409)
}

func TestPolicyManualRetryPreservesNewBlockMySQL(t *testing.T) {
	db := servicetest.Open(t)
	defer repository.SetDefaultDB(nil)
	r := repository.New(db).Policies
	s := New(r)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", automationtest.URL+"news/")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	t.Setenv("AI_POLICY_AUTO_REVIEW", "true")
	t.Setenv("AI_POLICY_MODEL_DAILY_LIMIT", "10")
	// 服务测试库已按用例独占。地址固定，避免随机长数字串命中原件的联系方式校验。
	const key = "manual-retry-new-block"
	src := automationtest.AddSource(t, r, time.Now().Truncate(time.Second), "news/"+key, "合成测试短引", false)
	defer func() {
		if err := db.Delete(&src).Error; err != nil {
			t.Error(err)
		}
	}()
	d := examplePolicy()
	d.Sources[0].URL = src.URL
	id := diagnosisPolicy(t, r, key, d)
	defer func() {
		for _, item := range []any{&model.PolicyEvent{}, &model.PolicyMaintenance{}, &model.PolicyVersion{}} {
			if err := db.Where("policy_id=?", id).Delete(item).Error; err != nil {
				t.Error(err)
			}
		}
		if err := db.Delete(&model.Policy{}, id).Error; err != nil {
			t.Error(err)
		}
	}()
	// 第一次重试已经读取了版本，另一连接在它取得原件锁前提交阻断。
	block := sync.OnceValue(func() error {
		return r.SaveMaintenance(&model.PolicyMaintenance{PolicyID: id, Version: 1, Blocked: true})
	})
	load := s.maintenance.Library
	s.maintenance.Library = func(tx *repository.PolicyRepo, at time.Time, urls []string) (policySettings, maintenance.Library, error) {
		if err := block(); err != nil {
			return policySettings{}, maintenance.Library{}, err
		}
		return load(tx, at, urls)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- s.RetryPolicy(t.Context(), 8, id, dto.PolicyRetry{Version: 1, Revision: 1})
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil {
		info, err := s.Diagnosis(t.Context(), id)
		t.Fatalf("两次重试均未排队 %v / %v，诊断 %s %s %v", first, second, info.Reason, info.RetryHint, err)
	}
	aitest.RequireCode(t, second, 422)
	if events, err := r.Events(id, 1); err != nil || len(events) != 1 || events[0].Action != "retry" {
		t.Fatal(events, err)
	}
	if v, err := r.KnowledgeVersion(id, 1); err != nil || !v.Blocked || v.Maintenance.Status != "waiting" {
		t.Fatal("重试覆盖了刚写入的阻断", err)
	}
}

func TestPolicySourceLinksScaleMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	n := seedKnowledgeScale(t, tx, time.Now().Truncate(time.Second), 2)
	s := New(repository.New(tx).Policies)
	reads := traceKnowledgeReads(t, tx)
	started := time.Now()
	page, err := s.Sources(t.Context(), 2, 20)
	if err != nil || len(page.Items) != 20 || reads.bytes != 0 || reads.sources != 20 {
		t.Fatalf("关联计数应只载入当页来源元数据 %+v %v", reads, err)
	}
	t.Logf("%d 条政策、%d 个来源，来源列表第 2 页含关联数耗时 %v，载入正文 %d 字节", n, page.Total, time.Since(started), reads.bytes)
	src := page.Items[0]
	policies, err := s.List(t.Context(), dto.PolicyQuery{SourceID: src.ID, Page: 1, PerPage: 20})
	if err != nil || src.LinkedCount == 0 || policies.Total != src.LinkedCount {
		t.Fatal(policies.Total, src.LinkedCount, err)
	}
}
