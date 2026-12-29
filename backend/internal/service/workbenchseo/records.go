//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 工作台底稿复验与编辑器按编号交接
//
//  Date: 2026-12-29
//  Author: mixlinker

package workbenchseo

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/snapshot"
)

// record 保留一次查询的原稿，按用途选择编辑器或预览字段。
type record struct {
	// source 与全站检查使用相同的投影。
	source repository.WorkbenchSource
	// base 是完整编辑底稿的版本。
	base string
	// article 仅用于页面和新闻。
	article *model.Page
	// category 仅用于类目。
	category *model.ProjectCategory
}

// articleSource 还原列表的检查输入，明确配置描述时正文只参与完整底稿版本。
func articleSource(p *model.Page) repository.WorkbenchSource {
	kind := "page"
	if p.PageType == "news" {
		kind = "news"
	}
	src := repository.WorkbenchSource{
		WorkbenchKey: dto.WorkbenchKey{
			Kind: kind,
			ID:   p.ID,
		},
		Slug:            p.Slug,
		Subject:         p.Title,
		MetaTitle:       p.MetaTitle,
		MetaDescription: p.MetaDescription,
		UpdatedAt:       p.UpdatedAt,
	}
	if p.Slug != "about" && trim(p.MetaDescription) == "" {
		src.Body = p.Content
	}
	return src
}

// records 将两个表的查询结果按实际类型和编号索引，不依赖勾选或后台列表顺序。
func (s *Service) records(ctx context.Context, refs []dto.WorkbenchRef) (map[dto.WorkbenchKey]record, error) {
	var pages, categories []uint64
	for _, ref := range refs {
		if ref.Kind == "category" {
			categories = append(categories, ref.ID)
		} else {
			pages = append(pages, ref.ID)
		}
	}
	articles, groups, err := s.repo.WorkbenchRecords(ctx, pages, categories)
	if err != nil {
		return nil, err
	}
	out := make(map[dto.WorkbenchKey]record, len(refs))
	for i := range articles {
		p := &articles[i]
		src := articleSource(p)
		out[src.WorkbenchKey] = record{
			source:  src,
			base:    snapshot.Page(*p),
			article: p,
		}
	}
	for i := range groups {
		c := &groups[i].ProjectCategory
		src := repository.WorkbenchSource{
			WorkbenchKey: dto.WorkbenchKey{
				Kind: "category",
				ID:   c.ID,
			},
			Slug:            c.Slug,
			Subject:         c.Name,
			MetaTitle:       c.SEOTitle,
			MetaDescription: c.SEODescription,
			UpdatedAt:       c.UpdatedAt,
			HasProjects:     groups[i].HasProjects,
		}
		if c.SEODescription == "" {
			src.Body = c.Intro
		}
		out[src.WorkbenchKey] = record{
			source:   src,
			base:     fmt.Sprintf("%x", snapshot.Digest(c)),
			category: c,
		}
	}
	return out, nil
}

// match 按检查版本定位，已预览的记录还须保持完整底稿不变。
func (r record) match(ref dto.WorkbenchRef) bool {
	return ref.Revision == fmt.Sprintf("%x", snapshot.Digest(r.source)) &&
		(ref.BaseRevision == "" || ref.BaseRevision == r.base)
}

// authorize 在查询前核实每种来源的读写权限，混合批次不能越权读取其中任一项。
func authorize(kind string, permissions []string) error {
	module := "pages"
	if kind == "category" || kind == "project" {
		module = "projects"
	}
	if !slices.Contains(permissions, module+":read") || !slices.Contains(permissions, module+":write") {
		return &ai.Error{
			Code:    403,
			Message: "无权编辑该来源",
		}
	}
	return nil
}

// Drafts 只返回仍可用于生成的版本，其余条目由前端按选择顺序标记为失效。
func (s *Service) Drafts(ctx context.Context, refs []dto.WorkbenchRef, permissions []string) ([]dto.WorkbenchDraft, error) {
	for _, ref := range refs {
		if ref.Kind == "project" {
			return nil, ai.ErrBadRequest
		}
		if err := authorize(ref.Kind, permissions); err != nil {
			return nil, err
		}
	}
	rows, err := s.records(ctx, refs)
	if err != nil {
		return nil, err
	}
	out := make([]dto.WorkbenchDraft, 0, len(refs))
	for _, ref := range refs {
		key := dto.WorkbenchKey{
			Kind: ref.Kind,
			ID:   ref.ID,
		}
		r, ok := rows[key]
		if !ok || !r.match(ref) {
			continue
		}
		var content string
		if ref.Kind == "category" {
			if !r.source.HasProjects {
				continue
			}
			content = r.category.Intro
		} else {
			if r.source.Slug == "about" {
				continue
			}
			content = r.article.Content
		}
		out = append(out, dto.WorkbenchDraft{
			WorkbenchKey: key,
			BaseRevision: r.base,
			Subject:      r.source.Subject,
			Content:      content,
			Title:        r.source.MetaTitle,
			Description:  r.source.MetaDescription,
		})
	}
	return out, nil
}

// Editor 只交接指定记录，沿用各后台编辑器的数据结构，避免依赖工作台或后台列表页码。
func (s *Service) Editor(ctx context.Context, ref dto.WorkbenchRef, permissions []string) (any, error) {
	if err := authorize(ref.Kind, permissions); err != nil {
		return nil, err
	}
	if ref.Kind == "project" {
		return s.editorProject(ref)
	}
	rows, err := s.records(ctx, []dto.WorkbenchRef{ref})
	if err != nil {
		return nil, err
	}
	r, ok := rows[dto.WorkbenchKey{
		Kind: ref.Kind,
		ID:   ref.ID,
	}]
	if !ok || !r.match(ref) {
		return nil, ai.ErrConflict
	}
	if ref.Kind == "category" {
		return r.category, nil
	}
	return page.AdminPageItem(*r.article), nil
}

// editorProject 项目只支持人工编辑，仍需带齐地区与类目，避免保存时清空关联。
func (s *Service) editorProject(ref dto.WorkbenchRef) (dto.AdminProject, error) {
	p, err := s.repo.Project.FindByID(ref.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return dto.AdminProject{}, ai.ErrConflict
	}
	if err != nil {
		return dto.AdminProject{}, err
	}
	r := record{
		source: repository.WorkbenchSource{
			WorkbenchKey: dto.WorkbenchKey{
				Kind: "project",
				ID:   p.ID,
			},
			Slug:             p.Slug,
			Subject:          p.Name,
			Tagline:          p.Tagline,
			InvestmentAmount: p.InvestmentAmount,
			ProcessingPeriod: p.ProcessingPeriod,
			TargetCrowd:      p.TargetCrowd,
			Body:             p.OverviewText,
			UpdatedAt:        p.UpdatedAt,
		},
	}
	if p.Status != 1 || !r.match(ref) {
		return dto.AdminProject{}, ai.ErrConflict
	}
	items, err := s.projects.AdminRows([]model.Project{*p})
	if err != nil {
		return dto.AdminProject{}, err
	}
	return items[0], nil
}
