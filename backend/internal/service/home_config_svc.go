package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/site"
)

// homeVersionReader 限定首页和网站设置刷新时需要的版本查询。
type homeVersionReader interface {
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

// publicHomeVersion 从同一批区块读取内容摘要和精选引用，避免同秒覆盖或关联查询失败造成漏刷。
func (s *HomeConfigService) publicHomeVersion(string) (repository.PublicVersion, error) {
	data, rows, err := s.readHomeSections()
	if err != nil {
		return repository.PublicVersion{}, err
	}
	return s.homeSnapshotVersion(data, rows)
}

// homeSnapshotVersion 使用实际展示的区块快照，在加载关联内容前获取依赖版本。
// 关联内容在两次查询间变更时，浏览器会再次刷新，不会把旧内容记成新版本。
func (s *HomeConfigService) homeSnapshotVersion(data *HomeConfigData, rows []model.HomeConfig) (repository.PublicVersion, error) {
	home := repository.PublicVersion{
		Count: int64(len(rows)),
	}
	hash := sha256.New()
	for _, row := range rows {
		// 仓储按键名排序，零字节不会出现在合法的 JSON 文本或区块键中。
		hash.Write([]byte(row.ConfigKey))
		hash.Write([]byte{0})
		hash.Write(row.ConfigValue)
		hash.Write([]byte{0})
		if row.UpdatedAt.After(home.UpdatedAt) {
			home.UpdatedAt = row.UpdatedAt
		}
	}
	home.Digest = hex.EncodeToString(hash.Sum(nil))

	// 轮播按 slug 关联，精选项目、案例和评价按 ID 关联。上架或下架均应重新取数。
	projects, err := s.versionRepo.PublishedProjectsVersion()
	if err != nil {
		return repository.PublicVersion{}, err
	}
	versions := []repository.PublicVersion{home, projects}
	if section := data.CaseShowcase; section != nil && len(section.FeaturedCaseIDs) > 0 {
		v, err := s.versionRepo.FeaturedCasesVersion(section.FeaturedCaseIDs)
		if err != nil {
			return repository.PublicVersion{}, err
		}
		versions = append(versions, v)
	}
	if section := data.TestimonialShowcase; section != nil && len(section.FeaturedTestimonialIDs) > 0 {
		v, err := s.versionRepo.FeaturedTestimonialsVersion(section.FeaturedTestimonialIDs)
		if err != nil {
			return repository.PublicVersion{}, err
		}
		versions = append(versions, v)
	}
	return repository.MergePublicVersions(versions...), nil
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
	// Version 对应本次官网读取的公开版本，只通过响应头传递。
	Version             string                     `json:"-"`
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

// readHomeSections 只允许尚未保存的区块缺失，读取或解析失败时不提供可回写的部分配置。
func (s *HomeConfigService) readHomeSections() (*HomeConfigData, []model.HomeConfig, error) {
	rows, err := s.repo.FindHomeSections(homepage.Keys())
	if err != nil {
		return nil, nil, fmt.Errorf("读取首页区块失败: %w", err)
	}
	data := &HomeConfigData{}
	for _, row := range rows {
		if err := data.decodeSection(row); err != nil {
			return nil, nil, fmt.Errorf("解析首页区块 %s 失败: %w", row.ConfigKey, err)
		}
	}
	return data, rows, nil
}

// decodeSection 在持久化读取边界还原区块，防止损坏的列表变成可提交的空值或被当作失效引用清除。
func (data *HomeConfigData) decodeSection(row model.HomeConfig) error {
	var err error
	switch row.ConfigKey {
	case "hero_slides":
		data.HeroSlides, err = homepage.DecodeItems[HeroSlide](row.ConfigValue)
	case "hero_trust":
		data.TrustItems, err = homepage.DecodeItems[TrustItem](row.ConfigValue)
	case "advantage_items":
		data.AdvantageItems, err = homepage.DecodeItems[AdvantageItem](row.ConfigValue)
	case "advantage_section":
		data.AdvantageSection, err = homepage.DecodeAdvantageSection(row.ConfigValue)
	case "project_showcase":
		section := &ProjectShowcaseConfig{}
		if err := json.Unmarshal(row.ConfigValue, section); err != nil {
			return err
		}
		data.ProjectShowcase = section
		return homepage.ValidateFeaturedIDs(section.FeaturedProjectIDs)
	case "case_showcase":
		// 早期案例和评价允许只存区块标题或空对象。缺失的选择按空数组回显，显式 null 仍属于坏数据。
		section := &CaseShowcaseConfig{
			FeaturedCaseIDs: []uint64{},
		}
		if err := json.Unmarshal(row.ConfigValue, &section); err != nil || section == nil {
			return homepage.ErrInvalidHomeSection
		}
		data.CaseShowcase = section
		return homepage.ValidateFeaturedIDs(section.FeaturedCaseIDs)
	case "testimonial_showcase":
		section := &TestimonialShowcaseConfig{
			FeaturedTestimonialIDs: []uint64{},
		}
		if err := json.Unmarshal(row.ConfigValue, &section); err != nil || section == nil {
			return homepage.ErrInvalidHomeSection
		}
		data.TestimonialShowcase = section
		return homepage.ValidateFeaturedIDs(section.FeaturedTestimonialIDs)
	default:
		return homepage.ErrInvalidHomeSection
	}
	return err
}

// get 按配置顺序填充已选内容。
func (s *HomeConfigService) get(public bool) (*HomeConfigData, error) {
	data, rows, err := s.readHomeSections()
	if err != nil {
		return nil, err
	}
	if public {
		version, err := s.homeSnapshotVersion(data, rows)
		if err != nil {
			return nil, err
		}
		data.Version = version.String()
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
	if section := data.AdvantageSection; section != nil {
		section.ImageVariants = ResolveImageVariants(section.Image, UploadContextGeneral)
	}
	// 回显依赖全部成功后再修复失效引用。公开过滤永远不写回后台配置。
	cleaned := make(map[string][]uint64)
	if section := data.ProjectShowcase; section != nil {
		count := len(section.FeaturedProjectIDs)
		if err := s.loadFeaturedProjects(section, public); err != nil {
			return nil, err
		}
		if !public && len(section.FeaturedProjectIDs) < count {
			cleaned["project_showcase"] = section.FeaturedProjectIDs
		}
	}
	if section := data.CaseShowcase; section != nil {
		count := len(section.FeaturedCaseIDs)
		if err := s.loadFeaturedCases(section, public); err != nil {
			return nil, err
		}
		if !public && len(section.FeaturedCaseIDs) < count {
			cleaned["case_showcase"] = section.FeaturedCaseIDs
		}
	}
	if section := data.TestimonialShowcase; section != nil {
		count := len(section.FeaturedTestimonialIDs)
		if err := s.loadFeaturedTestimonials(section, public); err != nil {
			return nil, err
		}
		if !public && len(section.FeaturedTestimonialIDs) < count {
			cleaned["testimonial_showcase"] = section.FeaturedTestimonialIDs
		}
	}
	if err := s.repairFeaturedIDs(rows, cleaned); err != nil {
		return nil, err
	}

	return data, nil
}

// loadFeaturedProjects 仅从实时查询生成项目明细，读取失败时不签发部分内容对应的版本。
func (s *HomeConfigService) loadFeaturedProjects(psc *ProjectShowcaseConfig, public bool) error {
	ids := psc.FeaturedProjectIDs
	psc.FeaturedProjects = nil
	if public {
		psc.FeaturedProjectIDs = []uint64{}
	}
	if len(ids) == 0 {
		return nil
	}
	projects, err := s.projectRepo.FindFeaturedByIDs(ids)
	if err != nil {
		return fmt.Errorf("读取首页精选项目失败: %w", err)
	}
	projectByID := make(map[uint64]model.Project, len(projects))
	for _, project := range projects {
		projectByID[project.ID] = project
	}

	visibleIDs := make([]uint64, 0, len(projects))
	items := make([]FeaturedProject, 0, len(projects))
	for _, id := range ids {
		p, ok := projectByID[id]
		if !ok || (public && !projectVisible(&p)) {
			continue
		}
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
	psc.FeaturedProjectIDs = visibleIDs
	psc.FeaturedProjects = items
	return nil
}

// loadFeaturedCases 仅从实时查询生成案例明细，读取失败时不签发部分内容对应的版本。
func (s *HomeConfigService) loadFeaturedCases(csc *CaseShowcaseConfig, public bool) error {
	ids := csc.FeaturedCaseIDs
	csc.FeaturedCases = nil
	if public {
		csc.FeaturedCaseIDs = []uint64{}
	}
	if len(ids) == 0 {
		return nil
	}
	cases, err := s.caseRepo.FindByIDs(ids, public)
	if err != nil {
		return fmt.Errorf("读取首页精选案例失败: %w", err)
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
		csc.FeaturedCaseIDs = cleanIDs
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
	return nil
}

// loadFeaturedTestimonials 按配置顺序加载评价，并批量补齐当前关联项目的名称。
func (s *HomeConfigService) loadFeaturedTestimonials(tsc *TestimonialShowcaseConfig, public bool) error {
	tsc.FeaturedTestimonials = nil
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
		tsc.FeaturedTestimonialIDs = cleanIDs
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

// deletedFeaturedRefs 描述同一次删除涉及的精选对象，案例和评价也可单独删除。
type deletedFeaturedRefs struct {
	// projectID 为被删除项目的标识，单独删除案例或评价时为零。
	projectID uint64
	// caseIDs 为本次删除的全部案例标识。
	caseIDs []uint64
	// testimonialIDs 为本次删除的全部评价标识。
	testimonialIDs []uint64
}

// cleanupFeaturedRefs 一次读取受影响区块，整批按原快照清理。读取、解析或并发冲突均交由删除入口处理。
func (s *HomeConfigService) cleanupFeaturedRefs(deleted deletedFeaturedRefs) error {
	keys := make([]string, 0, 3)
	if deleted.projectID != 0 {
		keys = append(keys, "project_showcase")
	}
	if len(deleted.caseIDs) > 0 {
		keys = append(keys, "case_showcase")
	}
	if len(deleted.testimonialIDs) > 0 {
		keys = append(keys, "testimonial_showcase")
	}
	rows, err := s.repo.FindHomeSections(keys)
	if err != nil {
		return err
	}
	cleaned := make(map[string][]uint64)
	for _, row := range rows {
		var data HomeConfigData
		if err := data.decodeSection(row); err != nil {
			return fmt.Errorf("解析首页区块 %s 失败: %w", row.ConfigKey, err)
		}
		var current, removed []uint64
		switch row.ConfigKey {
		case "project_showcase":
			current, removed = data.ProjectShowcase.FeaturedProjectIDs, []uint64{deleted.projectID}
		case "case_showcase":
			current, removed = data.CaseShowcase.FeaturedCaseIDs, deleted.caseIDs
		case "testimonial_showcase":
			current, removed = data.TestimonialShowcase.FeaturedTestimonialIDs, deleted.testimonialIDs
		}
		stale := make(map[uint64]bool, len(removed))
		for _, id := range removed {
			stale[id] = true
		}
		kept := slices.DeleteFunc(current, func(id uint64) bool { return stale[id] })
		if len(kept) != len(current) {
			cleaned[row.ConfigKey] = kept
		}
	}
	return s.repairFeaturedIDs(rows, cleaned)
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

// repairFeaturedIDs 在读取快照上只替换失效的精选引用，不将回显数据或并发保存的内容写回。
func (s *HomeConfigService) repairFeaturedIDs(rows []model.HomeConfig, cleaned map[string][]uint64) error {
	if len(cleaned) == 0 {
		return nil
	}
	updates := make(map[string]json.RawMessage, len(cleaned))
	for _, row := range rows {
		ids, ok := cleaned[row.ConfigKey]
		if !ok {
			continue
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(row.ConfigValue, &fields); err != nil {
			return err
		}
		raw, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		kind := strings.TrimSuffix(row.ConfigKey, "_showcase")
		fields["featured_"+kind+"_ids"] = raw
		value, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		updates[row.ConfigKey] = value
	}
	return s.repo.RepairHomeSections(rows, updates)
}
