// Package aigateway implements the server-side Chat Completions adapter.
// It has no access to content, users or the settings database.
package aigateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ErrTarget   = errors.New("不支持的模型服务地址")
	ErrAuth     = errors.New("模型服务鉴权失败")
	ErrBusy     = errors.New("模型服务限流")
	ErrResponse = errors.New("模型服务返回异常")
	ErrTimeout  = errors.New("模型请求超时")
)

type Request struct {
	Provider              string
	UseProxy              bool
	BaseURL, Model, Token string
	System, User          string
	BodyReview            bool
	Timeout               time.Duration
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

func (c Client) complete(ctx context.Context, in Request, transport http.RoundTripper) (Response, error) {
	var empty Response
	base, err := c.NormalizeTarget(in.Provider, in.BaseURL, in.UseProxy)
	if err != nil {
		return empty, err
	}
	if transport == nil {
		transport = c.transport(base, in.UseProxy)
	}
	maxTokens := 1800
	if in.BodyReview {
		maxTokens = 6000
	}
	limitField := "max_tokens"
	if in.Provider == "openai" {
		limitField = "max_completion_tokens"
	}
	body, err := json.Marshal(map[string]any{
		"model": in.Model, "stream": false, limitField: maxTokens,
		"messages": []map[string]string{{"role": "system", "content": in.System}, {"role": "user", "content": in.User}},
	})
	if err != nil {
		return empty, ErrResponse
	}
	ctx, cancel := context.WithTimeout(ctx, in.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return empty, ErrTarget
	}
	req.Header.Set("Authorization", "Bearer "+in.Token)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return empty, ErrTimeout
		}
		if errors.Is(err, ErrTarget) {
			return empty, ErrTarget
		}
		return empty, ErrResponse
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 401, 403:
		return empty, ErrAuth
	case 429:
		return empty, ErrBusy
	case 408, 504:
		return empty, ErrTimeout
	default:
		return empty, ErrResponse
	}
	const limit = 128 << 10
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if ctx.Err() != nil {
		return empty, ErrTimeout
	}
	if err != nil || len(data) > limit {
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
	if choice.Finish != "stop" || len(choice.Message.ToolCalls) > 0 || strings.TrimSpace(choice.Message.Content) == "" || (in.Token != "" && strings.Contains(choice.Message.Content, in.Token)) {
		return empty, ErrResponse
	}
	return Response{Content: choice.Message.Content, Tokens: payload.Usage.Total}, nil
}
