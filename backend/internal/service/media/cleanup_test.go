//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  媒体引用检查与清理测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/testimage"
	"mygo-immigration/backend/internal/servicetest"
)

type cleanupMediaRepo struct {
	repository.MediaRepository
	items     []model.Media
	deleted   []uint64
	deleteErr error
}

func (r *cleanupMediaRepo) FindAll(repository.MediaFilter) ([]model.Media, int64, error) {
	return r.items, int64(len(r.items)), nil
}

func (r *cleanupMediaRepo) FindByID(id uint64) (*model.Media, error) {
	for _, m := range r.items {
		if m.ID == id {
			return &m, nil
		}
	}
	return nil, errors.New("not found")
}

func (r *cleanupMediaRepo) Delete(id uint64) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	r.deleted = append(r.deleted, id)
	r.items = slices.DeleteFunc(r.items, func(item model.Media) bool { return item.ID == id })
	return nil
}

func (r *cleanupMediaRepo) DeleteByIDPermanently(id uint64) error { return r.Delete(id) }

type cleanupProjects struct {
	repository.ProjectRepository
	urls []string
	err  error
}

func (r *cleanupProjects) FindAllCoverImages() ([]string, error) { return r.urls, r.err }

type cleanupPages struct {
	repository.PageRepository
	contents []string
	err      error
}

func (r *cleanupPages) FindAllCoverImages() ([]string, error) { return nil, nil }
func (r *cleanupPages) FindAllContents() ([]string, error)    { return r.contents, r.err }

type cleanupConfig struct {
	repository.HomeConfigRepository
	values []json.RawMessage
	err    error
}

func (r *cleanupConfig) FindAllConfigValues() ([]json.RawMessage, error) { return r.values, r.err }

type cleanupNav struct {
	repository.NavigationRepository
	items []model.Navigation
	err   error
}

func (r *cleanupNav) FindAll() ([]model.Navigation, error) { return r.items, r.err }

