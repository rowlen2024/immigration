package aigateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// 评测文件沿用 HTTP N 文本，正式任务通过 errors.Is 区分重试和鉴权错误。
type researchStatus int

func (s researchStatus) Error() string { return fmt.Sprintf("HTTP %d", int(s)) }

func (s researchStatus) Unwrap() error {
	switch s {
	case 401, 403:
		return ErrAuth
	case 429:
		return ErrBusy
	case 408, 504:
		return ErrTimeout
	default:
		if s >= 500 {
			return ErrUpstream
		}
		return ErrRejected
	}
}

// ResearchResponse 仅向现有设置核准的模型端点发送强制联网请求。
// 调用方须检查完成状态和真实工具轨迹，不能只读取模型回答。
func (c Client) ResearchResponse(ctx context.Context, in Request) ([]byte, error) {
	return c.researchResponse(ctx, in, nil)
}

func (c Client) researchResponse(ctx context.Context, in Request, transport http.RoundTripper) ([]byte, error) {
	base, err := c.NormalizeTarget(in.Provider, in.BaseURL, in.UseProxy)
	if err != nil || base != in.BaseURL || in.Token == "" || in.Timeout <= 0 {
		return nil, ErrTarget
	}
	if transport == nil {
		transport = c.transport(base, in.UseProxy)
	}
	ctx, cancel := context.WithTimeout(ctx, in.Timeout)
	defer cancel()
	data := map[string]any{
		"model": in.Model, "input": in.User, "instructions": in.System,
		"store": false, "stream": false, "max_output_tokens": 10000,
		"reasoning":   map[string]string{"effort": "low"},
		"tools":       []any{map[string]string{"type": "web_search"}},
		"tool_choice": "required",
		"include":     []string{"web_search_call.action.sources"},
	}
	buf, err := json.Marshal(data)
	if err != nil {
		return nil, ErrResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/responses", bytes.NewReader(buf))
	if err != nil {
		return nil, ErrTarget
	}
	req.Header.Set("Authorization", "Bearer "+in.Token)
	req.Header.Set("Content-Type", "application/json")
	cli := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := cli.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ErrTimeout
		}
		return nil, ErrTransport
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		// 网关的错误体可能包含凭据、内部地址或原文，只返回状态码。
		return nil, researchStatus(res.StatusCode)
	}
	const limit = 6 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if ctx.Err() != nil {
		return nil, ErrTimeout
	}
	if err != nil || len(b) > limit || !json.Valid(b) || bytes.Contains(b, []byte(in.Token)) {
		return nil, ErrResponse
	}
	return b, nil
}
