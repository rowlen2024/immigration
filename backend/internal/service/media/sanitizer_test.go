//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  富文本净化与标题保留测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"strings"
	"testing"
)

// TestSanitizeRichTextKeepsHeadingAsAuthored 验证净化器【不改写】标题层级。
//
// 标题层级属于运营的正文内容：正文里写 H1 就是 H1，写 H4 就是 H4。
// 生产代码不应在入库时替运营把 H1 降级成 H2 ——
// 那是「污染生产代码」，正确做法是在后台写对，存量数据用清洗脚本处理。
func TestSanitizeRichTextKeepsHeadingAsAuthored(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "h1 kept as h1",
			input: `<h1>标题</h1><p>正文</p>`,
			want:  `<h1>标题</h1>`,
		},
		{
			name:  "h2 kept as h2",
			input: `<h2>小节</h2>`,
			want:  `<h2>小节</h2>`,
		},
		{
			name:  "h3 kept as h3",
			input: `<h3>子节</h3>`,
			want:  `<h3>子节</h3>`,
		},
		{
			name:  "h4 kept as h4 (no silent promotion)",
			input: `<h4>更细层级</h4>`,
			want:  `<h4>更细层级</h4>`,
		},
		{
			name:  "heading attributes preserved (whitelist allowed)",
			input: `<h2 id="x">标题</h2>`,
			want:  `<h2 id="x">标题</h2>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeRichText(tc.input)
			if !strings.Contains(got, tc.want) {
				t.Errorf("SanitizeRichText(%q) = %q, want to contain %q", tc.input, got, tc.want)
			}
		})
	}
}

// TestSanitizeRichTextStripsDangerousTags 验证富文本入库仍会净化危险标签。
// 标题层级不改写，但 XSS 防护必须保留。
func TestSanitizeRichTextStripsDangerousTags(t *testing.T) {
	got := SanitizeRichText(`<h1>标题</h1><p>正文</p><script>alert(1)</script>`)

	if strings.Contains(got, "alert(1)") {
		t.Errorf("SanitizeRichText kept script content: %q", got)
	}
	if strings.Contains(got, "<script") {
		t.Errorf("SanitizeRichText kept script tag: %q", got)
	}
}

// TestSanitizeRichTextKeepsInternalLinksFollowable 是本轮最关键的回归测试。
//
// 历史实现调用了 RequireNoFollowOnLinks(true)，会给所有链接（含站内链接）
// 强制加上 rel="nofollow"，导致站内权重无法在文章、项目、案例之间流动。
func TestSanitizeRichTextKeepsInternalLinksFollowable(t *testing.T) {
	got := SanitizeRichText(`<p><a href="/projects/eb5">美国EB-5</a></p>`)

	if strings.Contains(got, "nofollow") {
		t.Errorf("SanitizeRichText added nofollow to internal link: %q", got)
	}
	if !strings.Contains(got, `href="/projects/eb5"`) {
		t.Errorf("SanitizeRichText dropped internal link: %q", got)
	}
}

// TestSanitizeRichTextPreservesExplicitRel 验证编辑器显式设置的外链
// rel="noopener nofollow" 不会被净化掉。
func TestSanitizeRichTextPreservesExplicitRel(t *testing.T) {
	got := SanitizeRichText(`<p><a href="https://example.com" target="_blank" rel="noopener nofollow">外链</a></p>`)

	if !strings.Contains(got, "noopener") {
		t.Errorf("SanitizeRichText dropped external rel: %q", got)
	}
	if !strings.Contains(got, "nofollow") {
		t.Errorf("SanitizeRichText dropped external nofollow: %q", got)
	}
}
