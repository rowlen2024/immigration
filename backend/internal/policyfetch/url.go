// Package policyfetch 只访问调用方已核准的单个资源。解析出的链接不会自动进入请求队列。
package policyfetch

import (
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	hostPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	pagePattern = regexp.MustCompile(`^page=[1-9][0-9]{0,4}$`)
)

// ResourceURL 保留原始编码用于逐字授权。只允许 PDF 页码作为引用定位。
func ResourceURL(raw string) string {
	if len(raw) > 1500 || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "?\\") {
		return ""
	}
	resource, page, hasPage := strings.Cut(raw, "#")
	if hasPage && (!isPDF(resource) || !pagePattern.MatchString(page)) {
		return ""
	}
	u, err := url.Parse(resource)
	if err != nil || u.User != nil || u.String() != resource || !hostPattern.MatchString(u.Host) || len(u.Host) > 253 ||
		u.Path == "" || strings.Contains(u.Path, "//") || (u.Path != "/" && path.Clean(u.Path) != strings.TrimSuffix(u.Path, "/")) ||
		!utf8.ValidString(u.Path) || strings.ContainsAny(u.Path, "\\%?#<>;") || strings.ContainsFunc(u.Path, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError }) {
		return ""
	}
	// 编码限于非 ASCII 文字、空格及文件名常见标点。拒绝编码斜杠、点、二次转义和 ASCII 别名。
	escaped := u.EscapedPath()
	for i := 0; i < len(escaped); i++ {
		if escaped[i] != '%' {
			continue
		}
		code := escaped[i+1 : i+3]
		if code != strings.ToUpper(code) || code[0] < '8' && code != "20" && code != "28" && code != "29" && code != "3A" {
			return ""
		}
		i += 2
	}
	return resource
}

func isPDF(raw string) bool {
	return strings.HasSuffix(strings.ToLower(raw), ".pdf")
}
