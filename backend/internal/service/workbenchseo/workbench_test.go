//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 工作台全站查重与分页回归
//
//  Date: 2026-12-29
//  Author: mixlinker

package workbenchseo

import (
	"fmt"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWorkbenchGlobalMySQL 验证全站查重、底稿版本和各筛选条件下的分页范围。
func TestWorkbenchGlobalMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	defer repository.SetDefaultDB(nil)
	repo := repository.New(tx)
	workbench := New(repo.Page)
	prefix := fmt.Sprintf("wb%d", time.Now().UnixNano())
	var rows []model.Page
	for i := range 25 {
		name := fmt.Sprintf("%s-%d", prefix, i)
		// 短 SEO 标题隔离精确重复和相似判定。
		p := model.Page{
			PageType:        "news",
			Title:           name,
			Slug:            name,
			Content:         "<p>底稿</p>",
			MetaTitle:       fmt.Sprintf("标题%d", i),
			MetaDescription: name,
			Status:          "published",
		}
		if i == 22 {
			p.PageType = "default"
			p.MetaTitle = rows[0].MetaTitle
		}
		if i == 23 {
			p.Status = "draft"
		}
		if err := tx.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		if i == 24 {
			if err := tx.Delete(&p).Error; err != nil {
				t.Fatal(err)
			}
		}
		rows = append(rows, p)
	}
	page := rows[0]
	extra := model.Page{
		PageType: "other",
		Status:   "published",
		Title:    fmt.Sprintf("%s #%d", prefix, page.ID),
		Slug:     prefix + "-other",
	}
	if err := tx.Create(&extra).Error; err != nil {
		t.Fatal(err)
	}
	positions, err := repo.Page.FindAuditSources([]uint64{page.ID})
	if err != nil || len(positions) != 1 {
		t.Fatal(err)
	}
	// 编辑器使用数据库读回的时区、毫秒精度和标签，不能直接使用 Create 的内存副本。
	if err := tx.First(&page, page.ID).Error; err != nil {
		t.Fatal(err)
	}
	// load 查询指定筛选条件对应的工作台结果。
	load := func(f dto.WorkbenchFilter) dto.WorkbenchResult {
		t.Helper()
		f.PerPage = 20
		if f.Query == "" {
			f.Query = prefix
		}
		r, err := workbench.Articles(t.Context(), f, dto.PublicSiteConfig{SiteName: "官网示例"})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := load(dto.WorkbenchFilter{Page: 1})
	last := load(dto.WorkbenchFilter{Page: 43})
	if first.Total != 23 || len(first.Items) != 20 || last.Page != 2 || len(last.Items) != 3 || first.Summary.All != last.Summary.All {
		t.Fatal(first.Total, last.Total, last.Page, last.Summary)
	}
	result := load(dto.WorkbenchFilter{
		Page:   45,
		Kind:   "news",
		Issues: []string{"标题重复", "标题缺失"},
	})
	if result.Total != 1 || result.Page != 1 || result.Summary.Issues["标题重复"] < 2 {
		t.Fatal(result.Total, result.Summary)
	}
	item := result.Items[0]
	if item.Source.ID != page.ID || item.Source.Position != positions[0].Position || item.Source.BaseRevision != snapshot.Page(page) || len(item.Related) != 1 || item.Related[0].Path != "/pages/"+rows[22].Slug {
		t.Fatal(item)
	}
	byID := load(dto.WorkbenchFilter{Query: fmt.Sprintf("#%d", page.ID)})
	if byID.Total != 1 || byID.Items[0].Source.ID != page.ID {
		t.Fatal(byID.Summary)
	}
	if got := load(dto.WorkbenchFilter{Kind: "page"}); got.Total != 1 || got.Items[0].Source.ID != rows[22].ID {
		t.Fatal(got.Total)
	}
	if got := load(dto.WorkbenchFilter{
		Page:    2,
		FocusID: rows[23].ID,
	}); got.Page != 1 || got.Total != 0 || len(got.Items) != 0 {
		t.Fatal(got.Total)
	}
	if err := tx.Model(&page).Update("meta_title", "修改后标题").Error; err != nil {
		t.Fatal(err)
	}
	changed := load(dto.WorkbenchFilter{FocusID: page.ID})
	if changed.Total != 1 || len(changed.Items[0].Related) > 0 {
		t.Fatal(changed.Total, changed.Summary)
	}
}
