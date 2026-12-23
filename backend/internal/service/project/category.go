//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目类目与展示顺序
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/publicversion"
)

var (
	ErrProjectCategoryName       = errors.New("请输入类目名称")
	ErrProjectCategorySlug       = errors.New("类目 slug 只能由小写字母、数字和单个连字符组成")
	ErrProjectCategorySlugTaken  = errors.New("类目 slug 已被使用")
	ErrProjectCategorySlugFrozen = errors.New("类目首次发布后不能修改 slug")
	ErrProjectCategoryInUse      = errors.New("已有导航项引用此类目，请先解除引用")
	projectCategorySlug          = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// CategoryService 负责项目类目及类目内项目顺序管理。
type CategoryService struct {
	// repo 读写当前模块的数据。
	repo *repository.ProjectCategoryRepo
	// versionRepo 提供官网刷新所需的版本查询。
	versionRepo *repository.PublicVersionRepo
}

// NewCategory 组装类目管理和官网版本查询。
func NewCategory(repo *repository.ProjectCategoryRepo, versions *repository.PublicVersionRepo) *CategoryService {
	return &CategoryService{
		repo:        repo,
		versionRepo: versions,
	}
}

// List 分页读取后台类目列表。
func (s *CategoryService) List(req dto.ProjectCategoryListRequest) ([]repository.ProjectCategoryAdminRow, int64, error) {
	return s.repo.FindAll(repository.ProjectCategoryFilter{
		Name:    req.Name,
		Status:  req.Status,
		Page:    req.Page,
		PerPage: req.PerPage,
	})
}

// Options 查询可选类目并返回标识、名称、路径和状态。
func (s *CategoryService) Options(req dto.ProjectCategoryListRequest) ([]dto.ProjectCategoryOption, int64, error) {
	categories, total, err := s.repo.FindOptions(repository.ProjectCategoryFilter{
		Name:    req.Name,
		Status:  req.Status,
		Page:    req.Page,
		PerPage: req.PerPage,
	})
	if err != nil {
		return nil, 0, err
	}
	options := make([]dto.ProjectCategoryOption, 0, len(categories))
	for _, category := range categories {
		options = append(options, dto.ProjectCategoryOption{
			ID:     category.ID,
			Name:   category.Name,
			Slug:   category.Slug,
			Status: category.Status,
		})
	}
	return options, total, nil
}

// Create 检查类目字段后创建类目。
func (s *CategoryService) Create(req dto.SaveProjectCategoryRequest) (*model.ProjectCategory, error) {
	category := &model.ProjectCategory{Status: model.ProjectCategoryDraft}
	if err := applyProjectCategoryRequest(category, req); err != nil {
		return nil, err
	}
	if err := s.repo.Create(category); err != nil {
		return nil, categoryWriteError(err)
	}
	return category, nil
}

// Update 在更新回调中检查类目字段和首次发布状态。
func (s *CategoryService) Update(id uint64, req dto.SaveProjectCategoryRequest) (*model.ProjectCategory, error) {
	category, err := s.repo.Update(id, func(existing *model.ProjectCategory) error {
		return applyProjectCategoryRequest(existing, req)
	})
	return category, categoryWriteError(err)
}

// applyProjectCategoryRequest 核对路径格式及发布后不可变约束并设置类目属性。
func applyProjectCategoryRequest(category *model.ProjectCategory, req dto.SaveProjectCategoryRequest) error {
	name := strings.TrimSpace(req.Name)
	slug := strings.TrimSpace(req.Slug)
	if name == "" {
		return ErrProjectCategoryName
	}
	if !projectCategorySlug.MatchString(slug) {
		return ErrProjectCategorySlug
	}
	wasPublished := category.PublishedAt != nil || category.Status == model.ProjectCategoryPublished
	if wasPublished && category.Slug != slug {
		return ErrProjectCategorySlugFrozen
	}
	category.Name = name
	category.Slug = slug
	category.Intro = strings.TrimSpace(req.Intro)
	category.SEOTitle = strings.TrimSpace(req.SEOTitle)
	category.SEODescription = strings.TrimSpace(req.SEODescription)
	category.GuideQuestions = normalizeCategoryGuideQuestions(req.GuideQuestions)
	if req.Status != "" {
		category.Status = req.Status
	}
	if category.PublishedAt == nil && (wasPublished || category.Status == model.ProjectCategoryPublished) {
		now := time.Now()
		category.PublishedAt = &now
	}
	return nil
}

// categoryWriteError 将重复路径写入错误转换为类目业务错误。
func categoryWriteError(err error) error {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return ErrProjectCategorySlugTaken
	}
	return err
}

