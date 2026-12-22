package service

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// unexpectedHomeVersions 使配置单测中的意外版本查询直接失败，不接触包级事务连接。
type unexpectedHomeVersions struct{}

// VersionFromQuery 禁止额外读取首页区块版本。
func (unexpectedHomeVersions) VersionFromQuery(string, ...any) (repository.PublicVersion, error) {
	panic("配置读写不应查询首页区块版本")
}

// SiteConfigVersion 禁止额外读取网站版本。
func (unexpectedHomeVersions) SiteConfigVersion() (repository.PublicVersion, error) {
	panic("配置读写不应查询网站版本")
}

// PublishedProjectsVersion 禁止额外读取项目版本。
func (unexpectedHomeVersions) PublishedProjectsVersion() (repository.PublicVersion, error) {
	panic("配置读写不应查询项目版本")
}

// FeaturedCasesVersion 禁止额外读取案例版本。
func (unexpectedHomeVersions) FeaturedCasesVersion([]uint64) (repository.PublicVersion, error) {
	panic("配置读写不应查询精选案例版本")
}

// FeaturedTestimonialsVersion 禁止额外读取评价版本。
func (unexpectedHomeVersions) FeaturedTestimonialsVersion([]uint64) (repository.PublicVersion, error) {
	panic("配置读写不应查询精选评价版本")
}

// newHomeConfigForTest 按生产构造器装配首页和网站设置，共用传入的配置仓储。
func newHomeConfigForTest(repo repository.HomeConfigRepository) *HomeConfigService {
	return newHomeConfigService(repo, &mockProjectRepo{}, &mockCaseRepo{}, &mockTestimonialRepo{}, unexpectedHomeVersions{})
}

type mockHomeConfigRepo struct {
	configs     map[string]json.RawMessage
	createCalls int
	updateCalls int
}

