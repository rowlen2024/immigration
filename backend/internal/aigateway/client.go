// Package aigateway 封装模型对话与政策纠错的联网请求，不读取业务库或模型设置。
package aigateway

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

var (
	ErrTarget   = errors.New("不支持的模型服务地址")
	ErrAuth     = errors.New("模型服务鉴权失败")
	ErrBusy     = errors.New("模型服务限流")
	ErrResponse = errors.New("模型服务返回异常")
	ErrTimeout  = errors.New("模型请求超时")

	// 只保留固定分类。调用方仍可用 errors.Is(err, ErrResponse) 统一处理。
	ErrTransport = fmt.Errorf("%w：连接或读取失败", ErrResponse)
	ErrHandshake = fmt.Errorf("%w：代理线路 TLS 握手中断", ErrTransport)
	ErrRejected  = fmt.Errorf("%w：请求未被接受", ErrResponse)
	ErrUpstream  = fmt.Errorf("%w：上游服务异常", ErrResponse)
	ErrTruncated = fmt.Errorf("%w：输出达到长度上限", ErrResponse)
)

// ValidReasoningEffort 只检查协议值，具体模型是否支持由试连确认。
func ValidReasoningEffort(value string) bool {
	switch value {
	case "", "none", "minimal", "low", "medium", "high", "xhigh", "max":
		return true
	}
	return false
}

type Request struct {
	Provider              string
	UseProxy              bool
	BaseURL, Model, Token string
	ReasoningEffort       string
	System, User          string
	// PolicyOutput 为纠错、政策提取和自动复核使用较长的输出上限。
	PolicyOutput bool
	Timeout      time.Duration
}
type Response struct {
	Content string
	Tokens  *int
}

var restricted = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	if ip.Is6() && ip.As16()[0]&0xe0 != 0x20 {
		return false
	}
	for _, prefix := range restricted {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

var basePath = regexp.MustCompile(`^(/[a-zA-Z0-9._~-]+)*$`)

const hostLabel = `[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?`

var hostname = regexp.MustCompile(`^` + hostLabel + `(\.` + hostLabel + `)+$`)
var serviceName = regexp.MustCompile(`^` + hostLabel + `$`)

func gatewayPort(raw string) (uint16, error) {
	port, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || port == 0 {
		return 0, ErrTarget
	}
	return uint16(port), nil
}

func NormalizeBase(raw string) (string, error) {
	return normalizeBase(raw, false)
}

func normalizeBase(raw string, internal bool) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 512 || (u.Scheme != "http" && u.Scheme != "https") ||
		u.User != nil || u.Hostname() == "" || strings.ContainsAny(raw, "?#%\\") || strings.HasSuffix(u.Host, ":") {
		return "", ErrTarget
	}
	host := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(host); err == nil {
		valid := public(ip)
		if internal {
			valid = ip.IsPrivate() && !ip.Is4In6()
		}
		if !valid || ip.Is6() != strings.HasPrefix(u.Host, "[") {
			return "", ErrTarget
		}
		host = ip.String()
	} else if internal || strings.HasPrefix(u.Host, "[") || !hostname.MatchString(host) || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return "", ErrTarget
	}
	// The normalized URL also binds the encrypted credential and test ticket.
	// Only omit the default port of the explicitly selected scheme.
	var port uint16
	if u.Port() != "" {
		port, err = gatewayPort(u.Port())
		if err != nil {
			return "", err
		}
		if (u.Scheme == "http" && port == 80) || (u.Scheme == "https" && port == 443) {
			port = 0
		}
	}
	if port != 0 {
		host = net.JoinHostPort(host, strconv.Itoa(int(port)))
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	path := strings.TrimRight(u.Path, "/")
	if (internal && path != "/v1") || !basePath.MatchString(path) || strings.HasSuffix(path, "/chat/completions") {
		return "", ErrTarget
	}
	for _, part := range strings.Split(path, "/") {
		if part == ".." || part == "." {
			return "", ErrTarget
		}
	}
	return u.Scheme + "://" + host + path, nil
}

// Reject the entire target before dialing if any answer is non-public.
func publicEndpoints(ctx context.Context, address string) ([]netip.AddrPort, error) {
	host, rawPort, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrTarget
	}
	port, err := gatewayPort(rawPort)
	if err != nil {
		return nil, ErrTarget
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, ErrTarget
	}
	endpoints := make([]netip.AddrPort, 0, len(ips))
	for _, ip := range ips {
		if !public(ip) {
			return nil, ErrTarget
		}
		endpoints = append(endpoints, netip.AddrPortFrom(ip.Unmap(), port))
	}
	return endpoints, nil
}

