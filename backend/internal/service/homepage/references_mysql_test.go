//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证首页评价项目名称、后台回显与关联项目的缓存版本。
//
//  Date: 2026-12-04
//  Author: mixlinker

package homepage

import (
	"encoding/json"
	"errors"

	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/publicversion"
	websettings "mygo-immigration/backend/internal/service/site"
	"mygo-immigration/backend/internal/servicetest"
)

// TestHomeSameTimeVersionMySQL 逐键覆盖同一时间戳的配置，验证公开刷新且不干扰网站设置版本。
func TestHomeSameTimeVersionMySQL(t *testing.T) {
	now := time.Date(2032, 7, 1, 8, 0, 0, 0, time.UTC)
	tx := servicetest.Open(t).Session(&gorm.Session{
		NowFunc: func() time.Time { return now },
	}).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repos := repository.New(tx)
	svc := New(repos.HomeConfig, repos.Project, repos.Case, repos.Testimonial, repos.PublicVersion)
	registry := publicversion.New(svc, websettings.New(repos.HomeConfig, repos.PublicVersion))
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
	for _, key := range Keys() {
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
	rows, err := repos.HomeConfig.FindHomeSections(Keys())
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
	tx := servicetest.Open(t).Begin()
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
	svc := New(repos.HomeConfig, &testfixture.ProjectRepo{}, &testfixture.CaseRepo{}, &testfixture.TestimonialRepo{}, repos.PublicVersion)
	// 前两个回显查询均没有命中，最后一个查询期间插入一次独立保存。
	svc.testimonialRepo = &testfixture.TestimonialRepo{
		FindByIDsFn: func([]uint64) ([]model.Testimonial, error) {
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
	svc.testimonialRepo = &testfixture.TestimonialRepo{}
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
	tx := servicetest.Open(t).Begin()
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
	svc := New(repos.HomeConfig, repos.Project, repos.Case, repos.Testimonial, repos.PublicVersion)
	deleted := DeletedFeaturedRefs{
		ProjectID:      2,
		CaseIDs:        []uint64{1, 5},
		TestimonialIDs: []uint64{8},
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
	if err := svc.CleanupFeaturedRefs(deleted); !errors.Is(err, failure) {
		t.Fatal("未向删除入口报告清理失败", err)
	}
	before, _, err := svc.readHomeSections()
	if err != nil || !slices.Equal(before.CaseShowcase.FeaturedCaseIDs, []uint64{4, 1, 5}) ||
		!slices.Equal(before.ProjectShowcase.FeaturedProjectIDs, []uint64{2, 3}) ||
		!slices.Equal(before.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{6, 8, 7}) {
		t.Fatal("级联清理部分写入", before, err)
	}
	if err := svc.CleanupFeaturedRefs(deleted); err != nil {
		t.Fatal(err)
	}
	after, _, err := svc.readHomeSections()
	if err != nil || !slices.Equal(after.CaseShowcase.FeaturedCaseIDs, []uint64{4}) ||
		!slices.Equal(after.ProjectShowcase.FeaturedProjectIDs, []uint64{3}) ||
		!slices.Equal(after.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{6, 7}) ||
		after.CaseShowcase.SectionTitle != "案例" {
		t.Fatal("级联清理后其余选择或标题被改写", after, err)
	}
	if err := svc.CleanupFeaturedRefs(deleted); err != nil || writes != 6 {
		t.Fatal("无匹配引用时仍写入区块", writes, err)
	}
}
