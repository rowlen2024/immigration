package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
)

func TestProjectDeleteRollbackAndRetryMySQL(t *testing.T) {
	db := openServiceTestDB(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	services := New(repos, &config.Config{})
	svc := services.Project
	projects := make([]model.Project, 2)
	for i := range projects {
		p := &projects[i]
		p.Name = "事务回归项目"
		p.Slug = fmt.Sprintf("delete-test-%d-%d", time.Now().UnixNano(), i)
		if err := db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(&model.Project{}, p.ID) })
	}
	id := projects[0].ID
	linkedCase := model.Case{
		ProjectID: &id,
		Slug:      fmt.Sprintf("delete-case-%d", time.Now().UnixNano()),
	}
	if err := db.Create(&linkedCase).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&linkedCase) })
	linkedTestimonial := model.Testimonial{
		ProjectID: &id,
		Content:   "项目删除回归评价",
	}
	if err := db.Create(&linkedTestimonial).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&linkedTestimonial) })
	// 项目删除走真实事务，首页配置使用当前测试独占的仓储。
	featured, err := json.Marshal(ProjectShowcaseConfig{FeaturedProjectIDs: []uint64{id, projects[1].ID}})
	if err != nil {
		t.Fatal(err)
	}
	services.HomeConfig.repo = &mockHomeConfigRepo{
		configs: map[string]json.RawMessage{
			"project_showcase":     featured,
			"case_showcase":        json.RawMessage(fmt.Sprintf(`{"featured_case_ids":[%d]}`, linkedCase.ID)),
			"testimonial_showcase": json.RawMessage(fmt.Sprintf(`{"featured_testimonial_ids":[%d]}`, linkedTestimonial.ID)),
		},
	}
	assertFeatured := func(ids ...uint64) {
		t.Helper()
		data, _, err := services.HomeConfig.readHomeSections()
		if err != nil {
			t.Fatal(err)
		}
		if got := data.ProjectShowcase.FeaturedProjectIDs; !slices.Equal(got, ids) {
			t.Fatalf("featured IDs: got %v, want %v", got, ids)
		}
		linked := slices.Contains(ids, id)
		if slices.Contains(data.CaseShowcase.FeaturedCaseIDs, linkedCase.ID) != linked ||
			slices.Contains(data.TestimonialShowcase.FeaturedTestimonialIDs, linkedTestimonial.ID) != linked {
			t.Fatal("项目与级联删除的精选引用状态不一致", data)
		}
	}
	req := model.Requirement{ProjectID: id, Label: "事务回归条件"}
	if err := db.Create(&req).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&model.Requirement{}, req.ID) })
	nav := model.Navigation{Label: "事务回归导航", LinkType: "project", ProjectID: &id}
	if err := db.Create(&nav).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&model.Navigation{}, nav.ID) })
	if err := svc.Delete(id); err == nil {
		t.Fatal("should refuse to delete a linked project")
	}
	if err := db.Unscoped().Delete(&nav).Error; err != nil {
		t.Fatal(err)
	}

	// Fail after child rows have been deleted, before deleting their parent.
	forced := errors.New("simulated parent delete failure")
	if err := db.Callback().Delete().Before("gorm:delete").Register("test:reject_project_delete", func(tx *gorm.DB) {
		if tx.Statement.Table == "projects" {
			tx.AddError(forced)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(id); !errors.Is(err, forced) {
		t.Fatalf("expected simulated failure, got %v", err)
	}
	if err := db.Callback().Delete().Remove("test:reject_project_delete"); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&model.Requirement{}, req.ID).Error; err != nil {
		t.Fatalf("child not restored after rollback: %v", err)
	}
	assertFeatured(id, projects[1].ID)
	for i, p := range projects {
		if err := svc.Delete(p.ID); err != nil {
			t.Fatalf("delete %d: %v", p.ID, err)
		}
		if err := db.Unscoped().First(&model.Project{}, p.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("expected hard delete for project %d, got %v", p.ID, err)
		}
		if i == 0 {
			assertFeatured(projects[1].ID)
		}
	}
	assertFeatured()
	if err := db.Unscoped().First(&model.Requirement{}, req.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected hard delete for child, got %v", err)
	}
}

func TestConcurrentProjectDeletesMySQL(t *testing.T) {
	db := openServiceTestDB(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	services := New(repos, &config.Config{})
	svc := services.Project
	projects := make([]model.Project, 2)
	for i := range projects {
		p := &projects[i]
		p.Name = "并发删除回归"
		p.Slug = fmt.Sprintf("concurrent-delete-%d-%d", time.Now().UnixNano(), i)
		if err := db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(&model.Project{}, p.ID) })
	}
	start := make(chan struct{})
	results := make(chan error, len(projects))
	for _, p := range projects {
		go func() {
			<-start
			results <- svc.Delete(p.ID)
		}()
	}
	close(start)
	for range projects {
		if err := <-results; err != nil {
			t.Errorf("concurrent delete: %v", err)
		}
	}
	for _, p := range projects {
		if err := db.Unscoped().First(&model.Project{}, p.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("project %d still present: %v", p.ID, err)
		}
	}
}
