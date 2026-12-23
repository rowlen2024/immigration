//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目对比配置读写
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"fmt"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// CompareConfigService 处理项目对比设置。
type CompareConfigService struct {
	// repo 读写当前模块的数据。
	repo repository.CompareConfigRepository
}

// NewCompareConfig 组装项目对比配置服务。
func NewCompareConfig(repo repository.CompareConfigRepository) *CompareConfigService {
	return &CompareConfigService{repo: repo}
}

// GetByProjectID 查询项目对比设置，尚未配置时返回空结果。
func (s *CompareConfigService) GetByProjectID(projectID uint64) (*model.CompareConfig, error) {
	cfg, err := s.repo.FindByProjectID(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get compare config: %w", err)
	}
	return cfg, nil
}

// Save 新增或修改项目对比设置。
func (s *CompareConfigService) Save(cfg *model.CompareConfig) (*model.CompareConfig, error) {
	if err := s.repo.Upsert(cfg); err != nil {
		return nil, fmt.Errorf("failed to save compare config: %w", err)
	}
	return cfg, nil
}

// DeleteByProjectID 移除指定项目的对比设置。
func (s *CompareConfigService) DeleteByProjectID(projectID uint64) error {
	if err := s.repo.DeleteByProjectID(projectID); err != nil {
		return fmt.Errorf("failed to delete compare config: %w", err)
	}
	return nil
}
