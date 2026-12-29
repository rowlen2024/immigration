//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目查询、录入、对比与发布管理
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/card"
	"mygo-immigration/backend/internal/service/internal/projectlink"
	"mygo-immigration/backend/internal/service/media"
	"mygo-immigration/backend/internal/service/publicversion"
)

// NavigationReader 提供项目路径变更和删除前的导航引用计数。
type NavigationReader interface {
	// CountByProjectID 统计当前项目的关联导航项。
	CountByProjectID(id uint64) (int64, error)
}

// Dependencies 指明项目读写、关联查询和级联删除的依赖边界。
type Dependencies struct {
	// Projects 处理项目自身的读写和列表查询。
	Projects repository.ProjectRepository
	// Regions 用于地区查询和历史国家名称匹配。
	Regions repository.ProjectRegionRepository
	// Categories 批量查询后台项目的类目归属。
	Categories func([]uint64) ([]repository.ProjectCategoryAssignment, error)
	// Writer 与项目主表同步写入类目。
	Writer CategoryWriter
	// Navigation 查询阻止项目变更的导航引用。
	Navigation NavigationReader
	// Versions 提供项目、对比和地区的官网版本查询。
	Versions *repository.PublicVersionRepo
	// Delete 在同一事务中清理项目及其关联数据，返回待清理的首页引用。
	Delete func(uint64) (homepage.DeletedFeaturedRefs, error)
	// Cleanup 在项目删除事务成功后清理首页精选引用。
	Cleanup func(homepage.DeletedFeaturedRefs) error
}

// NewDependencies 将当前应用的项目仓储、事务和首页清理绑定到同一数据源。
func NewDependencies(repo *repository.Repository, home *homepage.Service) Dependencies {
	return Dependencies{
		Projects:   repo.Project,
		Regions:    repo.Project,
		Categories: repo.ProjectCategory.AssignmentsByProjectIDs,
		Writer:     repo.Project,
		Navigation: repo.Nav,
		Versions:   repo.PublicVersion,
		Delete:     func(id uint64) (homepage.DeletedFeaturedRefs, error) { return deleteProject(repo, id) },
		Cleanup:    home.CleanupFeaturedRefs,
	}
}

// Service 负责项目、关联资料、地区与对比数据的业务处理。
type Service struct {
	// deps 保存项目服务实际使用的依赖。
	deps Dependencies
}

// New 创建项目服务。
func New(deps Dependencies) *Service {
	return &Service{deps: deps}
}

// RegisterPublicVersions 注册项目列表、详情、地区及对比的刷新规则。
func (s *Service) RegisterPublicVersions(reg publicversion.Registry) {
	reg.Register("public:projects:list", func(string) (repository.PublicVersion, error) {
		return s.deps.Versions.PublishedProjectsVersion()
	})
	reg.Register("public:project-regions", s.publicProjectRegionsVersion)
	reg.Register("public:project:", s.publicProjectVersion)
	reg.Register("public:compare:", s.publicCompareVersion)
}

// publicCompareVersion 合并当前对比项目的公开版本。
func (s *Service) publicCompareVersion(key string) (repository.PublicVersion, error) {
	raw := publicversion.Slug(key, "public:compare:")
	parts := strings.Split(raw, ":")
	versions := make([]repository.PublicVersion, 0, len(parts))
	for _, slug := range parts {
		if slug == "" {
			continue
		}
		v, err := s.publicProjectVersion("public:project:" + slug)
		if err != nil {
			return repository.PublicVersion{}, err
		}
		versions = append(versions, v)
	}
	return repository.MergePublicVersions(versions...), nil
}

// publicProjectVersion 查询指定项目的公开版本。
func (s *Service) publicProjectVersion(key string) (repository.PublicVersion, error) {
	return s.deps.Versions.PublishedProjectVersion(publicversion.Slug(key, "public:project:"))
}

