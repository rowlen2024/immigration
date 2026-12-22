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
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
)

// TestHomeSameTimeVersionMySQL 逐键覆盖同一时间戳的配置，验证公开刷新且不干扰网站设置版本。
func TestHomeSameTimeVersionMySQL(t *testing.T) {
	now := time.Date(2032, 7, 1, 8, 0, 0, 0, time.UTC)
	tx := openServiceTestDB(t).Session(&gorm.Session{
		NowFunc: func() time.Time { return now },
	}).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	svc := newHomeConfigService(repos.HomeConfig, repos.Project, repos.Case, repos.Testimonial, repos.PublicVersion)
	registry := NewPublicVersionRegistry()
	svc.RegisterPublicVersions(registry)
	// versions 走官网使用的解析入口，确保同一内容重复查询得到稳定结果。
	versions := func() (string, string) {
		t.Helper()
		result, err := registry.Resolve([]string{"public:home", "public:site-config"})
		if err != nil {
			t.Fatal(err)
		}
		return result["public:home"], result["public:site-config"]
	}
	sections := map[string]json.RawMessage{
		"hero_slides":          json.RawMessage(`[{"title":"初版"}]`),
		"hero_trust":           json.RawMessage(`[{"label":"初版"}]`),
		"advantage_items":      json.RawMessage(`[{"title":"初版"}]`),
		"advantage_section":    json.RawMessage(`{"section_title":"初版"}`),
		"project_showcase":     json.RawMessage(`{"section_title":"初版","featured_project_ids":[]}`),
		"case_showcase":        json.RawMessage(`{"section_title":"初版","featured_case_ids":[]}`),
		"testimonial_showcase": json.RawMessage(`{"section_title":"初版","featured_testimonial_ids":[]}`),
	}
	if err := svc.Update(sections); err != nil {
		t.Fatal(err)
	}
	before, site := versions()
	for _, key := range homepage.Keys() {
		if err := svc.Update(map[string]json.RawMessage{
			key: json.RawMessage(strings.ReplaceAll(string(sections[key]), "初版", "新版")),
		}); err != nil {
			t.Fatal(err)
		}
		after, siteAfter := versions()
		repeated, _ := versions()
		if before == after || after != repeated || site != siteAfter {
			t.Fatalf("同一时间戳更新 %s 时版本异常，更新前 %s，更新后 %s", key, before, after)
		}
		before = after
	}
	rows, err := repos.HomeConfig.FindHomeSections(homepage.Keys())
	if err != nil || len(rows) != len(sections) {
		t.Fatal(len(rows), err)
	}
	for _, row := range rows {
		if !row.UpdatedAt.Equal(now) {
			t.Fatal("测试未能重现相同时间戳", row.ConfigKey, row.UpdatedAt)
		}
	}
	data, err := svc.Get()
	if err != nil || data.Version != before || data.AdvantageSection.SectionTitle != "新版" || data.HeroSlides[0].Title != "新版" {
		t.Fatal("官网未获取最新内容", data, err)
	}
}

// TestHomeReferenceRepairMySQL 模拟回显期间编辑提交，验证旧快照既不覆盖新选择也不留下部分修复。
func TestHomeReferenceRepairMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	if err := repos.HomeConfig.SaveHomeSections(map[string]json.RawMessage{
		"case_showcase":        json.RawMessage(`{"section_title":"案例","featured_case_ids":[1]}`),
		"project_showcase":     json.RawMessage(`{"featured_project_ids":[2]}`),
		"testimonial_showcase": json.RawMessage(`{"featured_testimonial_ids":[3]}`),
	}); err != nil {
		t.Fatal(err)
	}
	svc := newHomeConfigForTest(repos.HomeConfig)
	// 前两个回显查询均没有命中，最后一个查询期间插入一次独立保存。
	svc.testimonialRepo = &mockTestimonialRepo{
		findByIDsFn: func([]uint64) ([]model.Testimonial, error) {
			if err := repos.HomeConfig.SaveHomeSections(map[string]json.RawMessage{
				"project_showcase": json.RawMessage(`{"section_title":"新选择","featured_project_ids":[4]}`),
			}); err != nil {
				t.Fatal(err)
			}
			return nil, nil
		},
	}
	if data, err := svc.GetAdmin(); err == nil || data != nil {
		t.Fatal("使用过期读取覆盖了新保存", data, err)
	}
	before, _, err := svc.readHomeSections()
	if err != nil || !slices.Equal(before.ProjectShowcase.FeaturedProjectIDs, []uint64{4}) ||
		!slices.Equal(before.CaseShowcase.FeaturedCaseIDs, []uint64{1}) ||
		!slices.Equal(before.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{3}) {
		t.Fatal("旧版本修复未整批回滚", before, err)
	}
	svc.testimonialRepo = &mockTestimonialRepo{}
	if _, err := svc.GetAdmin(); err != nil {
		t.Fatal(err)
	}
	after, _, err := svc.readHomeSections()
	if err != nil || len(after.ProjectShowcase.FeaturedProjectIDs) != 0 || len(after.CaseShowcase.FeaturedCaseIDs) != 0 ||
		len(after.TestimonialShowcase.FeaturedTestimonialIDs) != 0 || after.ProjectShowcase.SectionTitle != "新选择" ||
		after.CaseShowcase.SectionTitle != "案例" {
		t.Fatal("重新读取未完成修复或丢失其他字段", after, err)
	}
}

