//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  站内 SEO 检查和文章工作台
//
//  Date: 2026-12-29
//  Author: mixlinker

package workbenchseo

import (
	"context"
	"slices"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/correction"
	"mygo-immigration/backend/internal/service/project"
	"mygo-immigration/backend/internal/service/site"
)

// Service 负责工作台的站内检查和编辑底稿版本。
type Service struct {
	// repo 提供全站检查来源和按编号读取的编辑底稿。
	repo *repository.Repository
	// projects 补全项目编辑器需要的类目和地区关联。
	projects    *project.Service
	site        *site.Service
	corrections *correction.Service
	// cache 仅复用相同权限范围、站点配置和检查输入对应的结果。
	cache Cache
}

// New 为当前站点建立独立的 SEO 检查缓存。
func New(repo *repository.Repository, projects *project.Service, settings *site.Service, corrections *correction.Service) *Service {
	return &Service{
		repo:        repo,
		projects:    projects,
		site:        settings,
		corrections: corrections,
	}
}

// displaySite 仅提取所有来源展示和查重都需要的公开配置。
func displaySite(cfg dto.PublicSiteConfig) Site {
	return Site{
		SiteName:         cfg.SiteName,
		OrganizationName: cfg.OrganizationName,
		SEODescription:   cfg.SeoDescription,
	}
}

// Check 先按有效权限读取所有可见来源，再按完整检查结果筛选分页。
func (s *Service) Check(ctx context.Context, uid uint64, permissions []string, filter dto.WorkbenchCheckFilter, keys []dto.WorkbenchKey) (dto.WorkbenchCheckResult, error) {
	cfg, _, err := s.site.GetPublicSiteConfig()
	if err != nil {
		return dto.WorkbenchCheckResult{}, err
	}
	query := repository.WorkbenchQuery{WorkbenchCheckFilter: filter}
	if keys != nil {
		query.Scope = make(map[dto.WorkbenchKey]bool, len(keys))
		for _, key := range keys {
			query.Scope[key] = true
		}
	}
	var progress *dto.WorkbenchProgress
	if filter.Correction != "" || filter.Handling != "" {
		query.Corrections, progress, err = s.corrections.Workbench(ctx, uid)
		if err != nil {
			return dto.WorkbenchCheckResult{}, err
		}
	}
	index, err := s.index(ctx, permissions, *cfg, filter.Refresh)
	if err != nil {
		return dto.WorkbenchCheckResult{}, err
	}
	result := index.Select(query)
	result.Progress = progress
	return result, nil
}

// Paths 复用完整检查的权限范围和公开路径，只交付搜索表现需要的字段。
func (s *Service) Paths(ctx context.Context, permissions []string) (dto.WorkbenchPaths, error) {
	cfg, _, err := s.site.GetPublicSiteConfig()
	if err != nil {
		return dto.WorkbenchPaths{}, err
	}
	index, err := s.index(ctx, permissions, *cfg, false)
	if err != nil {
		return dto.WorkbenchPaths{}, err
	}
	result := dto.WorkbenchPaths{
		CanonicalBase: cfg.CanonicalBase,
		Items:         make([]dto.WorkbenchPath, len(index.Rows)),
	}
	for i := range index.Rows {
		item := &index.Rows[i].Item
		result.Items[i] = dto.WorkbenchPath{
			WorkbenchKey: item.WorkbenchKey,
			Path:         item.Path,
			Subject:      item.Subject,
			Indexable:    item.Indexable,
		}
	}
	return result, nil
}

// index 在查重和生成路径目录前应用本次请求的有效读取权限。
func (s *Service) index(ctx context.Context, permissions []string, cfg dto.PublicSiteConfig, refresh bool) (*repository.WorkbenchIndex, error) {
	scope := repository.WorkbenchScope{
		Home:     slices.Contains(permissions, "settings:read"),
		Pages:    slices.Contains(permissions, "pages:read"),
		Projects: slices.Contains(permissions, "projects:read"),
	}
	sources, err := s.repo.WorkbenchSources(ctx, scope)
	if err != nil {
		return nil, err
	}
	if scope.Home {
		home := &sources[0]
		home.Subject = cfg.SiteName
		home.MetaTitle = cfg.SeoTitle
		home.MetaDescription = cfg.SeoDescription
	}
	return s.cache.check(displaySite(cfg), scope, sources, refresh), nil
}
