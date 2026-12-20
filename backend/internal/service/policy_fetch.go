package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"mygo-immigration/backend/internal/aigateway"
)

const sourceBytes = 1 << 20
const sourceCharacters = 12000

var errPolicyFetch = errors.New("来源不可达或正文不符合读取要求")

// 展示用官方链接不能直接用于出网。须与运维配置逐字匹配，包括路径。
// 拒绝任何用户信息、非默认端口、查询、锚点、编码变体及点路径。
func trustedPolicyURL(raw string) bool {
	if !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "?#%") || !officialSource(raw) ||
		!slices.Contains(strings.Fields(os.Getenv("AI_POLICY_SOURCE_URLS")), raw) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.String() != raw || u.Path == "" || strings.Contains(u.Path, "//") {
		return false
	}
	return u.Path == "/" || path.Clean(u.Path) == strings.TrimSuffix(u.Path, "/")
}

// 仅比较正文可见文字，忽略脚本、导航、空格和页脚动态更新时间。
// 未能读取全文或正文过长时失败，不以截断内容更新基准。
func sourceMaterial(body []byte, kind string) (string, error) {
	if len(body) > sourceBytes || !utf8.Valid(body) {
		return "", errPolicyFetch
	}
	var text string
	switch kind {
	case "text/plain":
		text = string(body)
	case "text/html":
		doc, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return "", errPolicyFetch
		}
		var main *html.Node
		var visit func(*html.Node, *strings.Builder)
		visit = func(n *html.Node, b *strings.Builder) {
			switch n.Type {
			case html.ElementNode:
				switch n.Data {
				case "head", "header", "footer", "nav", "aside", "noscript", "script", "style", "template", "form", "svg", "iframe":
					return
				}
				for _, a := range n.Attr {
					if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" {
						return
					}
				}
				if n.Data == "main" && main == nil {
					main = n
				}
				switch n.Data {
				case "div", "p", "br", "li", "article", "section", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6":
					b.WriteByte(' ')
					defer b.WriteByte(' ')
				}
			case html.TextNode:
				b.WriteString(n.Data)
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				visit(c, b)
			}
		}
		var b strings.Builder
		visit(doc, &b)
		if main != nil {
			b.Reset()
			visit(main, &b)
		}
		text = b.String()
	default:
		return "", errPolicyFetch
	}
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || !policyText(text, sourceCharacters) {
		return "", errPolicyFetch
	}
	return text, nil
}

func fetchPolicySource(ctx context.Context, raw string, transport http.RoundTripper) (string, error) {
	if !trustedPolicyURL(raw) {
		return "", errPolicyFetch
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", errPolicyFetch
	}
	req.Header.Set("Accept", "text/html, text/plain")
	if transport == nil {
		transport = aigateway.PolicyTransport()
	}
	client := http.Client{Transport: transport, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", errPolicyFetch
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > sourceBytes || resp.Header.Get("Content-Encoding") != "" {
		return "", errPolicyFetch
	}
	kind, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
		return "", errPolicyFetch
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, sourceBytes+1))
	if err != nil {
		return "", errPolicyFetch
	}
	return sourceMaterial(body, kind)
}
