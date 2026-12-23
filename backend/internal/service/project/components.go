//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目要求、费用、时间线与优势项
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"errors"
	"fmt"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// RequirementService 处理项目申请要求的查询和维护。
type RequirementService struct {
	// repo 读写当前模块的数据。
	repo repository.RequirementRepository
}

// NewRequirementService 组装项目申请要求服务。
func NewRequirementService(repo repository.RequirementRepository) *RequirementService {
	return &RequirementService{repo: repo}
}

// List 查询指定项目的申请要求。
func (s *RequirementService) List(projectID uint64) ([]model.Requirement, error) {
	items, err := s.repo.FindByProjectID(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list requirements: %w", err)
	}
	return items, nil
}

// Create 新增指定项目的申请要求。
func (s *RequirementService) Create(projectID uint64, item *model.Requirement) (*model.Requirement, error) {
	if item == nil {
		return nil, errors.New("requirement is nil")
	}
	if item.Label == "" {
		return nil, errors.New("label is required")
	}
	item.ProjectID = projectID
	if err := s.repo.Create(item); err != nil {
		return nil, fmt.Errorf("failed to create requirement: %w", err)
	}
	return item, nil
}

// Update 修改指定项目的申请要求。
func (s *RequirementService) Update(projectID uint64, id uint64, item *model.Requirement) (*model.Requirement, error) {
	if item == nil {
		return nil, errors.New("requirement is nil")
	}
	if id == 0 {
		return nil, errors.New("id is required")
	}
	item.ID = id
	item.ProjectID = projectID
	if err := s.repo.Update(item); err != nil {
		return nil, fmt.Errorf("failed to update requirement: %w", err)
	}
	return item, nil
}

// Delete 删除指定项目的申请要求。
func (s *RequirementService) Delete(projectID uint64, id uint64) error {
	if id == 0 {
		return errors.New("id is required")
	}
	_ = projectID
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete requirement: %w", err)
	}
	return nil
}

// CostItemService 处理项目费用项的查询和维护。
type CostItemService struct {
	// repo 读写当前模块的数据。
	repo repository.CostItemRepository
}

// NewCostItemService 组装项目费用项服务。
func NewCostItemService(repo repository.CostItemRepository) *CostItemService {
	return &CostItemService{repo: repo}
}

// List 查询指定项目的费用项。
func (s *CostItemService) List(projectID uint64) ([]model.CostItem, error) {
	items, err := s.repo.FindByProjectID(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list cost items: %w", err)
	}
	return items, nil
}

// Create 新增指定项目的费用项。
func (s *CostItemService) Create(projectID uint64, item *model.CostItem) (*model.CostItem, error) {
	if item == nil {
		return nil, errors.New("cost item is nil")
	}
	if item.Name == "" {
		return nil, errors.New("name is required")
	}
	item.ProjectID = projectID
	if err := s.repo.Create(item); err != nil {
		return nil, fmt.Errorf("failed to create cost item: %w", err)
	}
	return item, nil
}

// Update 修改指定项目的费用项。
func (s *CostItemService) Update(projectID uint64, id uint64, item *model.CostItem) (*model.CostItem, error) {
	if item == nil {
		return nil, errors.New("cost item is nil")
	}
	if id == 0 {
		return nil, errors.New("id is required")
	}
	item.ID = id
	item.ProjectID = projectID
	if err := s.repo.Update(item); err != nil {
		return nil, fmt.Errorf("failed to update cost item: %w", err)
	}
	return item, nil
}

// Delete 删除指定项目的费用项。
func (s *CostItemService) Delete(projectID uint64, id uint64) error {
	if id == 0 {
		return errors.New("id is required")
	}
	_ = projectID
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete cost item: %w", err)
	}
	return nil
}

// TimelinePhaseService 处理项目时间线阶段的查询和维护。
type TimelinePhaseService struct {
	// repo 读写当前模块的数据。
	repo repository.TimelinePhaseRepository
}

// NewTimelinePhaseService 组装项目时间线阶段服务。
func NewTimelinePhaseService(repo repository.TimelinePhaseRepository) *TimelinePhaseService {
	return &TimelinePhaseService{repo: repo}
}

// List 查询指定项目的时间线阶段。
func (s *TimelinePhaseService) List(projectID uint64) ([]model.TimelinePhase, error) {
	items, err := s.repo.FindByProjectID(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list timeline phases: %w", err)
	}
	return items, nil
}

// Create 新增指定项目的时间线阶段。
func (s *TimelinePhaseService) Create(projectID uint64, item *model.TimelinePhase) (*model.TimelinePhase, error) {
	if item == nil {
		return nil, errors.New("timeline phase is nil")
	}
	if item.Title == "" {
		return nil, errors.New("title is required")
	}
	item.ProjectID = projectID
	if err := s.repo.Create(item); err != nil {
		return nil, fmt.Errorf("failed to create timeline phase: %w", err)
	}
	return item, nil
}

// Update 修改指定项目的时间线阶段。
func (s *TimelinePhaseService) Update(projectID uint64, id uint64, item *model.TimelinePhase) (*model.TimelinePhase, error) {
	if item == nil {
		return nil, errors.New("timeline phase is nil")
	}
	if id == 0 {
		return nil, errors.New("id is required")
	}
	item.ID = id
	item.ProjectID = projectID
	if err := s.repo.Update(item); err != nil {
		return nil, fmt.Errorf("failed to update timeline phase: %w", err)
	}
	return item, nil
}

// Delete 删除指定项目的时间线阶段。
func (s *TimelinePhaseService) Delete(projectID uint64, id uint64) error {
	if id == 0 {
		return errors.New("id is required")
	}
	_ = projectID
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete timeline phase: %w", err)
	}
	return nil
}

// AdvantageService 处理项目优势项的查询和维护。
type AdvantageService struct {
	// repo 读写当前模块的数据。
	repo repository.ProjectAdvantageRepository
}

// NewAdvantage 组装项目优势项读写服务。
func NewAdvantage(repo repository.ProjectAdvantageRepository) *AdvantageService {
	return &AdvantageService{repo: repo}
}

// List 查询指定项目的优势项。
func (s *AdvantageService) List(projectID uint64) ([]model.ProjectAdvantage, error) {
	items, err := s.repo.FindByProjectID(projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to list project advantages: %w", err)
	}
	return items, nil
}

// Create 新增指定项目的优势项。
func (s *AdvantageService) Create(projectID uint64, item *model.ProjectAdvantage) (*model.ProjectAdvantage, error) {
	if item == nil {
		return nil, errors.New("project advantage is nil")
	}
	if item.Title == "" {
		return nil, errors.New("title is required")
	}
	item.ProjectID = projectID
	if err := s.repo.Create(item); err != nil {
		return nil, fmt.Errorf("failed to create project advantage: %w", err)
	}
	return item, nil
}

// Update 修改指定项目的优势项。
func (s *AdvantageService) Update(projectID uint64, id uint64, item *model.ProjectAdvantage) (*model.ProjectAdvantage, error) {
	if item == nil {
		return nil, errors.New("project advantage is nil")
	}
	if id == 0 {
		return nil, errors.New("id is required")
	}
	item.ID = id
	item.ProjectID = projectID
	if err := s.repo.Update(item); err != nil {
		return nil, fmt.Errorf("failed to update project advantage: %w", err)
	}
	return item, nil
}

// Delete 删除指定项目的优势项。
func (s *AdvantageService) Delete(projectID uint64, id uint64) error {
	if id == 0 {
		return errors.New("id is required")
	}
	_ = projectID
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete project advantage: %w", err)
	}
	return nil
}
