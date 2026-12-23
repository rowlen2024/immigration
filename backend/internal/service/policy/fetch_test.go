//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原件授权、采集响应和脱敏错误回归
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policyfetch"
)

func TestPolicyFetchResourceAuthorization(t *testing.T) {
	const doc = testPolicyURL + "%CE%94%3A%28A%29.pdf"
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	t.Setenv("AI_POLICY_SOURCE_URLS", doc+"#page=2")
	for _, raw := range []string{doc, doc + "#page=2", doc + "#page=15"} {
		if !envPolicySettings().trustedURL(raw) || policyfetch.ResourceURL(raw) != doc {
			t.Fatalf("同一文件页码未合并：%s", raw)
		}
	}
	if envPolicySettings().trustedURL(testPolicyURL + "other.pdf") {
		t.Fatal("未核准同行文件")
	}
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", testPolicyURL)
	if !envPolicySettings().trustedURL(doc) || envPolicySettings().trustedURL("https://www.immd.gov.hk/hks-other/1.pdf") {
		t.Fatal("栏目范围判定错误")
	}
	for _, suffix := range []string{
		"%2fother", "%2Fother", "%5Cother", "%252e%252e/file", "%00foo", "%0A", "%09", "%23", "%3F", "%2E%2E/", "%C0%AF", "%61", "%FF", "./foo", "../foo", "a//b",
		"x.pdf#page=0", "x.pdf#page=01", "x.pdf#page=2&download=1", "x.html#page=1", "x.pdf#", "x.pdf?#page=1",
	} {
		raw := testPolicyURL + suffix
		t.Setenv("AI_POLICY_SOURCE_URLS", raw)
		if envPolicySettings().trustedURL(raw) || policyfetch.ResourceURL(raw) != "" {
			t.Errorf("错误接受路径 %q", suffix)
		}
	}
}

func TestPolicyFetchLinksAndMaterial(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("COLLY_ASYNC", "true")
	t.Setenv("COLLY_MAX_BODY_SIZE", "4")
	body := `<title>官方资料</title><nav><a href="wrong">导航</a></nav>
    <div class="active lightbox">即日起调整办理范围</div>
    <main><form><h1>办理须知</h1><input value="敏感值"><input type="hidden" value="禁止">
    <table><tr><th>期间</th><th>费用</th></tr><tr><td>三年</td><td>1000</td></tr></table>
    <div class="tab-info" style="display: none"><p>申请须提供证明</p></div>
    <div style="display:none">隐藏值</div><textarea>未提交值</textarea>
    <p>联系电话 55555555 邮箱 abc@example.org</p>
    <p><a href="notice.html">公告一</a><a href="notice.html#foo">重复</a>
    <a href="/files/a%28b%29.pdf#page=2">公告二</a><a href="?key=private">查询</a>
    <a href="//www.gov.hk/other">站外</a><a href="javascript:alert(1)">脚本触发</a>
    <a href="https://x:y@www.immd.gov.hk/p">认证地址</a><a href="/%2F">错误</a></p>
    <footer>注脚有例外</footer></form></main><aside>侧栏相关政策</aside><script>不要采集</script>`
	calls := 0
	tr := policyRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{
			StatusCode:    200,
			Header:        http.Header{"Content-Type": {"text/html"}},
			ContentLength: int64(len(body)),
			Body:          io.NopCloser(strings.NewReader(body)),
		}, nil
	})
	text, links, err := envPolicySettings().fetchPolicyDocument(t.Context(), testPolicyURL, tr)
	if err != nil || calls != 1 || !slices.Equal(links, []string{testPolicyURL + "notice.html", "https://www.immd.gov.hk/files/a%28b%29.pdf"}) {
		t.Fatal(calls, links, err)
	}
	for _, v := range []string{"办理须知", "即日起调整办理范围", "三年\t1000", "申请须提供证明", "abc@example.org", "注脚有例外", "侧栏相关政策"} {
		if strings.Count(text, v) != 1 {
			t.Errorf("未保留完整结构 %q", v)
		}
	}
	for _, v := range []string{"隐藏值", "敏感值", "未提交值", "不要采集", "禁止", "导航"} {
		if strings.Contains(text, v) {
			t.Errorf("包含不可见内容 %q", v)
		}
	}
}

func TestPolicyFetchSafeFailures(t *testing.T) {
	const raw = testPolicyURL + "files/a%28b%29.pdf"
	t.Setenv("AI_POLICY_SOURCE_URLS", raw)
	tr := policyRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != raw || r.URL.Fragment != "" || r.Header.Get("Accept-Encoding") != "identity" {
			t.Fatal("文件请求地址或压缩策略错误")
		}
		return &http.Response{
			StatusCode:    200,
			Header:        http.Header{"Content-Type": {"text/html"}},
			ContentLength: -1,
			Body:          io.NopCloser(strings.NewReader("<p>Fake document</p>")),
		}, nil
	})
	if text, _, err := envPolicySettings().fetchPolicyDocument(t.Context(), raw+"#page=1", tr); err == nil || text != "" || !strings.Contains(policyfetch.Failure(err), "PDF") {
		t.Fatal(err)
	}
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	for _, tc := range []struct {
		status                 int
		length                 int64
		encoding, part, reason string
	}{
		{200, 100, "", "", "不完整"}, {200, -1, "gzip", "", "压缩"}, {200, -1, "", "bytes 0-9/100", "类型"}, {200, policyfetch.HTMLBytes + 1, "", "", "上限"}, {301, 0, "", "", "301"}, {403, 0, "", "", "403"}, {206, 0, "", "", "206"},
	} {
		tr := policyRoundTrip(func(r *http.Request) (*http.Response, error) {
			h := http.Header{
				"Content-Type": {"text/plain"},
				"Location":     {"https://secret.invalid/private"},
			}
			if tc.encoding != "" {
				h.Set("Content-Encoding", tc.encoding)
			}
			if tc.part != "" {
				h.Set("Content-Range", tc.part)
			}
			return &http.Response{
				StatusCode:    tc.status,
				Header:        h,
				ContentLength: tc.length,
				Body:          io.NopCloser(strings.NewReader("secret")),
			}, nil
		})
		text, _, err := envPolicySettings().fetchPolicyDocument(t.Context(), testPolicyURL, tr)
		reason := policyfetch.Failure(err)
		if text != "" || !strings.Contains(reason, tc.reason) || strings.Contains(reason, "secret") {
			t.Errorf("%+v: %s", tc, reason)
		}
	}
	if strings.Contains(policyfetch.Failure(errors.New("secret")), "secret") || !strings.Contains(policyfetch.Failure(context.DeadlineExceeded), "超时") {
		t.Fatal("诊断分类错误")
	}
}
