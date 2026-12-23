//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  站点地图的资源可见性和查询回归
//
//  Date: 2026-12-23
//  Author: mixlinker

package sitemap

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/servicetest"
)

// TestSitemapResourcesMySQL 核对地图中的可见资源及错误处理。
func TestSitemapResourcesMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	repos := repository.New(tx)
	svc := New(repos.Project, repos.Page, repos.Case)
	defer repository.SetDefaultDB(nil)

	prefix := fmt.Sprintf("sm-%d", time.Now().UnixNano())
	project := model.Project{
		Name:   prefix,
		Slug:   prefix,
		Status: 1,
	}
	if err := tx.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	pages := []model.Page{
		{
			Title:     prefix,
			Slug:      prefix + "/news",
			ProjectID: &project.ID,
			Status:    "published",
		},
		{
			Title:  prefix,
			Slug:   prefix + "/draft",
			Status: "draft",
		},
		{
			Title:  prefix,
			Slug:   prefix + "/deleted",
			Status: "published",
		},
	}
	cases := []model.Case{
		{
			Name:     prefix,
			Slug:     prefix + "-pinned",
			IsPinned: true,
		},
		{
			Name:      prefix,
			Slug:      prefix + "-linked",
			ProjectID: &project.ID,
		},
	}
	if err := tx.Create(&pages).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&pages[2]).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&cases).Error; err != nil {
		t.Fatal(err)
	}

	check := func(items []model.SitemapResource, want ...string) {
		t.Helper()
		var got []string
		for _, item := range items {
			if !strings.HasPrefix(item.Slug, prefix) {
				continue
			}
			if item.CreatedAt == nil || item.UpdatedAt == nil || item.CreatedAt.IsZero() || item.UpdatedAt.IsZero() {
				t.Errorf("missing sitemap dates for %s", item.Slug)
			}
			got = append(got, item.Slug)
		}
		if !slices.Equal(got, want) {
			t.Errorf("got sitemap slugs %v, want %v", got, want)
		}
	}
	for _, status := range []int8{1, 0, 1} {
		if err := tx.Model(&project).UpdateColumn("status", status).Error; err != nil {
			t.Fatal(err)
		}
		resources, err := svc.Resources()
		if err != nil {
			t.Fatal(err)
		}
		// 文章独立发布，只有绑定项目的案例跟随项目上下架。
		check(resources.Pages, pages[0].Slug)
		if status == 1 {
			check(resources.Projects, project.Slug)
			check(resources.Cases, cases[0].Slug, cases[1].Slug)
		} else {
			check(resources.Projects)
			check(resources.Cases, cases[0].Slug)
		}
	}
}
