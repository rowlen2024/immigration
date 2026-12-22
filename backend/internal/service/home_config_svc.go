package service

import (
	"encoding/json"
	"fmt"
	"slices"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/site"
)

// homeVersionReader 限定首页和网站设置刷新时需要的版本查询。
type homeVersionReader interface {
	// versionQuery 提供首页七个持久化区块的版本查询。
	versionQuery
	// SiteConfigVersion 读取独立网站设置的公开版本。
	SiteConfigVersion() (repository.PublicVersion, error)
	// PublishedProjectsVersion 读取轮播和精选项目依赖的已发布项目版本。
	PublishedProjectsVersion() (repository.PublicVersion, error)
	// FeaturedCasesVersion 读取指定精选案例的展示版本。
	FeaturedCasesVersion(ids []uint64) (repository.PublicVersion, error)
	// FeaturedTestimonialsVersion 读取指定精选评价的展示版本。
	FeaturedTestimonialsVersion(ids []uint64) (repository.PublicVersion, error)
}

// HomeConfigService 处理首页区块，保留原有网站设置方法供调用方使用。
type HomeConfigService struct {
	// siteService 以独立的网站服务提供原有设置方法。
	*siteService
	repo            repository.HomeConfigRepository
	projectRepo     repository.ProjectRepository
	caseRepo        repository.CaseRepository
	testimonialRepo repository.TestimonialRepository
	versionRepo     homeVersionReader
}

// newHomeConfigService 组装首页区块、展示关联、公开版本及独立的网站设置服务。
func newHomeConfigService(
	repo repository.HomeConfigRepository,
	projects repository.ProjectRepository,
	cases repository.CaseRepository,
	testimonials repository.TestimonialRepository,
	versions homeVersionReader,
) *HomeConfigService {
	return &HomeConfigService{
		siteService:     site.New(repo),
		repo:            repo,
		projectRepo:     projects,
		caseRepo:        cases,
		testimonialRepo: testimonials,
		versionRepo:     versions,
	}
}

func (s *HomeConfigService) RegisterPublicVersions(reg *PublicVersionRegistry) {
	reg.Register("public:site-config", func(string) (repository.PublicVersion, error) {
		return s.versionRepo.SiteConfigVersion()
	})
	reg.Register("public:home", s.publicHomeVersion)
}

func (s *HomeConfigService) publicHomeVersion(string) (repository.PublicVersion, error) {
	versions := make([]repository.PublicVersion, 0, 4)
	homeCfgVersion, err := tableVersion(
		s.versionRepo,
		"home_configs",
		"config_key IN ?",
		homepage.Keys(),
	)
	if err != nil {
		return repository.PublicVersion{}, err
	}
	versions = append(versions, homeCfgVersion)

	// 轮播按 slug 关联，精选项目、案例和评价按 ID 关联。上架或下架均应重新取数。
	projects, err := s.versionRepo.PublishedProjectsVersion()
	if err != nil {
		return repository.PublicVersion{}, err
	}
	versions = append(versions, projects)
	if ids := s.featuredCaseIDs(); len(ids) > 0 {
		v, err := s.versionRepo.FeaturedCasesVersion(ids)
		if err != nil {
			return repository.PublicVersion{}, err
		}
		versions = append(versions, v)
	}
	if ids := s.featuredTestimonialIDs(); len(ids) > 0 {
		v, err := s.versionRepo.FeaturedTestimonialsVersion(ids)
		if err != nil {
			return repository.PublicVersion{}, err
		}
		versions = append(versions, v)
	}
	return repository.MergePublicVersions(versions...), nil
}

func (s *HomeConfigService) featuredProjectIDs() []uint64 {
	cfg, err := s.repo.FindByKey("project_showcase")
	if err != nil {
		return nil
	}
	var data ProjectShowcaseConfig
	if json.Unmarshal(cfg.ConfigValue, &data) != nil {
		return nil
	}
	return data.FeaturedProjectIDs
}

func (s *HomeConfigService) featuredCaseIDs() []uint64 {
	cfg, err := s.repo.FindByKey("case_showcase")
	if err != nil {
		return nil
	}
	var data CaseShowcaseConfig
	if json.Unmarshal(cfg.ConfigValue, &data) != nil {
		return nil
	}
	return data.FeaturedCaseIDs
}