// normalizeCategoryGuideQuestions 清理后台提交的 FAQ 问答：
// 去掉空条目与首尾空白，丢弃没有标题或没有答案的条目。
func normalizeCategoryGuideQuestions(items []dto.CategoryGuideQuestion) model.CategoryGuideQuestions {
	cleaned := make(model.CategoryGuideQuestions, 0, len(items))
	for _, item := range items {
		title := strings.TrimSpace(item.Title)
		answer := strings.TrimSpace(item.Answer)
		if title == "" || answer == "" {
			continue
		}
		cleaned = append(cleaned, model.CategoryGuideQuestion{
			Title:  title,
			Answer: answer,
		})
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

// guideQuestionsForOutput 把存储结构转成对外 DTO 结构，空时返回空数组。
func guideQuestionsForOutput(items model.CategoryGuideQuestions) []dto.CategoryGuideQuestion {
	out := make([]dto.CategoryGuideQuestion, 0, len(items))
	for _, item := range items {
		out = append(out, dto.CategoryGuideQuestion{
			Title:  item.Title,
			Answer: item.Answer,
		})
	}
	return out
}

// Delete 删除未被导航引用的类目。
func (s *CategoryService) Delete(id uint64) error {
	err := s.repo.Delete(id)
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1451 {
		return ErrProjectCategoryInUse
	}
	return err
}

// Projects 按类目分页列出关联项目。
func (s *CategoryService) Projects(id uint64, page, perPage int) ([]repository.ProjectCategoryProjectRow, int64, error) {
	if _, err := s.repo.FindByID(id); err != nil {
		return nil, 0, err
	}
	return s.repo.FindProjects(id, page, perPage)
}

// UpdateProjectOrder 修改指定项目在类目内的展示顺序。
func (s *CategoryService) UpdateProjectOrder(id, projectID uint64, sortOrder int32) error {
	return s.repo.UpdateProjectOrder(id, projectID, sortOrder)
}

// PublicList 查询官网可展示的类目摘要。
func (s *CategoryService) PublicList() ([]dto.ProjectCategoryPublicSummary, error) {
	rows, err := s.repo.FindPublicSummaries()
	if err != nil {
		return nil, err
	}
	summaries := make([]dto.ProjectCategoryPublicSummary, 0, len(rows))
	for _, row := range rows {
		summaries = append(summaries, dto.ProjectCategoryPublicSummary(row))
	}
	return summaries, nil
}

// PublicDetail 读取已发布类目及其已发布项目卡片。
func (s *CategoryService) PublicDetail(slug string) (*dto.ProjectCategoryPublicDetail, error) {
	category, err := s.repo.FindPublishedBySlug(slug)
	if err != nil {
		return nil, err
	}
	projects, err := s.repo.FindPublishedProjects(category.ID)
	if err != nil {
		return nil, err
	}
	detail := &dto.ProjectCategoryPublicDetail{
		ProjectCategoryPublicSummary: dto.ProjectCategoryPublicSummary{
			ID:           category.ID,
			Name:         category.Name,
			Slug:         category.Slug,
			UpdatedAt:    category.UpdatedAt,
			ProjectCount: int64(len(projects)),
		},
		Intro:          category.Intro,
		SEOTitle:       category.SEOTitle,
		SEODescription: category.SEODescription,
		GuideQuestions: guideQuestionsForOutput(category.GuideQuestions),
		Projects:       make([]dto.ProjectCard, len(projects)),
	}
	for i := range projects {
		project := &projects[i]
		if project.UpdatedAt.After(detail.UpdatedAt) {
			detail.UpdatedAt = project.UpdatedAt
		}
		detail.Projects[i] = projectCard(project)
	}
	return detail, nil
}

// RegisterPublicVersions 注册本模块对应的官网版本查询。
func (s *CategoryService) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:project-categories:list", s.publicVersion)
	reg.Register("public:project-categories:detail:", s.publicVersion)
}

// publicVersion 查询类目及关联可见项目的变更版本。
func (s *CategoryService) publicVersion(key string) (repository.PublicVersion, error) {
	const sql = `SELECT MAX(updated_at) AS updated_at, COUNT(*) AS count FROM (
		SELECT c.updated_at FROM project_categories c WHERE c.status = 'published' %s
		UNION ALL
		SELECT p.updated_at FROM project_categories c
		JOIN project_category_memberships m ON m.category_id = c.id
		JOIN projects p ON p.id = m.project_id AND p.status = 1 AND p.deleted_at IS NULL
		WHERE c.status = 'published' %s
	) AS versions`
	const detailPrefix = "public:project-categories:detail:"
	if strings.HasPrefix(key, detailPrefix) {
		slug := publicversion.Slug(key, detailPrefix)
		return s.versionRepo.VersionFromQuery(fmt.Sprintf(sql, "AND c.slug = ?", "AND c.slug = ?"), slug, slug)
	}
	return s.versionRepo.VersionFromQuery(fmt.Sprintf(sql, "", ""))
}
