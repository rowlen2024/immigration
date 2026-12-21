package policyfetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gocolly/colly/v2"
	"mygo-immigration/backend/internal/aigateway"
)

// 不对外透出 URL、响应内容、连接地址或解析器报错。
type failure string

func (f failure) Error() string { return string(f) }

const (
	Unapproved        failure = "来源地址未核准或格式不安全"
	DirectoryOverflow failure = "栏目链接超过 500 条，请选取更具体的栏目"
	tooLarge          failure = "文件或提取正文超过上限"
	badFormat         failure = "不支持的响应类型或压缩编码"
	badEncoding       failure = "正文不是有效 UTF-8"
	invalidPDF        failure = "PDF 格式或文件末尾无效"
	scanned           failure = "PDF 缺少可提取文字，需人工核查"
	pdfFailure        failure = "PDF 提取失败，请检查文件及 pdftotext"
	empty             failure = "未提取到有效正文"
	wall              failure = "来源处于维护、登录或访问验证页面"
	incomplete        failure = "文件下载或提取不完整"
	timedOut          failure = "来源请求或提取超时"
)

func classify(err error) failure {
	var f failure
	var n net.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &f):
		return f
	case errors.Is(err, context.Canceled):
		return "来源请求已取消"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &n) && n.Timeout():
		return timedOut
	case errors.Is(err, aigateway.ErrTarget):
		return "来源 DNS 解析失败或包含非公网地址"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return incomplete
	default:
		return "来源连接或读取失败"
	}
}

func Failure(err error) string { return string(classify(err)) }

func Timeout(err error) bool { return classify(err) == timedOut }

// Fetch 只接收调用方明确批准的地址。使用同步单请求，禁止 Colly 环境变量、缓存、Cookie 和自动跳转。
func Fetch(ctx context.Context, raw string, tr http.RoundTripper) (Document, int, error) {
	if err := ctx.Err(); err != nil {
		return Document{}, 0, classify(err)
	}
	target := ResourceURL(raw)
	if target == "" {
		return Document{}, 0, Unapproved
	}
	if tr == nil {
		tr = aigateway.PolicyTransport()
	}
	timeout := 30 * time.Second
	if isPDF(target) || strings.HasSuffix(target, "/file") {
		timeout = 95 * time.Second
	}
	t := &sourceTransport{url: target, base: tr}
	var c colly.Collector
	c.Init()
	c.Context = ctx
	c.MaxBodySize = PDFBytes + 1
	c.MaxRequests = 1
	c.UserAgent = "MyGo-PolicyMonitor/1.0"
	c.SetClient(&http.Client{
		Timeout: timeout, Transport: t,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})
	var doc Document
	var parseErr error
	c.OnResponse(func(resp *colly.Response) {
		if len(resp.Body) > t.limit {
			parseErr = tooLarge
			return
		}
		if t.length >= 0 && int64(len(resp.Body)) != t.length {
			parseErr = incomplete
			return
		}
		doc, parseErr = Parse(ctx, target, t.kind, resp.Body)
	})
	if err := c.Visit(target); err != nil {
		return Document{}, t.status, classify(err)
	}
	if parseErr != nil {
		return Document{}, t.status, classify(parseErr)
	}
	if doc.Text == "" {
		return Document{}, t.status, empty
	}
	return doc, t.status, nil
}

type sourceTransport struct {
	url           string
	base          http.RoundTripper
	status, limit int
	length        int64
	kind          string
}

type boundedBody struct {
	io.Reader
	io.Closer
}

func (t *sourceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Colly 使用 WHATWG URL 解析器，再确认网络请求与授权字符串相同。
	if req.Method != http.MethodGet || req.URL.String() != t.url || req.Host != req.URL.Host || t.status != 0 {
		return nil, Unapproved
	}
	req = req.Clone(req.Context())
	req.Header.Set("Accept", "text/html, application/pdf, text/plain")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	t.status, t.length = resp.StatusCode, resp.ContentLength
	if err := t.validate(resp.Header); err != nil {
		resp.Body.Close()
		return nil, err
	}
	resp.Body = boundedBody{io.LimitReader(resp.Body, int64(t.limit+1)), resp.Body}
	return resp, nil
}

func (t *sourceTransport) validate(h http.Header) error {
	if t.status != http.StatusOK {
		if t.status >= 300 && t.status < 400 {
			return failure(fmt.Sprintf("HTTP %d，禁止自动跳转", t.status))
		}
		return failure(fmt.Sprintf("HTTP %d，来源未返回完整正文", t.status))
	}
	// 在第三方组件解码前校验，尤其避免按 MIME 参数或 .xml.gz 后缀自动展开压缩包。
	if len(h.Values("Content-Type")) != 1 || len(h.Values("Content-Encoding")) != 0 || h.Get("Content-Range") != "" || strings.HasSuffix(strings.ToLower(t.url), ".xml.gz") {
		return badFormat
	}
	kind, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		return badFormat
	}
	if charset := params["charset"]; charset != "" && !strings.EqualFold(charset, "utf-8") {
		return badEncoding
	}
	t.kind = kind
	switch kind {
	case "text/html", "text/plain":
		if isPDF(t.url) {
			return invalidPDF
		}
		t.limit = HTMLBytes
	case "application/pdf":
		t.limit = PDFBytes
	default:
		return badFormat
	}
	if t.length > int64(t.limit) {
		return tooLarge
	}
	h.Set("Content-Type", kind)
	return nil
}
