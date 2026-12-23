//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  内容处理器测试的业务服务和仓储依赖装配
//
//  Date: 2026-12-23
//  Author: mixlinker

package handler

import (
	"testing"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/cases"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/page"
	"mygo-immigration/backend/internal/service/project"
	"mygo-immigration/backend/internal/servicetest"
)

// contentNavigation 保留离线仓储并模拟本组用例中无导航引用的场景。
type contentNavigation struct {
	// NavRepo 提供导航查询接口。
	*repository.NavRepo
}

// CountByPageID 表示测试页面未被导航引用。
func (contentNavigation) CountByPageID(uint64) (int64, error) { return 0, nil }

// CountByProjectID 表示测试项目未被导航引用。
func (contentNavigation) CountByProjectID(uint64) (int64, error) { return 0, nil }

// bindNavigation 让模拟的 Edit 事务与页面服务共用导航状态。
func (m *handlerMockPageRepo) bindNavigation(nav repository.NavigationRepository) { m.nav = nav }

// testPageService 按实际编辑流程向仓储和服务同时注入导航查询。
func testPageService(t *testing.T, pages interface {
	repository.PageEditRepository
	bindNavigation(repository.NavigationRepository)
}) *page.Service {
	t.Helper()
	repos := servicetest.DryRun(t)
	nav := contentNavigation{NavRepo: repos.Nav}
	pages.bindNavigation(nav)
	return page.New(pages, nav, repos.PublicVersion)
}

// testCaseService 为案例处理器装配首页清理和公开版本依赖。
func testCaseService(t *testing.T, stories repository.CaseRepository) *cases.Service {
	t.Helper()
	repos := servicetest.DryRun(t)
	home := homepage.New(repos.HomeConfig, repos.Project, stories, repos.Testimonial, repos.PublicVersion)
	return cases.New(stories, home, repos.PublicVersion)
}

// contentRegions 模拟没有登记对应地区名称的项目。
type contentRegions struct {
	// ProjectRepo 提供项目地区查询。
	*repository.ProjectRepo
}

// FindRegionByName 触发历史国家名称的读取路径。
func (contentRegions) FindRegionByName(string) (*model.ProjectRegion, error) {
	return nil, gorm.ErrRecordNotFound
}

// testProjectService 将项目查询和写入注入同一替身，保留真实模块装配的依赖图。
func testProjectService(t *testing.T, projects interface {
	repository.ProjectRepository
	project.CategoryWriter
}) *project.Service {
	t.Helper()
	repos := servicetest.DryRun(t)
	home := homepage.New(repos.HomeConfig, projects, repos.Case, repos.Testimonial, repos.PublicVersion)
	deps := project.NewDependencies(repos, home)
	deps.Projects = projects
	deps.Writer = projects
	deps.Navigation = contentNavigation{NavRepo: repos.Nav}
	deps.Regions = contentRegions{ProjectRepo: repos.Project}
	deps.Categories = func([]uint64) ([]repository.ProjectCategoryAssignment, error) { return nil, nil }
	deps.Delete = func(id uint64) (homepage.DeletedFeaturedRefs, error) {
		if err := projects.DeleteNewsByProjectID(id); err != nil {
			return homepage.DeletedFeaturedRefs{}, err
		}
		return homepage.DeletedFeaturedRefs{ProjectID: id}, projects.Delete(id)
	}
	deps.Cleanup = func(homepage.DeletedFeaturedRefs) error { return nil }
	return project.New(deps)
}
