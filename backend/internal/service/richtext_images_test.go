package service

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
)

func TestDisplayRichText(t *testing.T) {
	prepareImage(t, "test.png", 800, 1200)
	specs, _ := GetContextSpecs(UploadContextGeneral)
	if _, err := GenerateVariantFiles("uploads/test.png", "test", "uploads", specs); err != nil {
		t.Fatal(err)
	}
	content := `<p class='test'>A &amp; B</p><img src="/uploads/test.png" alt="A &gt; B" width="300" loading="eager"/>`
	got := displayRichText(content)
	for _, part := range []string{`<p class='test'>A &amp; B</p>`, `alt="A &gt; B"`, `width="300"`, `height="450"`, `loading="eager"`, `decoding="async"`} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %q in %s", part, got)
		}
	}
	if !strings.Contains(got, `srcset="/uploads/test.png_sm.webp 200w, /uploads/test.png_md.webp 300w, /uploads/test.png_lg.webp 533w"`) {
		t.Errorf("expected proportional WebP candidates without a square thumbnail: %s", got)
	}
	if strings.Contains(got, "lazy") || got != displayRichText(got) {
		t.Errorf("unexpected changes on repeat: %s", got)
	}
	for _, test := range []struct{ tag, want string }{
		{`<img src="/uploads/test.png" alt="">`, `alt=""`},
		{`<img src="/uploads/test.png">`, `width="800" height="1200"`},
		{`<img src="/uploads/test.png" height="90">`, `width="60"`},
		{`<img src="/uploads/test.png" width="10" height="10">`, `width="10" height="10"`},
	} {
		if got := displayRichText(SanitizeRichText(test.tag)); !strings.Contains(got, test.want) {
			t.Errorf("missing %s in %s", test.want, got)
		}
	}
	for _, src := range []string{"https://cdn.example.com/uploads/test.png", "/uploads/not-there.png"} {
		got := displayRichText(`<img src="` + src + `" width="320">`)
		if strings.Contains(got, "height") || strings.Contains(got, "srcset") {
			t.Errorf("expected no inferred dimensions or candidates: %s", got)
		}
	}
	got = displayRichText(`<img src="/uploads/test.png?q=x, https://example.org/test.png" alt="示例">`)
	if strings.Contains(got, "srcset") {
		t.Errorf("unsafe srcset candidates: %s", got)
	}
}

func TestBodyImageCandidates(t *testing.T) {
	got := bodyImageCandidates(map[string]model.ImageVariantInfo{
		"original": {URL: "/uploads/photo.jpg", Width: 800, Height: 600},
		"thumb":    {URL: "square.jpg", Width: 200, Height: 200},
		"sm":       {URL: "small.jpg", Width: 400, Height: 300},
		"md":       {URL: "medium.jpg", Width: 400, Height: 300},
		"lg":       {URL: "large.jpg", Width: 800, Height: 500},
	})
	if got != "small.jpg 400w" {
		t.Errorf("unexpected candidates with duplicate widths or a different crop: %q", got)
	}
}

func TestRichImagesOnlyInDisplayResponses(t *testing.T) {
	prepareImage(t, "photo.png", 80, 120)
	const content = `<img src="/uploads/photo.png" alt="申请材料">`
	page := &model.Page{Content: content}
	findPage := func(string) (*model.Page, error) { return page, nil }
	svc := NewPageService(&mockPageRepo{
		findBySlugFn:          findPage,
		findBySlugPublishedFn: findPage,
	}, categoryNavFixture{})
	detail, err := svc.GetBySlug("test")
	if err != nil || !strings.Contains(detail.Content, `width="80" height="120"`) || page.Content != content {
		t.Fatalf("公开详情图片处理异常，详情 %+v，原文 %q，错误 %v", detail, page.Content, err)
	}
	preview, err := svc.GetBySlugPreview("test")
	if err != nil || preview.Content != detail.Content || page.Content != content {
		t.Fatalf("预览图片处理异常，预览 %+v，原文 %q，错误 %v", preview, page.Content, err)
	}
	c := &model.Case{Content: content}
	cs := NewCaseService(&mockCaseRepo{findBySlugFn: func(string) (*model.Case, error) { return c, nil }}, nil)
	got, err := cs.GetBySlug("test")
	if err != nil || !strings.Contains(got.Content, `width="80" height="120"`) || c.Content != content {
		t.Fatalf("case detail: %+v, source: %q, err: %v", got, c.Content, err)
	}
}
