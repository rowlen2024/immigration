//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证首页评价项目名称、后台回显与关联项目的缓存版本。
//
//  Date: 2026-12-04
//  Author: mixlinker

package integration

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"testing"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/navigation"
	"mygo-immigration/backend/internal/service/publicversion"
	"mygo-immigration/backend/internal/servicetest"
)

// TestHomeSingleDeleteMySQL 核对独立删除的提交顺序、故障返回与后续回显修复。
func TestHomeSingleDeleteMySQL(t *testing.T) {
	logging.Init("error")
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	services := service.New(repos, &config.Config{})
	project := model.Project{
		Name: "精选评价项目",
		Slug: fmt.Sprintf("home-cleanup-project-%d", time.Now().UnixNano()),
	}
	if err := tx.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	item := model.Testimonial{
		ProjectID: &project.ID,
		Content:   "精选评价",
	}
	if err := tx.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	story := model.Case{
		Slug: fmt.Sprintf("home-cleanup-%d", time.Now().UnixNano()),
	}
	if err := tx.Create(&story).Error; err != nil {
		t.Fatal(err)
	}
	if err := services.HomeConfig.Update(map[string]json.RawMessage{
		"testimonial_showcase": json.RawMessage(fmt.Sprintf(`{"featured_testimonial_ids":[%d]}`, item.ID)),
		"case_showcase":        json.RawMessage(fmt.Sprintf(`{"featured_case_ids":[%d]}`, story.ID)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := services.Testimonial.Delete(project.ID+1, item.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("不应删除其他项目的评价", err)
	}
	if err := services.Case.Delete(&project.ID, story.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("不应从项目下删除未关联项目的案例", err)
	}
	data, err := readFeatured(repos.HomeConfig)
	if err != nil || !slices.Equal(data.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{item.ID}) || !slices.Equal(data.CaseShowcase.FeaturedCaseIDs, []uint64{story.ID}) {
		t.Fatal("跨项目删除误清理了首页精选", data, err)
	}
	failure := errors.New("模拟评价删除失败")
	failDelete := true
	if err := tx.Callback().Delete().Before("gorm:delete").Register("test:fail_testimonial", func(q *gorm.DB) {
		if failDelete && q.Statement.Table == "testimonials" {
			q.AddError(failure)
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer tx.Callback().Delete().Remove("test:fail_testimonial")
	if err := services.Testimonial.Delete(project.ID, item.ID); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	data, err = readFeatured(repos.HomeConfig)
	if err != nil || !slices.Equal(data.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{item.ID}) {
		t.Fatal("删除失败丢失了精选评价", data, err)
	}
	if err := services.Case.Delete(nil, story.ID); err != nil {
		t.Fatal(err)
	}
	failDelete = false
	failCleanup := true
	if err := tx.Callback().Update().Before("gorm:update").Register("test:fail_single_cleanup", func(q *gorm.DB) {
		if failCleanup && q.Statement.Table == "home_configs" {
			q.AddError(errors.New("模拟清理失败"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer tx.Callback().Update().Remove("test:fail_single_cleanup")
	if err := services.Testimonial.Delete(project.ID, item.ID); err != nil {
		t.Fatal("清理失败改变了评价删除结果", err)
	}
	failCleanup = false
	data, err = readFeatured(repos.HomeConfig)
	if err != nil || len(data.CaseShowcase.FeaturedCaseIDs) != 0 || !slices.Equal(data.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{item.ID}) {
		t.Fatal("案例或评价引用清理结果错误", data, err)
	}
	if _, err := services.HomeConfig.GetAdmin(); err != nil {
		t.Fatal(err)
	}
	data, err = readFeatured(repos.HomeConfig)
	if err != nil || len(data.TestimonialShowcase.FeaturedTestimonialIDs) != 0 {
		t.Fatal("未清理删除后残留的评价引用", data, err)
	}
}

// TestHomeFeaturedTestimonialsMySQL 验证前后台评价明细、配置顺序及项目改名后的缓存版本。
func TestHomeFeaturedTestimonialsMySQL(t *testing.T) {
	db := servicetest.Open(t)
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
	raw, err := json.Marshal(homepage.TestimonialShowcaseConfig{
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
	svc := homepage.New(repos.HomeConfig, repos.Project, repos.Case, repos.Testimonial, repos.PublicVersion)
	for _, read := range []func() (*homepage.HomeConfigData, error){svc.GetAdmin, svc.Get} {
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
	reg := publicversion.New(svc)
	before, err := reg.Resolve([]string{"public:home"})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Model(&project).Updates(map[string]interface{}{
		"name":       "已更新的项目名称",
		"updated_at": baseTime.Add(time.Hour),
	}).Error; err != nil {
		t.Fatal(err)
	}
	after, err := reg.Resolve([]string{"public:home"})
	if err != nil {
		t.Fatal(err)
	}
	if after["public:home"] == before["public:home"] {
		t.Fatal("关联项目更新后首页缓存版本未变化")
	}
	data, err := svc.GetAdmin()
	if err != nil || data.TestimonialShowcase.FeaturedTestimonials[1].ProjectName != "已更新的项目名称" {
		t.Fatalf("项目改名后回显未更新: data=%#v err=%v", data, err)
	}

	// 只改发布状态，不更新 updated_at，验证轮播、导航和评价按实际发布状态刷新。
	nav := model.Navigation{
		Label:           project.Name,
		ProjectID:       &project.ID,
		LinkType:        "project",
		DisplayPosition: "both",
	}
	if err := tx.Create(&nav).Error; err != nil {
		t.Fatal(err)
	}
	navSvc := navigation.New(repos.Nav, repos.Project, repos.Page, repos.ProjectCategory, repos.PublicVersion)
	reg = publicversion.New()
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
	svc = homepage.New(repos.HomeConfig, &testfixture.ProjectRepo{
		FindByIDsLightFn: func([]uint64) ([]model.Project, error) {
			return nil, lookupError
		},
	}, repos.Case, repos.Testimonial, repos.PublicVersion)
	if _, err := svc.GetAdmin(); !errors.Is(err, lookupError) {
		t.Fatalf("项目读取失败不应被静默忽略: %v", err)
	}
}

// readFeatured 直接读取存储的精选编号，避免后台回显自动修复数据而掩盖删除流程的错误。
func readFeatured(repo repository.HomeConfigRepository) (homepage.HomeConfigData, error) {
	var result homepage.HomeConfigData
	rows, err := repo.FindHomeSections([]string{"project_showcase", "case_showcase", "testimonial_showcase"})
	if err != nil {
		return result, err
	}
	for _, row := range rows {
		var target any
		switch row.ConfigKey {
		case "project_showcase":
			target = &result.ProjectShowcase
		case "case_showcase":
			target = &result.CaseShowcase
		case "testimonial_showcase":
			target = &result.TestimonialShowcase
		}
		if err := json.Unmarshal(row.ConfigValue, target); err != nil {
			return result, err
		}
	}
	return result, nil
}
