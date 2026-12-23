//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  富文本图片候选和尺寸处理测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/internal/testimage"
)

func TestDisplayRichText(t *testing.T) {
	testimage.Prepare(t, "test.png", 800, 1200)
	specs, _ := GetContextSpecs(UploadContextGeneral)
	if _, err := GenerateVariantFiles("uploads/test.png", "test", "uploads", specs); err != nil {
		t.Fatal(err)
	}
	content := `<p class='test'>A &amp; B</p><img src="/uploads/test.png" alt="A &gt; B" width="300" loading="eager"/>`
	got := DisplayRichText(content)
	for _, part := range []string{`<p class='test'>A &amp; B</p>`, `alt="A &gt; B"`, `width="300"`, `height="450"`, `loading="eager"`, `decoding="async"`} {
		if !strings.Contains(got, part) {
			t.Errorf("missing %q in %s", part, got)
		}
	}
	if !strings.Contains(got, `srcset="/uploads/test.png_sm.webp 200w, /uploads/test.png_md.webp 300w, /uploads/test.png_lg.webp 533w"`) {
		t.Errorf("expected proportional WebP candidates without a square thumbnail: %s", got)
	}
	if strings.Contains(got, "lazy") || got != DisplayRichText(got) {
		t.Errorf("unexpected changes on repeat: %s", got)
	}
	for _, test := range []struct{ tag, want string }{
		{`<img src="/uploads/test.png" alt="">`, `alt=""`},
		{`<img src="/uploads/test.png">`, `width="800" height="1200"`},
		{`<img src="/uploads/test.png" height="90">`, `width="60"`},
		{`<img src="/uploads/test.png" width="10" height="10">`, `width="10" height="10"`},
	} {
		if got := DisplayRichText(SanitizeRichText(test.tag)); !strings.Contains(got, test.want) {
			t.Errorf("missing %s in %s", test.want, got)
		}
	}
	for _, src := range []string{"https://cdn.example.com/uploads/test.png", "/uploads/not-there.png"} {
		got := DisplayRichText(`<img src="` + src + `" width="320">`)
		if strings.Contains(got, "height") || strings.Contains(got, "srcset") {
			t.Errorf("expected no inferred dimensions or candidates: %s", got)
		}
	}
	got = DisplayRichText(`<img src="/uploads/test.png?q=x, https://example.org/test.png" alt="示例">`)
	if strings.Contains(got, "srcset") {
		t.Errorf("unsafe srcset candidates: %s", got)
	}
}

func TestBodyImageCandidates(t *testing.T) {
	got := bodyImageCandidates(map[string]model.ImageVariantInfo{
		"original": {
			URL:    "/uploads/photo.jpg",
			Width:  800,
			Height: 600,
		},
		"thumb": {
			URL:    "square.jpg",
			Width:  200,
			Height: 200,
		},
		"sm": {
			URL:    "small.jpg",
			Width:  400,
			Height: 300,
		},
		"md": {
			URL:    "medium.jpg",
			Width:  400,
			Height: 300,
		},
		"lg": {
			URL:    "large.jpg",
			Width:  800,
			Height: 500,
		},
	})
	if got != "small.jpg 400w" {
		t.Errorf("unexpected candidates with duplicate widths or a different crop: %q", got)
	}
}