// Dial a validated IP directly for both schemes. HTTPS still verifies the
// original hostname. Do not follow redirects or use a proxy.
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	endpoints, err := publicEndpoints(ctx, address)
	if err != nil {
		return nil, err
	}
	d := net.Dialer{}
	for _, endpoint := range endpoints {
		conn, err := d.DialContext(ctx, network, endpoint.String())
		if err == nil {
			return conn, nil
		}
	}
	return nil, ErrResponse
}

func (c Client) Complete(ctx context.Context, in Request) (Response, error) {
	return c.complete(ctx, in, nil)
}

// 仅当代理线路在 TLS 握手中断开，且尚未取得发送 POST 的连接时，允许重新建连一次。
// 两次建连共用原时限和代理。证书错误、超时、已发送或无法确定发送状态的请求均不重试。
func sendCompletion(ctx context.Context, transport http.RoundTripper, in Request, base string, body []byte) (*http.Response, error) {
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			return nil, ErrTarget
		}
		req.Header.Set("Authorization", "Bearer "+in.Token)
		req.Header.Set("Content-Type", "application/json")
		var interrupted, connected atomic.Bool
		if in.Provider == "openai" && in.UseProxy {
			trace := &httptrace.ClientTrace{
				GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
				TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
					interrupted.Store(errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET))
				},
			}
			req = req.WithContext(httptrace.WithClientTrace(ctx, trace))
		}
		res, err := client.Do(req)
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return nil, ErrTimeout
		}
		if errors.Is(err, ErrTarget) {
			return nil, ErrTarget
		}
		if !interrupted.Load() || connected.Load() {
			return nil, ErrTransport
		}
		if attempt > 0 {
			return nil, ErrHandshake
		}
	}
}

// responseStatusError 统一对话与联网请求的错误分类，不向上层传递网关错误正文。
func responseStatusError(code int) error {
	switch code {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrAuth
	case http.StatusTooManyRequests:
		return ErrBusy
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return ErrTimeout
	default:
		if code >= http.StatusInternalServerError {
			return ErrUpstream
		}
		return ErrRejected
	}
}

func (c Client) complete(ctx context.Context, in Request, transport http.RoundTripper) (Response, error) {
	var empty Response
	if !ValidReasoningEffort(in.ReasoningEffort) {
		return empty, ErrTarget
	}
	base, err := c.NormalizeTarget(in.Provider, in.BaseURL, in.UseProxy)
	if err != nil {
		return empty, err
	}
	if transport == nil {
		transport = c.transport(base, in.UseProxy)
	}
	maxTokens := 1800
	if in.PolicyOutput {
		maxTokens = 6000
	}
	limitField := "max_tokens"
	if in.Provider == "openai" {
		limitField = "max_completion_tokens"
	}
	requestBody := map[string]any{
		"model": in.Model, "stream": false, limitField: maxTokens,
		"messages": []map[string]string{{"role": "system", "content": in.System}, {"role": "user", "content": in.User}},
	}
	if in.ReasoningEffort != "" {
		requestBody["reasoning_effort"] = in.ReasoningEffort
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return empty, ErrResponse
	}
	ctx, cancel := context.WithTimeout(ctx, in.Timeout)
	defer cancel()
	res, err := sendCompletion(ctx, transport, in, base, body)
	if err != nil {
		return empty, err
	}
	defer res.Body.Close()
	if err := responseStatusError(res.StatusCode); err != nil {
		return empty, err
	}
	const limit = 128 << 10
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if ctx.Err() != nil {
		return empty, ErrTimeout
	}
	if err != nil {
		return empty, ErrTransport
	}
	if len(data) > limit {
		return empty, ErrResponse
	}
	var payload struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content   string            `json:"content"`
				ToolCalls []json.RawMessage `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Total *int `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(data, &payload) != nil || len(payload.Choices) != 1 {
		return empty, ErrResponse
	}
	choice := payload.Choices[0]
	if choice.Finish == "length" {
		return empty, ErrTruncated
	}
	if choice.Finish != "stop" || len(choice.Message.ToolCalls) > 0 || strings.TrimSpace(choice.Message.Content) == "" || (in.Token != "" && strings.Contains(choice.Message.Content, in.Token)) {
		return empty, ErrResponse
	}
	return Response{Content: choice.Message.Content, Tokens: payload.Usage.Total}, nil
}
