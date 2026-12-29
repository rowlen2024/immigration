//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  案例读写及分页测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package cases

import (
	"errors"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/servicetest"
)

// newTestCase 注入独立的首页仓储和离线版本查询。
func newTestCase(t *testing.T, repo repository.CaseRepository) *Service {
	t.Helper()
	home := homepage.New(&testfixture.HomeConfigRepo{}, &testfixture.ProjectRepo{}, repo, &testfixture.TestimonialRepo{}, testfixture.HomeVersions{})
	return New(repo, home, servicetest.DryRun(t).PublicVersion)
}

func TestCaseService_Options(t *testing.T) {
	projectID := uint64(9)
	repo := &testfixture.CaseRepo{
		FindOptionsFn: func(filter repository.CaseFilter) ([]repository.CaseOptionRow, int64, error) {
			if filter.ProjectID == nil || *filter.ProjectID != projectID {
				t.Fatalf("expected project_id %d, got %#v", projectID, filter.ProjectID)
			}
			if filter.Name != "case" {
				t.Fatalf("expected name filter case, got %q", filter.Name)
			}
			if filter.Page != 2 || filter.PerPage != 20 {
				t.Fatalf("expected pagination 2/20, got %d/%d", filter.Page, filter.PerPage)
			}
			return []repository.CaseOptionRow{{
				ID:   7,
				Name: "case one",
			}}, 1, nil
		},
	}
	svc := newTestCase(t, repo)

	items, total, err := svc.Options(dto.CaseOptionRequest{
		OptionPaginationRequest: dto.OptionPaginationRequest{
			Page:    2,
			PerPage: 20,
		},
		ProjectID: &projectID,
		Name:      "case",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != 7 {
		t.Fatalf("unexpected options result: total=%d items=%v", total, items)
	}
}

func TestCase_List(t *testing.T) {
	sampleCases := []model.Case{
		{
			ID:   1,
			Name: "Case A",
		},
		{
			ID:   2,
			Name: "Case B",
		},
		{
			ID:   3,
			Name: "Case C",
		},
	}

	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			return sampleCases, 3, nil
		},
	}

	svc := newTestCase(t, repo)

	cases, total, err := svc.List(dto.CaseListRequest{})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if total != 3 {
		t.Errorf("expected total 3, got %d", total)
	}
	if len(cases) != 3 {
		t.Errorf("expected 3 cases, got %d", len(cases))
	}
}

func TestCase_List_Error(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			return nil, 0, errors.New("db error")
		},
	}

	svc := newTestCase(t, repo)

	_, _, err := svc.List(dto.CaseListRequest{})
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

func TestCase_List_Paginated(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			return []model.Case{
				{
					ID:   1,
					Name: "Case A",
				},
				{
					ID:   2,
					Name: "Case B",
				},
			}, 5, nil
		},
	}

	svc := newTestCase(t, repo)

	cases, total, err := svc.List(dto.CaseListRequest{
		PaginationRequest: dto.PaginationRequest{
			Page:    1,
			PerPage: 2,
		},
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if total != 5 {
		t.Errorf("expected total 5, got %d", total)
	}
	if len(cases) != 2 {
		t.Errorf("expected 2 cases on page 1 with perPage=2, got %d", len(cases))
	}
}

func TestCase_List_Page2(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			return []model.Case{
				{
					ID:   3,
					Name: "Case C",
				},
			}, 3, nil
		},
	}

	svc := newTestCase(t, repo)

	cases, total, err := svc.List(dto.CaseListRequest{
		PaginationRequest: dto.PaginationRequest{
			Page:    2,
			PerPage: 2,
		},
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if total != 3 {
		t.Errorf("expected total 3, got %d", total)
	}
	if len(cases) != 1 {
		t.Errorf("expected 1 case on page 2 with perPage=2, got %d", len(cases))
	}
}

func TestCase_List_BeyondRange(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			return []model.Case{}, 1, nil
		},
	}

	svc := newTestCase(t, repo)

	cases, total, err := svc.List(dto.CaseListRequest{
		PaginationRequest: dto.PaginationRequest{
			Page:    5,
			PerPage: 10,
		},
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if total != 1 {
		t.Errorf("expected total 1, got %d", total)
	}
	if len(cases) != 0 {
		t.Errorf("expected empty slice when page exceeds range, got %d cases", len(cases))
	}
}

func TestCase_List_RepoError(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			return nil, 0, errors.New("db error")
		},
	}

	svc := newTestCase(t, repo)

	_, _, err := svc.List(dto.CaseListRequest{
		PaginationRequest: dto.PaginationRequest{
			Page:    1,
			PerPage: 10,
		},
	})
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

func TestCase_List_FilterByName(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			if filter.Name != "test" {
				t.Errorf("expected Name='test', got '%s'", filter.Name)
			}
			return []model.Case{{
				ID:   1,
				Name: "Test Case",
			}}, 1, nil
		},
	}

	svc := newTestCase(t, repo)

	cases, total, err := svc.List(dto.CaseListRequest{Name: "test"})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if total != 1 {
		t.Errorf("expected total 1, got %d", total)
	}
	if len(cases) != 1 {
		t.Errorf("expected 1 case, got %d", len(cases))
	}
}

