package service

import (
	"context"
	"net/http"

	"mygo-immigration/backend/internal/policyfetch"
)

const sourceBytes = policyfetch.HTMLBytes
const sourceCharacters = 12000 // 仅用于模型材料，不限制官网监测全文。

var errPolicyFetch error = policyfetch.Unapproved

func policyResourceURL(raw string) string { return policyfetch.ResourceURL(raw) }

func sourceMaterial(body []byte, kind string) (string, error) {
	doc, err := policyfetch.Parse(context.Background(), "", kind, body)
	return doc.Text, err
}

// ProbePolicySource 供离线核验命令使用，按命令环境授权，不连接业务数据库。
func ProbePolicySource(ctx context.Context, raw string) (policyfetch.Document, int, error) {
	return envPolicySettings().readPolicyDocument(ctx, raw, nil)
}

func (cfg policySettings) readPolicyDocument(ctx context.Context, raw string, transport http.RoundTripper) (policyfetch.Document, int, error) {
	if !cfg.trustedURL(raw) {
		return policyfetch.Document{}, 0, errPolicyFetch
	}
	return policyfetch.Fetch(ctx, raw, transport)
}

func (cfg policySettings) fetchPolicyDocument(ctx context.Context, raw string, transport http.RoundTripper) (string, []string, error) {
	doc, _, err := cfg.readPolicyDocument(ctx, raw, transport)
	return doc.Text, doc.Links, err
}

func policyFetchFailure(err error) string { return policyfetch.Failure(err) }
