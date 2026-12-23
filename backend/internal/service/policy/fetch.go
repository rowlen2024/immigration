//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  从已核准的官方来源采集原件
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"net/http"

	"mygo-immigration/backend/internal/policyfetch"
)

// ProbePolicySource 供离线核验命令使用，按命令环境授权，不连接业务数据库。
func ProbePolicySource(ctx context.Context, raw string) (policyfetch.Document, int, error) {
	return envPolicySettings().readPolicyDocument(ctx, raw, nil)
}

func (cfg policySettings) readPolicyDocument(ctx context.Context, raw string, transport http.RoundTripper) (policyfetch.Document, int, error) {
	if !cfg.trustedURL(raw) {
		return policyfetch.Document{}, 0, policyfetch.Unapproved
	}
	return policyfetch.Fetch(ctx, raw, transport)
}

func (cfg policySettings) fetchPolicyDocument(ctx context.Context, raw string, transport http.RoundTripper) (string, []string, error) {
	doc, _, err := cfg.readPolicyDocument(ctx, raw, transport)
	return doc.Text, doc.Links, err
}
