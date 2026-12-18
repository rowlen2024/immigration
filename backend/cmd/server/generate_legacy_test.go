package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/testdb"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func TestVariantRecordMySQL(t *testing.T) {
	tx := testdb.Open(t, testdb.Repository).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	// The temporary table belongs to this connection; never touch the fixture
	// tables used by the concurrently running repository tests.
	if err := tx.Exec(`CREATE TEMPORARY TABLE media (
		id BIGINT UNSIGNED PRIMARY KEY, filename VARCHAR(128), url VARCHAR(256),
		variants JSON, updated_at DATETIME, deleted_at DATETIME
	)`).Error; err != nil {
		t.Fatal(err)
	}
	defer tx.Exec("DROP TEMPORARY TABLE media")
	if err := tx.Exec(`INSERT INTO media (id,filename,url,variants) VALUES
		(1, 'a.png','/uploads/a.png', NULL),
		(2, 'b.png','/uploads/b.png', 'null'),
		(3, 'c.png','/uploads/c.png', '{"sm":"/uploads/c_sm.jpg"}')`).Error; err != nil {
		t.Fatal(err)
	}
	repos := repository.New(tx)
	defer repository.SetDefaultDB(nil)
	batch, err := loadVariantBatch(repos)
	if err != nil || len(batch.records) != 3 {
		t.Fatalf("scan before conversion: %v, %v", batch, err)
	}
	for name, row := range batch.records {
		values := row.urls
		if values == nil {
			values = make(map[string]string)
		}
		if err := registerWebP(values, service.VariantSpec{Name: "sm"}, name); err != nil {
			t.Fatal(err)
		}
		if err := updateVariantRecord(tx, row.media, values); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := updateVariantRecord(tx, row.media, map[string]string{}); err == nil {
			t.Fatal("overwrote a newer media version")
		}
	}
	next, err := loadVariantBatch(repos)
	if err != nil || next.records["c.png"].urls["legacy_sm"] != "/uploads/c_sm.jpg" ||
		next.records["c.png"].urls["sm"] != "/uploads/c.png_sm.webp" {
		t.Fatalf("scan after conversion: %v, %v", next, err)
	}
}

