package service

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/logging"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
)

// testHomeVersions 提供与空关联数据对应的稳定版本，不访问包级事务连接。
type testHomeVersions struct{}

// SiteConfigVersion 禁止额外读取网站版本。
func (testHomeVersions) SiteConfigVersion() (repository.PublicVersion, error) {
	panic("配置读写不应查询网站版本")
}

// PublishedProjectsVersion 返回模拟的项目版本。
func (testHomeVersions) PublishedProjectsVersion() (repository.PublicVersion, error) {
	return repository.PublicVersion{}, nil
}

// FeaturedCasesVersion 返回模拟的案例版本。
func (testHomeVersions) FeaturedCasesVersion([]uint64) (repository.PublicVersion, error) {
	return repository.PublicVersion{}, nil
}

// FeaturedTestimonialsVersion 返回模拟的评价版本。
func (testHomeVersions) FeaturedTestimonialsVersion([]uint64) (repository.PublicVersion, error) {
	return repository.PublicVersion{}, nil
}

// newHomeConfigForTest 按生产构造器装配首页和网站设置，共用传入的配置仓储。
func newHomeConfigForTest(repo repository.HomeConfigRepository) *HomeConfigService {
	return newHomeConfigService(repo, &mockProjectRepo{}, &mockCaseRepo{}, &mockTestimonialRepo{}, testHomeVersions{})
}

type mockHomeConfigRepo struct {
	configs     map[string]json.RawMessage
	updateCalls int
	// readErr 模拟读取整批首页配置失败。
	readErr error
}

// FindHomeSections 只返回已保存的指定区块，按键名排序。
func (m *mockHomeConfigRepo) FindHomeSections(keys []string) ([]model.HomeConfig, error) {
	if m.readErr != nil {
		return nil, m.readErr
	}
	var rows []model.HomeConfig
	slices.Sort(keys)
	for _, key := range keys {
		if value, ok := m.configs[key]; ok {
			rows = append(rows, model.HomeConfig{
				ConfigKey:   key,
				ConfigValue: value,
			})
		}
	}
	return rows, nil
}

