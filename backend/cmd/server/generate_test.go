package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestImageRefsJSON(t *testing.T) {
	refs := make(imageRefs)
	slides := `[{"title":"` + strings.Repeat("x", 1000) + `",
		"image":"\/uploads\/sunsets%20west.png?v=2",
		"image_variants":{"sm":{"url":"/uploads/sunsets_sm.jpg"}}},
		{"image":"/uploads/sunsets%20west.png#hash"},
		{"image":"/uploads/last,s.jpg"}]`
	for section, data := range map[string]string{
		"hero_slides":       slides,
		"advantage_section": `{"image":"/uploads/advantage.png"}`,
		"site":              `{"nested":[{"contact_wechat":"/uploads/wechat.png","og_image":"/uploads/share.jpg"}]}`,
		"site_favicon":      `"/uploads/star.png"`,
	} {
		if err := refs.addJSON(section, []byte(data)); err != nil {
			t.Fatalf("%s: %v", section, err)
		}
	}
	if err := refs.addJSON("bad", []byte(`{"image":"/uploads/bad.jpg"`)); err == nil {
		t.Fatal("ignored invalid JSON")
	}
	want := imageRefs{
		"sunsets west.png": {"homepage-slide"}, "last,s.jpg": {"homepage-slide"},
		"advantage.png": {"general"}, "wechat.png": {"qr-code"},
		"share.jpg": {"og-image"}, "star.png": {"favicon"},
	}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("references = %v, want %v", refs, want)
	}
}

func TestImageRefsLocalAndRichText(t *testing.T) {
	refs := make(imageRefs)
	refs.addHTML(`<IMG data-src="/uploads/ignored.jpg" SRC='/uploads/one.png?v=2&amp;x=3'>
		<img src=https://www.northstarvisa.com/uploads/two.jpg>
		<img src="/uploads/broken.jpg`)
	for _, raw := range []string{
		"https://external.invalid/uploads/a.jpg", "file:///uploads/test.jpg",
		"/uploads/", "/uploads/.", "/uploads/..", "/uploads/../escape.jpg",
		"/uploads/%2e%2e%2fescape.jpg", "/uploads/folder%5cfile.jpg",
		"/uploads/a%00.jpg", "/uploads/b%0a.jpg", "/uploads/folder/other.jpg",
	} {
		refs.add(raw, service.UploadContextGeneral)
	}
	if want := (imageRefs{"one.png": {fallbackImageContext}, "two.jpg": {fallbackImageContext}}); !reflect.DeepEqual(refs, want) {
		t.Fatalf("references = %v, want %v", refs, want)
	}
}

func scanTestRepos(t *testing.T, onQuery func(*gorm.DB)) *repository.Repository {
	t.Helper()
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "unused:unused@tcp(localhost:9910)/unused",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := db.Callback().Query().Before("gorm:query").Register("test_scan", onQuery); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.SetDefaultDB(nil) })
	return repository.New(db)
}

func TestImageRefsScanFailure(t *testing.T) {
	queryErr := errors.New("scan failure")
	for _, table := range []string{"media", "projects", "home_configs"} {
		repos := scanTestRepos(t, func(tx *gorm.DB) {
			if tx.Statement.Table == table {
				tx.AddError(queryErr)
			}
		})
		if refs, err := collectImageRefs(repos); refs != nil || !errors.Is(err, queryErr) {
			t.Fatalf("%s: references = %v, err = %v", table, refs, err)
		}
	}
}