func TestProtectReferencedUploads(t *testing.T) {
	prepareBackfill(t)
	for _, file := range []string{"test.png_thumb.webp", "test_thumb.jpg"} {
		if err := os.WriteFile("uploads/"+file, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	repos := scanTestRepos(t, func(tx *gorm.DB) {
		switch tx.Statement.Table {
		case "pages":
			*tx.Statement.Dest.(*[]string) = []string{`<img srcset="/uploads/Test.png_Thumb.WEBP 400w">`}
		case "navigations":
			link := "/uploads/TEST_thumb.jpg?x=1"
			*tx.Statement.Dest.(*[]model.Navigation) = []model.Navigation{{Link: &link}}
		}
	})
	batch := testBatch(t, `{"thumb":"/uploads/test.png_thumb.webp"}`)
	batch.mark = service.New(repos, &config.Config{}).Media.MarkReferencedFiles
	if err := batch.generateVariants(io.Discard, imageRefs{"test.png": {"favicon"}}, true, false); err == nil {
		t.Fatal("force-overwrote a srcset reference")
	}
	index, err := batch.scanUploads(nil)
	if err != nil || !index.used["test_thumb.jpg"] {
		t.Fatalf("missed a navigation link: %v, %v", index, err)
	}
}

func TestConvertAndPruneJPEG(t *testing.T) {
	prepareBackfill(t)
	var old bytes.Buffer
	if err := jpeg.Encode(&old, image.NewRGBA(image.Rect(0, 0, 32, 32)), nil); err != nil {
		t.Fatal(err)
	}
	const legacy = "uploads/test_thumb.jpg"
	if err := os.WriteFile(legacy, old.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	checkLegacy := func() {
		t.Helper()
		if got, err := os.ReadFile(legacy); err != nil || !bytes.Equal(got, old.Bytes()) {
			t.Fatalf("legacy JPEG changed: %v", err)
		}
	}
	refs := imageRefs{"test.png": {"favicon"}}
	batch := testBatch(t, `{"thumb":"/uploads/test_thumb.jpg","md":"/uploads/other.jpg"}`)
	batch.update = func(name string, urls map[string]string) error {
		if urls["legacy_thumb"] != "/"+legacy || urls["thumb"] != "/uploads/test.png_thumb.webp" || urls["md"] != "/uploads/other.jpg" {
			t.Fatalf("missing metadata for %s: %v", name, urls)
		}
		return nil
	}
	if err := batch.generateVariants(io.Discard, refs, false, false); err != nil {
		t.Fatal(err)
	}
	checkLegacy()
	const registered = `{"thumb":"/uploads/test.png_thumb.webp","legacy_thumb":"/uploads/test_thumb.jpg","md":"/uploads/other.jpg"}`
	batch = testBatch(t, registered)
	var out bytes.Buffer
	if err := batch.generateVariants(&out, refs, false, false); err != nil || !strings.Contains(out.String(), "SKIP test.png") {
		t.Fatalf("rerun: %s %v", out.String(), err)
	}
	if err := batch.pruneJPEG(&out, true); err != nil || !strings.Contains(out.String(), "PLAN test.png") {
		t.Fatalf("preview: %s %v", out.String(), err)
	}
	checkLegacy()
	unused := batch.mark
	batch.mark = func(map[string]bool) error { return errors.New("scan failed") }
	if err := batch.pruneJPEG(io.Discard, false); err == nil {
		t.Fatal("ignored failed source scan")
	}
	batch.mark = func(used map[string]bool) error {
		used["test_thumb.jpg"] = true
		return nil
	}
	if err := batch.pruneJPEG(io.Discard, false); err != nil {
		t.Fatal(err)
	}
	batch.mark = unused
	checkLegacy()
	for _, other := range []model.Media{
		{ID: 2, Filename: "test_thumb.jpg"},
		{ID: 2, Filename: "TEST.jpg"},
		{ID: 2, Filename: "other.png", Variants: datatypes.JSON(`{"sm":"/uploads/test_thumb.jpg"}`)},
	} {
		if err := testBatch(t, registered, other).pruneJPEG(io.Discard, false); err != nil {
			t.Fatal(err)
		}
		checkLegacy()
	}
	batch.update = func(string, map[string]string) error { return errors.New("save failed") }
	if err := batch.pruneJPEG(io.Discard, false); err == nil {
		t.Fatal("ignored failed metadata update")
	}
	checkLegacy()
	batch.update = func(name string, urls map[string]string) error {
		if name != "test.png" || len(urls) != 2 || urls["thumb"] != "/uploads/test.png_thumb.webp" || urls["md"] != "/uploads/other.jpg" {
			t.Fatalf("lost metadata: %s %v", name, urls)
		}
		return nil
	}
	if err := batch.pruneJPEG(io.Discard, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old JPEG retained: %v", err)
	}
	if _, err := checkImage("test.png_thumb.webp", "webp"); err != nil {
		t.Fatal(err)
	}
	if _, err := checkImage("test.png", "png"); err != nil {
		t.Fatal(err)
	}
}

func TestRespectExistingMetadataAndBrokenReplacements(t *testing.T) {
	prepareBackfill(t)
	refs := imageRefs{"test.png": {"favicon"}}
	conflict := testBatch(t, `{"thumb":"/uploads/test_thumb.jpg","legacy_thumb":"/uploads/other.jpg"}`)
	if err := conflict.generateVariants(io.Discard, refs, true, false); err == nil {
		t.Fatal("overwrote a different legacy marker")
	}
	if err := os.WriteFile("uploads/test.png_thumb.webp", []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	batch := testBatch(t, `{"thumb":"/uploads/test.png_thumb.webp","legacy_thumb":"/uploads/test_thumb.jpg"}`)
	if err := batch.generateVariants(io.Discard, refs, false, false); err == nil {
		t.Fatal("accepted damaged WebP")
	}
	var out bytes.Buffer
	if err := batch.pruneJPEG(&out, false); err != nil ||
		!strings.Contains(out.String(), "KEEP test.png legacy_thumb") {
		t.Fatalf("cleanup without valid replacement: %s %v", out.String(), err)
	}
}

func TestUnregisteredWebPIsNeverAdoptedOrOverwritten(t *testing.T) {
	prepareBackfill(t)
	refs := imageRefs{"test.png": {"favicon"}}
	// A historical source with no media row can still fill missing files.
	unregistered := &variantBatch{mark: func(map[string]bool) error { return nil }}
	if err := unregistered.generateVariants(io.Discard, refs, false, false); err != nil {
		t.Fatal(err)
	}
	const path = "uploads/test.png_thumb.webp"
	before, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	// The existing WebP file alone isn't proof that it replaces a registered JPEG.
	registered := testBatch(t, `{"thumb":"/uploads/test_thumb.jpg"}`)
	registered.update = func(string, map[string]string) error {
		t.Fatal("adopted unregistered WebP")
		return nil
	}
	for _, batch := range []*variantBatch{unregistered, registered} {
		for _, force := range []bool{false, true} {
			var out bytes.Buffer
			if err := batch.generateVariants(&out, refs, force, false); err != nil ||
				!strings.Contains(out.String(), "KEEP test.png_thumb.webp") || !sameFile(before, path) {
				t.Fatalf("force=%t: %s, %v", force, out.String(), err)
			}
		}
	}
}

func TestConflictingOriginalOrLegacyOwner(t *testing.T) {
	prepareBackfill(t)
	const jpegEntry = `{"thumb":"/uploads/test_thumb.jpg"}`
	refs := imageRefs{"test.png": {"favicon"}}
	conflict := testBatch(t, jpegEntry, model.Media{ID: 2, Filename: "test_thumb.jpg"})
	if err := conflict.generateVariants(io.Discard, refs, true, false); err == nil {
		t.Fatal("marked another original for later JPEG cleanup")
	}
	if err := os.WriteFile("uploads/TEST.jpeg", []byte("unregistered"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := testBatch(t, jpegEntry).generateVariants(io.Discard, refs, true, false); err == nil {
		t.Fatal("missed unregistered original with same stem")
	}
}

func TestRetirementRollbackPreservesConcurrentFile(t *testing.T) {
	prepareBackfill(t)
	const name = "test_thumb.jpg"
	path := filepath.Join("uploads", name)
	if err := os.WriteFile(path, []byte("backup"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	err = replaceVariants(map[string]os.FileInfo{name: before}, nil, func() error {
		if err := os.WriteFile(path, []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
		return errors.New("database update failed")
	})
	if err == nil || !strings.Contains(err.Error(), "保留暂存目录") {
		t.Fatalf("expected restore conflict, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "new" {
		t.Fatalf("overwrote concurrent file: %s, %v", data, err)
	}
	backups, err := filepath.Glob(filepath.Join("uploads", ".variants-*", name+".bak"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("missing backup: %v, %v", backups, err)
	}
	if data, err := os.ReadFile(backups[0]); err != nil || string(data) != "backup" {
		t.Fatalf("backup corrupted: %s, %v", data, err)
	}
}