// GetBySlug 读取已发布项目，排除已下架的对比目标。
func (s *Service) GetBySlug(slug string) (*dto.ProjectPublicDetail, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}
	project, err := s.deps.Projects.FindPublishedBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get project by slug: %w", err)
	}
	if !projectlink.Visible(project) {
		return nil, gorm.ErrRecordNotFound
	}
	compareConfig, err := s.publicCompareConfig(project.CompareConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to check comparison targets: %w", err)
	}
	return &dto.ProjectPublicDetail{
		ProjectListItem:    projectListItem(project),
		InvestmentValue:    project.InvestmentValue,
		InvestmentCurrency: project.InvestmentCurrency,
		OverviewTitle:      project.OverviewTitle,
		PolicyTitle:        project.PolicyTitle,
		PolicyText:         project.PolicyText,
		CostsTotal:         project.CostsTotal,
		CostsNote:          project.CostsNote,
		CtaText:            project.CtaText,
		HeroTitle:          project.HeroTitle,
		HeroDesc:           project.HeroDesc,
		HeroGradient:       project.HeroGradient,
		SortOrder:          project.SortOrder,
		IsPinned:           project.IsPinned,
		Status:             project.Status,
		Requirements:       publicRequirements(project.Requirements),
		CostItems:          publicCostItems(project.CostItems),
		TimelinePhases:     publicTimelinePhases(project.TimelinePhases),
		Milestones:         publicMilestones(project.Milestones),
		Advantages:         publicAdvantages(project.Advantages),
		FAQs:               publicFAQs(project.FAQs),
		Cases:              card.ProjectCases(project.Cases),
		Testimonials:       card.Testimonials(project.Testimonials),
		CompareConfig:      compareConfig,
		News:               card.RelatedPages(project.News),
	}, nil
}

// 按配置顺序展示已发布的项目，不修改已保存的列表。
// 同一项目重复出现时仍按一个项目计算，至少两个不同项目才展示对比表。
func (s *Service) publicCompareConfig(cfg *model.CompareConfig) (*dto.PublicCompareConfig, error) {
	var slugs []string
	if cfg == nil || json.Unmarshal(cfg.CompareWith, &slugs) != nil || len(slugs) < 2 {
		return nil, nil
	}
	visible, err := projectlink.PublishedSlugs(s.deps.Projects, slugs)
	if err != nil {
		return nil, err
	}
	targets := make([]string, 0, len(slugs))
	for _, slug := range slugs {
		if visible[slug] {
			targets = append(targets, slug)
			delete(visible, slug)
		}
	}
	if len(targets) < 2 {
		return nil, nil
	}
	return &dto.PublicCompareConfig{
		ID:            cfg.ID,
		ProjectID:     cfg.ProjectID,
		CompareWith:   targets,
		CompareFields: json.RawMessage(cfg.CompareFields),
		CreatedAt:     cfg.CreatedAt,
		UpdatedAt:     cfg.UpdatedAt,
	}, nil
}

// list 按调用方选择详情字段或公开卡片字段并查询列表。
func (s *Service) list(req dto.ProjectListRequest, cardsOnly bool) ([]model.Project, int64, error) {
	projects, total, err := s.deps.Projects.FindAll(repository.ProjectFilter{
		CardsOnly: cardsOnly,
		Name:      req.Name,
		Country:   req.Country,
		Status:    req.Status,
		Page:      req.Page,
		PerPage:   req.PerPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list projects: %w", err)
	}
	return projects, total, nil
}

// List 返回后台编辑所需的项目完整字段。
func (s *Service) List(req dto.ProjectListRequest) ([]model.Project, int64, error) {
	projects, total, err := s.list(req, false)
	for i := range projects {
		projects[i].CoverImageVariants = media.ResolveImageVariants(projects[i].CoverImage, media.UploadContextProject)
	}
	return projects, total, err
}

// ListPublic 查询已发布项目并返回列表卡片。
func (s *Service) ListPublic(req dto.ProjectListRequest) ([]dto.ProjectListItem, int64, error) {
	// 公开列表的行和总数都限定为已发布状态，忽略请求中的状态筛选。
	req.Status = "1"
	projects, total, err := s.list(req, true)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.ProjectListItem, len(projects))
	for i := range projects {
		items[i] = projectListItem(&projects[i])
	}
	return items, total, nil
}

