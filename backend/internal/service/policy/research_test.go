//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策待补资料与原文匹配测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/servicetest"
)

// TestPolicyResearchMySQL 核对历史待补列表的来源时效、关闭和知识库统计。
func TestPolicyResearchMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx).Policies
	svc := New(repo)
	ctx := t.Context()
	now := time.Now().UTC().Add(-time.Minute)
	src := model.PolicySource{
		URL:           testPolicyURL + "research-proof",
		Enabled:       true,
		Revision:      1,
		Title:         "公开指引",
		IntervalHours: 24,
		AttemptedAt:   &now,
		CheckedAt:     &now,
		NextCheckAt:   now,
		Material:      "延期申请应当提交证明。",
		Status:        "baseline",
	}
	t.Setenv("AI_POLICY_SOURCE_URLS", src.URL)
	if err := repo.AddSource(&src); err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&model.PolicyResearch{
		SourceID:       src.ID,
		SourceRevision: src.Revision,
		Excerpt:        src.Material,
		Fingerprint:    uuid.NewString(),
		Question:       "申请 · 延期",
		Occurrences:    2,
		UpdatedAt:      now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	list, err := svc.Research(ctx, 1, 20)
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("待补队列长度 %d %v", len(list.Items), err)
	}
	if board, err := svc.Knowledge(ctx, "", 1, 20); err != nil || int64(board.Missing) != list.Total {
		t.Fatalf("缺证汇总 %d 与队列总数 %d 不符，错误 %v", board.Missing, list.Total, err)
	}
	got := list.Items[0]
	if got.SourceID != src.ID || got.SourceTitle != src.Title || got.Excerpt != src.Material || got.Occurrences != 2 {
		t.Fatal("没有正确关联核验材料", got)
	}
	stale := now.Add(-30 * 24 * time.Hour)
	if err := tx.Model(&src).Updates(map[string]any{
		"attempted_at": stale,
		"checked_at":   stale,
	}).Error; err != nil {
		t.Fatal(err)
	}
	list, err = svc.Research(ctx, 1, 20)
	if err != nil || len(list.Items) != 1 || list.Items[0].Excerpt != "" || list.Items[0].SourceID != 0 {
		t.Fatal("失效材料仍可供提取", err)
	}
	if err := svc.ResolveResearch(ctx, got.ID, got.Occurrences); err != nil {
		t.Fatal(err)
	}
	list, err = svc.Research(ctx, 1, 20)
	if err != nil || list.Total != 0 {
		t.Fatal("旧待办被重新打开", err)
	}
	if board, err := svc.Knowledge(ctx, "", 1, 20); err != nil || board.Missing != 0 {
		t.Fatalf("已解决的缺证仍被统计，数量 %d，错误 %v", board.Missing, err)
	}
}
