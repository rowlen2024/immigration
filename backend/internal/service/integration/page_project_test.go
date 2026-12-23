//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  文章关联与项目版本集成验证
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service"
	pagesvc "mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/servicetest"
)

func TestAdminPageProjectsMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	repos := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{})
	prefix := fmt.Sprintf("news-projects-%d", time.Now().UnixNano())
	projects := []model.Project{
		{
			Slug:      prefix + "-a",
			Name:      prefix + "-a",
			SortOrder: 9,
			IsPinned:  true,
		},
		{
			Slug: prefix + "-b",
			Name: prefix + "-b",
		},
		{
			Slug: prefix + "-c",
			Name: prefix + "-c",
		},
		{
			Slug: prefix + "-d",
			Name: prefix + "-d",
		},
	}
	if err := tx.Create(&projects).Error; err != nil {
		t.Fatal(err)
	}
	a, draft, c, removed := projects[0], projects[1], projects[2], projects[3]
	if err := tx.Model(&draft).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&removed).Error; err != nil {
		t.Fatal(err)
	}
	pages := []model.Page{
		{
			Slug:      prefix + "-news",
			Title:     "新闻",
			PageType:  "news",
			Status:    "published",
			ProjectID: &c.ID,
		},
		{
			Slug:     prefix + "-draft",
			Title:    "草稿新闻",
			PageType: "news",
			Status:   "draft",
		},
		{
			Slug:     prefix + "-normal",
			Title:    "普通页面",
			PageType: "default",
		},
		{
			Slug:     prefix + "-deleted",
			Title:    "已删除",
			PageType: "news",
		},
	}
	if err := tx.Create(&pages).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&pages[3]).Error; err != nil {
		t.Fatal(err)
	}
	page := pages[0]
	query := dto.PageProjectListRequest{
		Page:    1,
		PerPage: 1,
		Name:    prefix,
		Linked:  true,
	}
	check := func(total int64, want uint64, status int8) {
		t.Helper()
		rows, count, err := svc.Page.ListProjects(page.ID, query)
		if err != nil || count != total || (want == 0 && len(rows) != 0) ||
			(want != 0 && (len(rows) != 1 || rows[0].ID != want || rows[0].Status != status)) {
			t.Fatalf("query %+v: got %v of %d, err %v", query, rows, count, err)
		}
	}
	check(0, 0, 0)
	for _, invalid := range []model.Page{pages[2], pages[3]} {
		if _, _, err := svc.Page.ListProjects(invalid.ID, query); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("expected unavailable news, got %v", err)
		}
		if err := svc.Page.AddProjects(invalid.ID, []uint64{a.ID}); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("unexpected write to unavailable news: %v", err)
		}
	}
	if err := svc.Page.AddProjects(pages[1].ID, []uint64{a.ID}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Page.AddProjects(page.ID, []uint64{a.ID, removed.ID}); !errors.Is(err, pagesvc.ErrInvalidPageProjects) {
		t.Fatalf("deleted project: %v", err)
	}
	check(0, 0, 0)
	if err := svc.Page.AddProjects(page.ID, []uint64{draft.ID}); err != nil {
		t.Fatal(err)
	}
	check(1, draft.ID, 0)
	keys := []string{"public:page:" + page.Slug, "public:project:" + a.Slug}
	before, err := svc.PublicVersion.Resolve(keys)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := svc.Page.AddProjects(page.ID, []uint64{a.ID, a.ID}); err != nil {
			t.Fatal(err)
		}
	}
	after, err := svc.PublicVersion.Resolve(keys)
	if err != nil || before[keys[0]] == after[keys[0]] || before[keys[1]] == after[keys[1]] {
		t.Fatalf("news or project version unchanged: %v -> %v, %v", before, after, err)
	}
	check(2, a.ID, 1)
	query.Page = 2
	check(2, draft.ID, 0)
	query.Page, query.Linked = 1, false
	check(1, c.ID, 1)
	query.Name = prefix + "-a"
	check(0, 0, 0)
	public, err := svc.Page.GetBySlug(page.Slug)
	if err != nil || len(public.Projects) != 1 || public.Projects[0].ID != a.ID ||
		public.ProjectID == nil || *public.ProjectID != c.ID {
		t.Fatalf("public projects or legacy project_id changed: %v, %v", public, err)
	}

	// 在 INSERT 执行后模拟错误，确认整个批次回滚且已有关系仍保留。
	failure := errors.New("simulated link failure")
	const callback = "test:fail_news_link"
	if err := tx.Callback().Create().After("gorm:create").Register(callback, func(db *gorm.DB) {
		if db.Statement.Table == "project_news" {
			db.AddError(failure)
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer tx.Callback().Create().Remove(callback)
	if err := svc.Page.AddProjects(page.ID, []uint64{a.ID, c.ID}); !errors.Is(err, failure) {
		t.Fatalf("expected write failure: %v", err)
	}
	query.Name, query.Linked = prefix, true
	check(2, a.ID, 1)
}
