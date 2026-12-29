package correction

import (
	"golang.org/x/net/html"
	"regexp"
	"strings"
)

var originalVisibleStyle = regexp.MustCompile(`^(?:display\s*:\s*(?:block|inline|inline-block|flex|grid|table|list-item)|visibility\s*:\s*visible|opacity\s*:\s*1)\s*(?:!\s*important)?$`)

func voidTag(tag string) bool {
	switch tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

// nonBodyTag 标识核查范围外的组件。正常过滤这些组件不会造成正文漏查。
func nonBodyTag(tag string) bool {
	switch tag {
	case "script", "style", "iframe", "audio", "video", "head", "template", "noscript", "title", "object", "svg",
		"form", "nav", "footer", "code", "select", "textarea", "datalist":
		return true
	}
	return false
}

// readable 判断节点能否送审。折叠区、旁注和预排版文本可能含有政策正文。
func readable(n html.Token) bool {
	if nonBodyTag(n.Data) {
		return false
	}
	switch n.Data {
	case "aside", "pre", "details", "dialog":
		return false
	}
	for _, a := range n.Attr {
		switch a.Key {
		case "inert", "hidden":
			return false
		case "aria-hidden":
			if strings.EqualFold(strings.TrimSpace(a.Val), "true") {
				return false
			}
		case "class":
			for _, name := range strings.Fields(a.Val) {
				switch name {
				case "hidden", "invisible", "sr-only", "visually-hidden", "d-none":
					return false
				}
			}
		case "style":
			// 保留旧格式的颜色、字号和排版，无法确认可见性时不外发。
			style := strings.ToLower(a.Val)
			if strings.Contains(style, "/*") || strings.Contains(style, "\\") {
				return false
			}
			for declaration := range strings.SplitSeq(style, ";") {
				name, _, _ := strings.Cut(declaration, ":")
				switch strings.TrimSpace(name) {
				case "display", "visibility", "content-visibility", "opacity":
					if !originalVisibleStyle.MatchString(strings.TrimSpace(declaration)) {
						return false
					}
				}
			}
		}
	}
	return true
}
