//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策知识库分页在跨请求复用时的时效、外部变更与响应隔离回归
//
//  Date: 2026-12-22
//  Author: mixlinker

package policy

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// TestPolicyKnowledgeRefreshMySQL 在同一实例反复读取，另一个仓储直接更新隔离事务中的事实。
func TestPolicyKnowledgeRefreshMySQL(t *testing.T) {
	tx := servicetest.Open(t).Session(&gorm.Session{Logger: logger.Discard}).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	now := time.Date(2026, 12, 22, 15, 59, 59, 0, time.UTC)
	n := seedKnowledgeScale(t, tx, now, 1)
	svc := New(repository.New(tx).Policies)
	repo := repository.New(tx).Policies

	// read 同时检查排序、逐条状态、证据与凭证，期望值从完整原文重新核验。
	read := func(at time.Time) dto.PolicyKnowledge {
		t.Helper()
		got, err := svc.knowledge.Page(t.Context(), "", 1, n, at)
		if err != nil {
			t.Fatal(err)
		}
		lib, err := readPolicyLibrary(repo, at)
		if err != nil {
			t.Fatal(err)
		}
		policies, err := replayKnowledge(repo)
		if err != nil {
			t.Fatal(err)
		}
		if got.Published != n || got.Total != int64(n) || len(got.Items) != n || len(policies) != n {
			t.Fatalf("发布 %d，总数 %d，返回 %d，实时查询 %d，预期 %d", got.Published, got.Total, len(got.Items), len(policies), n)
		}
		for i, p := range policies {
			if want := lib.Check(p).Item; !reflect.DeepEqual(got.Items[i], want) {
				t.Fatalf("%v 第 %d 项与实时核验不符，列表 %+v，实时 %+v", at, i, got.Items[i], want)
			}
		}
		return got
	}
	var target dto.PolicyKnowledgeItem
	for _, row := range read(now).Items {
		if row.Status == "normal" && row.Eligible && row.LastUpdateAt == nil {
			target = row
			break
		}
	}
	if target.Token == "" {
		t.Fatal("样本缺少可核验的正常政策")
	}
	// find 以政策 ID 定位，续核改变复核日期时排序也应相应改变。
	find := func(board dto.PolicyKnowledge) *dto.PolicyKnowledgeItem {
		t.Helper()
		for i := range board.Items {
			if board.Items[i].PolicyID == target.PolicyID {
				return &board.Items[i]
			}
		}
		t.Fatalf("列表缺少政策 %d", target.PolicyID)
		return nil
	}

	// 只更新维护记录，内容版本和草稿修订号保持不变。跨日后该条目才落入七天到期范围。
	midnight := now.Add(time.Second)
	windowEnd := midnight.Add(5 * time.Minute)
	lastUpdate := windowEnd.AddDate(0, 0, -30)
	nextAttempt := now.Add(time.Hour)
	run := model.PolicyMaintenance{
		PolicyID:     target.PolicyID,
		Version:      target.Version,
		CheckedOn:    policyWindow(now, 0),
		ReviewDueAt:  policyWindow(now, 8),
		LastUpdateAt: &lastUpdate,
		PolicyRun: model.PolicyRun{
			NextAttemptAt: &nextAttempt,
		},
	}
	if err := repo.SaveMaintenance(&run); err != nil {
		t.Fatal(err)
	}
	before := read(now)
	row := find(before)
	if row.Token == target.Token || row.ReviewDueAt != run.ReviewDueAt || row.LastUpdateAt == nil || row.NextAttemptAt == nil {
		t.Fatalf("续核后日期或凭证未刷新 %+v", row)
	}
	// 调用方修改列表、嵌套证据与时间对象，下一次命中时仍应与原始事实一致。
	row.Title, row.Evidence[0].Excerpt = "调用方改写的标题", "调用方改写的摘录"
	*row.LastUpdateAt, *row.NextAttemptAt = time.Time{}, time.Time{}
	read(now)
	after := read(midnight)
	if before.Future == 0 || after.Future != 0 || after.Due != before.Due+1 {
		t.Fatalf("北京时间跨日后未来项 %d → %d，七天到期 %d → %d", before.Future, after.Future, before.Due, after.Due)
	}
	// 最近更新使用精确时刻的闭区间，同一天也会有条目退出筛选结果。
	for _, at := range []time.Time{windowEnd, windowEnd.Add(time.Second)} {
		updated, err := svc.knowledge.Page(t.Context(), "updated", 1, n, at)
		if err != nil {
			t.Fatal(err)
		}
		want := after.Updated
		if at.After(windowEnd) {
			want--
		}
		if updated.Updated != want || updated.Total != int64(want) || len(updated.Items) != want {
			t.Fatalf("%v 最近更新汇总 %d，筛选 %d，返回 %d，预期 %d", at, updated.Updated, updated.Total, len(updated.Items), want)
		}
		for _, item := range updated.Items {
			if item.LastUpdateAt == nil || item.LastUpdateAt.Before(at.AddDate(0, 0, -30)) {
				t.Fatalf("最近更新筛选包含超期政策 %d", item.PolicyID)
			}
		}
	}

	// 仅撤销前缀授权，数据库未产生任何修订。恢复后应重新展示可核验的证据。
	at := windowEnd.Add(time.Minute)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	if off := read(at); off.Ready != 0 || off.Healthy != 0 || off.Covered != 0 {
		t.Fatal("撤销前缀授权后仍保留可核验状态")
	}
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", testPolicyURL)
	if restored := read(at); restored.Ready != after.Ready || restored.Healthy != after.Healthy {
		t.Fatal("恢复前缀授权后没有还原可核验状态")
	}

	// 增加未被政策直接引用的上级栏目。栏目待办可以独立于来源修订号变化。
	parent := model.PolicySource{
		Title:            "测试上级栏目",
		URL:              testPolicyURL + "news/",
		Directory:        true,
		DirectoryChecked: true,
		Enabled:          true,
		Revision:         1,
		IntervalHours:    source.DefaultHours,
		AttemptedAt:      &now,
		NextCheckAt:      now.Add(24 * time.Hour),
	}
	source.RecordCheck(&parent, 4, now, "栏目首轮清单", nil)
	parent.ConfirmedAt, parent.ConfirmedDigest, parent.ConfirmedMaterial = &now, parent.Digest, parent.Material
	if err := repo.AddSource(&parent); err != nil {
		t.Fatal(err)
	}
	childID := target.Evidence[0].SourceID
	if err := tx.Model(&model.PolicySource{}).Where("id = ?", childID).UpdateColumns(map[string]any{
		"parent_id":      parent.ID,
		"interval_hours": 24,
		"revision":       gorm.Expr("revision + 1"),
	}).Error; err != nil {
		t.Fatal(err)
	}
	linked := read(at)
	if linked.Healthy != after.Healthy+1 || !find(linked).Eligible {
		t.Fatal("新增上级栏目未计入健康来源或阻断了正常依据")
	}
	url := parent.URL + "notice"
	if err := repo.RecordLinks(parent.ID, false, []string{url}, at); err != nil {
		t.Fatal(err)
	}
	pending := read(at)
	if pending.Discovered != 1 || find(pending).Evidence[0].Status != "discovery" || find(pending).Token != "" {
		t.Fatal("上级栏目新增待处理公告后仍能核验下级依据")
	}
	if err := repo.CloseLinks(url, "ignore"); err != nil {
		t.Fatal(err)
	}
	if closed := read(at); !reflect.DeepEqual(closed, linked) {
		t.Fatal("处理上级公告后列表、汇总或凭证未还原")
	}

	// 仅该来源采用一天检查周期，最后成功时间来自规模样本，宽限期恰好结束时仍有效。
	child, err := repo.Source(childID)
	if err != nil {
		t.Fatal(err)
	}
	expiry := child.CheckedAt.Add(24*time.Hour + 20*time.Minute)
	if !find(read(expiry)).Eligible {
		t.Fatal("宽限期截止时刻提前失效")
	}
	expired := read(expiry.Add(time.Second))
	if expired.Healthy != linked.Healthy-1 || find(expired).Evidence[0].Status != "stale" || find(expired).Token != "" {
		t.Fatal("超过宽限期后仍显示旧证据或凭证")
	}

	// 采集器写入新原文，政策仍引用原来的短引。到达检查时刻后须按新原文重新定位。
	checked := expiry.Add(time.Minute)
	child.AttemptedAt = &checked
	child.Revision++
	source.RecordCheck(&child, 4, checked, "合成替换文档中不再包含原有短引", nil)
	if ok, err := repo.UpdateSource(&child, "attempted_at", "checked_at", "changed_at", "material", "digest", "difference", "status"); err != nil || !ok {
		t.Fatalf("写入来源新原文失败 %v", err)
	}
	if find(read(checked.Add(-time.Second))).Evidence[0].Status != "stale" {
		t.Fatal("提前采用未来的检查结果")
	}
	changed := read(checked)
	if evidence := find(changed).Evidence[0]; changed.Changed != 1 || evidence.Status != "changed" || evidence.Excerpt != "" {
		t.Fatalf("原文更新后未重新定位短引 %+v", evidence)
	}
}

// TestPolicyKnowledgeConcurrentMySQL 直接使用连接池，覆盖真实的只读事务和并发首次读取。
func TestPolicyKnowledgeConcurrentMySQL(t *testing.T) {
	db := servicetest.Open(t)
	defer repository.SetDefaultDB(nil)
	svc := New(repository.New(db).Policies)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := svc.Knowledge(ctx, "", 1, 20); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消的冷读返回 %v", err)
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			out, err := svc.Knowledge(t.Context(), "", 1, 20)
			if err != nil || out.Items == nil || int64(len(out.Items)) != min(out.Total, 20) {
				t.Errorf("并发读取返回 %d/%d 条，错误 %v", len(out.Items), out.Total, err)
			}
		})
	}
	group.Wait()
	if _, err := svc.Knowledge(ctx, "", 1, 20); !errors.Is(err, context.Canceled) {
		t.Fatalf("查询失败时仍返回热读结果 %v", err)
	}
}