func (m *mockHomeConfigRepo) FindByKey(key string) (*model.HomeConfig, error) {
	if value, ok := m.configs[key]; ok {
		return &model.HomeConfig{ConfigKey: key, ConfigValue: value}, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (m *mockHomeConfigRepo) FindAll() ([]model.HomeConfig, error) {
	return nil, nil
}

func (m *mockHomeConfigRepo) Create(cfg *model.HomeConfig) error {
	m.createCalls++
	m.configs[cfg.ConfigKey] = append(json.RawMessage(nil), cfg.ConfigValue...)
	return nil
}

func (m *mockHomeConfigRepo) Update(cfg *model.HomeConfig) error {
	m.updateCalls++
	m.configs[cfg.ConfigKey] = append(json.RawMessage(nil), cfg.ConfigValue...)
	return nil
}

func (m *mockHomeConfigRepo) FindAllConfigValues() ([]json.RawMessage, error) {
	return nil, nil
}

func (m *mockHomeConfigRepo) SaveHomeSections(sections map[string]json.RawMessage) error {
	for key, value := range sections {
		m.configs[key] = value
		m.updateCalls++
	}
	return nil
}

// SiteSettings 使用测试中的站点快照模拟已迁移的单例。
func (m *mockHomeConfigRepo) SiteSettings() (*model.SiteSettings, error) {
	row := &model.SiteSettings{
		ID:          1,
		ConfigValue: m.configs["site"],
	}
	if row.ConfigValue != nil {
		var cfg SiteConfig
		if err := json.Unmarshal(row.ConfigValue, &cfg); err != nil {
			return nil, err
		}
		row.Revision = cfg.Revision
	}
	return row, nil
}

// ReplaceSite 模拟原子替换，旧版本不得覆盖新写入。
func (m *mockHomeConfigRepo) ReplaceSite(previous *model.SiteSettings, value json.RawMessage, _ model.OperationLog) (bool, error) {
	if !slices.Equal(previous.ConfigValue, m.configs["site"]) {
		return false, nil
	}
	m.configs["site"] = slices.Clone(value)
	return true, nil
}

// TestHomeConfigServiceGetAdminLoadsSelectedItems 验证后台按配置顺序补齐已选项目、案例及评价明细。
func TestHomeConfigServiceGetAdminLoadsSelectedItems(t *testing.T) {
	svc := newHomeConfigForTest(&mockHomeConfigRepo{
		configs: map[string]json.RawMessage{
			"project_showcase":     json.RawMessage(`{"featured_project_ids":[621,21]}`),
			"case_showcase":        json.RawMessage(`{"featured_case_ids":[612,12]}`),
			"testimonial_showcase": json.RawMessage(`{"featured_testimonial_ids":[34]}`),
		},
	})
	svc.projectRepo = &mockProjectRepo{
		findByIDsLightFn: func(ids []uint64) ([]model.Project, error) {
			if len(ids) != 2 || ids[0] != 621 || ids[1] != 21 {
				t.Fatalf("后台只应读取已选项目，实际为 %#v", ids)
			}
			return []model.Project{
				{
					ID:   21,
					Name: "项目二",
				},
				{
					ID:   621,
					Name: "项目一",
				},
			}, nil
		},
	}
	svc.caseRepo = &mockCaseRepo{
		findByIDsFn: func(ids []uint64) ([]model.Case, error) {
			if len(ids) != 2 || ids[0] != 612 || ids[1] != 12 {
				t.Fatalf("后台只应读取已选案例，实际为 %#v", ids)
			}
			return []model.Case{
				{
					ID:   12,
					Name: "案例二",
				},
				{
					ID:   612,
					Name: "案例一",
				},
			}, nil
		},
	}
	svc.testimonialRepo = &mockTestimonialRepo{
		findByIDsFn: func(ids []uint64) ([]model.Testimonial, error) {
			if len(ids) != 1 || ids[0] != 34 {
				t.Fatalf("后台只应读取已选评价，实际为 %#v", ids)
			}
			return []model.Testimonial{
				{
					ID:       34,
					Nickname: "已选客户",
				},
			}, nil
		},
	}

	data, err := svc.GetAdmin()
	if err != nil {
		t.Fatalf("GetAdmin returned error: %v", err)
	}

	raw, err := json.Marshal(data.ProjectShowcase)
	if err != nil {
		t.Fatalf("marshal project showcase: %v", err)
	}
	var projectShowcase map[string]json.RawMessage
	if err := json.Unmarshal(raw, &projectShowcase); err != nil {
		t.Fatalf("unmarshal project showcase: %v", err)
	}
	var projectIDs []uint64
	if err := json.Unmarshal(projectShowcase["featured_project_ids"], &projectIDs); err != nil {
		t.Fatalf("expected featured_project_ids in admin response: %v", err)
	}
	if len(projectIDs) != 2 || projectIDs[0] != 621 || projectIDs[1] != 21 {
		t.Fatalf("expected featured project ids to be preserved, got %#v", projectIDs)
	}
	if got := data.CaseShowcase.FeaturedCaseIDs; len(got) != 2 || got[0] != 612 || got[1] != 12 {
		t.Fatalf("expected featured case ids to be preserved, got %#v", got)
	}
	if got := data.TestimonialShowcase.FeaturedTestimonialIDs; len(got) != 1 || got[0] != 34 {
		t.Fatalf("expected featured testimonial ids to be preserved, got %#v", got)
	}

	if got := data.ProjectShowcase.FeaturedProjects; len(got) != 2 || got[0].Name != "项目一" || got[1].Name != "项目二" {
		t.Fatalf("后台项目明细应与已选标识顺序一致，实际为 %#v", got)
	}
	if got := data.CaseShowcase.FeaturedCases; len(got) != 2 || got[0].ID != 612 || got[0].Name != "案例一" || got[1].ID != 12 || got[1].Name != "案例二" {
		t.Fatalf("后台案例明细应与已选标识顺序一致，实际为 %#v", got)
	}
	if got := data.TestimonialShowcase.FeaturedTestimonials; len(got) != 1 || got[0].Nickname != "已选客户" {
		t.Fatalf("后台配置应返回已选评价的回显明细，实际为 %#v", got)
	}
}

func TestHomeConfigServiceGetPreservesFeaturedProjectIDOrder(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"project_showcase":     json.RawMessage(`{"featured_project_ids":[3,1,2]}`),
		"case_showcase":        json.RawMessage(`{}`),
		"testimonial_showcase": json.RawMessage(`{}`),
	}}
	svc := newHomeConfigForTest(repo)
	svc.projectRepo = &mockProjectRepo{findByIDsLightFn: func(ids []uint64) ([]model.Project, error) {
		return []model.Project{
			{
				ID:     1,
				Slug:   "one",
				Name:   "项目一",
				Status: 1,
			},
			{
				ID:     2,
				Slug:   "two",
				Name:   "项目二",
				Status: 1,
			},
			{
				ID:     3,
				Slug:   "three",
				Name:   "项目三",
				Status: 1,
			},
		}, nil
	}}

	data, err := svc.Get()
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	got := data.ProjectShowcase.FeaturedProjects
	if len(got) != 3 || got[0].Slug != "three" || got[1].Slug != "one" || got[2].Slug != "two" {
		t.Fatalf("expected configured project order [three one two], got %#v", got)
	}
}

