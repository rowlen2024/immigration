package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
)

// projectFeaturedCleanup 限定项目删除事务提交后可清理的首页引用。
type projectFeaturedCleanup interface {
	// CleanupFeaturedRefs 移除一同删除的案例和评价编号。
	CleanupFeaturedRefs(caseIDs, testimonialIDs []uint64) error
	// RemoveFeaturedProjectID 移除已删除项目编号。
	RemoveFeaturedProjectID(projectID uint64) error
}

// ProjectService handles business logic for immigration projects.
type ProjectService struct {
	repo           repository.ProjectRepository
	regionRepo     repository.ProjectRegionRepository
	categoryRepo   *repository.ProjectCategoryRepo
	categoryWriter projectCategoryWriter
	navRepo        repository.NavigationRepository
	homeConfigSvc  projectFeaturedCleanup
	deleteRepos    *repository.Repository
	versionRepo    *repository.PublicVersionRepo
}

// NewProjectService creates a new ProjectService with the given dependencies.
func NewProjectService(repo repository.ProjectRepository, navRepo repository.NavigationRepository) *ProjectService {
	categoryWriter, _ := repo.(projectCategoryWriter)
	return &ProjectService{repo: repo, navRepo: navRepo, categoryWriter: categoryWriter}
}

func (s *ProjectService) RegisterPublicVersions(reg *PublicVersionRegistry) {
	reg.Register("public:projects:list", func(string) (repository.PublicVersion, error) {
		return s.versionRepo.PublishedProjectsVersion()
	})
	reg.Register("public:project-regions", s.publicProjectRegionsVersion)
	reg.Register("public:project:", s.publicProjectVersion)
	reg.Register("public:compare:", s.publicCompareVersion)
}

