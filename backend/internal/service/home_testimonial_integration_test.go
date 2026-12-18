//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证首页评价项目名称、后台回显与关联项目的缓存版本。
//
//  Date: 2026-12-04
//  Author: mixlinker

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// TestHomeFeaturedTestimonialsMySQL 验证前后台评价明细、配置顺序及项目改名后的缓存版本。
func TestHomeFeaturedTestimonialsMySQL(t *testing.T) {
	db := openServiceTestDB(t)
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })
	// 使用晚于普通业务数据的时间，确保版本变化明确来自本次项目更新。
	baseTime := time.Date(2099, time.January, 1, 0, 0, 0, 0, time.UTC)
	project := model.Project{
		Name:      "评价关联项目",
		Slug:      fmt.Sprintf("testimonial_home_%d", time.Now().UnixNano()),
		UpdatedAt: baseTime,
	}
	if err := tx.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	items := []model.Testimonial{
		{
			ProjectID: &project.ID,
			Nickname:  "项目客户",
			Rating:    5,
			Content:   "项目评价",
		},
		{
			Nickname: "独立评价客户",
			Rating:   5,
			Content:  "未关联项目的评价",
		},
	}
	if err := tx.Create(&items).Error; err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(TestimonialShowcaseConfig{
		SectionTitle:           "精选评价",
		FeaturedTestimonialIDs: []uint64{items[1].ID, items[0].ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	config := model.HomeConfig{
		ConfigKey:   "testimonial_showcase",
		ConfigValue: raw,
	}
	if err := tx.Where("config_key = ?", config.ConfigKey).Assign("config_value", raw).FirstOrCreate(&config).Error; err != nil {
		t.Fatal(err)
	}
	repos := repository.New(tx)
	// New 会注册包级事务连接，结束后恢复其他单元测试的未初始化状态。
	t.Cleanup(func() { repository.SetDefaultDB(nil) })
	svc := &HomeConfigService{
		repo:            repos.HomeConfig,
		projectRepo:     repos.Project,
		caseRepo:        repos.Case,
		testimonialRepo: repos.Testimonial,
		versionRepo:     repos.PublicVersion,
	}
	for _, read := range []func() (*HomeConfigData, error){svc.GetAdmin, svc.Get} {
		data, err := read()
		if err != nil {
			t.Fatal(err)
		}
		got := data.TestimonialShowcase.FeaturedTestimonials
		if len(got) != 2 || got[0].ID != items[1].ID || got[1].ID != items[0].ID {
			t.Fatalf("评价未保持配置顺序: %#v", got)
		}
		if got[0].ProjectName != "" || got[1].ProjectName != project.Name {
			t.Fatalf("项目名称回显不正确: %#v", got)
		}
	}
	before, err := svc.publicHomeVersion("")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&project).Updates(map[string]interface{}{
		"name":       "已更新的项目名称",
		"updated_at": baseTime.Add(time.Hour),
	}).Error; err != nil {
		t.Fatal(err)
	}
	after, err := svc.publicHomeVersion("")
	if err != nil {
		t.Fatal(err)
	}
	if after.String() == before.String() {
		t.Fatal("关联项目更新后首页缓存版本未变化")
	}
	data, err := svc.GetAdmin()
	if err != nil || data.TestimonialShowcase.FeaturedTestimonials[1].ProjectName != "已更新的项目名称" {
		t.Fatalf("项目改名后回显未更新: data=%#v err=%v", data, err)
	}

	// 只改发布状态，不更新 updated_at，验证轮播、导航和评价按实际发布状态刷新。
	nav := model.Navigation{Label: project.Name, ProjectID: &project.ID, LinkType: "project", DisplayPosition: "both"}
	if err := tx.Create(&nav).Error; err != nil {
		t.Fatal(err)
	}
	navSvc := &NavService{repo: repos.Nav, projectRepo: repos.Project, pageRepo: repos.Page, categoryRepo: repos.ProjectCategory, versionRepo: repos.PublicVersion}
	reg := NewPublicVersionRegistry()
	navSvc.RegisterPublicVersions(reg)
	svc.RegisterPublicVersions(reg)
	if err := svc.Update(map[string]json.RawMessage{
		"hero_slides": json.RawMessage(fmt.Sprintf(`[{"project_slug":%q}]`, project.Slug)),
	}); err != nil {
		t.Fatal(err)
	}
	keys := []string{"public:home", "public:navigation:header", "public:navigation:footer"}
	versions, err := reg.Resolve(keys)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int8{0, 1} {
		if err := tx.Model(&project).UpdateColumn("status", status).Error; err != nil {
			t.Fatal(err)
		}
		next, err := reg.Resolve(keys)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range keys {
			if next[key] == versions[key] {
				t.Fatalf("项目状态变更至 %d 未刷新 %s", status, key)
			}
		}
		versions = next
		tree, err := navSvc.GetTree("header")
		if err != nil || slices.ContainsFunc(tree, func(n model.Navigation) bool { return n.ID == nav.ID }) != (status == 1) {
			t.Fatalf("项目状态 %d 与公开导航不符: %v", status, err)
		}
		home, err := svc.Get()
		if err != nil || len(home.HeroSlides) != int(status) ||
			len(home.TestimonialShowcase.FeaturedTestimonials) != 1+int(status) ||
			home.TestimonialShowcase.FeaturedTestimonials[0].ID != items[1].ID {
			t.Fatalf("项目状态 %d 与公开轮播或评价不符: %v", status, err)
		}
		admin, err := svc.GetAdmin()
		if err != nil || len(admin.HeroSlides) != 1 || len(admin.TestimonialShowcase.FeaturedTestimonials) != 2 {
			t.Fatalf("后台配置不应随项目状态变化: %v", err)
		}
	}
	lookupError := errors.New("项目读取失败")
	svc.projectRepo = &mockProjectRepo{
		findByIDsLightFn: func([]uint64) ([]model.Project, error) {
			return nil, lookupError
		},
	}
	if _, err := svc.GetAdmin(); !errors.Is(err, lookupError) {
		t.Fatalf("项目读取失败不应被静默忽略: %v", err)
	}
}
