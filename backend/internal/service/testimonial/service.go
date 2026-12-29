//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  客户评价展示与维护
//
//  Date: 2026-12-23
//  Author: mixlinker

package testimonial

import (
	"errors"
	"fmt"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/card"
	"mygo-immigration/backend/internal/service/publicversion"
)

// Service 负责客户评价展示、后台维护和精选引用清理。
type Service struct {
	// repo 读写当前模块的数据。
	repo repository.TestimonialRepository
	// homeConfigSvc 在删除后清理首页精选引用。
	homeConfigSvc *homepage.Service
	// versionRepo 提供官网刷新所需的版本查询。
	versionRepo *repository.PublicVersionRepo
}

// New 组装评价读写、精选引用清理和版本查询。
func New(repo repository.TestimonialRepository, home *homepage.Service, versions *repository.PublicVersionRepo) *Service {
	return &Service{
		repo:          repo,
		homeConfigSvc: home,
		versionRepo:   versions,
	}
}

// RegisterPublicVersions 注册本模块对应的官网版本查询。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:testimonials:list", func(string) (repository.PublicVersion, error) {
		return s.versionRepo.TestimonialsVersion()
	})
}

// List 查询后台客户评价列表。
func (s *Service) List(req dto.TestimonialListRequest) ([]model.Testimonial, int64, error) {
	items, total, err := s.list(req, false)
	card.PopulateAvatars(items)
	return items, total, err
}

// ListPublic 按官网可见范围读取客户评价。
func (s *Service) ListPublic(req dto.TestimonialListRequest) ([]dto.PublicTestimonial, int64, error) {
	items, total, err := s.list(req, true)
	if err != nil {
		return nil, 0, err
	}
	return card.Testimonials(items), total, nil
}

// list 按访问范围查询评价。
func (s *Service) list(req dto.TestimonialListRequest, public bool) ([]model.Testimonial, int64, error) {
	items, total, err := s.repo.FindAll(repository.TestimonialFilter{
		Public:    public,
		ProjectID: req.ProjectID,
		Nickname:  req.Nickname,
		Rating:    req.Rating,
		Page:      req.Page,
		PerPage:   req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list testimonials: %w", err)
	}
	return items, total, nil
}

// Delete 删除指定项目的评价后清理首页精选引用。
func (s *Service) Delete(projectID, id uint64) error {
	if id == 0 {
		return errors.New("testimonial id is required")
	}
	if err := s.repo.Delete(projectID, id); err != nil {
		return fmt.Errorf("failed to delete testimonial: %w", err)
	}
	// 与项目、案例保持一致，删除失败时保留精选引用。删除已成功时，清理故障不改变删除结果。
	if err := s.homeConfigSvc.CleanupFeaturedRefs(homepage.DeletedFeaturedRefs{
		TestimonialIDs: []uint64{id},
	}); err != nil {
		logging.Logger.Warn("评价已删除，首页精选引用清理失败", "testimonial_id", id, "error", err)
	}
	return nil
}

// Create 校验并保存指定项目的评价。
func (s *Service) Create(projectID uint64, t *model.Testimonial) (*model.Testimonial, error) {
	if t == nil {
		return nil, errors.New("testimonial is nil")
	}
	if strings.TrimSpace(t.Nickname) == "" {
		return nil, errors.New("nickname is required")
	}
	if strings.TrimSpace(t.Content) == "" {
		return nil, errors.New("content is required")
	}
	if t.Rating < 1 || t.Rating > 5 {
		t.Rating = 5
	}
	t.ProjectID = &projectID
	if err := s.repo.Create(t); err != nil {
		return nil, fmt.Errorf("failed to create testimonial: %w", err)
	}
	return t, nil
}

// Update 更新指定项目下的评价展示字段。
func (s *Service) Update(projectID, id uint64, req dto.UpdateTestimonialRequest) (*model.Testimonial, error) {
	if id == 0 {
		return nil, errors.New("testimonial id is required")
	}
	existing, err := s.repo.FindByID(projectID, id)
	if err != nil {
		return nil, fmt.Errorf("testimonial not found: %w", err)
	}
	if strings.TrimSpace(req.Nickname) == "" {
		return nil, errors.New("nickname is required")
	}
	if strings.TrimSpace(req.Content) == "" {
		return nil, errors.New("content is required")
	}
	if req.Rating < 1 || req.Rating > 5 {
		req.Rating = 5
	}
	existing.AvatarURL = req.AvatarURL
	existing.Nickname = req.Nickname
	existing.Rating = req.Rating
	existing.Content = req.Content
	existing.SortOrder = req.SortOrder
	if err := s.repo.Update(projectID, existing); err != nil {
		return nil, fmt.Errorf("failed to update testimonial: %w", err)
	}
	return existing, nil
}
