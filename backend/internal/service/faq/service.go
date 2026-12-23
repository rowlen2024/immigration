//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  常见问题展示与后台维护
//
//  Date: 2026-12-23
//  Author: mixlinker

package faq

import (
	"errors"
	"fmt"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/card"
	"mygo-immigration/backend/internal/service/internal/option"
	"mygo-immigration/backend/internal/service/publicversion"
)

// Service 处理常见问题的展示和维护。
type Service struct {
	// repo 读写当前模块的数据。
	repo repository.FAQRepository
	// versionRepo 提供官网刷新所需的版本查询。
	versionRepo *repository.PublicVersionRepo
}

// New 组装常见问题读写和官网版本查询。
func New(repo repository.FAQRepository, versions *repository.PublicVersionRepo) *Service {
	return &Service{
		repo:        repo,
		versionRepo: versions,
	}
}

// RegisterPublicVersions 注册本模块对应的官网版本查询。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	resolver := func(string) (repository.PublicVersion, error) {
		return s.versionRepo.FAQsVersion()
	}
	reg.Register("public:faqs:list", resolver)
	reg.Register("public:faqs:projects", resolver)
}

// List 按筛选和分页条件查询常见问题。
func (s *Service) List(req dto.FAQListRequest) ([]dto.FAQResponse, int64, error) {
	return s.list(req, false)
}

// ListPublic 查询官网可见的问题与回答。
func (s *Service) ListPublic(req dto.FAQListRequest) ([]dto.FAQResponse, int64, error) {
	return s.list(req, true)
}

// list 按访问范围和筛选条件读取常见问题。
func (s *Service) list(req dto.FAQListRequest, public bool) ([]dto.FAQResponse, int64, error) {
	results, total, err := s.repo.FindAll(repository.FAQQueryParams{
		Public:    public,
		ProjectID: req.ProjectID,
		IsGlobal:  req.IsGlobal,
		Search:    req.Search,
		Page:      req.Page,
		PerPage:   req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list faqs: %w", err)
	}
	return toFAQResponses(results), total, nil
}

// toFAQResponses 为后台与公开响应填入项目名称、路径和排序字段。
func toFAQResponses(rows []repository.FAQWithProject) []dto.FAQResponse {
	result := make([]dto.FAQResponse, len(rows))
	for i, r := range rows {
		result[i] = dto.FAQResponse{
			FAQItem:     card.FAQ(&r.FAQ),
			ProjectName: r.ProjectName,
			ProjectSlug: r.ProjectSlug,
			SortOrder:   r.SortOrder,
			CreatedAt:   r.CreatedAt.Format(time.RFC3339),
			UpdatedAt:   r.UpdatedAt.Format(time.RFC3339),
		}
	}
	return result
}

// ListProjects 返回存在常见问题的项目。
func (s *Service) ListProjects() ([]dto.ProjectOption, error) {
	projects, err := s.repo.FindDistinctProjects()
	if err != nil {
		return nil, fmt.Errorf("failed to list faq projects: %w", err)
	}
	result := make([]dto.ProjectOption, len(projects))
	for i := range projects {
		result[i] = option.Project(&projects[i])
	}
	return result, nil
}

// Create 创建常见问题。
func (s *Service) Create(faq *model.FAQ) (*model.FAQ, error) {
	if faq == nil {
		return nil, errors.New("faq is nil")
	}
	if faq.Question == "" {
		return nil, errors.New("faq question is required")
	}
	if faq.Answer == "" {
		return nil, errors.New("faq answer is required")
	}
	if err := s.repo.Create(faq); err != nil {
		return nil, fmt.Errorf("failed to create faq: %w", err)
	}
	return faq, nil
}

// Update 修改常见问题。
func (s *Service) Update(id uint64, req dto.UpdateFAQRequest) (*model.FAQ, error) {
	if id == 0 {
		return nil, errors.New("faq id is required")
	}
	existing, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("faq not found: %w", err)
	}
	existing.ProjectID = req.ProjectID
	existing.Question = req.Question
	existing.Answer = req.Answer
	existing.IsGlobal = req.IsGlobal
	existing.SortOrder = req.SortOrder
	if err := s.repo.Update(existing); err != nil {
		return nil, fmt.Errorf("failed to update faq: %w", err)
	}
	return existing, nil
}

// Delete 删除指定编号的常见问题。
func (s *Service) Delete(id uint64) error {
	if id == 0 {
		return errors.New("faq id is required")
	}
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete faq: %w", err)
	}
	return nil
}
