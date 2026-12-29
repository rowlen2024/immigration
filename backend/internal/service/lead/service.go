//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  客户咨询管理与通知调度
//
//  Date: 2026-12-23
//  Author: mixlinker

package lead

import (
	"errors"
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/projectlink"

	"github.com/microcosm-cc/bluemonday"
)

// Service 负责客户咨询的保存、查询和异步通知。
type Service struct {
	// repo 保存和查询咨询记录。
	repo repository.LeadRepository
	// projectRepo 核对新咨询的项目可见性，并为历史咨询读取项目名称。
	projectRepo projectlink.SlugReader
	// notifier 处理成功保存后的咨询通知，构造时必须注入。
	notifier Notifier
}

// New 注入咨询仓储、意向项目名称查询和通知器。
func New(repo repository.LeadRepository, projects projectlink.SlugReader, notifier Notifier) *Service {
	return &Service{
		repo:        repo,
		projectRepo: projects,
		notifier:    notifier,
	}
}

// ErrProjectUnavailable 表示访客选择的项目已无法在官网访问。
var ErrProjectUnavailable = errors.New("意向项目已不可用，请重新选择或清空后提交")

// leadSanitizer 清除咨询展示文本中的 HTML 标签。
var leadSanitizer = bluemonday.StrictPolicy()

// Create 净化并保存咨询，保存成功后异步通知且不等待邮件结果。
func (s *Service) Create(req *dto.LeadRequest) (*model.Lead, error) {
	if req == nil {
		return nil, errors.New("lead is nil")
	}
	if req.Name == "" {
		return nil, errors.New("lead name is required")
	}
	if req.Phone == "" {
		return nil, errors.New("lead phone is required")
	}

	// 官网可不选项目或选择“其他或尚不确定”。具体项目可能在填表期间下架。
	if slug := req.InterestedProject; slug != "" && slug != "other" {
		visible, err := projectlink.PublishedSlugs(s.projectRepo, []string{slug})
		if err != nil {
			return nil, fmt.Errorf("查询意向项目失败: %w", err)
		}
		if !visible[slug] {
			return nil, ErrProjectUnavailable
		}
	}

	lead := &model.Lead{
		Name:              leadSanitizer.Sanitize(req.Name),
		Phone:             req.Phone,
		Email:             req.Email,
		InterestedProject: req.InterestedProject,
		Message:           leadSanitizer.Sanitize(req.Message),
	}
	if err := s.repo.Create(lead); err != nil {
		return nil, fmt.Errorf("failed to create lead: %w", err)
	}
	// goroutine 参数在启动前按值复制，避免与返回记录的后续修改共享数据。
	go s.notifyLead(*lead)
	return lead, nil
}

// notifyLead 处理独立于 HTTP 请求的通知，失败只记录日志。
func (s *Service) notifyLead(lead model.Lead) {
	if err := s.notifier.Notify(lead); err != nil {
		logging.Logger.Error("failed to send lead notification", "lead_id", lead.ID, "error", err)
	}
}

// List 按筛选和分页条件查询咨询，补充意向项目名称。
func (s *Service) List(req dto.LeadListRequest) ([]model.Lead, int64, error) {
	leads, total, err := s.repo.FindAll(repository.LeadFilter{
		Status:            req.Status,
		Name:              req.Name,
		Email:             req.Email,
		InterestedProject: req.InterestedProject,
		Page:              req.Page,
		PerPage:           req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list leads: %w", err)
	}

	// 将同页引用的项目去重后一次性读取名称。
	if len(leads) > 0 {
		slugSet := make(map[string]struct{})
		for _, l := range leads {
			if l.InterestedProject != "" {
				slugSet[l.InterestedProject] = struct{}{}
			}
		}
		if len(slugSet) > 0 {
			slugs := make([]string, 0, len(slugSet))
			for slug := range slugSet {
				slugs = append(slugs, slug)
			}
			projects, err := s.projectRepo.FindBySlugsLight(slugs)
			if err == nil {
				nameBySlug := make(map[string]string, len(projects))
				for _, p := range projects {
					nameBySlug[p.Slug] = p.Name
				}
				for i := range leads {
					if name, ok := nameBySlug[leads[i].InterestedProject]; ok {
						leads[i].ProjectName = name
					}
				}
			}
		}
	}

	return leads, total, nil
}

// Update 按咨询编号更新状态与备注。
func (s *Service) Update(id uint64, status, notes string) (*model.Lead, error) {
	if id == 0 {
		return nil, errors.New("lead id is required")
	}
	validStatuses := map[string]bool{
		"new":       true,
		"contacted": true,
		"qualified": true,
		"closed":    true,
	}
	if !validStatuses[status] {
		return nil, fmt.Errorf("invalid status: %s", status)
	}
	if err := s.repo.UpdateStatus(id, status, notes); err != nil {
		return nil, fmt.Errorf("failed to update lead status: %w", err)
	}
	return &model.Lead{
		ID:     id,
		Status: status,
		Notes:  notes,
	}, nil
}
