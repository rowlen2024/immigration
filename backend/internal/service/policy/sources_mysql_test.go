//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  来源登记、监测、重试及并发控制集成测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/aitest"
	"mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// 由独立 MySQL 测试套件运行，所有来源检查使用内存材料。
func TestPolicyMonitorMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "false")
	ctx := t.Context()
	repo := repository.New(tx).Policies
	s := New(repo)
	in := dto.PolicySourceEdit{
		Title:         "登记示例",
		URL:           testPolicyURL,
		IntervalHours: 24,
		Enabled:       true,
	}
	item, err := s.SaveSource(ctx, 9, 0, in)
	if err != nil || item.Revision != 1 || item.Monitoring {
		t.Fatal(item, err)
	}
	_, err = s.SaveSource(ctx, 9, 0, in)
	aitest.RequireCode(t, err, 409)
	list, err := s.Sources(ctx, 1, 20)
	if err != nil || list.Total != 1 || len(list.Items) != 1 || list.Items[0].URL != testPolicyURL {
		t.Fatal(list, err)
	}
	hits := 0
	fetch := func(context.Context, string) (string, error) {
		hits++
		return "示例材料。", nil
	}
	_, err = s.checkSource(ctx, 0, item.ID, 1, fetch)
	aitest.RequireCode(t, err, 409)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	if time.Until(item.NextCheckAt) < source.CheckGap-time.Second || time.Until(item.NextCheckAt) > 24*time.Hour {
		t.Fatal("首次检查未错峰", item.NextCheckAt)
	}
	_, err = s.checkSource(ctx, 0, item.ID, 1, fetch)
	aitest.RequireCode(t, err, 409)
	if err := tx.Model(&model.PolicySource{}).Where("id=?", item.ID).Update("next_check_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	item, err = s.checkSource(ctx, 0, item.ID, 1, fetch)
	if err != nil || item.Status != "baseline" || item.Revision != 3 || !item.Monitoring {
		t.Fatal(item, err)
	}
	_, err = s.checkSource(ctx, 9, item.ID, 1, fetch)
	aitest.RequireCode(t, err, 409)
	_, err = s.checkSource(ctx, 9, item.ID, 3, fetch)
	aitest.RequireCode(t, err, 429)
	if hits != 1 {
		t.Fatalf("重复检查 %d", hits)
	}
	in.Revision = 3
	in.Enabled = false
	item, err = s.SaveSource(ctx, 9, item.ID, in)
	if err != nil || item.Enabled || item.Monitoring || item.Revision != 4 {
		t.Fatal(item, err)
	}
	_, err = s.SaveSource(ctx, 9, item.ID, in)
	aitest.RequireCode(t, err, 409)
	if err := tx.Model(&model.PolicySource{}).Where("id=?", item.ID).Update("attempted_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	_, err = s.checkSource(ctx, 9, item.ID, item.Revision, func(context.Context, string) (string, error) {
		in.Revision = 5
		in.Title = "检查期间已修改"
		if _, err := s.SaveSource(ctx, 9, item.ID, in); err != nil {
			t.Fatal(err)
		}
		return "迟到结果。", nil
	})
	aitest.RequireCode(t, err, 409)
	saved, err := repo.Source(item.ID)
	if err != nil || saved.Title != in.Title || saved.Material != "示例材料。" {
		t.Fatal(saved, err)
	}
	var events []model.PolicySourceCheck
	if err := tx.Where("source_id=?", item.ID).Find(&events).Error; err != nil || len(events) != 1 || events[0].ActorID != 0 {
		t.Fatal(events, err)
	}
}

func TestPolicyPageReviewsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	ctx := t.Context()
	repo := repository.New(tx).Policies
	s := New(repo)
	base := examplePolicy()
	base.Program = "示例计划" + uuid.NewString()[:6]
	head := model.Policy{
		PolicyKey:      "test-" + uuid.NewString(),
		Title:          base.Title,
		CurrentVersion: 2,
		State:          "published",
		UpdatedAt:      time.Now(),
	}
	if err := repo.Save(&head); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		v := base
		if i == 2 {
			v.ValidFrom = "2024-01-01"
			v.Conclusion = "修订后的结论"
		}
		row := writingVersion(uint64(i), v).PolicyVersion
		row.PolicyID = head.ID
		if err := repo.Publish(&row); err != nil {
			t.Fatal(err)
		}
	}
	want := map[uint64]string{}
	ids := map[string]uint64{}
	for _, status := range []string{"revise", "review", "historical", "unchanged", "untracked", "ordinary", "deleted"} {
		p := model.Page{
			Title:    status,
			Content:  "公开正文。",
			Slug:     uuid.NewString(),
			PageType: "default",
			Tags:     []string{},
			Status:   "published",
		}
		// 草稿仍须出现在原清单中，限定已发布后才从统计和分页中排除。
		if status == "revise" {
			p.Status = "draft"
		}
		if err := tx.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		ids[status] = p.ID
		ref := model.PagePolicyRef{
			PageID:      p.ID,
			PolicyID:    head.ID,
			Version:     1,
			Scope:       base.Scope,
			Quote:       base.Program,
			SavedDigest: fmt.Sprintf("%x", p.ReviewDigest()),
		}
		switch status {
		case "review":
			ref.Stale = true
		case "historical":
			ref.Historical = true
			ref.EventDate = "2023-01-01"
		case "unchanged":
			ref.Version = 2
		case "ordinary":
			ref.PolicyID = 0
			ref.Version = 0
		case "deleted":
			if err := tx.Delete(&p).Error; err != nil {
				t.Fatal(err)
			}
		case "untracked":
			continue
		}
		if status != "deleted" && status != "ordinary" {
			want[p.ID] = status
		}
		if err := tx.Create(&ref).Error; err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.ReviewPages(ctx, head.ID, 0, dto.PolicyReviewFilter{}, 1, 20)
	if err != nil || all.Total != 4 || len(all.Items) != 4 {
		t.Fatal(all, err)
	}
	for _, item := range all.Items {
		if item.Status != want[item.PageID] {
			t.Error(item)
		}
	}
	bound, err := s.ReviewPages(ctx, head.ID, 1, dto.PolicyReviewFilter{}, 2, 2)
	if err != nil || bound.Total != 3 || len(bound.Items) != 1 || bound.Items[0].Version != 1 {
		t.Fatal(bound, err)
	}
	for _, status := range []string{"revise", "review", "untracked"} {
		list, err := s.ReviewPages(ctx, 0, 0, dto.PolicyReviewFilter{Status: status}, 1, 100)
		if err != nil || list.Total < 1 {
			t.Fatalf("%s: %v %v", status, list, err)
		}
		found := false
		for _, it := range list.Items {
			if it.Status != status || it.Title == "ordinary" || it.Title == "deleted" {
				t.Fatal(it)
			}
			if it.Title == status {
				found = true
			}
		}
		if !found {
			t.Fatalf("缺少 %s 条目", status)
		}
	}
	first, err := s.ReviewPages(ctx, 0, 0, dto.PolicyReviewFilter{}, 1, 1)
	if err != nil || first.Total < 3 || len(first.Items) != 1 {
		t.Fatal(first, err)
	}
	next, err := s.ReviewPages(ctx, 0, 0, dto.PolicyReviewFilter{}, 2, 1)
	if err != nil || next.Total != first.Total || len(next.Items) != 1 || next.Items[0].PageID == first.Items[0].PageID {
		t.Fatal(next, err)
	}
	filter := dto.PolicyReviewFilter{
		IDs:       []uint64{ids["untracked"], ids["review"], ids["deleted"], ids["revise"], ids["ordinary"]},
		Published: true,
	}
	// 先给出已引用的待核稿，再给出未建立记录的稿件，不受编号输入顺序影响。
	for i, status := range []string{"review", "untracked"} {
		part, err := s.ReviewPages(ctx, 0, 0, filter, i+1, 1)
		if err != nil || part.Total != 2 || len(part.Items) != 1 || part.Items[0].PageID != ids[status] {
			t.Fatalf("已发布清单第 %d 页范围错误，得到 %+v，错误 %v", i+1, part, err)
		}
	}
	filter.IDs = []uint64{ids["untracked"]}
	filter.Status = "review"
	none, err := s.ReviewPages(ctx, 0, 0, filter, 1, 20)
	if err != nil || none.Total != 0 || len(none.Items) != 0 {
		t.Fatal("指定编号后意外返回其他文章", none, err)
	}
	filter.IDs = []uint64{ids["review"]}
	filter.Status = "untracked"
	none, err = s.ReviewPages(ctx, 0, 0, filter, 1, 20)
	if err != nil || none.Total != 0 || len(none.Items) != 0 {
		t.Fatal("未建记录统计超出指定编号范围", none, err)
	}
}
