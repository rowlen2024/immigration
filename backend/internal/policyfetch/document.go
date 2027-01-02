package policyfetch

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

const (
	HTMLBytes = 4 << 20
	TextBytes = 2 << 20
)

var (
	blockedTitle = regexp.MustCompile(`(?i)^(?:access denied|forbidden|request (?:blocked|rejected)|error(?:\s+[0-9]+)?|(?:site |system |scheduled )?maintenance|page not found|just a moment|please wait|verify you are human|attention required|captcha|sign in|login|log in|登录|登入|系统维护|页面不存在|访问受限|[45][0-9]{2})(?:\b|[\s|：-]|$)`)
	shellText    = regexp.MustCompile(`(?i)^(?:loading|search|login|sign in|log in|maintenance|please wait|搜索|查询|登录|登入|加载中|系统维护中)[ .…。!！]*$`)
	hiddenStyle  = regexp.MustCompile(`(?i)(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*hidden)\s*(?:!important\s*)?(?:;|$)`)
)

func htmlDocument(body []byte) (string, error) {
	dom, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return "", badFormat
	}
	title := strings.Join(strings.Fields(dom.Find("title").First().Text()), " ")
	if blockedTitle.MatchString(title) || dom.Find("#challenge-form, #cf-challenge-running, #captcha-form, meta[http-equiv=refresh i]").Length() > 0 {
		return "", wall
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
	removeDecorations(dom)
	markTableCells(dom)
	var b strings.Builder
	roots.Each(func(_ int, s *goquery.Selection) {
		if s.Parents().FilterSelection(roots).Length() == 0 {
			flatten(s.Get(0), &b)
		}
	})
	text := lines(b.String())
	if shellText.MatchString(text) || blockedTitle.MatchString(text) && len(text) < 250 {
		return "", wall
	}
	if hasLogin && utf8.RuneCountInString(text) < 200 {
		return "", wall
	}
	if len(text) < 500 {
		l := strings.ToLower(text)
		for _, v := range []string{"enable javascript", "checking your browser", "verify you are human", "access denied", "please log in", "please sign in", "请先登录", "请开启javascript", "页面加载中"} {
			if strings.Contains(l, v) {
				return "", wall
			}
		}
	}
	if text == "" {
		return "", empty
	}
	return text, nil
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
