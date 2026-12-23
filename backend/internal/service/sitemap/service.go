//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  站点地图公开资源汇总
//
//  Date: 2026-12-23
//  Author: mixlinker

package sitemap

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
)

// Service 读取站点地图列出的公开资源。
type Service struct {
	// project 提供已发布项目。
	project *repository.ProjectRepo
	// page 提供公开页面。
	page *repository.PageRepo
	// cases 提供公开案例。
	cases *repository.CaseRepo
}

// New 绑定站点地图的三个资源仓储。
func New(project *repository.ProjectRepo, page *repository.PageRepo, cases *repository.CaseRepo) *Service {
	return &Service{
		project: project,
		page:    page,
		cases:   cases,
	}
}

// Resources 在任一查询失败时返回错误，避免输出残缺的站点地图。
func (s *Service) Resources() (*dto.SitemapResources, error) {
	projects, err := s.project.SitemapResources()
	if err != nil {
		return nil, err
	}
	pages, err := s.page.SitemapResources()
	if err != nil {
		return nil, err
	}
	cases, err := s.cases.SitemapResources()
	if err != nil {
		return nil, err
	}
	return &dto.SitemapResources{
		Projects: projects,
		Pages:    pages,
		Cases:    cases,
	}, nil
}