// TestHomeCascadeCleanupMySQL 在第三个区块注入写入故障，确认事务回滚、可重试且只移除删除对象。
func TestHomeCascadeCleanupMySQL(t *testing.T) {
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	if err := repos.HomeConfig.SaveHomeSections(map[string]json.RawMessage{
		"case_showcase":        json.RawMessage(`{"section_title":"案例","featured_case_ids":[4,1,5]}`),
		"project_showcase":     json.RawMessage(`{"featured_project_ids":[2,3]}`),
		"testimonial_showcase": json.RawMessage(`{"featured_testimonial_ids":[6,8,7]}`),
	}); err != nil {
		t.Fatal(err)
	}
	svc := newHomeConfigService(repos.HomeConfig, repos.Project, repos.Case, repos.Testimonial, repos.PublicVersion)
	deleted := deletedFeaturedRefs{
		projectID:      2,
		caseIDs:        []uint64{1, 5},
		testimonialIDs: []uint64{8},
	}
	writes := 0
	failure := errors.New("模拟第三个区块写入失败")
	if err := tx.Callback().Update().Before("gorm:update").Register("test:fail_cleanup", func(q *gorm.DB) {
		if q.Statement.Table == "home_configs" {
			writes++
			if writes == 3 {
				q.AddError(failure)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer tx.Callback().Update().Remove("test:fail_cleanup")
	if err := svc.cleanupFeaturedRefs(deleted); !errors.Is(err, failure) {
		t.Fatal("未向删除入口报告清理失败", err)
	}
	before, _, err := svc.readHomeSections()
	if err != nil || !slices.Equal(before.CaseShowcase.FeaturedCaseIDs, []uint64{4, 1, 5}) ||
		!slices.Equal(before.ProjectShowcase.FeaturedProjectIDs, []uint64{2, 3}) ||
		!slices.Equal(before.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{6, 8, 7}) {
		t.Fatal("级联清理部分写入", before, err)
	}
	if err := svc.cleanupFeaturedRefs(deleted); err != nil {
		t.Fatal(err)
	}
	after, _, err := svc.readHomeSections()
	if err != nil || !slices.Equal(after.CaseShowcase.FeaturedCaseIDs, []uint64{4}) ||
		!slices.Equal(after.ProjectShowcase.FeaturedProjectIDs, []uint64{3}) ||
		!slices.Equal(after.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{6, 7}) ||
		after.CaseShowcase.SectionTitle != "案例" {
		t.Fatal("级联清理后其余选择或标题被改写", after, err)
	}
	if err := svc.cleanupFeaturedRefs(deleted); err != nil || writes != 6 {
		t.Fatal("无匹配引用时仍写入区块", writes, err)
	}
}

// TestHomeSingleDeleteMySQL 核对独立删除的提交顺序、故障返回与后续回显修复。
func TestHomeSingleDeleteMySQL(t *testing.T) {
	logging.Init("error")
	tx := openServiceTestDB(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	services := New(repos, &config.Config{})
	item := model.Testimonial{
		Content: "精选评价",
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
	if err := services.Testimonial.Delete(item.ID); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	data, _, err := services.HomeConfig.readHomeSections()
	if err != nil || !slices.Equal(data.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{item.ID}) {
		t.Fatal("删除失败丢失了精选评价", data, err)
	}
	if err := services.Case.Delete(story.ID); err != nil {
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
	if err := services.Testimonial.Delete(item.ID); err != nil {
		t.Fatal("清理失败改变了评价删除结果", err)
	}
	failCleanup = false
	data, _, err = services.HomeConfig.readHomeSections()
	if err != nil || len(data.CaseShowcase.FeaturedCaseIDs) != 0 || !slices.Equal(data.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{item.ID}) {
		t.Fatal("案例或评价引用清理结果错误", data, err)
	}
	if _, err := services.HomeConfig.GetAdmin(); err != nil {
		t.Fatal(err)
	}
	data, _, err = services.HomeConfig.readHomeSections()
	if err != nil || len(data.TestimonialShowcase.FeaturedTestimonialIDs) != 0 {
		t.Fatal("未清理删除后残留的评价引用", data, err)
	}
}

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
	svc := newHomeConfigService(repos.HomeConfig, repos.Project, repos.Case, repos.Testimonial, repos.PublicVersion)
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