func TestHomeConfigServiceGetUsesLatestSlugForFeaturedProjectID(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"project_showcase":     json.RawMessage(`{"featured_project_ids":[7]}`),
		"case_showcase":        json.RawMessage(`{}`),
		"testimonial_showcase": json.RawMessage(`{}`),
	}}
	currentSlug := "old-slug"
	svc := newHomeConfigForTest(repo)
	svc.projectRepo = &mockProjectRepo{findByIDsLightFn: func(ids []uint64) ([]model.Project, error) {
		return []model.Project{{
			ID:     7,
			Slug:   currentSlug,
			Status: 1,
		}}, nil
	}}

	before, err := svc.Get()
	if err != nil {
		t.Fatalf("Get returned error before slug update: %v", err)
	}
	if got := before.ProjectShowcase.FeaturedProjects[0].Slug; got != "old-slug" {
		t.Fatalf("expected old slug before update, got %q", got)
	}

	currentSlug = "new-slug"
	after, err := svc.Get()
	if err != nil {
		t.Fatalf("Get returned error after slug update: %v", err)
	}
	if got := after.ProjectShowcase.FeaturedProjects[0].Slug; got != "new-slug" {
		t.Fatalf("expected latest slug after update, got %q", got)
	}

	var stored struct {
		FeaturedProjectIDs []uint64 `json:"featured_project_ids"`
	}
	if err := json.Unmarshal(repo.configs["project_showcase"], &stored); err != nil {
		t.Fatalf("unmarshal stored config: %v", err)
	}
	if len(stored.FeaturedProjectIDs) != 1 || stored.FeaturedProjectIDs[0] != 7 {
		t.Fatalf("expected featured project id 7 to remain, got %#v", stored.FeaturedProjectIDs)
	}
}