func (s *HomeConfigService) featuredTestimonialIDs() []uint64 {
	cfg, err := s.repo.FindByKey("testimonial_showcase")
	if err != nil {
		return nil
	}
	var data TestimonialShowcaseConfig
	if json.Unmarshal(cfg.ConfigValue, &data) != nil {
		return nil
	}
	return data.FeaturedTestimonialIDs
}

// HeroSlide 沿用首页轮播项定义。
type HeroSlide = homepage.HeroSlide

// TrustItem 沿用首页信任数据定义。
type TrustItem = homepage.TrustItem

// AdvantageItem 沿用首页优势卡片定义。
type AdvantageItem = homepage.AdvantageItem

// AdvantageSectionConfig 沿用首页优势区的标题和图片定义。
type AdvantageSectionConfig = homepage.AdvantageSectionConfig

// FeaturedProject holds lightweight project data embedded in home-config.
type FeaturedProject struct {
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	Tagline      string `json:"tagline"`
	CoverImage   string `json:"cover_image"`
	OverviewText string `json:"overview_text"`

	CoverImageVariants map[string]model.ImageVariantInfo `json:"cover_image_variants,omitempty"`
}

// The public showcase uses summary only. Admin responses retain the original
// content field, including an empty string for cases with no body.
type FeaturedCase struct {
	dto.CasePreview
	ProjectName string  `json:"project_name"`
	Summary     *string `json:"summary,omitempty"`
	Content     *string `json:"content,omitempty"`
}

// FeaturedTestimonial holds lightweight testimonial data embedded in home-config.
type FeaturedTestimonial struct {
	ID        uint64 `json:"id"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatar_url"`
	Rating    uint8  `json:"rating"`
	Content   string `json:"content"`
	// ProjectName 是评价关联项目的当前名称。
	ProjectName string `json:"project_name"`

	AvatarVariants map[string]model.ImageVariantInfo `json:"avatar_variants,omitempty"`
}

// ProjectShowcaseConfig holds the project showcase section settings.
type ProjectShowcaseConfig struct {
	SectionTitle       string            `json:"section_title"`
	SectionSubtitle    string            `json:"section_subtitle"`
	FeaturedProjectIDs []uint64          `json:"featured_project_ids"`
	FeaturedProjects   []FeaturedProject `json:"featured_projects,omitempty"`
}

// CaseShowcaseConfig holds the case showcase section settings.
type CaseShowcaseConfig struct {
	SectionTitle    string         `json:"section_title"`
	SectionSubtitle string         `json:"section_subtitle"`
	FeaturedCaseIDs []uint64       `json:"featured_case_ids"`
	FeaturedCases   []FeaturedCase `json:"featured_cases"`
}

// TestimonialShowcaseConfig holds the testimonial showcase section settings.
type TestimonialShowcaseConfig struct {
	SectionTitle           string                `json:"section_title"`
	SectionSubtitle        string                `json:"section_subtitle"`
	FeaturedTestimonialIDs []uint64              `json:"featured_testimonial_ids"`
	FeaturedTestimonials   []FeaturedTestimonial `json:"featured_testimonials"`
}

// HomeConfigData holds the parsed homepage configuration data.
type HomeConfigData struct {
	HeroSlides          []HeroSlide                `json:"hero_slides"`
	AdvantageItems      []AdvantageItem            `json:"advantage_items"`
	AdvantageSection    *AdvantageSectionConfig    `json:"advantage_section"`
	ProjectShowcase     *ProjectShowcaseConfig     `json:"project_showcase"`
	CaseShowcase        *CaseShowcaseConfig        `json:"case_showcase"`
	TestimonialShowcase *TestimonialShowcaseConfig `json:"testimonial_showcase"`
	TrustItems          []TrustItem                `json:"hero_trust"`
}

// Get returns the homepage configuration with parsed sections and embedded featured items.
func (s *HomeConfigService) Get() (*HomeConfigData, error) {
	return s.get(true)
}

// GetAdmin 返回后台配置，并附带分页选择器回显所需的已选项目、案例及评价明细。
func (s *HomeConfigService) GetAdmin() (*HomeConfigData, error) {
	return s.get(false)
}

