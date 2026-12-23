//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  律师展示与后台维护
//
//  Date: 2026-12-23
//  Author: mixlinker

package lawyer

import (
	"fmt"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/media"
	"mygo-immigration/backend/internal/service/publicversion"
)

// Service 负责律师列表、资料和照片维护。
type Service struct {
	// repo 读写当前模块的数据。
	repo repository.LawyerRepository
	// versionRepo 提供官网刷新所需的版本查询。
	versionRepo *repository.PublicVersionRepo
}

// New 组装律师读写和官网版本查询。
func New(repo repository.LawyerRepository, versions *repository.PublicVersionRepo) *Service {
	return &Service{
		repo:        repo,
		versionRepo: versions,
	}
}

// RegisterPublicVersions 注册本模块对应的官网版本查询。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:lawyers:list", func(string) (repository.PublicVersion, error) {
		return publicversion.TableVersion(s.versionRepo, "lawyers", "deleted_at IS NULL")
	})
}

// List 查询律师列表并补充展示用图片变体。
func (s *Service) List(req dto.LawyerListRequest) ([]model.Lawyer, int64, error) {
	items, total, err := s.repo.FindAll(repository.LawyerFilter{
		Name:    req.Name,
		Page:    req.Page,
		PerPage: req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list lawyers: %w", err)
	}
	for i := range items {
		items[i].PhotoVariants = media.ResolveImageVariants(items[i].PhotoURL, media.UploadContextLawyer)
	}
	return items, total, nil
}

// GetByID 查询指定律师资料。
func (s *Service) GetByID(id uint64) (*model.Lawyer, error) {
	item, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("lawyer not found: %w", err)
	}
	return item, nil
}

// Create 新增律师资料。
func (s *Service) Create(input *dto.CreateLawyerInput) (*model.Lawyer, error) {
	item := &model.Lawyer{
		PhotoURL:  input.PhotoURL,
		Name:      input.Name,
		Title:     input.Title,
		Tags:      strings.Join(input.Tags, ","),
		SortOrder: input.SortOrder,
	}
	if err := s.repo.Create(item); err != nil {
		return nil, fmt.Errorf("failed to create lawyer: %w", err)
	}
	return item, nil
}

// Update 更新指定律师资料。
func (s *Service) Update(id uint64, input *dto.CreateLawyerInput) (*model.Lawyer, error) {
	item, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("lawyer not found: %w", err)
	}
	item.PhotoURL = input.PhotoURL
	item.Name = input.Name
	item.Title = input.Title
	item.Tags = strings.Join(input.Tags, ",")
	item.SortOrder = input.SortOrder
	if err := s.repo.Update(item); err != nil {
		return nil, fmt.Errorf("failed to update lawyer: %w", err)
	}
	return item, nil
}

// Delete 删除指定律师资料。
func (s *Service) Delete(id uint64) error {
	if err := s.repo.Delete(id); err != nil {
		return fmt.Errorf("failed to delete lawyer: %w", err)
	}
	return nil
}