func TestMergeSpecs(t *testing.T) {
	refs := make(imageRefs)
	for _, context := range []string{fallbackImageContext, "case", "case", "project"} {
		refs.add("/uploads/test.jpg", context)
	}
	specs, err := mergeSpecs(refs["test.jpg"])
	if err != nil || len(specs) != 4 || len(refs["test.jpg"]) != 3 {
		t.Fatalf("references = %v, specs = %v, err = %v", refs, specs, err)
	}
	if _, err := mergeSpecs([]string{"project", "homepage-slide"}); err == nil {
		t.Fatal("incompatible thumb crops accepted")
	}
	if err := refs.addJSON("advantage_section", []byte(`{"image":"/uploads/test.jpg"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := mergeSpecs(refs["test.jpg"]); err == nil {
		t.Fatal("ignored explicit general sizes in advantage_section")
	}
	if specs, err := mergeSpecs([]string{fallbackImageContext}); err != nil || len(specs) != 4 {
		t.Fatalf("standalone inline image: specs = %v, err = %v", specs, err)
	}
}

func prepareBackfill(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("uploads", 0700); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 80, 40))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("uploads/test.png", b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateVariantsPreviewAndApply(t *testing.T) {
	prepareBackfill(t)
	refs := imageRefs{"test.png": {"favicon"}, "missing.png": {"general"}}
	var out bytes.Buffer
	if err := generateVariants(&out, refs, false, true, nil); err != nil ||
		!strings.Contains(out.String(), "PLAN test.png") || !strings.Contains(out.String(), "MISSING missing.png") {
		t.Fatalf("preview = %q, err = %v", out.String(), err)
	}
	if entries, err := os.ReadDir("uploads"); err != nil || len(entries) != 1 {
		t.Fatalf("preview changed uploads: entries = %v, err = %v", entries, err)
	}

	updates := 0
	update := func(name string, variants map[string]string) error {
		updates++
		if name != "test.png" || len(variants) != 1 || variants["thumb"] != "/uploads/test_thumb.jpg" {
			t.Fatalf("unexpected update: %s %v", name, variants)
		}
		return nil
	}
	for _, step := range []struct {
		force, dry  bool
		action      string
		wantUpdates int
	}{
		{false, false, "OK", 1},
		{false, false, "SKIP", 1},
		{true, true, "PLAN", 1},
		{true, false, "OK", 2},
	} {
		out.Reset()
		if err := generateVariants(&out, refs, step.force, step.dry, update); err != nil ||
			updates != step.wantUpdates || !strings.Contains(out.String(), step.action+" test.png") {
			t.Fatalf("step = %+v, out = %q, updates = %d, err = %v", step, out.String(), updates, err)
		}
	}
	b, err := os.ReadFile("uploads/test_thumb.jpg")
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || format != "jpeg" || cfg.Width != 32 || cfg.Height != 32 {
		t.Fatalf("thumbnail = %s %dx%d, err = %v", format, cfg.Width, cfg.Height, err)
	}
}

func TestGenerateVariantsRollback(t *testing.T) {
	prepareBackfill(t)
	if err := os.WriteFile("uploads/test_thumb.jpg", []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	refs := imageRefs{"test.png": {"qr-code"}}
	var out bytes.Buffer
	err := generateVariants(&out, refs, true, false, func(_ string, variants map[string]string) error {
		if len(variants) != 3 {
			t.Errorf("expected complete replacement: %v", variants)
		}
		return errors.New("update failed")
	})
	if err == nil || !strings.Contains(out.String(), "update failed") {
		t.Fatalf("out = %q, err = %v", out.String(), err)
	}
	if entries, err := os.ReadDir("uploads"); err != nil || len(entries) != 2 {
		t.Fatalf("orphaned files: %v, err = %v", entries, err)
	}
	if b, err := os.ReadFile("uploads/test_thumb.jpg"); err != nil || string(b) != "old" {
		t.Fatalf("previous file = %q, err = %v", b, err)
	}
}

func TestGenerateVariantsRejectsConflicts(t *testing.T) {
	prepareBackfill(t)
	for _, refs := range []imageRefs{
		{"test.png": {"project", "lawyer"}},
		{"test.png": {"favicon"}, "test.jpg": {"favicon"}},
		{"test.png": {"favicon"}, "test_thumb.jpg": {"general"}},
	} {
		if err := generateVariants(io.Discard, refs, true, false, nil); err == nil {
			t.Fatalf("accepted conflicting targets %v", refs)
		}
	}
	if entries, err := os.ReadDir("uploads"); err != nil || len(entries) != 1 {
		t.Fatalf("modified files: %v, err = %v", entries, err)
	}
}

func TestGenerateVariantsProtectsUnreferencedMedia(t *testing.T) {
	prepareBackfill(t)
	for _, registered := range []string{"test_thumb.jpg", "Test.JPEG"} {
		repos := scanTestRepos(t, func(tx *gorm.DB) {
			switch tx.Statement.Table {
			case "media":
				if !tx.Statement.Unscoped {
					t.Fatal("soft-deleted originals not protected")
				}
				*tx.Statement.Dest.(*[]string) = []string{"test.png", registered, "other.jpg"}
			case "projects":
				*tx.Statement.Dest.(*[]string) = []string{"/uploads/test.png"}
			}
		})
		refs, err := collectImageRefs(repos)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("uploads/"+registered, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, force := range []bool{false, true} {
			var out bytes.Buffer
			if err := generateVariants(&out, refs, force, false, nil); err == nil ||
				!strings.Contains(out.String(), "FAIL test.png") || strings.Contains(out.String(), "other.jpg") {
				t.Fatalf("%s: out = %q, err = %v", registered, out.String(), err)
			}
			if b, err := os.ReadFile("uploads/" + registered); err != nil || string(b) != "original" {
				t.Fatalf("modified %s: %q, err = %v", registered, b, err)
			}
		}
	}
}

func TestGenerateVariantsOnlyBackfillsMissingOrEmpty(t *testing.T) {
	prepareBackfill(t)
	if err := os.WriteFile("uploads/test_thumb.jpg", []byte("kept"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("uploads/test_sm.jpg", nil, 0600); err != nil {
		t.Fatal(err)
	}
	var saved map[string]string
	err := generateVariants(io.Discard, imageRefs{"test.png": {"qr-code"}}, false, false, func(_ string, variants map[string]string) error {
		saved = variants
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"thumb", "sm", "md"} {
		target := "uploads/test_" + key + ".jpg"
		if saved[key] != "/"+target {
			t.Fatalf("missing %s in metadata %v", key, saved)
		}
		b, err := os.ReadFile(target)
		if err != nil || len(b) == 0 || (key == "thumb" && string(b) != "kept") {
			t.Fatalf("%s: size = %d, err = %v", key, len(b), err)
		}
	}
}

func TestGenerateVariantsSkipsUnsupportedFilesButRejectsBrokenImages(t *testing.T) {
	prepareBackfill(t)
	refs := imageRefs{"logo.SVG": {"general"}, "site.ico": {"favicon"}, "document.pdf": {fallbackImageContext}}
	for _, dry := range []bool{true, false} {
		var out bytes.Buffer
		if err := generateVariants(&out, refs, true, dry, nil); err != nil || strings.Count(out.String(), "SKIP ") != 3 {
			t.Fatalf("unsupported files: out = %q, err = %v", out.String(), err)
		}
	}
	if err := os.WriteFile("uploads/bad.webp", []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := generateVariants(&out, imageRefs{"bad.webp": {"general"}}, false, false, nil); err == nil ||
		!strings.Contains(out.String(), "FAIL bad.webp") {
		t.Fatalf("corrupt image: out = %q, err = %v", out.String(), err)
	}
}
