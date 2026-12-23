//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  富文本入库净化规则
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"github.com/microcosm-cc/bluemonday"
)

// HTMLSanitizer 只允许保留后台正文支持的标签、属性和链接协议。
var HTMLSanitizer = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("h1", "h2", "h3", "h4", "h5", "h6", "p", "br", "hr",
		"ul", "ol", "li", "blockquote", "pre", "code", "strong", "em", "u", "s",
		"a", "img", "table", "thead", "tbody", "tr", "th", "td",
		"div", "span", "iframe", "video", "source")
	p.AllowAttrs("src", "alt", "title", "width", "height").OnElements("img")
	// 允许 loading / decoding，利于懒加载与 CLS 控制。
	p.AllowAttrs("loading", "decoding").OnElements("img")
	p.AllowAttrs("href", "title", "target", "rel").OnElements("a")
	// 允许 id，支持正文目录锚点跳转。
	p.AllowAttrs("id").OnElements("a", "h1", "h2", "h3", "h4", "h5", "h6")
	p.AllowAttrs("src", "frameborder", "allowfullscreen").OnElements("iframe")
	p.AllowAttrs("src", "controls", "width", "height").OnElements("video", "source")
	p.AllowAttrs("style", "class").OnElements("span", "div", "td", "th")
	p.AllowAttrs("class").OnElements("table", "thead", "tbody", "tr", "img", "a")
	p.AllowStyles("color", "background-color", "text-align").OnElements("span", "td", "th")
	p.AllowURLSchemes("http", "https", "mailto")
	p.AllowRelativeURLs(true)
	// 注意：此处不要使用 RequireNoFollowOnLinks(true)。
	// 该调用会给所有链接（含站内链接）强制加上 rel="nofollow"，
	// 导致站内权重无法在文章、项目、案例之间流动，全站退化成孤岛。
	// 外链的 nofollow 由编辑器在插入时按需补齐（见 frontend/components/RichEditor.vue）。
	return p
}()

// SanitizeRichText 是富文本入库的统一入口：执行白名单净化。
//
// 注意：这里【不做】任何标题层级改写（H1→H2、H4→H3）。
// 标题层级属于运营的正文内容，应该在后台编辑器里写对，
// 而不是由生产代码在入库/渲染时替运营改写。
// 存量数据的层级问题用 scripts/sql/seo-content-cleanup.sql 一次性清洗。
func SanitizeRichText(html string) string {
	if html == "" {
		return ""
	}
	return HTMLSanitizer.Sanitize(html)
}