// get 解析首页配置，并按配置顺序填充已选内容。
func (s *HomeConfigService) get(public bool) (*HomeConfigData, error) {
	data := &HomeConfigData{}

	if heroCfg, err := s.repo.FindByKey("hero_slides"); err == nil {
		if err := json.Unmarshal(heroCfg.ConfigValue, &data.HeroSlides); err != nil {
			logging.Logger.Warn("home_config: failed to unmarshal hero_slides", "error", err)
		}
	}
	if public && len(data.HeroSlides) > 0 {
		slugs := make([]string, 0, len(data.HeroSlides))
		for _, slide := range data.HeroSlides {
			if slide.ProjectSlug != "" {
				slugs = append(slugs, slide.ProjectSlug)
			}
			if slug := projectSlugFromLink(slide.Link); slug != "" {
				slugs = append(slugs, slug)
			}
		}
		visible, err := publishedLinkSlugs(s.projectRepo, slugs)
		if err != nil {
			return nil, err
		}
		data.HeroSlides = slices.DeleteFunc(data.HeroSlides, func(slide HeroSlide) bool {
			slug := projectSlugFromLink(slide.Link)
			return (slide.ProjectSlug != "" && !visible[slide.ProjectSlug]) || (slug != "" && !visible[slug])
		})
	}
	for i := range data.HeroSlides {
		data.HeroSlides[i].ImageVariants = ResolveImageVariants(data.HeroSlides[i].Image, UploadContextHomepageSlide)
	}
	if advCfg, err := s.repo.FindByKey("advantage_items"); err == nil {
		if err := json.Unmarshal(advCfg.ConfigValue, &data.AdvantageItems); err != nil {
			logging.Logger.Warn("home_config: failed to unmarshal advantage_items", "error", err)
		}
	}
	if advSecCfg, err := s.repo.FindByKey("advantage_section"); err == nil {
		var asc AdvantageSectionConfig
		if err := json.Unmarshal(advSecCfg.ConfigValue, &asc); err == nil {
			asc.ImageVariants = ResolveImageVariants(asc.Image, UploadContextGeneral)
			data.AdvantageSection = &asc
		}
	}
	if projCfg, err := s.repo.FindByKey("project_showcase"); err == nil {
		var psc ProjectShowcaseConfig
		if err := json.Unmarshal(projCfg.ConfigValue, &psc); err == nil {
			s.loadFeaturedProjects(&psc, public)
			data.ProjectShowcase = &psc
		} else {
			logging.Logger.Warn("home_config: failed to unmarshal project_showcase", "error", err)
		}
	} else {
		logging.Logger.Warn("home_config: project_showcase config not found", "error", err)
	}
	if caseCfg, err := s.repo.FindByKey("case_showcase"); err == nil {
		var csc CaseShowcaseConfig
		if err := json.Unmarshal(caseCfg.ConfigValue, &csc); err == nil {
			s.loadFeaturedCases(&csc, public)
			data.CaseShowcase = &csc
		} else {
			logging.Logger.Warn("home_config: failed to unmarshal case_showcase", "error", err)
		}
	} else {
		logging.Logger.Warn("home_config: case_showcase config not found", "error", err)
	}
	if testimonialCfg, err := s.repo.FindByKey("testimonial_showcase"); err == nil {
		var tsc TestimonialShowcaseConfig
		if err := json.Unmarshal(testimonialCfg.ConfigValue, &tsc); err == nil {
			if err := s.loadFeaturedTestimonials(&tsc, public); err != nil {
				return nil, err
			}
			data.TestimonialShowcase = &tsc
		} else {
			logging.Logger.Warn("home_config: failed to unmarshal testimonial_showcase", "error", err)
		}
	} else {
		logging.Logger.Warn("home_config: testimonial_showcase config not found", "error", err)
	}
	if trustCfg, err := s.repo.FindByKey("hero_trust"); err == nil {
		if err := json.Unmarshal(trustCfg.ConfigValue, &data.TrustItems); err != nil {
			logging.Logger.Warn("home_config: failed to unmarshal hero_trust", "error", err)
		}
	}

	return data, nil
}

