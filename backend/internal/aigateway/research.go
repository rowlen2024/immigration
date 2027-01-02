//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策纠错的联网模型请求和来源追溯
//
//  Date: 2026-12-29
//  Author: mixlinker

package aigateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
)

type evidenceOnlyKey struct{}

// EvidenceOnly 用在补读后的局部核对。此时模型只能看已取回的内容，不能再自行联网。
func EvidenceOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, evidenceOnlyKey{}, true)
}

func IsEvidenceOnly(ctx context.Context) bool {
	return ctx.Value(evidenceOnlyKey{}) == true
}

// ResearchResponse 仅向现有设置核准的模型端点发送可按需联网的政策核查请求。
// 调用方须检查完成状态和真实工具轨迹，不能只读取模型回答。
func (c Client) ResearchResponse(ctx context.Context, in Request) ([]byte, error) {
	return c.researchResponse(ctx, in, nil)
}

// researchResponse 发起可按需联网的政策核查请求，限制返回体大小并阻止凭据回显。
func (c Client) researchResponse(ctx context.Context, in Request, transport http.RoundTripper) ([]byte, error) {
	base, err := c.NormalizeTarget(in.Provider, in.BaseURL, in.UseProxy)
	if err != nil || base != in.BaseURL || in.Token == "" || in.Timeout <= 0 || !ValidReasoningEffort(in.ReasoningEffort) {
		return nil, ErrTarget
	}
	if transport == nil {
		transport = c.transport(base, in.UseProxy)
	}
	ctx, cancel := context.WithTimeout(ctx, in.Timeout)
	defer cancel()
	// 政策纠错和纠错技能试跑默认使用极高强度，显式配置优先。
	effort := in.ReasoningEffort
	if effort == "" {
		effort = "xhigh"
	}
	data := map[string]any{
		"model":             in.Model,
		"input":             in.User,
		"instructions":      in.System,
		"store":             false,
		"stream":            false,
		"max_output_tokens": 10000,
		"reasoning":         map[string]string{"effort": effort},
	}
	if !IsEvidenceOnly(ctx) {
		data["tools"] = []any{map[string]string{"type": "web_search"}}
		data["tool_choice"] = "auto"
		data["include"] = []string{"web_search_call.action.sources"}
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
	cli := http.Client{
		Transport: transport,
		// 联网请求携带模型凭据，禁止跟随重定向。
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := cli.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ErrTimeout
		}
		return nil, ErrTransport
	}
	defer res.Body.Close()
	if err := responseStatusError(res.StatusCode); err != nil {
		return nil, err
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