func (s *ProjectService) publicCompareVersion(key string) (repository.PublicVersion, error) {
	raw := publicSlug(key, "public:compare:")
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

func (s *ProjectService) publicProjectVersion(key string) (repository.PublicVersion, error) {
	return s.versionRepo.PublishedProjectVersion(publicSlug(key, "public:project:"))
}

func projectVisible(p *model.Project) bool {
	return p != nil && p.Status == 1 && !p.DeletedAt.Valid
}

// Shared with public navigation and homepage links. Keep the underlying
// historical lookup unrestricted for admin and lead notifications.
func publishedLinkSlugs(repo repository.ProjectRepository, slugs []string) (map[string]bool, error) {
	visible := make(map[string]bool)
	if len(slugs) == 0 {
		return visible, nil
	}
	projects, err := repo.FindBySlugsLight(slugs)
	if err != nil {
		return nil, err
	}
	for i := range projects {
		if projectVisible(&projects[i]) {
			visible[projects[i].Slug] = true
		}
	}
	return visible, nil
}

// GetBySlug returns a published project without exposing withdrawn comparison targets.
func (s *ProjectService) GetBySlug(slug string) (*dto.ProjectPublicDetail, error) {
	if slug == "" {
		return nil, errors.New("slug is required")
	}
	project, err := s.repo.FindPublishedBySlug(slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get project by slug: %w", err)
	}
	if !projectVisible(project) {
		return nil, gorm.ErrRecordNotFound
	}
	compareConfig, err := s.publicCompareConfig(project.CompareConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to check comparison targets: %w", err)
	}
	populateAvatarVariants(project.Testimonials)
	return &dto.ProjectPublicDetail{
		ProjectListItem: projectListItem(project),
		InvestmentValue: project.InvestmentValue, InvestmentCurrency: project.InvestmentCurrency,
		OverviewTitle: project.OverviewTitle,
		PolicyTitle:   project.PolicyTitle, PolicyText: project.PolicyText,
		CostsTotal: project.CostsTotal, CostsNote: project.CostsNote, CtaText: project.CtaText,
		HeroTitle: project.HeroTitle, HeroDesc: project.HeroDesc, HeroGradient: project.HeroGradient,
		SortOrder: project.SortOrder, IsPinned: project.IsPinned, Status: project.Status,
		Requirements: project.Requirements, CostItems: project.CostItems, TimelinePhases: project.TimelinePhases,
		Milestones: project.Milestones, Advantages: project.Advantages, FAQs: project.FAQs,
		Cases: projectCaseCards(project.Cases), Testimonials: project.Testimonials, CompareConfig: compareConfig,
		News: relatedPageCards(project.News),
	}, nil
}

// Preserve configuration order without rewriting the stored list. Duplicate
// slugs do not count as separate projects for the two-column minimum.
func (s *ProjectService) publicCompareConfig(cfg *model.CompareConfig) (*model.CompareConfig, error) {
	var slugs []string
	if cfg == nil || json.Unmarshal(cfg.CompareWith, &slugs) != nil || len(slugs) < 2 {
		return nil, nil
	}
	visible, err := publishedLinkSlugs(s.repo, slugs)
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
	filtered := *cfg
	filtered.CompareWith, err = json.Marshal(targets)
	return &filtered, err
}

func (s *ProjectService) list(req dto.ProjectListRequest, cardsOnly bool) ([]model.Project, int64, error) {
	projects, total, err := s.repo.FindAll(repository.ProjectFilter{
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

// List returns complete projects for admin editing.
func (s *ProjectService) List(req dto.ProjectListRequest) ([]model.Project, int64, error) {
	projects, total, err := s.list(req, false)
	for i := range projects {
		projects[i].CoverImageVariants = ResolveImageVariants(projects[i].CoverImage, UploadContextProject)
	}
	return projects, total, err
}

func (s *ProjectService) ListPublic(req dto.ProjectListRequest) ([]dto.ProjectListItem, int64, error) {
	// Apply publication status to both count and rows, regardless of the query string.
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

func projectListItem(p *model.Project) dto.ProjectListItem {
	return dto.ProjectListItem{ProjectCard: projectCard(p), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func projectCard(p *model.Project) dto.ProjectCard {
	return dto.ProjectCard{
		ID: p.ID, Name: p.Name, Slug: p.Slug, Country: p.Country, FlagEmoji: p.FlagEmoji,
		Tagline: p.Tagline, OverviewText: p.OverviewText,
		InvestmentAmount: p.InvestmentAmount, ProcessingPeriod: p.ProcessingPeriod,
		TargetCrowd: p.TargetCrowd, CoverImage: p.CoverImage,
		CoverImageVariants: ResolveImageVariants(p.CoverImage, UploadContextProject),
	}
}

// Compare returns multiple projects by their slugs for side-by-side comparison.
func (s *ProjectService) Compare(slugs []string) ([]model.Project, error) {
	if len(slugs) == 0 {
		return nil, errors.New("at least one slug is required")
	}
	if len(slugs) > 5 {
		return nil, errors.New("cannot compare more than 5 projects at once")
	}
	projects, err := s.repo.FindBySlugs(slugs)
	if err != nil {
		return nil, fmt.Errorf("failed to compare projects: %w", err)
	}
	visible := make([]model.Project, 0, len(projects))
	for i := range projects {
		if projectVisible(&projects[i]) {
			visible = append(visible, projects[i])
		}
	}
	return visible, nil
}

// fieldBuilder maps a compare field key to its label and value extraction function.
type fieldBuilder struct {
	Label   string
	Extract func(model.Project) string
	ItemsFn func([]model.Project) [][]string
}

// compareFieldBuilders maps each compare field key to its builder.
var compareFieldBuilders = map[string]fieldBuilder{
	"investment_amount":  {Label: "投资金额", Extract: func(p model.Project) string { return p.InvestmentAmount }},
	"processing_period":  {Label: "办理周期", Extract: func(p model.Project) string { return p.ProcessingPeriod }},
	"target_crowd":       {Label: "适合人群", Extract: func(p model.Project) string { return p.TargetCrowd }},
	"country":            {Label: "国家", Extract: func(p model.Project) string { return p.Country }},
	"costs_total":        {Label: "费用总计", Extract: func(p model.Project) string { return p.CostsTotal }},
	"requirements_count": {Label: "申请条件", Extract: func(p model.Project) string { return joinRequirements(p.Requirements) }, ItemsFn: pluckRequirements},
	"timeline_steps":     {Label: "流程步骤数", Extract: func(p model.Project) string { return fmt.Sprintf("%d 个阶段", len(p.TimelinePhases)) }},
	"overview_text":      {Label: "项目介绍", Extract: func(p model.Project) string { return p.OverviewText }},
	"tagline":            {Label: "标语", Extract: func(p model.Project) string { return p.Tagline }},
	"policy_title":       {Label: "政策标题", Extract: func(p model.Project) string { return p.PolicyTitle }},
}

// CompareRows returns formatted comparison rows for N projects.
// If fields is empty, all default fields from config.CompareFields are returned.
// Otherwise, only the requested field keys are included (unknown keys are skipped).
func (s *ProjectService) CompareRows(slugs []string, fields []string) (*dto.CompareResult, error) {
	projects, err := s.Compare(slugs)
	if err != nil {
		return nil, err
	}
	if len(projects) < 2 {
		return nil, errors.New("需要至少两个项目进行对比")
	}

	projInfo := make([]dto.CompareProject, len(projects))
	for i, p := range projects {
		projInfo[i] = dto.CompareProject{Title: p.Name, Slug: p.Slug}
	}

	// Determine which field keys to use
	selectedKeys := fields
	if len(selectedKeys) == 0 {
		selectedKeys = make([]string, len(config.CompareFields))
		for i, f := range config.CompareFields {
			selectedKeys[i] = f.Key
		}
	}

	// Build rows for selected keys, skipping unknown keys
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

	return &dto.CompareResult{Projects: projInfo, Rows: rows}, nil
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

// Create creates a new project.
func (s *ProjectService) Create(project *model.Project) (*model.Project, error) {
	return s.CreateWithCategories(project, nil, nil)
}

func (s *ProjectService) CreateWithCategories(project *model.Project, categoryIDs []uint64, requestedStatus *int8) (*model.Project, error) {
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
		err = s.categoryWriter.CreateWithCategories(project, categoryIDs, requestedStatus)
	} else {
		err = s.repo.Create(project)
	}
	if err != nil {
		if errors.Is(err, repository.ErrUnknownProjectCategories) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to create project: %w", err)
	}
	return project, nil
}

// Update updates an existing project.
func (s *ProjectService) Update(id uint64, req dto.UpdateProjectRequest) (*model.Project, error) {
	if id == 0 {
		return nil, errors.New("project id is required")
	}

	existing, err := s.repo.FindByID(id)
	if err != nil {
		return nil, fmt.Errorf("project not found: %w", err)
	}

	// 检查 slug 唯一性（如果 slug 变更了）
	if req.Slug != "" && req.Slug != existing.Slug {
		other, err := s.repo.FindBySlug(req.Slug)
		if err == nil && other != nil && other.ID != id {
			return nil, fmt.Errorf("slug %s 已被使用", req.Slug)
		}
		if s.navRepo != nil {
			count, err := s.navRepo.CountByProjectID(id)
			if err != nil {
				return nil, fmt.Errorf("failed to check navigation references: %w", err)
			}
			if count > 0 {
				return nil, fmt.Errorf("%d 个导航项引用了此项目，请先解除引用", count)
			}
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
		err = s.categoryWriter.UpdateWithCategories(existing, req.CategoryIDs)
	} else {
		err = s.repo.Update(existing)
	}
	if err != nil {
		if errors.Is(err, repository.ErrUnknownProjectCategories) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to update project: %w", err)
	}
	return existing, nil
}

func (s *ProjectService) Unpublish(id uint64) error {
	if id == 0 {
		return errors.New("project id is required")
	}
	return s.repo.Unpublish(id)
}

// ListNews returns news pages linked to a project.
func (s *ProjectService) ListNews(projectID uint64) ([]model.Page, error) {
	return s.repo.FindNews(projectID)
}

// AddNews links news pages to a project.
func (s *ProjectService) AddNews(projectID uint64, pageIDs []uint64) error {
	return s.repo.AddNews(projectID, pageIDs)
}

// RemoveNews unlinks a news page from a project.
func (s *ProjectService) RemoveNews(projectID, pageID uint64) error {
	return s.repo.RemoveNews(projectID, pageID)
}

func (s *ProjectService) Delete(id uint64) error {
	if id == 0 {
		return errors.New("project id is required")
	}
	if s.navRepo != nil {
		count, err := s.navRepo.CountByProjectID(id)
		if err != nil {
			return fmt.Errorf("failed to check navigation references: %w", err)
		}
		if count > 0 {
			return fmt.Errorf("%d 个导航项引用了此项目，请先解除引用", count)
		}
	}

	// Production uses this service's root connection. Standalone callers keep
	// the legacy transaction entry point and its no-DB fallback.
	run := repository.Tx
	if s.deleteRepos != nil {
		run = s.deleteRepos.Tx
	}
	var caseIDs, testimonialIDs []uint64
	remove := func(repos *repository.Repository) error {
		if repos == nil {
			if err := s.repo.DeleteNewsByProjectID(id); err != nil {
				return err
			}
			return s.repo.Delete(id)
		}
		if s.homeConfigSvc != nil {
			cases, _, err := repos.Case.FindAll(repository.CaseFilter{ProjectID: &id})
			if err != nil {
				return err
			}
			for _, c := range cases {
				caseIDs = append(caseIDs, c.ID)
			}
			testimonials, _, err := repos.Testimonial.FindAll(repository.TestimonialFilter{ProjectID: &id})
			if err != nil {
				return err
			}
			for _, item := range testimonials {
				testimonialIDs = append(testimonialIDs, item.ID)
			}
		}
		if err := cascadeDeleteResources(repos, id); err != nil {
			return err
		}
		return repos.Project.Delete(id)
	}
	err := run(remove)
	if errors.Is(err, repository.ErrTxNotReady) {
		err = remove(s.deleteRepos)
	}
	if err != nil {
		return fmt.Errorf("failed to delete project: %w", err)
	}
	s.postDeleteHomeConfigCleanup(id, caseIDs, testimonialIDs)
	return nil
}

func cascadeDeleteResources(repo *repository.Repository, id uint64) error {
	for _, remove := range []func(uint64) error{
		repo.Requirement.DeleteByProjectID,
		repo.CostItem.DeleteByProjectID,
		repo.TimelinePhase.DeleteByProjectID,
		repo.Milestone.DeleteByProjectID,
		repo.ProjectAdvantage.DeleteByProjectID,
		repo.CompareConfig.DeleteByProjectID,
		repo.Project.DeleteNewsByProjectID,
		repo.Case.DeleteByProjectID,
		repo.Testimonial.DeleteByProjectID,
		repo.FAQ.DeleteByProjectID,
	} {
		if err := remove(id); err != nil {
			return err
		}
	}
	return nil
}

func (s *ProjectService) postDeleteHomeConfigCleanup(id uint64, caseIDs, testimonialIDs []uint64) {
	if s.homeConfigSvc == nil {
		return
	}
	if len(caseIDs) > 0 || len(testimonialIDs) > 0 {
		if err := s.homeConfigSvc.CleanupFeaturedRefs(caseIDs, testimonialIDs); err != nil {
			logging.Logger.Warn("home_config: failed to clean up featured refs after cascade delete",
				"project_id", id, "case_ids", caseIDs, "testimonial_ids", testimonialIDs, "error", err)
		}
	}
	if err := s.homeConfigSvc.RemoveFeaturedProjectID(id); err != nil {
		logging.Logger.Warn("home_config: failed to clean up featured project ref after delete",
			"project_id", id, "error", err)
	}
}
