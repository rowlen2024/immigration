package repository

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
)

func TestProjectUnpublishMySQL(t *testing.T) {
	tx := openRepositoryTestDB(t).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	projects := &ProjectRepo{db: tx}
	categories := &ProjectCategoryRepo{db: tx}
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	category := model.ProjectCategory{Name: "下架测试", Slug: "unpublish-category", Status: model.ProjectCategoryPublished, UpdatedAt: past}
	project := model.Project{
		Name: "最新项目名称", Slug: "unpublish-project", Country: "加拿大", PolicyText: "最新政策",
		InvestmentCurrency: "CAD", IsPinned: true, SortOrder: 9, Status: 1, UpdatedAt: past,
	}
	if err := tx.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	link := model.ProjectCategoryMembership{ProjectID: project.ID, CategoryID: category.ID, SortOrder: 42}
	if err := tx.Create(&link).Error; err != nil {
		t.Fatal(err)
	}
	before, err := projects.FindByID(project.ID)
	if err != nil {
		t.Fatal(err)
	}

	// 类目更新时间失败时，项目状态也必须回滚。
	forced := errors.New("category update failed")
	const callback = "test:reject_unpublish_category_update"
	if err := tx.Callback().Update().Before("gorm:update").Register(callback, func(db *gorm.DB) {
		if db.Statement.Table == "project_categories" {
			db.AddError(forced)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := projects.Unpublish(project.ID); !errors.Is(err, forced) {
		t.Fatalf("expected category update failure, got %v", err)
	}
	if err := tx.Callback().Update().Remove(callback); err != nil {
		t.Fatal(err)
	}
	if got, err := projects.FindByID(project.ID); err != nil || !reflect.DeepEqual(got, before) {
		t.Fatalf("failed unpublish changed the project: %+v, %v", got, err)
	}

	if err := projects.Unpublish(project.ID); err != nil {
		t.Fatal(err)
	}
	after, err := projects.FindByID(project.ID)
	if err != nil || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("project timestamp not refreshed: %+v, %v", after, err)
	}
	want := *before
	want.Status, want.UpdatedAt = 0, after.UpdatedAt
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("unexpected fields after unpublish: %+v", after)
	}
	updated, err := categories.FindByID(category.ID)
	if err != nil || !updated.UpdatedAt.After(past) {
		t.Fatalf("category timestamp not refreshed: %+v, %v", updated, err)
	}
	if _, err := projects.FindPublishedBySlug(project.Slug); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unpublished project remained public: %v", err)
	}
	if rows, total, err := categories.FindProjects(category.ID, 1, 10); err != nil || total != 1 || len(rows) != 1 || rows[0].SortOrder != link.SortOrder {
		t.Fatalf("lost category membership or order: %+v, %v", rows, err)
	}

	if err := projects.Unpublish(project.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := projects.FindByID(project.ID); err != nil || !reflect.DeepEqual(got, after) {
		t.Fatalf("repeat unpublish changed the project: %+v, %v", got, err)
	}
	if got, err := categories.FindByID(category.ID); err != nil || !got.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("repeat unpublish changed the category: %+v, %v", got, err)
	}
	if err := tx.Delete(&project).Error; err != nil {
		t.Fatal(err)
	}
	if err := projects.Unpublish(project.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("expected not found for soft-deleted project, got %v", err)
	}
}