func (s *HomeConfigService) loadFeaturedProjects(psc *ProjectShowcaseConfig, public bool) {
	ids := psc.FeaturedProjectIDs
	if public {
		// 不使用历史配置中内嵌的明细，所有公开数据均从实时记录重新生成。
		psc.FeaturedProjects = nil
		psc.FeaturedProjectIDs = []uint64{}
	}
	if len(ids) == 0 || s.projectRepo == nil {
		return
	}
	projects, err := s.projectRepo.FindFeaturedByIDs(ids)
	if err != nil {
		logging.Logger.Warn("home_config: failed to load featured projects", "error", err)
		return
	}
	projectByID := make(map[uint64]model.Project, len(projects))
	for _, project := range projects {
		projectByID[project.ID] = project
	}

	visibleIDs := make([]uint64, 0, len(projects))
	items := make([]FeaturedProject, 0, len(projects))
	seen := make(map[uint64]struct{}, len(projects))
	for _, id := range ids {
		p, ok := projectByID[id]
		if !ok || (public && !projectVisible(&p)) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		visibleIDs = append(visibleIDs, id)
		items = append(items, FeaturedProject{
			Name:               p.Name,
			Slug:               p.Slug,
			Tagline:            p.Tagline,
			CoverImage:         p.CoverImage,
			CoverImageVariants: ResolveImageVariants(p.CoverImage, UploadContextProject),
			OverviewText:       p.OverviewText,
		})
	}
	// 仅后台可以自动修复失效引用。公开过滤结果不能覆盖下架项目的配置。
	if !public && len(visibleIDs) != len(ids) {
		logging.Logger.Warn("home_config: detected stale featured project refs, auto-healing",
			"before", len(ids), "after", len(visibleIDs))
		_ = s.persistFromJSONArray("project_showcase", "featured_project_ids", visibleIDs)
	}
	psc.FeaturedProjectIDs = visibleIDs
	psc.FeaturedProjects = items
}

func (s *HomeConfigService) loadFeaturedCases(csc *CaseShowcaseConfig, public bool) {
	ids := csc.FeaturedCaseIDs
	if public {
		csc.FeaturedCases = nil
		csc.FeaturedCaseIDs = []uint64{}
	}
	if len(ids) == 0 || s.caseRepo == nil {
		return
	}
	cases, err := s.caseRepo.FindByIDs(ids, public)
	if err != nil {
		logging.Logger.Warn("home_config: failed to load featured cases", "error", err)
		return
	}
	// Self-healing: remove stale IDs (soft-deleted or hard-deleted records not returned by GORM)
	if !public && len(cases) < len(ids) {
		foundIDs := make(map[uint64]bool, len(cases))
		for _, c := range cases {
			foundIDs[c.ID] = true
		}
		cleanIDs := make([]uint64, 0, len(cases))
		for _, id := range csc.FeaturedCaseIDs {
			if foundIDs[id] {
				cleanIDs = append(cleanIDs, id)
			}
		}
		logging.Logger.Warn("home_config: detected stale featured case refs, auto-healing",
			"before", len(csc.FeaturedCaseIDs), "after", len(cleanIDs))
		csc.FeaturedCaseIDs = cleanIDs
		_ = s.persistFromJSONArray("case_showcase", "featured_case_ids", cleanIDs)
	}
	if public {
		cases = slices.DeleteFunc(cases, func(c model.Case) bool {
			return c.ProjectID != nil && !projectVisible(c.Project)
		})
	}
	// Preserve configured order
	orderMap := make(map[uint64]int)
	for i, id := range ids {
		orderMap[id] = i
	}
	items := make([]FeaturedCase, len(cases))
	for i := range cases {
		c := &cases[i]
		items[i].CasePreview = casePreview(c)
		if c.Project != nil && (!public || projectVisible(c.Project)) {
			items[i].ProjectName = c.Project.Name
		}
		if public {
			summary := caseSummary(c.Content)
			items[i].Summary = &summary
		} else {
			items[i].Content = &c.Content
		}
	}
	// Sort by configured order
	sortByOrder(items, func(item FeaturedCase) int {
		if idx, ok := orderMap[item.ID]; ok {
			return idx
		}
		return len(orderMap)
	})
	csc.FeaturedCases = items
	if public {
		for _, item := range items {
			csc.FeaturedCaseIDs = append(csc.FeaturedCaseIDs, item.ID)
		}
	}
}