func (m *mockHomeConfigRepo) FindAll() ([]model.HomeConfig, error) {
	return nil, nil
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

// RepairHomeSections 模拟原始快照条件更新，任一区块已变则不写入。
func (m *mockHomeConfigRepo) RepairHomeSections(previous []model.HomeConfig, updates map[string]json.RawMessage) error {
	for _, row := range previous {
		if _, ok := updates[row.ConfigKey]; ok && !slices.Equal(m.configs[row.ConfigKey], row.ConfigValue) {
			return errors.New("首页区块已变化")
		}
	}
	return m.SaveHomeSections(updates)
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

// TestHomeReadSections 区分从未配置和读取失败，七区块任一损坏都不能交给编辑保存。
func TestHomeReadSections(t *testing.T) {
	repo := &mockHomeConfigRepo{
		configs: make(map[string]json.RawMessage),
	}
	svc := newHomeConfigForTest(repo)
	if data, err := svc.GetAdmin(); err != nil || data == nil || data.AdvantageSection != nil {
		t.Fatal("未保存的区块应允许缺失", data, err)
	}
	repo.readErr = errors.New("读取失败")
	if data, err := svc.GetAdmin(); !errors.Is(err, repo.readErr) || data != nil {
		t.Fatal("读取失败仍返回了表单", data, err)
	}
	if _, err := svc.publicHomeVersion(""); !errors.Is(err, repo.readErr) {
		t.Fatal("读取失败仍生成了版本", err)
	}
	repo.readErr = nil
	for _, key := range homepage.Keys() {
		invalid := []string{"null", "42", "[{", "[null]"}
		if strings.HasSuffix(key, "_showcase") {
			kind := strings.TrimSuffix(key, "_showcase")
			if kind == "project" {
				invalid = append(invalid, "{}")
			}
			for _, ids := range []string{"null", "[null]", "[1,1]"} {
				invalid = append(invalid, `{"featured_`+kind+`_ids":`+ids+`}`)
			}
		}
		for _, raw := range invalid {
			repo.configs[key] = json.RawMessage(raw)
			if data, err := svc.GetAdmin(); err == nil || data != nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("解析 %s 的 %s 失败仍返回表单 %#v，错误 %v", key, raw, data, err)
			}
			if _, err := svc.publicHomeVersion(""); err == nil {
				t.Fatalf("损坏的 %s 仍生成了版本", key)
			}
		}
		delete(repo.configs, key)
	}
	if repo.updateCalls != 0 {
		t.Fatal("读取失败时写入了配置")
	}
}

// TestHomeDependencyErrors 关联查询失败时，后台不能拿到可保存的表单，官网不能拿到标记为最新的部分内容。
func TestHomeDependencyErrors(t *testing.T) {
	readErr := errors.New("回显失败")
	for _, kind := range []string{"project", "case", "testimonial", "testimonial_project"} {
		key := kind
		if kind == "testimonial_project" {
			key = "testimonial"
		}
		repo := &mockHomeConfigRepo{
			configs: map[string]json.RawMessage{
				key + "_showcase": json.RawMessage(`{"featured_` + key + `_ids":[1]}`),
			},
		}
		svc := newHomeConfigForTest(repo)
		svc.projectRepo = &mockProjectRepo{
			findByIDsLightFn: func([]uint64) ([]model.Project, error) {
				return nil, readErr
			},
		}
		svc.caseRepo = &mockCaseRepo{
			findByIDsFn: func([]uint64) ([]model.Case, error) {
				return nil, readErr
			},
		}
		svc.testimonialRepo = &mockTestimonialRepo{
			findByIDsFn: func([]uint64) ([]model.Testimonial, error) {
				if kind == "testimonial_project" {
					projectID := uint64(2)
					return []model.Testimonial{{
						ID:        1,
						ProjectID: &projectID,
					}}, nil
				}
				return nil, readErr
			},
		}
		if data, err := svc.GetAdmin(); !errors.Is(err, readErr) || data != nil || repo.updateCalls != 0 {
			t.Fatal(kind, data, err, repo.updateCalls)
		}
		if data, err := svc.Get(); !errors.Is(err, readErr) || data != nil || repo.updateCalls != 0 {
			t.Fatal("官网收到不完整的快照", kind, data, err, repo.updateCalls)
		}
	}
}

// TestHomeAdminFailedReadLeavesStaleReferences 确保后续区块回显失败时不会先改写前一个区块。
func TestHomeAdminFailedReadLeavesStaleReferences(t *testing.T) {
	repo := &mockHomeConfigRepo{
		configs: map[string]json.RawMessage{
			"project_showcase": json.RawMessage(`{"featured_project_ids":[10]}`),
			"case_showcase":    json.RawMessage(`{"featured_case_ids":[12]}`),
		},
	}
	svc := newHomeConfigForTest(repo)
	readErr := errors.New("精选案例回显失败")
	svc.caseRepo = &mockCaseRepo{
		findByIDsFn: func([]uint64) ([]model.Case, error) {
			return nil, readErr
		},
	}
	if data, err := svc.GetAdmin(); !errors.Is(err, readErr) || data != nil || repo.updateCalls != 0 {
		t.Fatal("读取未完成已经写入失效项目修复", data, err, repo.updateCalls)
	}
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
		"project_showcase": json.RawMessage(`{"featured_project_ids":[3,1,2]}`),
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
		"project_showcase": json.RawMessage(`{"featured_project_ids":[7]}`),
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
		"project_showcase": json.RawMessage(`{"section_title":"精选项目","featured_project_ids":[3,99,1]}`),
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
	// 关联对象已不存在时，不得回退到存储中的旧明细。
	svc := newHomeConfigForTest(repo)
	failure := errors.New("关联查询失败")
	svc.caseRepo = &mockCaseRepo{
		findByIDsFn: func([]uint64) ([]model.Case, error) {
			return nil, failure
		},
	}
	if data, err := svc.Get(); !errors.Is(err, failure) || data != nil {
		t.Fatal("读取失败时仍响应旧内容或版本", data, err)
	}
	svc.caseRepo = &mockCaseRepo{}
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
	if repo.updateCalls != 0 {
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
		if repo.updateCalls != 0 {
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
	if repo.updateCalls != 0 {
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

// TestHomeEmptyShowcases 验证历史空案例、评价和当前显式空数组均可安全回显且不触发写入。
func TestHomeEmptyShowcases(t *testing.T) {
	repo := &mockHomeConfigRepo{
		configs: map[string]json.RawMessage{
			"case_showcase":        json.RawMessage(`{}`),
			"testimonial_showcase": json.RawMessage(`{"section_title":"评价"}`),
			"project_showcase":     json.RawMessage(`{"featured_project_ids":[]}`),
		},
	}
	svc := newHomeConfigForTest(repo)
	data, err := svc.GetAdmin()
	if err != nil || data.CaseShowcase.FeaturedCaseIDs == nil || data.TestimonialShowcase.FeaturedTestimonialIDs == nil ||
		data.ProjectShowcase.FeaturedProjectIDs == nil || data.TestimonialShowcase.SectionTitle != "评价" {
		t.Fatal("空区块未按空数组回显", data, err)
	}
	if err := svc.cleanupFeaturedRefs(deletedFeaturedRefs{
		projectID:      1,
		caseIDs:        []uint64{2},
		testimonialIDs: []uint64{3},
	}); err != nil || repo.updateCalls != 0 {
		t.Fatal("未命中引用仍改写了空区块", err, repo.updateCalls)
	}
}

// TestHomeCleanupReadErrors 确认删除后清理不会忽略查询错误，也不会在发现损坏区块前写回部分结果。
func TestHomeCleanupReadErrors(t *testing.T) {
	repo := &mockHomeConfigRepo{
		configs: map[string]json.RawMessage{
			"case_showcase":        json.RawMessage(`{"featured_case_ids":[1]}`),
			"testimonial_showcase": json.RawMessage(`{"featured_testimonial_ids":null}`),
		},
		readErr: errors.New("查询失败"),
	}
	svc := newHomeConfigForTest(repo)
	deleted := deletedFeaturedRefs{
		caseIDs:        []uint64{1},
		testimonialIDs: []uint64{2},
	}
	if err := svc.cleanupFeaturedRefs(deleted); !errors.Is(err, repo.readErr) {
		t.Fatal("未报告查询失败", err)
	}
	repo.readErr = nil
	if err := svc.cleanupFeaturedRefs(deleted); err == nil || repo.updateCalls != 0 {
		t.Fatal("解析失败时改写了其他区块", err, repo.updateCalls)
	}
}

// TestHomeCleanupFeaturedProject 验证移除已删除项目不会改变剩余项目的顺序及标题。
func TestHomeCleanupFeaturedProject(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{
		"project_showcase": json.RawMessage(`{"section_title":"精选项目","featured_project_ids":[3,2,1]}`),
	}}
	svc := newHomeConfigForTest(repo)

	if err := svc.cleanupFeaturedRefs(deletedFeaturedRefs{
		projectID: 2,
	}); err != nil {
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
		t.Fatalf("expected ids [3 1], got %#v", stored.FeaturedProjectIDs)
	}
}