// projectListItem 为官网项目卡片附带创建与更新时间。
func projectListItem(p *model.Project) dto.ProjectListItem {
	return dto.ProjectListItem{
		ProjectCard: projectCard(p),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

// projectCard 组装列表和类目页共用的项目卡片。
func projectCard(p *model.Project) dto.ProjectCard {
	return dto.ProjectCard{
		ID:                 p.ID,
		Name:               p.Name,
		Slug:               p.Slug,
		Country:            p.Country,
		FlagEmoji:          p.FlagEmoji,
		Tagline:            p.Tagline,
		OverviewText:       p.OverviewText,
		InvestmentAmount:   p.InvestmentAmount,
		ProcessingPeriod:   p.ProcessingPeriod,
		TargetCrowd:        p.TargetCrowd,
		CoverImage:         p.CoverImage,
		CoverImageVariants: media.ResolveImageVariants(p.CoverImage, media.UploadContextProject),
	}
}

// Compare 按项目路径查询多项并列对比的项目。
func (s *Service) Compare(slugs []string) ([]model.Project, error) {
	if len(slugs) == 0 {
		return nil, errors.New("at least one slug is required")
	}
	if len(slugs) > 5 {
		return nil, errors.New("cannot compare more than 5 projects at once")
	}
	projects, err := s.deps.Projects.FindBySlugs(slugs)
	if err != nil {
		return nil, fmt.Errorf("failed to compare projects: %w", err)
	}
	visible := make([]model.Project, 0, len(projects))
	for i := range projects {
		if projectlink.Visible(&projects[i]) {
			visible = append(visible, projects[i])
		}
	}
	return visible, nil
}

// fieldBuilder 将对比字段关联到展示名称和取值函数。
type fieldBuilder struct {
	Label   string
	Extract func(model.Project) string
	ItemsFn func([]model.Project) [][]string
}

// compareFieldBuilders 记录每个对比字段的生成规则。
var compareFieldBuilders = map[string]fieldBuilder{
	"investment_amount": {
		Label:   "投资金额",
		Extract: func(p model.Project) string { return p.InvestmentAmount },
	},
	"processing_period": {
		Label:   "办理周期",
		Extract: func(p model.Project) string { return p.ProcessingPeriod },
	},
	"target_crowd": {
		Label:   "适合人群",
		Extract: func(p model.Project) string { return p.TargetCrowd },
	},
	"country": {
		Label:   "国家",
		Extract: func(p model.Project) string { return p.Country },
	},
	"costs_total": {
		Label:   "费用总计",
		Extract: func(p model.Project) string { return p.CostsTotal },
	},
	"requirements_count": {
		Label:   "申请条件",
		Extract: func(p model.Project) string { return joinRequirements(p.Requirements) },
		ItemsFn: pluckRequirements,
	},
	"timeline_steps": {
		Label:   "流程步骤数",
		Extract: func(p model.Project) string { return fmt.Sprintf("%d 个阶段", len(p.TimelinePhases)) },
	},
	"overview_text": {
		Label:   "项目介绍",
		Extract: func(p model.Project) string { return p.OverviewText },
	},
	"tagline": {
		Label:   "标语",
		Extract: func(p model.Project) string { return p.Tagline },
	},
	"policy_title": {
		Label:   "政策标题",
		Extract: func(p model.Project) string { return p.PolicyTitle },
	},
}

// CompareRows 生成多个项目的对比表行。
// 未指定字段时使用默认对比字段。
// 指定字段时只返回已知的请求字段。
func (s *Service) CompareRows(slugs []string, fields []string) (*dto.CompareResult, error) {
	projects, err := s.Compare(slugs)
	if err != nil {
		return nil, err
	}
	if len(projects) < 2 {
		return nil, errors.New("需要至少两个项目进行对比")
	}

	projInfo := make([]dto.CompareProject, len(projects))
	for i, p := range projects {
		projInfo[i] = dto.CompareProject{
			Title: p.Name,
			Slug:  p.Slug,
		}
	}

	// 确定本次需要展示的字段。
	selectedKeys := fields
	if len(selectedKeys) == 0 {
		selectedKeys = make([]string, len(config.CompareFields))
		for i, f := range config.CompareFields {
			selectedKeys[i] = f.Key
		}
	}

	// 逐字段生成对比行，跳过未知字段。
	rows := make([]dto.CompareRow, 0, len(selectedKeys))
	for _, key := range selectedKeys {
		builder, ok := compareFieldBuilders[key]
		if !ok {
			continue
		}
		row := dto.CompareRow{
			Label:  builder.Label,
			Values: pluck(projects, builder.Extract),
		}
		if builder.ItemsFn != nil {
			row.Items = builder.ItemsFn(projects)
		}
		rows = append(rows, row)
	}

	return &dto.CompareResult{
		Projects: projInfo,
		Rows:     rows,
	}, nil
}

func pluck(projects []model.Project, fn func(model.Project) string) []string {
	values := make([]string, len(projects))
	for i, p := range projects {
		values[i] = fn(p)
	}
	return values
}

func joinRequirements(reqs []model.Requirement) string {
	labels := requirementLabels(reqs)
	if len(labels) == 0 {
		return ""
	}
	return strings.Join(labels, "；")
}

func requirementLabels(reqs []model.Requirement) []string {
	labels := make([]string, len(reqs))
	for i, r := range reqs {
		prefix := ""
		if r.IsRequired {
			prefix = "✓ "
		} else {
			prefix = "○ "
		}
		labels[i] = prefix + r.Label
	}
	return labels
}

func pluckRequirements(projects []model.Project) [][]string {
	items := make([][]string, len(projects))
	for i, p := range projects {
		items[i] = requirementLabels(p.Requirements)
	}
	return items
}

// Create 新建项目。
func (s *Service) Create(project *model.Project) (*model.Project, error) {
	return s.CreateWithCategories(project, nil, nil)
}

// CreateWithCategories 按指定的状态和类目创建项目。
func (s *Service) CreateWithCategories(project *model.Project, categoryIDs []uint64, requestedStatus *int8) (*model.Project, error) {
	if project == nil {
		return nil, errors.New("project is nil")
	}
	if project.Slug == "" {
		return nil, errors.New("project slug is required")
	}
	if project.Name == "" {
		return nil, errors.New("project name is required")
	}
	if err := s.applyProjectRegion(project, project.RegionID, project.Country); err != nil {
		return nil, err
	}
	if requestedStatus != nil {
		project.Status = *requestedStatus
	}
	var err error
	if len(categoryIDs) > 0 || requestedStatus != nil && *requestedStatus == 0 {
		err = s.deps.Writer.CreateWithCategories(project, categoryIDs, requestedStatus)
	} else {
		err = s.deps.Projects.Create(project)
	}
	if err != nil {
		if errors.Is(err, repository.ErrUnknownProjectCategories) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to create project: %w", err)
	}
	return project, nil
}

// Update 编辑已有项目。
func (s *Service) Update(id uint64, req dto.UpdateProjectRequest) (*model.Project, error) {
	if id == 0 {
		return nil, errors.New("project id is required")
	}

	existing, err := s.deps.Projects.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("project not found: %w", err)
	}

	// 检查 slug 唯一性（如果 slug 变更了）
	if req.Slug != "" && req.Slug != existing.Slug {
		other, err := s.deps.Projects.FindBySlug(req.Slug)
		if err == nil && other != nil && other.ID != id {
			return nil, fmt.Errorf("slug %s 已被使用", req.Slug)
		}
		count, err := s.deps.Navigation.CountByProjectID(id)
		if err != nil {
			return nil, fmt.Errorf("failed to check navigation references: %w", err)
		}
		if count > 0 {
			return nil, fmt.Errorf("%d 个导航项引用了此项目，请先解除引用", count)
		}
	}

	existing.Slug = req.Slug
	existing.Name = req.Name
	if err := s.applyProjectRegion(existing, req.RegionID, req.Country); err != nil {
		return nil, err
	}
	existing.FlagEmoji = req.FlagEmoji
	existing.Tagline = req.Tagline
	existing.InvestmentAmount = req.InvestmentAmount
	existing.InvestmentValue = req.InvestmentValue
	existing.InvestmentCurrency = req.InvestmentCurrency
	existing.ProcessingPeriod = req.ProcessingPeriod
	existing.TargetCrowd = req.TargetCrowd
	existing.OverviewTitle = req.OverviewTitle
	existing.OverviewText = req.OverviewText
	existing.PolicyTitle = req.PolicyTitle
	existing.PolicyText = req.PolicyText
	existing.CostsTotal = req.CostsTotal
	existing.CostsNote = req.CostsNote
	existing.CtaText = req.CtaText
	existing.HeroTitle = req.HeroTitle
	existing.HeroDesc = req.HeroDesc
	existing.HeroGradient = req.HeroGradient
	existing.CoverImage = req.CoverImage
	existing.SortOrder = req.SortOrder
	existing.IsPinned = req.IsPinned
	existing.Status = req.Status

	if req.CategoryIDs != nil {
		err = s.deps.Writer.UpdateWithCategories(existing, req.CategoryIDs)
	} else {
		err = s.deps.Projects.Update(existing)
	}
	if err != nil {
		if errors.Is(err, repository.ErrUnknownProjectCategories) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to update project: %w", err)
	}
	return existing, nil
}

// Unpublish 下架指定项目。
func (s *Service) Unpublish(id uint64) error {
	if id == 0 {
		return errors.New("project id is required")
	}
	return s.deps.Projects.Unpublish(id)
}

// ListNews 查询关联项目的资讯。
func (s *Service) ListNews(projectID uint64) ([]model.Page, error) {
	return s.deps.Projects.FindNews(projectID)
}

// AddNews 将资讯与项目关联。
func (s *Service) AddNews(projectID uint64, pageIDs []uint64) error {
	return s.deps.Projects.AddNews(projectID, pageIDs)
}

// RemoveNews 解除资讯与项目的关联。
func (s *Service) RemoveNews(projectID, pageID uint64) error {
	return s.deps.Projects.RemoveNews(projectID, pageID)
}

// Delete 先核对导航引用并完成级联删除，再清理首页精选引用。
func (s *Service) Delete(id uint64) error {
	if id == 0 {
		return errors.New("project id is required")
	}
	count, err := s.deps.Navigation.CountByProjectID(id)
	if err != nil {
		return fmt.Errorf("failed to check navigation references: %w", err)
	}
	if count > 0 {
		return fmt.Errorf("%d 个导航项引用了此项目，请先解除引用", count)
	}

	deleted, err := s.deps.Delete(id)
	if err != nil {
		return fmt.Errorf("failed to delete project: %w", err)
	}
	// 项目删除已经成功，后续精选引用清理失败沿用原来的告警语义。
	if err := s.deps.Cleanup(deleted); err != nil {
		logging.Logger.Warn("项目已删除，首页精选引用清理失败",
			"project_id", id, "case_ids", deleted.CaseIDs, "testimonial_ids", deleted.TestimonialIDs, "error", err)
	}
	return nil
}
