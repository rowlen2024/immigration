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

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/snapshot"
)

// Service 负责工作台的站内检查和编辑底稿版本。
type Service struct {
	// pages 提供已发布文章索引及当前页的完整底稿。
	pages *repository.PageRepo
	// cache 仅复用相同站点配置及文章内容对应的查重结果。
	cache Cache
}

// New 为当前站点建立独立的 SEO 检查缓存。
func New(pages *repository.PageRepo) *Service {
	return &Service{
		pages: pages,
	}
}

// Articles 对所有已发布文章查重，按筛选分页结果附上编辑版本。
func (s *Service) Articles(ctx context.Context, filter dto.WorkbenchFilter, cfg dto.PublicSiteConfig) (dto.WorkbenchResult, error) {
	site := Site{
		SiteName:         cfg.SiteName,
		OrganizationName: cfg.OrganizationName,
		SEODescription:   cfg.SeoDescription,
	}
	// audit 在分页前计算每篇文章的完整检查结果，保证跨页重复项可见。
	audit := func(pages []model.Page) map[uint64]repository.WorkbenchSEO {
		results := s.cache.Analyze(site, pages, filter.Refresh)
		rows := make(map[uint64]repository.WorkbenchSEO, len(pages))
		for id, r := range results {
			rows[id] = repository.WorkbenchSEO(r)
		}
		return rows
	}
	result, err := s.pages.Workbench(ctx, filter, audit)
	if err != nil {
		return dto.WorkbenchResult{}, err
	}
	for i := range result.Items {
		src := &result.Items[i].Source
		src.BaseRevision = snapshot.Page(src.Page)
	}
	return result, nil
}