func TestHomeConfigServiceGetRemovesStaleFeaturedProjectIDs(t *testing.T) {
	logging.Init("error")
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"project_showcase":     json.RawMessage(`{"section_title":"精选项目","featured_project_ids":[3,99,1]}`),
		"case_showcase":        json.RawMessage(`{}`),
		"testimonial_showcase": json.RawMessage(`{}`),
	}}
	svc := newHomeConfigForTest(repo)
	svc.projectRepo = &mockProjectRepo{findByIDsLightFn: func(ids []uint64) ([]model.Project, error) {
		return []model.Project{{
			ID:     1,
			Slug:   "one",
			Status: 1,
		}, {
			ID:     3,
			Slug:   "three",
			Status: 1,
		}}, nil
	}}

	data, err := svc.Get()
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	got := data.ProjectShowcase.FeaturedProjects
	if len(got) != 2 || got[0].Slug != "three" || got[1].Slug != "one" {
		t.Fatalf("expected stale id to be removed without changing order, got %#v", got)
	}
	if repo.updateCalls != 0 || !slices.Equal(data.ProjectShowcase.FeaturedProjectIDs, []uint64{3, 1}) {
		t.Fatal("public filtering must not rewrite the saved selection")
	}
	if _, err := svc.GetAdmin(); err != nil {
		t.Fatal(err)
	}

	var stored struct {
		SectionTitle       string   `json:"section_title"`
		FeaturedProjectIDs []uint64 `json:"featured_project_ids"`
	}
	if err := json.Unmarshal(repo.configs["project_showcase"], &stored); err != nil {
		t.Fatalf("unmarshal stored config: %v", err)
	}
	if stored.SectionTitle != "精选项目" {
		t.Fatalf("expected unrelated fields to be preserved, got %q", stored.SectionTitle)
	}
	if len(stored.FeaturedProjectIDs) != 2 || stored.FeaturedProjectIDs[0] != 3 || stored.FeaturedProjectIDs[1] != 1 {
		t.Fatalf("expected cleaned ids [3 1], got %#v", stored.FeaturedProjectIDs)
	}
}

func TestHomePublicProjectVisibility(t *testing.T) {
	prepareImage(t, "demo.png", 320, 240)
	logging.Init("error")
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"hero_slides": json.RawMessage(`[
			{"project_slug":"hidden"},{"link":"/projects/hidden?x=1#detail"},
			{"project_slug":"shown"},{"link":"/projects/category/demo"},{"link":"/contact"}
		]`),
		"project_showcase":     json.RawMessage(`{"featured_project_ids":[2,1]}`),
		"case_showcase":        json.RawMessage(`{"featured_case_ids":[13,12,11]}`),
		"testimonial_showcase": json.RawMessage(`{"featured_testimonial_ids":[23,22,21]}`),
	}}
	shown := model.Project{
		ID:     1,
		Name:   "Shown",
		Slug:   "shown",
		Status: 1,
	}
	hidden := model.Project{
		ID:   2,
		Name: "Hidden",
		Slug: "hidden",
	}
	svc := newHomeConfigForTest(repo)
	svc.projectRepo = &mockProjectRepo{
		findByIDsLightFn:   func([]uint64) ([]model.Project, error) { return []model.Project{shown, hidden}, nil },
		findBySlugsLightFn: func([]string) ([]model.Project, error) { return []model.Project{shown, hidden}, nil },
	}
	svc.caseRepo = &mockCaseRepo{findByIDsFn: func([]uint64) ([]model.Case, error) {
		return []model.Case{
			{
				ID:        11,
				ProjectID: &shown.ID,
				Project:   &shown,
				PhotoURL:  "/uploads/demo.png",
				Content:   "<p>正文</p>",
			},
			{
				ID:        12,
				ProjectID: &hidden.ID,
				Project:   &hidden,
				Name:      "Hidden Case",
			},
			{ID: 13},
		}, nil
	}}
	svc.testimonialRepo = &mockTestimonialRepo{findByIDsFn: func([]uint64) ([]model.Testimonial, error) {
		return []model.Testimonial{
			{
				ID:        21,
				ProjectID: &shown.ID,
			},
			{
				ID:        22,
				ProjectID: &hidden.ID,
				Nickname:  "Hidden Testimonial",
			},
			{ID: 23},
		}, nil
	}}
	data, err := svc.Get()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(data)
	if err != nil || strings.Contains(strings.ToLower(string(raw)), "hidden") ||
		len(data.HeroSlides) != 3 || !slices.Equal(data.ProjectShowcase.FeaturedProjectIDs, []uint64{1}) ||
		!slices.Equal(data.CaseShowcase.FeaturedCaseIDs, []uint64{13, 11}) ||
		!slices.Equal(data.TestimonialShowcase.FeaturedTestimonialIDs, []uint64{23, 21}) ||
		len(data.CaseShowcase.FeaturedCases) != 2 || len(data.TestimonialShowcase.FeaturedTestimonials) != 2 {
		t.Fatalf("unexpected public homepage: %s, %v", raw, err)
	}
	admin, err := svc.GetAdmin()
	if err != nil || len(admin.HeroSlides) != 5 || admin.ProjectShowcase.FeaturedProjects[0].Name != "Hidden" ||
		admin.CaseShowcase.FeaturedCases[1].ProjectName != "Hidden" ||
		admin.TestimonialShowcase.FeaturedTestimonials[1].ProjectName != "Hidden" || repo.updateCalls != 0 {
		t.Fatalf("public filtering changed admin config: %+v, %v", admin, err)
	}
	card := data.CaseShowcase.FeaturedCases[1]
	original := admin.CaseShowcase.FeaturedCases[2]
	assertCardFields(t, card, casePreviewFields+" project_name summary")
	assertCardFields(t, original, casePreviewFields+" project_name content")
	if card.Summary == nil || *card.Summary != "正文" || original.Content == nil || *original.Content != "<p>正文</p>" {
		t.Fatalf("incorrect featured case content: %+v, %+v", card, original)
	}
	hidden.Status = 1
	restored, err := svc.Get()
	if err != nil || len(restored.HeroSlides) != 5 || !slices.Equal(restored.ProjectShowcase.FeaturedProjectIDs, []uint64{2, 1}) {
		t.Fatalf("publishing should restore the configured order: %+v, %v", restored, err)
	}
}

