//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  案例公开详情、预览与后台管理
//
//  Date: 2026-12-23
//  Author: mixlinker

package cases

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/card"
	"mygo-immigration/backend/internal/service/internal/option"
	"mygo-immigration/backend/internal/service/media"
	"mygo-immigration/backend/internal/service/publicversion"
)

// Service 负责案例展示、后台维护与删除后的精选引用清理。
type Service struct {
	// repo 读写当前模块的数据。
	repo repository.CaseRepository
	// homeConfigSvc 在删除后清理首页精选引用。
	homeConfigSvc *homepage.Service
	// versionRepo 提供官网刷新所需的版本查询。
	versionRepo *repository.PublicVersionRepo
}

// New 将案例仓储、首页清理与版本查询绑定到同一套依赖。
func New(repo repository.CaseRepository, home *homepage.Service, versions *repository.PublicVersionRepo) *Service {
	return &Service{
		repo:          repo,
		homeConfigSvc: home,
		versionRepo:   versions,
	}
}

// RegisterPublicVersions 注册本模块对应的官网版本查询。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:cases:list", func(string) (repository.PublicVersion, error) {
		return s.versionRepo.CasesVersion()
	})
	reg.Register("public:case:", func(key string) (repository.PublicVersion, error) {
		return s.versionRepo.CaseVersion(publicversion.Slug(key, "public:case:"))
	})
}

// GetBySlug 按路径读取公开案例详情。
func (s *Service) GetBySlug(slug string) (*dto.CaseDetail, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}
	c, err := s.repo.FindBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get case by slug: %w", err)
	}
	return &dto.CaseDetail{
		PublicCase:       publicCase(c),
		Content:          media.DisplayRichText(c.Content),
		InvestmentAmount: c.InvestmentAmount,
		ProcessingPeriod: c.ProcessingPeriod,
	}, nil
}

// List 查询后台案例列表。
func (s *Service) List(req dto.CaseListRequest) ([]model.Case, int64, error) {
	cases, total, err := s.list(req, false)
	for i := range cases {
		cases[i].PhotoVariants = media.ResolveImageVariants(cases[i].PhotoURL, media.UploadContextCase)
	}
	return cases, total, err
}

// ListPublic 按公开可见范围生成案例摘要列表。
func (s *Service) ListPublic(req dto.CaseListRequest) ([]dto.CaseListItem, int64, error) {
	cases, total, err := s.list(req, true)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.CaseListItem, len(cases))
	for i := range cases {
		c := &cases[i]
		items[i] = dto.CaseListItem{
			PublicCase: publicCase(c),
			Summary:    card.CaseSummary(c.Content),
		}
	}
	return items, total, nil
}

// list 按公开或后台访问范围查询案例。
func (s *Service) list(req dto.CaseListRequest, public bool) ([]model.Case, int64, error) {
	cases, total, err := s.repo.FindAll(repository.CaseFilter{
		Public:      public,
		ProjectID:   req.ProjectID,
		CountryFrom: req.CountryFrom,
		Name:        req.Name,
		Page:        req.Page,
		PerPage:     req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list cases: %w", err)
	}
	return cases, total, nil
}

// publicCase 从案例及可见项目组装公开字段。
func publicCase(c *model.Case) dto.PublicCase {
	item := dto.PublicCase{
		CasePreview: card.CasePreview(c),
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
	if c.Project != nil {
		option := option.Project(c.Project)
		item.Project = &option
	}
	return item
}

// Create 清理正文并创建案例。
func (s *Service) Create(c *model.Case) (*model.Case, error) {
	if c == nil {
		return nil, errors.New("case is nil")
	}
	if c.Name == "" {
		return nil, errors.New("case name is required")
	}
	if c.Slug == "" {
		c.Slug = uuid.New().String()
	}
	c.Content = media.SanitizeRichText(c.Content)
	if err := s.repo.Create(c); err != nil {
		return nil, fmt.Errorf("failed to create case: %w", err)
	}
	return c, nil
}

// Update 更新案例资料和正文。独立案例管理传入 nil，可修改或解除归属。
func (s *Service) Update(projectID *uint64, id uint64, req dto.UpdateCaseRequest) (*model.Case, error) {
	if id == 0 {
		return nil, errors.New("case id is required")
	}
	existing, err := s.repo.FindByID(projectID, id)
	if err != nil {
		return nil, fmt.Errorf("case not found: %w", err)
	}
	existing.Name = req.Name
	existing.CountryFrom = req.CountryFrom
	if projectID == nil {
		// 转属或解除关联后，不能把修改前预加载的项目作为当前项目返回。
		if existing.Project != nil && (req.ProjectID == nil || existing.Project.ID != *req.ProjectID) {
			existing.Project = nil
		}
		existing.ProjectID = req.ProjectID
	}
	existing.InvestmentAmount = req.InvestmentAmount
	existing.InvestmentValue = req.InvestmentValue
	existing.ProcessingPeriod = req.ProcessingPeriod
	existing.Content = media.SanitizeRichText(req.Content)
	existing.PhotoURL = req.PhotoURL
	existing.SortOrder = req.SortOrder
	existing.IsPinned = req.IsPinned
	if err := s.repo.Update(projectID, existing); err != nil {
		return nil, fmt.Errorf("failed to update case: %w", err)
	}
	return existing, nil
}

// Delete 在指定项目内删除案例，独立案例管理传入 nil。删除成功后清理首页精选引用。
func (s *Service) Delete(projectID *uint64, id uint64) error {
	if id == 0 {
		return errors.New("case id is required")
	}
	if err := s.repo.Delete(projectID, id); err != nil {
		return fmt.Errorf("failed to delete case: %w", err)
	}
	if err := s.homeConfigSvc.CleanupFeaturedRefs(homepage.DeletedFeaturedRefs{
		CaseIDs: []uint64{id},
	}); err != nil {
		logging.Logger.Warn("home_config: failed to clean up featured case ref after delete",
			"case_id", id, "error", err)
	}
	return nil
}
