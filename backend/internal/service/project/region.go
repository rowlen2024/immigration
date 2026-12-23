//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目所属地区与历史国家字段匹配
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// PublishedProjectRegions 读取指定已发布项目的国家和地区信息。
func (s *Service) PublishedProjectRegions(ids []uint64) ([]dto.PublishedProjectRegion, error) {
	projects, err := s.deps.Regions.FindPublishedProjectRegions(ids)
	if err != nil {
		return nil, err
	}
	result := make([]dto.PublishedProjectRegion, 0, len(projects))
	for _, project := range projects {
		item := dto.PublishedProjectRegion{ProjectID: project.ID}
		if project.Region != nil {
			region := projectRegionInfo(*project.Region)
			item.Region = &region
		}
		result = append(result, item)
	}
	return result, nil
}

// RegionOptions 读取可选地区。
func (s *Service) RegionOptions() ([]dto.ProjectRegionOption, error) {
	regions, err := s.deps.Regions.ListRegions()
	if err != nil {
		return nil, err
	}
	result := make([]dto.ProjectRegionOption, 0, len(regions))
	for _, region := range regions {
		result = append(result, dto.ProjectRegionOption{
			ID:            region.ID,
			ProjectRegion: projectRegionInfo(region),
		})
	}
	return result, nil
}

// projectRegionInfo 保留公开地区编码、显示名和旗帜。
func projectRegionInfo(region model.ProjectRegion) dto.ProjectRegion {
	return dto.ProjectRegion{
		Code:      region.Code,
		Name:      region.Name,
		FlagEmoji: region.FlagEmoji,
	}
}

// publicProjectRegionsVersion 读取项目及关联地区的公开版本。
func (s *Service) publicProjectRegionsVersion(string) (repository.PublicVersion, error) {
	const query = `
SELECT MAX(updated_at) AS updated_at, COUNT(*) AS count FROM (
  SELECT updated_at FROM projects WHERE status = 1 AND deleted_at IS NULL
  UNION ALL SELECT updated_at FROM project_regions
) AS versions`
	return s.deps.Versions.VersionFromQuery(query)
}

// applyProjectRegion 按所选地区和存量名称同步关联，避免对含义不明的旧值自动归类。
func (s *Service) applyProjectRegion(project *model.Project, regionID *uint64, country string) error {
	if regionID != nil {
		region, err := s.deps.Regions.FindRegionByID(*regionID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("所选国家或地区不存在")
		}
		if err != nil {
			return fmt.Errorf("failed to get project region: %w", err)
		}
		if project.ID == 0 || project.RegionID == nil || *project.RegionID != *regionID || project.Country == "" {
			project.Country = region.Name
		}
		project.RegionID = regionID
		return nil
	}

	if project.ID != 0 && project.Country == country {
		return nil
	}
	project.Country = country
	project.RegionID = nil
	name := strings.TrimSpace(country)
	if name == "" {
		return nil
	}
	if name == "中国（香港特别行政区）" {
		name = "中国香港"
	}
	// 存量香港人才项目的「中国」需由运营选择，不从歧义文案推断。
	if project.Slug == "xiang-gang-gao-duan-ren-cai" && name == "中国" {
		return nil
	}
	region, err := s.deps.Regions.FindRegionByName(name)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to match project region: %w", err)
	}
	project.RegionID = &region.ID
	return nil
}
