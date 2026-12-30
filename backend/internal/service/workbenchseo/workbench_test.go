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
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/project"
	"mygo-immigration/backend/internal/service/site"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
)

// TestWorkbenchGlobalMySQL 验证全站查重、底稿版本和各筛选条件下的分页范围。
func TestWorkbenchGlobalMySQL(t *testing.T) {
	tx := servicetest.Open(t).Begin()
	defer tx.Rollback()
	repo := repository.New(tx)
	home := homepage.New(repo.HomeConfig, repo.Project, repo.Case, repo.Testimonial, repo.PublicVersion)
	workbench := New(repo, project.New(project.NewDependencies(repo, home)), site.New(repo.HomeConfig, repo.PublicVersion), nil)
	perms := []string{"pages:read", "pages:write", "ai:seo"}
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
	// 编辑器使用数据库读回的时区、毫秒精度和标签，不能直接使用 Create 的内存副本。
	if err := tx.First(&page, page.ID).Error; err != nil {
		t.Fatal(err)
	}
	// load 查询指定筛选条件对应的工作台结果。
	load := func(f dto.WorkbenchCheckFilter) dto.WorkbenchCheckResult {
		t.Helper()
		f.PerPage = 20
		f.Page = max(1, f.Page)
		if f.Query == "" {
			f.Query = prefix
		}
		r, err := workbench.Check(t.Context(), 1, perms, f, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := load(dto.WorkbenchCheckFilter{Page: 1})
	last := load(dto.WorkbenchCheckFilter{Page: 43})
	if first.Total != 23 || len(first.Items) != 20 || last.Page != 2 || len(last.Items) != 3 || first.Summary.All != last.Summary.All {
		t.Fatal(first.Total, last.Total, last.Page, last.Summary)
	}
	result := load(dto.WorkbenchCheckFilter{
		Page:   45,
		Kinds:  []string{"news"},
		Issues: []string{"标题重复", "标题缺失"},
	})
	if result.Total != 1 || result.Page != 1 || result.Summary.Issues["标题重复"] < 2 {
		t.Fatal(result.Total, result.Summary)
	}
	item := result.Items[0]
	if item.ID != page.ID || len(item.Related) != 1 || item.Related[0].Path != "/pages/"+rows[22].Slug {
		t.Fatal(item)
	}
	ref := dto.WorkbenchRef{
		Kind:     item.Kind,
		ID:       item.ID,
		Revision: item.Revision,
	}
	wrong := ref
	wrong.Kind = "page"
	drafts, err := workbench.Drafts(t.Context(), []dto.WorkbenchRef{wrong, ref}, perms)
	if err != nil || len(drafts) != 1 || drafts[0].BaseRevision != snapshot.Page(page) || drafts[0].Content != page.Content {
		t.Fatal(drafts, err)
	}
	ref.BaseRevision = drafts[0].BaseRevision
	if _, err := workbench.Editor(t.Context(), ref, perms); err != nil {
		t.Fatal(err)
	}
	// 模拟同一时间戳内仅正文变更，展示投影未变仍不能采用旧预览。
	if err := tx.Model(&page).UpdateColumn("content", "新正文").Error; err != nil {
		t.Fatal(err)
	}
	if drafts, err := workbench.Drafts(t.Context(), []dto.WorkbenchRef{ref}, perms); err != nil || len(drafts) != 0 {
		t.Fatal(drafts, err)
	}
	if _, err := workbench.Editor(t.Context(), ref, perms); err != ai.ErrConflict {
		t.Fatal(err)
	}
	byID := load(dto.WorkbenchCheckFilter{Query: fmt.Sprintf("#%d", page.ID)})
	if byID.Total != 1 || byID.Items[0].ID != page.ID {
		t.Fatal(byID.Summary)
	}
	if got := load(dto.WorkbenchCheckFilter{Kinds: []string{"page"}}); got.Total != 1 || got.Items[0].ID != rows[22].ID {
		t.Fatal(got.Total)
	}
	if got := load(dto.WorkbenchCheckFilter{
		Page:    2,
		FocusID: rows[23].ID,
	}); got.Page != 1 || got.Total != 0 || len(got.Items) != 0 {
		t.Fatal(got.Total)
	}
	if err := tx.Model(&page).Update("meta_title", "修改后标题").Error; err != nil {
		t.Fatal(err)
	}
	changed := load(dto.WorkbenchCheckFilter{FocusID: page.ID})
	if changed.Total != 1 || len(changed.Items[0].Related) > 0 {
		t.Fatal(changed.Total, changed.Summary)
	}
}