func newCleanupService(t *testing.T) (*Service, *cleanupMediaRepo) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("uploads", 0700); err != nil {
		t.Fatal(err)
	}
	repo := &cleanupMediaRepo{items: []model.Media{{
		ID:       1,
		Filename: "photo.png",
		URL:      "/uploads/photo.png",
		Variants: []byte(`{"sm":"/uploads/photo_sm.jpg"}`),
	}}}
	for _, name := range []string{"photo.png", "photo_sm.jpg"} {
		if err := os.WriteFile(filepath.Join("uploads", name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return newMediaForTest(t, repo), repo
}

// newMediaForTest 为媒体测试提供包含全部业务引用来源的服务。
func newMediaForTest(t *testing.T, repo repository.MediaRepository) *Service {
	t.Helper()
	svc := New(servicetest.DryRun(t))
	svc.repo = repo
	svc.projectRepo = &cleanupProjects{}
	svc.pageRepo = &cleanupPages{}
	svc.homeConfigRepo = &cleanupConfig{}
	svc.navRepo = &cleanupNav{}
	return svc
}

func TestMedia_ScanFailurePreventsCleanup(t *testing.T) {
	queryErr := errors.New("reference lookup failed")
	for name, inject := range map[string]func(*Service){
		"cover":      func(s *Service) { s.projectRepo.(*cleanupProjects).err = queryErr },
		"content":    func(s *Service) { s.pageRepo.(*cleanupPages).err = queryErr },
		"config":     func(s *Service) { s.homeConfigRepo.(*cleanupConfig).err = queryErr },
		"navigation": func(s *Service) { s.navRepo.(*cleanupNav).err = queryErr },
	} {
		t.Run(name, func(t *testing.T) {
			s, repo := newCleanupService(t)
			inject(s)
			if unused, err := s.FindUnused(); len(unused) > 0 || !errors.Is(err, queryErr) {
				t.Errorf("preview = %v, err = %v", unused, err)
			}
			count, _, err := s.CleanupUnused([]uint64{1})
			if count != 0 || len(repo.deleted) > 0 || !errors.Is(err, queryErr) {
				t.Errorf("deleted = %v, err = %v", repo.deleted, err)
			}
			testimage.AssertCleanupFiles(t, "photo.png", "photo_sm.jpg")
		})
	}
}

func TestMedia_RescansReferencesAfterPreview(t *testing.T) {
	for name, link := range map[string]func(*Service){
		"cover": func(s *Service) { s.projectRepo.(*cleanupProjects).urls = []string{"/uploads/photo.png"} },
		"variant": func(s *Service) {
			s.projectRepo.(*cleanupProjects).urls = []string{"https://example.test/uploads/photo_sm.jpg?v=3"}
		},
		"content": func(s *Service) {
			s.pageRepo.(*cleanupPages).contents = []string{`<a href="/uploads/photo.png#link">link</a>`}
		},
		"config": func(s *Service) {
			s.homeConfigRepo.(*cleanupConfig).values = []json.RawMessage{json.RawMessage(`{"slides":[{"image":"\/uploads\/photo.png"}]}`)}
		},
		"navigation": func(s *Service) {
			url := "/uploads/photo.png"
			s.navRepo.(*cleanupNav).items = []model.Navigation{{Link: &url}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, repo := newCleanupService(t)
			unused, err := s.FindUnused()
			if err != nil || len(unused) != 1 {
				t.Fatalf("preview = %v, err = %v", unused, err)
			}
			link(s)
			count, failed, err := s.CleanupUnused([]uint64{unused[0].ID})
			if err != nil || count != 0 || len(failed) != 1 || len(repo.deleted) > 0 {
				t.Errorf("deleted = %v, failed = %v, err = %v", repo.deleted, failed, err)
			}
			testimage.AssertCleanupFiles(t, "photo.png", "photo_sm.jpg")
		})
	}
}

func TestMedia_CleanupKeepsImportedNames(t *testing.T) {
	s, repo := newCleanupService(t)
	// 每个来源使用不同的引用，避免其他来源的命中掩盖漏查。
	names := []string{"import(1).jpg", "cover, two.jpg", "icon (3), large.jpg", "slide (4), new.jpg", "small,5.jpg", "large(6).jpg"}
	for i, name := range names {
		if err := os.WriteFile(filepath.Join("uploads", name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		repo.items = append(repo.items, model.Media{
			ID:       uint64(i + 2),
			Filename: name,
			URL:      "/uploads/" + name,
		})
	}
	repo.items[0].Variants = []byte(`{"sm":"/uploads/photo_sm.jpg","lg":"/uploads/photo (7), big.jpg"}`)
	repo.items = append(repo.items, model.Media{
		ID:       8,
		Filename: "import(11).jpg",
		URL:      "/uploads/import(11).jpg",
	})
	s.projectRepo.(*cleanupProjects).urls = []string{"/uploads/import(1).jpg", "https://example.test/uploads/cover, two.jpg?v=1"}
	s.pageRepo.(*cleanupPages).contents = []string{
		`<a href="/uploads/icon (3), large.jpg#top">图标</a>`,
		`<img srcset="/uploads/small,5.jpg 400w, /uploads/large(6).jpg 800w">`,
		`<img srcset="/uploads/photo%20%287%29%2C%20big.jpg 2x">`,
	}
	s.homeConfigRepo.(*cleanupConfig).values = []json.RawMessage{json.RawMessage(`{"slides":[{"image":"/uploads/slide (4), new.jpg"}]}`)}
	unused, err := s.FindUnused()
	if err != nil || len(unused) != 1 || unused[0].ID != 8 {
		t.Errorf("only the unrelated name should be unused, got %v, err = %v", unused, err)
	}
	count, failed, err := s.CleanupUnused([]uint64{1, 2, 3, 4, 5, 6, 7})
	if err != nil || count != 0 || len(failed) != 7 || len(repo.deleted) != 0 {
		t.Errorf("deleted = %v, failed = %v, err = %v", repo.deleted, failed, err)
	}
	testimage.AssertCleanupFiles(t, append(names, "photo.png", "photo_sm.jpg")...)
}

func TestMedia_CleanupDuringWebPMigration(t *testing.T) {
	s, repo := newCleanupService(t)
	repo.items[0].Variants = []byte(`{"sm":"/uploads/photo_sm.webp","legacy_sm":"/uploads/photo_sm.jpg"}`)
	if err := os.WriteFile("uploads/photo_sm.webp", []byte("photo_sm.webp"), 0600); err != nil {
		t.Fatal(err)
	}
	pages := s.pageRepo.(*cleanupPages)
	for _, name := range []string{"PHOTO_SM.JPG", "photo_sm.webp"} {
		pages.contents = []string{`<img srcset="/uploads/` + name + ` 400w">`}
		if unused, err := s.FindUnused(); err != nil || len(unused) != 0 {
			t.Fatalf("reference to %s must protect all files: %v, %v", name, unused, err)
		}
	}
	pages.contents = nil
	if n, failed, err := s.CleanupUnused([]uint64{1}); n != 1 || len(failed) != 0 || err != nil {
		t.Fatalf("cleanup: %d %v %v", n, failed, err)
	}
	testimage.AssertCleanupFiles(t)
}

func TestMedia_CleanupRemovesOnlyUnusedFiles(t *testing.T) {
	s, repo := newCleanupService(t)
	repo.items = append(repo.items, model.Media{
		ID:       2,
		Filename: "used.jpg",
		URL:      "/uploads/used.jpg",
	})
	s.projectRepo.(*cleanupProjects).urls = []string{"/uploads/used.jpg"}
	count, failed, err := s.CleanupUnused([]uint64{2, 1, 99})
	if err != nil || count != 1 || len(failed) != 2 || !slices.Equal(repo.deleted, []uint64{1}) {
		t.Fatalf("deleted = %v, failed = %v, err = %v", repo.deleted, failed, err)
	}
	testimage.AssertCleanupFiles(t)
	if count, _, err = s.CleanupUnused([]uint64{1}); count != 0 || err != nil || len(repo.deleted) != 1 {
		t.Errorf("repeated cleanup = %v, err = %v", repo.deleted, err)
	}
}

func TestMedia_MetadataFailureRestoresOriginalAndVariants(t *testing.T) {
	s, repo := newCleanupService(t)
	repo.deleteErr = errors.New("write failed")
	count, failed, err := s.CleanupUnused([]uint64{1})
	if err != nil || count != 0 || len(failed) != 1 {
		t.Errorf("count = %d, failed = %v, err = %v", count, failed, err)
	}
	testimage.AssertCleanupFiles(t, "photo.png", "photo_sm.jpg")
	if err := s.Delete(1); !errors.Is(err, repo.deleteErr) {
		t.Errorf("delete = %v", err)
	}
	testimage.AssertCleanupFiles(t, "photo.png", "photo_sm.jpg")
}

func TestMedia_InvalidVariantRestoresStagedFiles(t *testing.T) {
	s, repo := newCleanupService(t)
	if err := os.Mkdir("uploads/unexpected", 0700); err != nil {
		t.Fatal(err)
	}
	repo.items[0].Variants = []byte(`{"sm":"/uploads/photo_sm.jpg","md":"/uploads/unexpected"}`)
	count, failed, err := s.CleanupUnused([]uint64{1})
	if err != nil || count != 0 || len(failed) != 1 || len(repo.deleted) > 0 {
		t.Errorf("deleted = %v, failed = %v, err = %v", repo.deleted, failed, err)
	}
	if err := os.Remove("uploads/unexpected"); err != nil {
		t.Fatal(err)
	}
	testimage.AssertCleanupFiles(t, "photo.png", "photo_sm.jpg")
}

func TestMedia_CleanupKeepsSharedFiles(t *testing.T) {
	s, repo := newCleanupService(t)
	repo.items = append(repo.items, model.Media{
		ID:       2,
		Filename: "photo_sm.jpg",
		URL:      "/uploads/photo_sm.jpg",
	})
	if unused, err := s.FindUnused(); len(unused) != 0 || err != nil {
		t.Fatalf("preview = %v, err = %v", unused, err)
	}
	count, failed, err := s.CleanupUnused([]uint64{1, 2})
	if err != nil || count != 0 || len(failed) != 2 || len(repo.deleted) > 0 {
		t.Errorf("deleted = %v, failed = %v, err = %v", repo.deleted, failed, err)
	}
	testimage.AssertCleanupFiles(t, "photo.png", "photo_sm.jpg")
}

func TestMedia_CleanupRejectsInvalidMetadata(t *testing.T) {
	s, repo := newCleanupService(t)
	for _, raw := range []string{`{"sm":"/uploads/../photo.png"}`, `{"sm":"/uploads/%2e%2e%2fphoto.png"}`, `{"sm":{}}`} {
		repo.items[0].Variants = []byte(raw)
		if count, _, err := s.CleanupUnused([]uint64{1}); err == nil || count != 0 || len(repo.deleted) > 0 {
			t.Fatalf("variants %s, deleted = %v, err = %v", raw, repo.deleted, err)
		}
		testimage.AssertCleanupFiles(t, "photo.png", "photo_sm.jpg")
	}
}

func TestMedia_ExplicitDeletePreservesExistingBehavior(t *testing.T) {
	s, repo := newCleanupService(t)
	s.projectRepo.(*cleanupProjects).urls = []string{"/uploads/photo.png"}
	if err := os.Remove("uploads/photo_sm.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(1); err != nil || !slices.Equal(repo.deleted, []uint64{1}) {
		t.Fatalf("deleted = %v, err = %v", repo.deleted, err)
	}
	testimage.AssertCleanupFiles(t)
}
