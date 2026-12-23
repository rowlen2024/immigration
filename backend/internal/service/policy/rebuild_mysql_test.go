//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策重建的数据写入与回滚测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
	sources "mygo-immigration/backend/internal/service/policy/source"
	"mygo-immigration/backend/internal/servicetest"
)

// 使用隔离库和合成数据，外层事务回滚。清单的时效测试与这里的事务测试独立。
func TestPolicyRebuildMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	repo := repos.Policies
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	put := func(v any) { t.Helper(); must(tx.Create(v).Error) }
	now := time.Now().Add(-time.Minute)
	user := model.User{
		Username:     "rb-" + uuid.NewString(),
		PasswordHash: "unused",
		Role:         "admin",
		Status:       1,
	}
	put(&user)
	old := examplePolicy()
	old.Conclusion = old.Conditions + old.Conclusion + old.Exceptions
	head := model.Policy{
		PolicyKey:      "old-" + uuid.NewString(),
		CurrentVersion: 1,
		State:          "draft",
		Draft:          &old,
		UpdatedAt:      now,
	}
	put(&head)
	put(&model.PolicyVersion{
		PolicyID:    head.ID,
		Version:     1,
		Snapshot:    old,
		PublishedAt: now,
	})
	put(&model.PolicyEvent{
		PolicyID: head.ID,
		Action:   "publish",
		Version:  1,
		EventAt:  now,
	})
	source := model.PolicySource{
		URL:         old.Sources[0].URL,
		Material:    "旧正文",
		Revision:    1,
		NextCheckAt: now,
	}
	put(&source)
	put(&model.PolicyIntake{SourceID: source.ID})
	put(&model.PolicyMaintenance{
		PolicyID: head.ID,
		Version:  1,
		Blocked:  true,
	})
	put(&model.PolicySourceCheck{
		SourceID:  source.ID,
		Status:    "baseline",
		CheckedAt: now,
	})
	put(&model.PolicySourceLink{
		SourceID: source.ID,
		URL:      "https://www.immd.gov.hk/old",
		FoundAt:  now,
	})
	put(&model.PolicyResearch{
		SourceID:    source.ID,
		Question:    "需清理的问题",
		Fingerprint: uuid.NewString(),
		UpdatedAt:   now,
	})
	page := model.Page{
		Title:    "保留标题",
		Slug:     uuid.NewString(),
		PageType: "news",
		Content:  "保留内容",
		Tags:     []string{},
	}
	put(&page)
	for i := 0; i < 2; i++ {
		put(&model.PagePolicyRef{
			PageID:      page.ID,
			PolicyID:    head.ID,
			Version:     1,
			Scope:       old.Scope,
			Quote:       "旧引文",
			SavedDigest: "旧摘要",
		})
	}
	clear := model.Page{
		Title:    "无政策主张",
		Slug:     uuid.NewString(),
		PageType: "default",
		Content:  "正文",
		Tags:     []string{},
	}
	put(&clear)
	put(&model.PagePolicyRef{
		PageID:      clear.ID,
		SavedDigest: "独立摘要",
	})
	t.Setenv("AI_POLICY_SOURCE_URLS", source.URL)
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	body := old.Sources[0].Quote
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
	item := dto.PolicyCreate{
		Key:   head.PolicyKey,
		Draft: &old,
	}
	plan := PolicyRebuild{
		preview:   envPolicySettings(),
		rows:      []dto.PolicyCreate{item},
		resources: []string{source.URL},
		citations: map[string][]domain.Source{source.URL: old.Sources},
		baselines: map[string]policySeedSnapshot{source.URL: {
			Digest:    digest,
			FetchedAt: now,
			Text:      body,
			confirmed: true,
		}},
		confirmation: "test-confirmation",
	}
	apply := func() error { return plan.Apply(ctx, repo, user.ID, plan.Confirmation()) }
	if plan.Apply(ctx, repo, user.ID, "wrong") == nil {
		t.Fatal("确认摘要未生效")
	}
	must(tx.Model(&user).Update("status", 0).Error)
	if err := apply(); err == nil || !strings.Contains(err.Error(), "审核人及其角色") {
		t.Fatal("停用用户未命中权限检查", err)
	}
	must(tx.Model(&user).Update("status", 1).Error)
	for _, code := range []string{"ai:policy", "ai:policy-publish", "ai:manage"} {
		var p model.Permission
		must(tx.Where("code=?", code).Take(&p).Error)
		deny := model.UserPermissionOverride{
			UserID:       user.ID,
			PermissionID: p.ID,
			Effect:       "deny",
		}
		put(&deny)
		if err := apply(); err == nil || !strings.Contains(err.Error(), "审核人及其角色") {
			t.Fatal("拒绝权限未生效", code, err)
		}
		must(tx.Delete(&deny).Error)
	}
	aborted := errors.New("模拟中途失败")
	if err := repo.ReplacePolicies(user.ID, func(r *repository.PolicyRepo) error {
		if _, err := r.Get(head.ID, false); !errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("旧政策尚未清理")
		}
		if _, err := r.Source(source.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("旧来源尚未清理")
		}
		if err := r.AddSource(&model.PolicySource{
			URL:         source.URL,
			Material:    "中间状态",
			NextCheckAt: now,
		}); err != nil {
			return err
		}
		temp := model.Policy{
			PolicyKey:      item.Key,
			State:          "published",
			CurrentVersion: 1,
		}
		if err := r.Save(&temp); err != nil {
			return err
		}
		if err := r.Publish(&model.PolicyVersion{
			PolicyID:    temp.ID,
			Version:     1,
			Snapshot:    old,
			PublishedAt: now,
		}); err != nil {
			return err
		}
		return aborted
	}); !errors.Is(err, aborted) {
		t.Fatalf("中途回滚失败 %v", err)
	}
	if row, err := repo.Get(head.ID, false); err != nil || row.Draft == nil {
		t.Fatal("旧草稿未回滚", err)
	}
	if row, err := repo.Source(source.ID); err != nil || row.Material != "旧正文" {
		t.Fatal("旧来源未回滚", err)
	}
	oldRefs, err := repo.ReviewRefs([]uint64{page.ID}, head.ID, 1)
	if err != nil || len(oldRefs) != 2 {
		t.Fatal("旧引用未回滚", err)
	}
	// 后台收窄授权后，旧预览不能再次启用来源，事务应完整回滚。
	settings := New(repo)
	cfg, err := settings.Settings(ctx)
	must(err)
	cfg.SourceURLs = []string{}
	cfg, err = settings.SaveSettings(ctx, user.ID, cfg)
	must(err)
	if err := apply(); err == nil || !strings.Contains(err.Error(), "监测配置不一致") {
		t.Fatal("重建授权未与后台一致", err)
	}
	if row, err := repo.Source(source.ID); err != nil || row.Material != "旧正文" {
		t.Fatal("授权变化未回滚旧来源", err)
	}
	cfg.SourceURLs = []string{source.URL}
	_, err = settings.SaveSettings(ctx, user.ID, cfg)
	must(err)
	must(apply())
	if apply() == nil {
		t.Fatal("重复重建破坏新库")
	}
	if _, err := repo.Get(head.ID, false); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("旧政策 ID 仍有效", err)
	}
	if _, err := repo.Source(source.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("旧来源 ID 仍有效", err)
	}
	var current model.Policy
	must(tx.Where("policy_key=?", item.Key).Take(&current).Error)
	if current.ID <= head.ID || current.Draft != nil || current.CurrentVersion != 1 || current.State != "published" {
		t.Fatal(current)
	}
	version, err := repo.Version(current.ID, 1)
	if err != nil || version.ReviewerID != user.ID || version.EditorID != user.ID {
		t.Fatal(version, err)
	}
	events, err := repo.Events(current.ID, 0)
	if err != nil || len(events) != 1 || events[0].ActorID != user.ID || events[0].Action != "rebuild" {
		t.Fatal(events, err)
	}
	var resource model.PolicySource
	must(tx.Where("url=?", source.URL).Take(&resource).Error)
	if resource.ID <= source.ID || !resource.Enabled || !sources.Confirmed(resource) || resource.Material != body || resource.SuccessCount != 1 || resource.ConfirmedMaterial != body {
		t.Fatal("核验基线不完整")
	}
	var check model.PolicySourceCheck
	must(tx.Where("source_id=?", resource.ID).Take(&check).Error)
	if check.Digest != digest || check.ActorID != user.ID || check.Status != "baseline" {
		t.Fatal(check)
	}
	for _, table := range []string{"ai_policy_source_links", "ai_policy_research", "ai_policy_maintenance", "ai_policy_intakes"} {
		var n int64
		must(tx.Table(table).Count(&n).Error)
		if n != 0 {
			t.Fatal("遗留记录", table, n)
		}
	}
	var saved model.Page
	must(tx.First(&saved, page.ID).Error)
	if saved.Title != page.Title || saved.Content != page.Content {
		t.Fatal("文章被改动")
	}
	refs, err := repo.ReviewRefs([]uint64{page.ID}, 0, 0)
	if err != nil || len(refs) != 1 || refs[0].PolicyID != 0 || refs[0].Version != 0 || refs[0].Quote != "" || refs[0].SavedDigest != "" || !refs[0].Stale {
		t.Fatal(refs, err)
	}
	if items := evidence.ClassifyPages(repository.PolicyReviewsQuery{Today: evidence.Day(now)}, []model.Page{saved}, refs, nil); len(items) != 1 || items[0].Status != "review" {
		t.Fatal(items)
	}
	refs, err = repo.ReviewRefs([]uint64{clear.ID}, 0, 0)
	if err != nil || len(refs) != 1 || refs[0].Stale || refs[0].SavedDigest != "独立摘要" {
		t.Fatal("无政策文章受影响", err)
	}
}
