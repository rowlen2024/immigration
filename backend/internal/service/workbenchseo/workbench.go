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
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/snapshot"
)

// Service 负责工作台的站内检查和编辑底稿版本。
type Service struct {
	// repo 提供全站检查来源及旧文章接口的编辑底稿。
	repo *repository.Repository
	// cache 仅复用相同权限范围、站点配置和检查输入对应的结果。
	cache Cache
}

// New 为当前站点建立独立的 SEO 检查缓存。
func New(repo *repository.Repository) *Service {
	return &Service{
		repo: repo,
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
func (s *Service) Check(ctx context.Context, filter dto.WorkbenchCheckFilter, permissions []string, cfg dto.PublicSiteConfig) (dto.WorkbenchCheckResult, error) {
	scope := repository.WorkbenchScope{
		Home:     slices.Contains(permissions, "settings:read"),
		Pages:    slices.Contains(permissions, "pages:read"),
		Projects: slices.Contains(permissions, "projects:read"),
	}
	sources, err := s.repo.WorkbenchSources(ctx, scope)
	if err != nil {
		return dto.WorkbenchCheckResult{}, err
	}
	if scope.Home {
		home := &sources[0]
		home.Subject = cfg.SiteName
		home.MetaTitle = cfg.SeoTitle
		home.MetaDescription = cfg.SeoDescription
	}
	index := s.cache.check(displaySite(cfg), scope, sources, filter.Refresh)
	return index.Select(filter), nil
}

// Articles 对所有已发布文章查重，按筛选分页结果附上编辑版本。
func (s *Service) Articles(ctx context.Context, filter dto.WorkbenchFilter, cfg dto.PublicSiteConfig) (dto.WorkbenchResult, error) {
	// audit 在分页前计算每篇文章的完整检查结果，保证跨页重复项可见。
	audit := func(pages []model.Page) map[uint64]repository.WorkbenchSEO {
		return s.cache.Analyze(displaySite(cfg), pages, filter.Refresh)
	}
	result, err := s.repo.Page.Workbench(ctx, filter, audit)
	if err != nil {
		return dto.WorkbenchResult{}, err
	}
	for i := range result.Items {
		src := &result.Items[i].Source
		src.BaseRevision = snapshot.Page(src.Page)
	}
	return result, nil
}
