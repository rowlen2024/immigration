package policyfetch

import (
	"bytes"
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

const (
	HTMLBytes         = 4 << 20
	PDFBytes          = 16 << 20
	TextBytes         = 2 << 20
	MaxDirectoryLinks = 500
)

type Document struct {
	Text  string
	Title string
	Pages []string
	Links []string
}

var (
	blockedTitle = regexp.MustCompile(`(?i)^(?:access denied|forbidden|request (?:blocked|rejected)|error(?:\s+[0-9]+)?|(?:site |system |scheduled )?maintenance|page not found|just a moment|please wait|verify you are human|attention required|captcha|sign in|login|log in|登录|登入|系统维护|页面不存在|访问受限|[45][0-9]{2})(?:\b|[\s|：-]|$)`)
	shellText    = regexp.MustCompile(`(?i)^(?:loading|search|login|sign in|log in|maintenance|please wait|搜索|查询|登录|登入|加载中|系统维护中)[ .…。!！]*$`)
	hiddenStyle  = regexp.MustCompile(`(?i)(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*hidden)\s*(?:!important\s*)?(?:;|$)`)
)

func Parse(ctx context.Context, raw, kind string, body []byte) (Document, error) {
	if len(body) > PDFBytes || kind != "application/pdf" && len(body) > HTMLBytes {
		return Document{}, tooLarge
	}
	if isPDF(raw) && kind != "application/pdf" {
		return Document{}, invalidPDF
	}
	if e := ctx.Err(); e != nil {
		return Document{}, e
	}
	var doc Document
	var err error
	switch kind {
	case "application/pdf":
		doc, err = parsePDF(ctx, body)
	case "text/plain", "text/html":
		if !utf8.Valid(body) || bytes.ContainsRune(body, 0) || bytes.HasPrefix(body, []byte("%PDF-")) {
			return Document{}, badEncoding
		}
		if kind == "text/html" {
			doc, err = parseHTML(raw, body)
		} else {
			doc.Text = lines(string(body))
		}
	default:
		return Document{}, badFormat
	}
	if err != nil {
		return Document{}, err
	}
	if e := ctx.Err(); e != nil {
		return Document{}, e
	}
	if len(doc.Text) > TextBytes {
		return Document{}, tooLarge
	}
	if strings.ContainsRune(doc.Text, utf8.RuneError) {
		return Document{}, badEncoding
	}
	if doc.Text == "" || !strings.ContainsFunc(doc.Text, unicode.IsLetter) {
		return Document{}, empty
	}
	return doc, nil
}

func parseHTML(raw string, body []byte) (Document, error) {
	return htmlDocument(raw, body, false)
}

func htmlDocument(raw string, body []byte, preserveTables bool) (Document, error) {
	dom, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return Document{}, badFormat
	}
	title := strings.Join(strings.Fields(dom.Find("title").First().Text()), " ")
	if blockedTitle.MatchString(title) || dom.Find("#challenge-form, #cf-challenge-running, #captcha-form, meta[http-equiv=refresh i]").Length() > 0 {
		return Document{}, wall
	}
	hasLogin := dom.Find("input[type=password i]").Length() != 0
	dom.Find("head,script,style,noscript,svg,iframe,object,template,nav,[role=navigation],.breadcrumb,.breadcrumbs,[hidden],[aria-hidden=true i],input,select,option,button,textarea,form label").Remove()
	dom.Find("[style]").Each(func(_ int, el *goquery.Selection) {
		// 可展开的问答和选项卡常以 display:none 初始折叠，正文仍在 DOM 内。
		if hiddenStyle.MatchString(el.AttrOr("style", "")) && !el.Is("[role=tabpanel],.tab-info,.tab-content,.tab-pane,.accordion-body,.accordion-content,.collapse,.section-content") {
			el.Remove()
		}
	})
	// 保留表单包裹的正文、文章页眉、脚注和主栏外的政策公告。密码框也可能仅是站点登录组件。
	dom.Find("body > header, body > footer, [role=banner], [role=contentinfo]").Each(func(_ int, el *goquery.Selection) {
		if el.Find("article,main,aside,[role=main],[role=alert]").Length() == 0 && el.ParentsFiltered("article,main").Length() == 0 {
			el.Remove()
		}
	})
	roots := dom.Find("main,[role=main]")
	if roots.Length() == 0 {
		roots = dom.Find("body")
	} else {
		roots = roots.AddSelection(dom.Find("article,aside,[role=alert],[role=dialog],[role=status],[class*=notice i],[class*=announcement i],[class*=popup i],[class*=lightbox i]"))
	}
	// 栏目仍需发现导航组件中的原文链接。正文只过滤结构明确的站点组件。
	links := siteLinks(raw, roots)
	removeDecorations(dom)
	if preserveTables {
		markTableCells(dom)
	}
	var b strings.Builder
	roots.Each(func(_ int, s *goquery.Selection) {
		if s.Parents().FilterSelection(roots).Length() == 0 {
			flatten(s.Get(0), &b)
		}
	})
	text := lines(b.String())
	if shellText.MatchString(text) || blockedTitle.MatchString(text) && len(text) < 250 {
		return Document{}, wall
	}
	if hasLogin && utf8.RuneCountInString(text) < 200 {
		return Document{}, wall
	}
	if len(text) < 500 {
		l := strings.ToLower(text)
		for _, v := range []string{"enable javascript", "checking your browser", "verify you are human", "access denied", "please log in", "please sign in", "请先登录", "请开启javascript", "页面加载中"} {
			if strings.Contains(l, v) {
				return Document{}, wall
			}
		}
	}
	return Document{Title: title, Text: text, Links: links}, nil
}

func siteLinks(raw string, roots *goquery.Selection) []string {
	base, err := url.Parse(raw)
	if err != nil || base.Host == "" {
		return nil
	}
	var links []string
	seen := map[string]bool{raw: true}
	roots.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href := strings.TrimSpace(a.AttrOr("href", ""))
		if href == "" || strings.ContainsAny(href, "?\\") || strings.HasPrefix(href, "#") {
			return true
		}
		u, e := base.Parse(href)
		if e != nil || u.Host != base.Host {
			return true
		}
		u.Fragment, u.RawFragment = "", ""
		ref := ResourceURL(u.String())
		if ref != "" && !seen[ref] {
			links = append(links, ref)
			seen[ref] = true
		}
		// 多取一条，供监测服务识别栏目超限，避免把不完整链接集合当作基线。
		return len(links) <= MaxDirectoryLinks
	})
	return links
}

func flatten(n *html.Node, b *strings.Builder) {
	if n.Type == html.TextNode {
		b.WriteString(n.Data)
		return
	}
	sep := ""
	if n.Type == html.ElementNode {
		switch n.Data {
		case "li", "tr", "br", "h1", "h2", "h3", "h4", "h5", "h6", "section", "article", "aside", "p", "div", "blockquote", "pre", "details", "summary", "dd", "dt", "caption", "hr", "figcaption":
			sep = "\n"
		case "td", "th":
			sep = "\t"
		}
	}
	b.WriteString(sep)
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		flatten(child, b)
	}
	b.WriteString(sep)
}

func lines(s string) string {
	var out strings.Builder
	for line := range strings.SplitSeq(s, "\n") {
		var row []string
		for cell := range strings.SplitSeq(line, "\t") {
			if v := strings.Join(strings.Fields(cell), " "); v != "" {
				row = append(row, v)
			}
		}
		if len(row) > 0 {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(strings.Join(row, "\t"))
		}
	}
	return out.String()
}
