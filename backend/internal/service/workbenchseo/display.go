// Package workbenchseo 按官网展示规则检查已发布页面和新闻。
package workbenchseo

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"mygo-immigration/backend/internal/model"
)

// Site 仅包含影响文章标题、描述或查重的站点配置。
type Site struct {
	SiteName, OrganizationName, SEODescription string
}

type display struct {
	name, description  string
	brands, normalized []string
}

// 与 frontend/utils/seo-display.ts 一致，标题展示按配置顺序处理，查重先去掉较长的品牌。
func newDisplay(site Site) display {
	d := display{name: trim(site.SiteName), description: site.SEODescription}
	for _, raw := range []string{site.SiteName, strings.TrimSuffix(site.SiteName, "官网"), site.OrganizationName} {
		if name := trim(raw); name != "" && !slices.Contains(d.brands, name) {
			d.brands = append(d.brands, name)
		}
		if key := normalize(raw); key != "" {
			d.normalized = append(d.normalized, key)
		}
	}
	slices.SortStableFunc(d.normalized, func(a, b string) int {
		return len(utf16.Encode([]rune(b))) - len(utf16.Encode([]rune(a)))
	})
	return d
}

func (d display) title(raw string) string {
	raw = trim(raw)
	if raw == "" {
		return d.name
	}
	target := raw
	for _, name := range d.brands {
		target = stripSuffix(target, name)
		if short := strings.TrimSuffix(name, "官网"); short != "" && short != name {
			// 与展示层的可选“官网”后缀一致，兼容历史稿中连续出现两次品牌。
			if !strings.HasSuffix(target, name) {
				name = short
			}
			target = stripSuffix(target, name)
		}
	}
	if target == "" {
		target = raw
	}
	resolved := strings.ReplaceAll(target, "{site_name}", d.name)
	if d.name == "" {
		return resolved
	}
	for _, name := range d.brands {
		if strings.Contains(resolved, strings.TrimSuffix(name, "官网")) {
			return resolved
		}
	}
	return resolved + " - " + d.name
}

func stripSuffix(text, name string) string {
	if left, ok := strings.CutSuffix(text, name); ok {
		left = strings.TrimRightFunc(left, space)
		if sep, size := utf8.DecodeLastRuneInString(left); strings.ContainsRune("|｜-–—·", sep) {
			return strings.TrimRightFunc(left[:len(left)-size], space)
		}
	}
	return text
}

// render 同时返回是否使用了全站默认描述，该描述不参加查重。
func (d display) render(page *model.Page) (Result, bool) {
	raw := page.MetaTitle
	if raw == "" {
		raw = page.Title
	}
	desc := trim(page.MetaDescription)
	fromBody := desc == ""
	if fromBody {
		desc = summary(page.Content)
	}
	fromSite := desc == ""
	if fromSite {
		desc = d.description
	}
	row := Result{
		Title: d.title(raw),
		Description: strings.TrimRightFunc(trim(desc), func(r rune) bool {
			return space(r) || strings.ContainsRune("。．.，,、；;：:！!？?", r)
		}),
	}
	if row.Title == "" {
		row.Issues = append(row.Issues, "标题缺失")
	}
	if row.Description == "" {
		row.Issues = append(row.Issues, "描述缺失")
	}
	noTitle := trim(raw) == ""
	if (row.Title != "" && noTitle) || (row.Description != "" && fromSite) {
		row.Issues = append(row.Issues, "全站回退")
	}
	fromPageTitle := page.MetaTitle == "" && !noTitle && row.Title != ""
	if fromPageTitle || (fromBody && !fromSite && row.Description != "") {
		row.Issues = append(row.Issues, "内容回退")
	}
	return row, fromSite
}

// 按 richtext.ts 的解码次序处理有限的命名实体，避免把转义后的标签再次当作 HTML。
var summaryReplacements = []struct {
	pattern *regexp.Regexp
	text    string
}{
	{regexp.MustCompile("(?is)<script.*?</script>"), " "},
	{regexp.MustCompile("(?is)<style.*?</style>"), " "},
	{regexp.MustCompile("<[^>]+>"), " "},
	{regexp.MustCompile("(?i)&nbsp;"), " "},
	{regexp.MustCompile("(?i)&amp;"), "&"},
	{regexp.MustCompile("(?i)&lt;"), "<"},
	{regexp.MustCompile("(?i)&gt;"), ">"},
	{regexp.MustCompile("(?i)&quot;"), "\""},
}

// 浏览器的 \s 包含 BOM，但不包含 U+0085。
func space(r rune) bool    { return r == '\ufeff' || (r != '\u0085' && unicode.IsSpace(r)) }
func trim(s string) string { return strings.TrimFunc(s, space) }

func summary(html string) string {
	if html == "" {
		return ""
	}
	for _, rule := range summaryReplacements {
		html = rule.pattern.ReplaceAllString(html, rule.text)
	}
	s := strings.Join(strings.FieldsFunc(html, space), " ")
	// JavaScript slice 的长度单位是 UTF-16 码元。
	const limit = 160
	units := 0
	for i, r := range s {
		if units == limit {
			return strings.TrimRight(s[:i], "，,、。;； ") + "…"
		}
		units += utf16.RuneLen(r)
		if units > limit {
			return s[:i] + "\ufffd…"
		}
	}
	// 只有一个非空片段时 Join 会复用原字符串，避免缓存保留其余正文。
	return strings.Clone(s)
}