func TestCase_List_FilterByProject(t *testing.T) {
	projectID := uint64(10)
	repo := &testfixture.CaseRepo{
		FindAllFn: func(filter repository.CaseFilter) ([]model.Case, int64, error) {
			if filter.ProjectID == nil || *filter.ProjectID != 10 {
				t.Errorf("expected ProjectID=10, got %v", filter.ProjectID)
			}
			return []model.Case{{
				ID:   1,
				Name: "Project Case",
			}}, 1, nil
		},
	}

	svc := newTestCase(t, repo)

	_, _, err := svc.List(dto.CaseListRequest{ProjectID: &projectID})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
}

func TestCase_Create_Success(t *testing.T) {
	created := false
	repo := &testfixture.CaseRepo{
		CreateFn: func(c *model.Case) error {
			created = true
			c.ID = 50
			return nil
		},
	}

	svc := newTestCase(t, repo)

	c, err := svc.Create(&model.Case{Name: "Test Case"})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if !created {
		t.Error("expected Create to be called on repo")
	}
	if c.ID != 50 {
		t.Errorf("expected ID 50, got %d", c.ID)
	}
}

func TestCase_Create_NilCase(t *testing.T) {
	repo := &testfixture.CaseRepo{}
	svc := newTestCase(t, repo)

	_, err := svc.Create(nil)
	if err == nil {
		t.Fatal("expected error for nil case")
	}
}

func TestCase_Create_MissingName(t *testing.T) {
	repo := &testfixture.CaseRepo{}
	svc := newTestCase(t, repo)

	_, err := svc.Create(&model.Case{})
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestCase_Update_Success(t *testing.T) {
	updated := false
	updatedPinned := false
	repo := &testfixture.CaseRepo{
		FindByIDFn: func(id uint64) (*model.Case, error) {
			return &model.Case{
				ID:   id,
				Slug: "existing-slug",
			}, nil
		},
		UpdateFn: func(c *model.Case) error {
			updated = true
			updatedPinned = c.IsPinned
			return nil
		},
	}

	svc := newTestCase(t, repo)

	c, err := svc.Update(nil, 1, dto.UpdateCaseRequest{
		Name:     "Updated Case",
		IsPinned: true,
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if !updated {
		t.Error("expected Update to be called on repo")
	}
	if c.ID != 1 {
		t.Errorf("expected ID 1, got %d", c.ID)
	}
	if !updatedPinned || !c.IsPinned {
		t.Error("expected update service to persist is_pinned")
	}
}

func TestCase_Update_NotFound(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindByIDFn: func(id uint64) (*model.Case, error) {
			return nil, errors.New("not found")
		},
	}
	svc := newTestCase(t, repo)

	_, err := svc.Update(nil, 1, dto.UpdateCaseRequest{Name: "Test"})
	if err == nil {
		t.Fatal("expected error for non-existent case")
	}
}

func TestCase_Update_ZeroID(t *testing.T) {
	repo := &testfixture.CaseRepo{}
	svc := newTestCase(t, repo)

	_, err := svc.Update(nil, 0, dto.UpdateCaseRequest{Name: "Test"})
	if err == nil {
		t.Fatal("expected error for zero id")
	}
}

func TestCase_Update_RepoError(t *testing.T) {
	repo := &testfixture.CaseRepo{
		FindByIDFn: func(id uint64) (*model.Case, error) {
			return &model.Case{
				ID:   id,
				Slug: "existing",
			}, nil
		},
		UpdateFn: func(c *model.Case) error {
			return errors.New("db error")
		},
	}

	svc := newTestCase(t, repo)

	_, err := svc.Update(nil, 1, dto.UpdateCaseRequest{Name: "Test"})
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

func TestCase_Delete_Success(t *testing.T) {
	deleted := false
	var deletedID uint64
	repo := &testfixture.CaseRepo{
		DeleteFn: func(id uint64) error {
			deleted = true
			deletedID = id
			return nil
		},
	}

	svc := newTestCase(t, repo)

	err := svc.Delete(nil, 5)
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if !deleted {
		t.Error("expected Delete to be called on repo")
	}
	if deletedID != 5 {
		t.Errorf("expected ID 5, got %d", deletedID)
	}
}

func TestCase_Delete_ZeroID(t *testing.T) {
	repo := &testfixture.CaseRepo{}
	svc := newTestCase(t, repo)

	err := svc.Delete(nil, 0)
	if err == nil {
		t.Fatal("expected error for zero id")
	}
}

func TestCase_Delete_RepoError(t *testing.T) {
	repo := &testfixture.CaseRepo{
		DeleteFn: func(id uint64) error {
			return errors.New("db error")
		},
	}

	svc := newTestCase(t, repo)

	err := svc.Delete(nil, 1)
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

func TestCase_Create_RepoError(t *testing.T) {
	repo := &testfixture.CaseRepo{
		CreateFn: func(c *model.Case) error {
			return errors.New("db error")
		},
	}

	svc := newTestCase(t, repo)

	_, err := svc.Create(&model.Case{Name: "Test"})
	if err == nil {
		t.Fatal("expected error from repo")
	}
}