// loadFeaturedTestimonials 按配置顺序加载评价，并批量补齐当前关联项目的名称。
func (s *HomeConfigService) loadFeaturedTestimonials(tsc *TestimonialShowcaseConfig, public bool) error {
	if public {
		tsc.FeaturedTestimonials = nil
	}
	if len(tsc.FeaturedTestimonialIDs) == 0 {
		return nil
	}
	testimonials, err := s.testimonialRepo.FindByIDs(tsc.FeaturedTestimonialIDs)
	if err != nil {
		return fmt.Errorf("failed to load featured testimonials: %w", err)
	}
	// 仅查询这些评价关联的项目，避免逐条查询或加载全部项目。
	projectIDs := make([]uint64, 0, len(testimonials))
	for _, testimonial := range testimonials {
		if testimonial.ProjectID != nil {
			projectIDs = append(projectIDs, *testimonial.ProjectID)
		}
	}
	projectNames := make(map[uint64]string)
	if len(projectIDs) > 0 {
		projects, err := s.projectRepo.FindByIDsLight(projectIDs)
		if err != nil {
			return fmt.Errorf("failed to load testimonial project names: %w", err)
		}
		for _, project := range projects {
			if public && !projectVisible(&project) {
				continue
			}
			projectNames[project.ID] = project.Name
		}
	}
	// Self-healing: remove stale IDs
	if !public && len(testimonials) < len(tsc.FeaturedTestimonialIDs) {
		foundIDs := make(map[uint64]bool, len(testimonials))
		for _, t := range testimonials {
			foundIDs[t.ID] = true
		}
		cleanIDs := make([]uint64, 0, len(testimonials))
		for _, id := range tsc.FeaturedTestimonialIDs {
			if foundIDs[id] {
				cleanIDs = append(cleanIDs, id)
			}
		}
		logging.Logger.Warn("home_config: detected stale featured testimonial refs, auto-healing",
			"before", len(tsc.FeaturedTestimonialIDs), "after", len(cleanIDs))
		tsc.FeaturedTestimonialIDs = cleanIDs
		_ = s.persistFromJSONArray("testimonial_showcase", "featured_testimonial_ids", cleanIDs)
	}
	if public {
		testimonials = slices.DeleteFunc(testimonials, func(t model.Testimonial) bool {
			if t.ProjectID == nil {
				return false
			}
			_, visible := projectNames[*t.ProjectID]
			return !visible
		})
	}
	orderMap := make(map[uint64]int)
	for i, id := range tsc.FeaturedTestimonialIDs {
		orderMap[id] = i
	}
	items := make([]FeaturedTestimonial, len(testimonials))
	for i, t := range testimonials {
		projectName := ""
		if t.ProjectID != nil {
			projectName = projectNames[*t.ProjectID]
		}
		items[i] = FeaturedTestimonial{
			ID:             t.ID,
			Nickname:       t.Nickname,
			AvatarURL:      t.AvatarURL,
			AvatarVariants: ResolveImageVariants(t.AvatarURL, UploadContextTestimonial),
			Rating:         t.Rating,
			Content:        t.Content,
			ProjectName:    projectName,
		}
	}
	sortByOrder(items, func(item FeaturedTestimonial) int {
		if idx, ok := orderMap[item.ID]; ok {
			return idx
		}
		return len(orderMap)
	})
	tsc.FeaturedTestimonials = items
	if public {
		tsc.FeaturedTestimonialIDs = tsc.FeaturedTestimonialIDs[:0]
		for _, item := range items {
			tsc.FeaturedTestimonialIDs = append(tsc.FeaturedTestimonialIDs, item.ID)
		}
	}
	return nil
}

// removeFromJSONArray removes a uint64 value from a JSON array field within a home_config row.
func (s *HomeConfigService) removeFromJSONArray(configKey, fieldName string, targetID uint64) error {
	cfg, err := s.repo.FindByKey(configKey)
	if err != nil {
		return nil // row doesn't exist, nothing to clean
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(cfg.ConfigValue, &m); err != nil {
		return fmt.Errorf("home_config: failed to unmarshal %s: %w", configKey, err)
	}
	rawIDs, ok := m[fieldName]
	if !ok {
		return nil
	}
	var ids []uint64
	if err := json.Unmarshal(rawIDs, &ids); err != nil {
		return fmt.Errorf("home_config: failed to unmarshal %s.%s: %w", configKey, fieldName, err)
	}
	newIDs := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id != targetID {
			newIDs = append(newIDs, id)
		}
	}
	if len(newIDs) == len(ids) {
		return nil // target not found
	}
	newRaw, err := json.Marshal(newIDs)
	if err != nil {
		return fmt.Errorf("home_config: failed to marshal %s.%s: %w", configKey, fieldName, err)
	}
	m[fieldName] = newRaw
	updated, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("home_config: failed to marshal %s: %w", configKey, err)
	}
	cfg.ConfigValue = updated
	return s.repo.Update(cfg)
}