func TestHomePublicDoesNotExposeEmbeddedSnapshots(t *testing.T) {
	logging.Init("error")
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"project_showcase":     json.RawMessage(`{"featured_project_ids":[9],"featured_projects":[{"slug":"withdrawn"}]}`),
		"case_showcase":        json.RawMessage(`{"featured_case_ids":[8],"featured_cases":[{"project_name":"withdrawn"}]}`),
		"testimonial_showcase": json.RawMessage(`{"featured_testimonial_ids":[],"featured_testimonials":[{"project_name":"withdrawn"}]}`),
	}}
	lookupErr := errors.New("lookup failed")
	svc := newHomeConfigForTest(repo)
	svc.projectRepo = &mockProjectRepo{findByIDsLightFn: func([]uint64) ([]model.Project, error) {
		return nil, lookupErr
	}}
	svc.caseRepo = &mockCaseRepo{findByIDsFn: func([]uint64) ([]model.Case, error) {
		return nil, lookupErr
	}}
	data, err := svc.Get()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(data)
	if err != nil || strings.Contains(string(raw), "withdrawn") || len(data.ProjectShowcase.FeaturedProjectIDs) != 0 ||
		len(data.CaseShowcase.FeaturedCaseIDs) != 0 || repo.updateCalls != 0 {
		t.Fatalf("unexpected fallback to unverified references: %s, %v", raw, err)
	}
}

func TestHomeConfigServiceUpdateRejectsDuplicateFeaturedProjectIDs(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{}}
	svc := newHomeConfigForTest(repo)

	err := svc.Update(map[string]json.RawMessage{
		"project_showcase": json.RawMessage(`{"featured_project_ids":[1,1]}`),
	})
	if err == nil {
		t.Fatal("expected duplicate featured project ids to be rejected")
	}
	if repo.createCalls != 0 || repo.updateCalls != 0 {
		t.Fatal("expected invalid config not to be persisted")
	}
}

