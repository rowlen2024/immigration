//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  媒体清理与引用关系集成验证
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/internal/testimage"
	"mygo-immigration/backend/internal/servicetest"
)

func TestMediaCleanupRechecksCoverMySQL(t *testing.T) {
	db := servicetest.Open(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	svc := service.New(repos, &config.Config{}).Media

	t.Chdir(t.TempDir())
	if err := os.Mkdir("uploads", 0700); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("media-regression-%d", time.Now().UnixNano())
	name := key + " (1).jpg"
	variant := key + "_sm.webp"
	for _, file := range []string{name, variant} {
		if err := os.WriteFile(filepath.Join("uploads", file), []byte(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	item := model.Media{
		Filename: name,
		URL:      "/uploads/" + name,
		Variants: []byte(fmt.Sprintf(`{"sm":"/uploads/%s"}`, variant)),
	}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&model.Media{}, item.ID) })

	unused, err := svc.FindUnused()
	if err != nil || !slices.ContainsFunc(unused, func(m model.Media) bool { return m.ID == item.ID }) {
		t.Fatalf("expected the test file to be unused: %v", err)
	}
	project := model.Project{
		Name:       key,
		Slug:       key,
		CoverImage: item.URL,
	}
	if err := db.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&model.Project{}, project.ID) })
	if n, failed, err := svc.CleanupUnused([]uint64{item.ID}); err != nil || n != 0 || len(failed) != 1 {
		t.Fatalf("protected cover: deleted %d, failed %v, err %v", n, failed, err)
	}
	testimage.AssertCleanupFiles(t, name, variant)

	if err := db.Model(&project).Update("cover_image", "").Error; err != nil {
		t.Fatal(err)
	}
	if n, failed, err := svc.CleanupUnused([]uint64{item.ID}); err != nil || n != 1 || len(failed) != 0 {
		t.Fatalf("unlinked cover: deleted %d, failed %v, err %v", n, failed, err)
	}
	testimage.AssertCleanupFiles(t)
	if err := db.Unscoped().First(&model.Media{}, item.ID).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("metadata was not removed: %v", err)
	}
}