// RemoveFeaturedCaseID removes a case ID from case_showcase.featured_case_ids.
func (s *HomeConfigService) RemoveFeaturedCaseID(caseID uint64) error {
	return s.removeFromJSONArray("case_showcase", "featured_case_ids", caseID)
}

// RemoveFeaturedProjectID 从 project_showcase.featured_project_ids 中移除项目 ID。
func (s *HomeConfigService) RemoveFeaturedProjectID(projectID uint64) error {
	return s.removeFromJSONArray("project_showcase", "featured_project_ids", projectID)
}

// RemoveFeaturedTestimonialID removes a testimonial ID from testimonial_showcase.featured_testimonial_ids.
func (s *HomeConfigService) RemoveFeaturedTestimonialID(testimonialID uint64) error {
	return s.removeFromJSONArray("testimonial_showcase", "featured_testimonial_ids", testimonialID)
}

// CleanupFeaturedRefs removes stale case and testimonial IDs from home_config featured lists.
// Reads once, conditionally writes once per section — fixed 2-4 SQL regardless of stale count.
func (s *HomeConfigService) CleanupFeaturedRefs(caseIDs, testimonialIDs []uint64) error {
	if len(caseIDs) > 0 {
		staleCaseSet := make(map[uint64]bool, len(caseIDs))
		for _, id := range caseIDs {
			staleCaseSet[id] = true
		}
		cfg, err := s.repo.FindByKey("case_showcase")
		if err == nil {
			var m map[string]json.RawMessage
			if json.Unmarshal(cfg.ConfigValue, &m) == nil {
				if raw, ok := m["featured_case_ids"]; ok {
					var ids []uint64
					if json.Unmarshal(raw, &ids) == nil {
						cleaned := make([]uint64, 0, len(ids))
						for _, id := range ids {
							if !staleCaseSet[id] {
								cleaned = append(cleaned, id)
							}
						}
						if len(cleaned) < len(ids) {
							newRaw, _ := json.Marshal(cleaned)
							m["featured_case_ids"] = newRaw
							updated, _ := json.Marshal(m)
							cfg.ConfigValue = updated
							_ = s.repo.Update(cfg)
						}
					}
				}
			}
		}
	}
	if len(testimonialIDs) > 0 {
		staleTestimonialSet := make(map[uint64]bool, len(testimonialIDs))
		for _, id := range testimonialIDs {
			staleTestimonialSet[id] = true
		}
		cfg, err := s.repo.FindByKey("testimonial_showcase")
		if err == nil {
			var m map[string]json.RawMessage
			if json.Unmarshal(cfg.ConfigValue, &m) == nil {
				if raw, ok := m["featured_testimonial_ids"]; ok {
					var ids []uint64
					if json.Unmarshal(raw, &ids) == nil {
						cleaned := make([]uint64, 0, len(ids))
						for _, id := range ids {
							if !staleTestimonialSet[id] {
								cleaned = append(cleaned, id)
							}
						}
						if len(cleaned) < len(ids) {
							newRaw, _ := json.Marshal(cleaned)
							m["featured_testimonial_ids"] = newRaw
							updated, _ := json.Marshal(m)
							cfg.ConfigValue = updated
							_ = s.repo.Update(cfg)
						}
					}
				}
			}
		}
	}
	return nil
}

func sortByOrder[T any](items []T, keyFn func(T) int) {
	// insertion sort — items are small (typically < 10)
	for i := 1; i < len(items); i++ {
		j := i
		for j > 0 && keyFn(items[j]) < keyFn(items[j-1]) {
			items[j], items[j-1] = items[j-1], items[j]
			j--
		}
	}
}

// persistFromJSONArray writes a uint64 array back to a home_config JSON field.
func (s *HomeConfigService) persistFromJSONArray(configKey, fieldName string, ids []uint64) error {
	cfg, err := s.repo.FindByKey(configKey)
	if err != nil {
		return err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(cfg.ConfigValue, &m); err != nil {
		return err
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	m[fieldName] = raw
	updated, err := json.Marshal(m)
	if err != nil {
		return err
	}
	cfg.ConfigValue = updated
	return s.repo.Update(cfg)
}
