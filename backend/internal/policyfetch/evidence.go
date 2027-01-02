package policyfetch

import (
	"bytes"
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
	"mygo-immigration/backend/internal/aigateway"
)

// 补读与知识库的来源授权分开。只开放核对过的公开静态资料路径，不能用这个名单判断政策权威性。
func CanReadEvidence(raw string) bool {
	if raw == "" || ResourceURL(raw) != raw || strings.Contains(raw, "#") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	p := u.Path
	switch u.Host {
	case "www.gov.hk":
		for _, lang := range []string{"/tc/", "/sc/", "/en/"} {
			if (strings.HasPrefix(p, lang+"residents/immigration/") || strings.HasPrefix(p, lang+"nonresidents/visarequire/")) && strings.HasSuffix(p, ".htm") {
				return true
			}
		}
	case "www.immd.gov.hk":
		for _, lang := range []string{"/hkt/", "/hks/", "/eng/"} {
			if (strings.HasPrefix(p, lang+"services/") || strings.HasPrefix(p, lang+"faq/") || strings.HasPrefix(p, lang+"press/")) && strings.HasSuffix(p, ".html") {
				return true
			}
		}
	case "www.info.gov.hk":
		return strings.HasPrefix(p, "/gia/general/") && strings.HasSuffix(p, ".htm")
	case "www.newcies.gov.hk":
		return p == "/zh-hk/resources/faqs/" || p == "/zh-cn/resources/faqs/" || p == "/en/resources/faqs/"
	case "www.uscis.gov":
		return strings.HasPrefix(p, "/sites/default/files/document/data/") && strings.HasSuffix(p, ".xlsx")
	}
	return false
}

const spreadsheetMIME = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// ReadEvidence 只读取一次，不转发用户请求头、代理凭据、Cookie 或网站跳转。
func ReadEvidence(ctx context.Context, raw string) (string, error) {
	return readEvidence(ctx, raw, aigateway.PolicyTransport())
}

func readEvidence(ctx context.Context, raw string, tr http.RoundTripper) (string, error) {
	if !CanReadEvidence(raw) {
		return "", Unapproved
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", Unapproved
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Accept", "text/html, "+spreadsheetMIME)
	req.Header.Set("User-Agent", "MyGo-PolicyMonitor/1.0")
	resp, err := tr.RoundTrip(req)
	if err != nil {
		return "", classify(err)
	}
	defer resp.Body.Close()
	h := resp.Header
	if resp.StatusCode != http.StatusOK || len(h.Values("Content-Type")) != 1 || len(h.Values("Content-Encoding")) != 0 || h.Get("Content-Range") != "" {
		return "", badFormat
	}
	kind, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	book := strings.HasSuffix(raw, ".xlsx")
	if err != nil || book && kind != spreadsheetMIME || !book && kind != "text/html" {
		return "", badFormat
	}
	if charset := params["charset"]; charset != "" && !strings.EqualFold(charset, "utf-8") {
		return "", badEncoding
	}
	if resp.ContentLength > HTMLBytes {
		return "", tooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, HTMLBytes+1))
	if err != nil || resp.ContentLength >= 0 && resp.ContentLength != int64(len(data)) {
		return "", incomplete
	}
	if len(data) > HTMLBytes {
		return "", tooLarge
	}
	if book {
		return workbookText(ctx, data)
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", badEncoding
	}
	doc, err := htmlDocument(raw, data, true)
	if err != nil {
		return "", err
	}
	if len(doc.Text) > TextBytes {
		return "", tooLarge
	}
	if doc.Text == "" {
		return "", empty
	}
	return doc.Text, ctx.Err()
}

// 保留空列、勾选图标和列顺序。仅在补读时使用，不改变知识库正文的摘要值。
func markTableCells(dom *goquery.Document) {
	dom.Find("td,th").Each(func(_ int, cell *goquery.Selection) {
		cell.Find("img[alt]").Each(func(_ int, img *goquery.Selection) {
			alt := strings.TrimSpace(img.AttrOr("alt", ""))
			if alt != "" && len(alt) <= 80 {
				img.ReplaceWithNodes(&html.Node{Type: html.TextNode, Data: "[" + alt + "]"})
			}
		})
		if cell.Find("table").Length() != 0 {
			return
		}
		value := strings.Join(strings.Fields(cell.Text()), " ")
		if value == "" {
			value = "[空]"
		}
		for _, attr := range []string{"rowspan", "colspan"} {
			if span := cell.AttrOr(attr, "1"); span != "1" && len(span) <= 4 {
				value += " [" + attr + "=" + span + "]"
			}
		}
		cell.SetText(value)
	})
}
