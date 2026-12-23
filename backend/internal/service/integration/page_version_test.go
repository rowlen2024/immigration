//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  文章公开版本回归
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/servicetest"
)

func TestPageProjectVersionMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	repos := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{})
	prefix := fmt.Sprintf("page-version-%d", time.Now().UnixNano())
	// 页面日期晚于项目，单看最大更新时间无法感知关联变更。
	page := model.Page{
		Title:     "文章",
		Slug:      prefix,
		Status:    "published",
		PageType:  "news",
		UpdatedAt: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	projects := []model.Project{{
		Name: "甲",
		Slug: prefix + "-a",
	}, {
		Name: "乙",
		Slug: prefix + "-b",
	}}
	if err := tx.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&projects).Error; err != nil {
		t.Fatal(err)
	}
	version := func() string {
		t.Helper()
		key := "public:page:" + page.Slug
		values, err := svc.PublicVersion.Resolve([]string{key})
		if err != nil || values[key] == "" {
			t.Fatalf("读取文章版本失败: %v, %v", values, err)
		}
		return values[key]
	}
	before := version()
	if err := repos.Project.AddNews(projects[0].ID, []uint64{page.ID}); err != nil {
		t.Fatal(err)
	}
	linked := version()
	if linked == before {
		t.Fatal("绑定项目未刷新文章版本")
	}
	if err := tx.Model(&projects[1]).Update("name", "无关项目").Error; err != nil {
		t.Fatal(err)
	}
	if version() != linked {
		t.Fatal("无关项目不应刷新文章")
	}
	if err := tx.Model(&projects[0]).UpdateColumn("name", "改名").Error; err != nil {
		t.Fatal(err)
	}
	renamed := version()
	if renamed == linked {
		t.Fatal("关联项目改名未刷新文章版本")
	}
	if err := repos.Project.RemoveNews(projects[0].ID, page.ID); err != nil {
		t.Fatal(err)
	}
	if version() != before {
		t.Fatal("解绑项目后应恢复无关联的版本")
	}
	if err := repos.Project.AddNews(projects[1].ID, []uint64{page.ID}); err != nil {
		t.Fatal(err)
	}
	if version() == renamed {
		t.Fatal("等量替换关联项目未刷新文章版本")
	}
	if err := tx.Model(&projects[1]).UpdateColumn("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if version() != before {
		t.Fatal("下架后应恢复无关联的文章版本")
	}
	if err := tx.Model(&projects[1]).UpdateColumn("status", 1).Error; err != nil {
		t.Fatal(err)
	}
	if version() == before {
		t.Fatal("重新发布后应恢复关联版本")
	}
	if err := tx.Delete(&projects[1]).Error; err != nil {
		t.Fatal(err)
	}
	if version() != before {
		t.Fatal("已删除项目不应继续影响文章版本")
	}
}
