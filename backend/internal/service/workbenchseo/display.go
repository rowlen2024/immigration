// Package workbenchseo 按官网展示规则检查当前账号可读的已发布内容。
package workbenchseo

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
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

// render 与官网 seo-display.ts 使用相同的字段组合和回退顺序。
func (d display) render(src *repository.WorkbenchSource) dto.WorkbenchItem {
	row := dto.WorkbenchItem{
		WorkbenchPeer: dto.WorkbenchPeer{
			WorkbenchKey: src.WorkbenchKey,
			Path:         resourcePath(src.Kind, src.Slug),
		},
		Subject:           src.Subject,
		Indexable:         true,
		TitleSource:       "SEO 标题",
		DescriptionSource: "SEO 描述",
	}
	title, desc := src.MetaTitle, src.MetaDescription
	switch src.Kind {
	case "home":
		row.Subject = d.name
		if row.Subject == "" {
			row.Subject = "首页"
		}
		row.TitleSource, row.DescriptionSource = "首页 SEO 标题", "首页 SEO 描述"
	case "project":
		if row.Subject == "" {
			row.Subject = src.Slug
		}
		title, desc = projectMetadata(src, row.Subject)
		row.TitleSource, row.DescriptionSource = "项目字段组合", "项目字段组合"
	case "category":
		row.Indexable = src.HasProjects
		if title == "" {
			title, row.TitleSource = src.Subject, "类目名称"
		}
		if desc == "" {
			desc, row.DescriptionSource = src.Body, "类目简介"
		}
	default:
		// 仅旧 CMS 路径重定向，嵌套路径中的 about 仍是独立文章。
		if src.Slug == "about" {
			row.Indexable = false
			row.TitleSource, row.DescriptionSource = "重定向至 /about", "重定向至 /about"
			row.Issues = []string{"不收录"}
			return row
		}
		if title == "" {
			title, row.TitleSource = src.Subject, "页面标题"
		}
		if trim(desc) == "" {
			desc, row.DescriptionSource = summary(src.Body, 160), "正文摘要"
		}
	}

	row.Title = d.title(title)
	if row.Title == "" {
		row.TitleSource = "未设置"
	} else if trim(title) == "" {
		row.TitleSource = "站点名"
	}
	if trim(desc) == "" {
		desc, row.DescriptionSource = d.description, "全站默认描述"
	}
	row.Description = stripPunctuation(desc)
	if row.Description == "" {
		row.DescriptionSource = "未设置"
	}
	if !row.Indexable {
		row.Issues = []string{"不收录"}
		return row
	}
	if row.Title == "" {
		row.Issues = append(row.Issues, "标题缺失")
	}
	if row.Description == "" {
		row.Issues = append(row.Issues, "描述缺失")
	}
	if row.TitleSource == "站点名" || row.DescriptionSource == "全站默认描述" {
		row.Issues = append(row.Issues, "全站回退")
	}
	if row.TitleSource == "页面标题" || row.TitleSource == "类目名称" || row.DescriptionSource == "正文摘要" || row.DescriptionSource == "类目简介" {
		row.Issues = append(row.Issues, "内容回退")
	}
	return row
}

// resourcePath 保留文章分段路径，各段按浏览器 encodeURIComponent 的规则编码。
func resourcePath(kind, slug string) string {
	if kind == "home" {
		return "/"
	}
	prefix := "/pages/"
	if kind == "category" {
		prefix = "/projects/category/"
	} else if kind == "project" {
		prefix = "/projects/"
	}
	parts := strings.Split(slug, "/")
	for i, part := range parts {
		parts[i] = componentEscapes.Replace(url.QueryEscape(part))
	}
	return prefix + strings.Join(parts, "/")
}

// componentEscapes 补齐查询参数转义和浏览器路径分段转义之间的差异。
var componentEscapes = strings.NewReplacer("+", "%20", "%21", "!", "%27", "'", "%28", "(", "%29", ")", "%2A", "*")

// projectMetadata 按项目详情的字段顺序与 UTF-16 长度限制生成标题和描述。
func projectMetadata(src *repository.WorkbenchSource, subject string) (string, string) {
	parts := []string{trim(subject)}
	var facts, segments []string
	if src.InvestmentAmount != "" {
		parts = append(parts, trim(src.InvestmentAmount))
		facts = append(facts, "投资金额 "+src.InvestmentAmount)
	}
	if src.ProcessingPeriod != "" {
		parts = append(parts, trim(src.ProcessingPeriod))
		facts = append(facts, "办理周期 "+src.ProcessingPeriod)
	}
	if src.TargetCrowd != "" {
		facts = append(facts, "适合人群 "+src.TargetCrowd)
	}
	title := strings.Join(parts, "｜")
	if src.Tagline != "" {
		if len(utf16.Encode([]rune(title))) < 20 {
			title += "｜" + trim(src.Tagline)
		}
		segments = append(segments, stripPunctuation(src.Tagline))
	}
	if text := summary(src.Body, 120); text != "" && text != src.Tagline {
		segments = append(segments, stripPunctuation(text))
	}
	if len(facts) > 0 {
		segments = append(segments, strings.Join(facts, "，"))
	}
	// 官网在拼接后补句号，属性全空时格式化为缺失，不触发站点描述回退。
	return title, strings.Join(segments, "。") + "。"
}

// stripPunctuation 清理展示描述末尾连续的空白和标点。
func stripPunctuation(text string) string {
	return strings.TrimRightFunc(trim(text), func(r rune) bool {
		return space(r) || strings.ContainsRune("。．.，,、；;：:！!？?", r)
	})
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

// summary 按官网富文本规则提取指定长度的展示摘要。
func summary(html string, limit int) string {
	if html == "" {
		return ""
	}
	for _, rule := range summaryReplacements {
		html = rule.pattern.ReplaceAllString(html, rule.text)
	}
	s := strings.Join(strings.FieldsFunc(html, space), " ")
	// JavaScript slice 的长度单位是 UTF-16 码元。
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