func TestHomeConfigServiceUpdateRequiresFeaturedProjectIDs(t *testing.T) {
	for _, raw := range []json.RawMessage{
		json.RawMessage(`{"section_title":"精选项目"}`),
		json.RawMessage(`{"featured_project_ids":null}`),
	} {
		repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{}}
		svc := newHomeConfigForTest(repo)

		err := svc.Update(map[string]json.RawMessage{"project_showcase": raw})
		if err == nil {
			t.Fatalf("expected featured_project_ids to be required for %s", raw)
		}
		if repo.createCalls != 0 || repo.updateCalls != 0 {
			t.Fatal("expected invalid config not to be persisted")
		}
	}
}

func TestHomeConfigServiceUpdateRejectsMissingFeaturedProjectID(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{}}
	svc := newHomeConfigForTest(repo)
	svc.projectRepo = &mockProjectRepo{findByIDsLightFn: func(ids []uint64) ([]model.Project, error) {
		return []model.Project{{ID: 1}}, nil
	}}

	err := svc.Update(map[string]json.RawMessage{
		"project_showcase": json.RawMessage(`{"featured_project_ids":[1,2]}`),
	})
	if err == nil {
		t.Fatal("expected missing featured project id to be rejected")
	}
	if repo.createCalls != 0 || repo.updateCalls != 0 {
		t.Fatal("expected invalid config not to be persisted")
	}
}

func TestHomeConfigServiceUpdatePersistsOnlyProjectShowcaseConfig(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"project_showcase": json.RawMessage(`{"featured_project_ids":[]}`),
	}}
	svc := newHomeConfigForTest(repo)
	svc.projectRepo = &mockProjectRepo{findByIDsLightFn: func(ids []uint64) ([]model.Project, error) {
		return []model.Project{{ID: 2}, {ID: 1}}, nil
	}}

	err := svc.Update(map[string]json.RawMessage{
		"project_showcase": json.RawMessage(`{"section_title":"精选项目","section_subtitle":"副标题","featured_project_ids":[2,1],"featured_projects":[{"slug":"stale"}],"featured_slugs":["legacy"]}`),
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	var stored map[string]json.RawMessage
	if err := json.Unmarshal(repo.configs["project_showcase"], &stored); err != nil {
		t.Fatalf("unmarshal stored config: %v", err)
	}
	if _, ok := stored["featured_projects"]; ok {
		t.Fatal("expected derived featured_projects not to be persisted")
	}
	if _, ok := stored["featured_slugs"]; ok {
		t.Fatal("expected legacy featured_slugs not to be persisted")
	}
	var ids []uint64
	if err := json.Unmarshal(stored["featured_project_ids"], &ids); err != nil {
		t.Fatalf("unmarshal featured_project_ids: %v", err)
	}
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 1 {
		t.Fatalf("expected ids [2 1], got %#v", ids)
	}
}

func TestHomeConfigServiceRemoveFeaturedProjectID(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"project_showcase": json.RawMessage(`{"section_title":"精选项目","featured_project_ids":[3,2,1]}`),
	}}
	svc := newHomeConfigForTest(repo)

	if err := svc.RemoveFeaturedProjectID(2); err != nil {
		t.Fatalf("RemoveFeaturedProjectID returned error: %v", err)
	}

	var stored struct {
		SectionTitle       string   `json:"section_title"`
		FeaturedProjectIDs []uint64 `json:"featured_project_ids"`
	}
	if err := json.Unmarshal(repo.configs["project_showcase"], &stored); err != nil {
		t.Fatalf("unmarshal stored config: %v", err)
	}
	if stored.SectionTitle != "精选项目" {
		t.Fatalf("expected unrelated fields to be preserved, got %q", stored.SectionTitle)
	}
	if len(stored.FeaturedProjectIDs) != 2 || stored.FeaturedProjectIDs[0] != 3 || stored.FeaturedProjectIDs[1] != 1 {
		t.Fatalf("expected ids [3 1], got %#v", stored.FeaturedProjectIDs)
	}
}
