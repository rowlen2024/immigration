package service

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
)

const testPolicyURL = "https://www.immd.gov.hk/hks/"

type policyRoundTrip func(*http.Request) (*http.Response, error)

func (f policyRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPolicySourceAllowlist(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "")
	RunPolicyMonitor(t.Context(), nil)
	if envPolicySettings().trustedURL(testPolicyURL) {
		t.Fatal("未配置时应默认禁用")
	}
	t.Setenv("AI_POLICY_SOURCE_URLS", "https://www.gov.hk/\n"+testPolicyURL)
	if !envPolicySettings().trustedURL(testPolicyURL) || envPolicySettings().trustedURL(testPolicyURL+"unapproved") {
		t.Fatal("未逐字核对路径")
	}
	for _, url := range []string{"http://www.gov.hk/", "https://user:pw@www.gov.hk/", "https://www.gov.hk:443/", "https://localhost/", "https://127.0.0.1/", "https://www.gov.hk.evil.tld/", testPolicyURL + "?query=abc", testPolicyURL + "#fragment", testPolicyURL + "../private", testPolicyURL + "%2fpath", testPolicyURL + "/path"} {
		t.Setenv("AI_POLICY_SOURCE_URLS", url)
		if envPolicySettings().trustedURL(url) {
			t.Errorf("不安全地址被接受 %s", url)
		}
	}
	tr := aigateway.PolicyTransport()
	if tr.Proxy != nil || tr.DialContext == nil || !tr.DisableCompression {
		t.Fatal("来源传输策略")
	}
	for _, endpoint := range []string{"127.0.0.1:443", "192.168.1.72:443", "[::1]:443", "169.254.169.254:443", "[::ffff:127.0.0.1]:443"} {
		if _, err := tr.DialContext(t.Context(), "tcp", endpoint); err != aigateway.ErrTarget {
			t.Errorf("拦截失败 %s", endpoint)
		}
	}
}

func TestPolicySourceRead(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	for _, tc := range []struct {
		status          int
		typ, body, want string
	}{
		{200, "text/html; charset=UTF-8", "<body>skip<main><p>政策 <strong>公告</strong></p><script>ignore</script><span hidden>skip</span><p>期限 5 天</p></main><footer>变动日期</footer></body>", "政策 公告\n期限 5 天"},
		{200, "text/plain", "公开\n    内容", "公开\n内容"},
		{200, "text/plain", "公开咨询 contact@example.org", "公开咨询 contact@example.org"},
		{200, "text/plain", "办理须知 https://example.org", "办理须知 https://example.org"},
		{200, "text/html", "<nav>菜单</nav>", ""}, {200, "text/html; charset=GBK", "测试", ""},
		{200, "application/pdf", "PDF", ""}, {200, "text/plain", strings.Repeat("字", sourceCharacters+1), strings.Repeat("字", sourceCharacters+1)},
		{200, "text/plain", strings.Repeat("A", policyfetch.HTMLBytes+1), ""}, {200, "text/plain", string([]byte{0xff}), ""},
		{302, "text/html", "redirect", ""}, {404, "text/html", "错误页", ""},
	} {
		calls := 0
		tr := policyRoundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls != 1 || req.Method != "GET" || req.URL.String() != testPolicyURL || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
				t.Fatal("重定向或转发凭据")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": {tc.typ}, "Location": {"https://www.gov.hk/"}}, Body: io.NopCloser(strings.NewReader(tc.body)), ContentLength: -1}, nil
		})
		text, _, err := envPolicySettings().fetchPolicyDocument(t.Context(), testPolicyURL, tr)
		if text != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("读取结果 %s，正文长度 %d，错误 %v", tc.typ, len(text), err)
		}
		if _, _, err := envPolicySettings().fetchPolicyDocument(t.Context(), testPolicyURL+"extra", tr); err == nil || calls != 1 {
			t.Fatal("非许可地址触发请求")
		}
	}
}

func TestPolicySourceChanges(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", testPolicyURL)
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "false")
	now := time.Now()
	row := model.PolicySource{ID: 1, URL: testPolicyURL, Enabled: true, Revision: 4, AttemptedAt: &now}
	if envPolicySettings().sourceView(row).Monitoring {
		t.Fatal("服务器未启用")
	}
	t.Setenv("AI_POLICY_MONITOR_ENABLED", "true")
	if !envPolicySettings().sourceView(row).Monitoring {
		t.Fatal("监测开关")
	}
	a := noteSourceCheck(&row, 0, now, "申请费 1000 港元", nil)
	b := noteSourceCheck(&row, 3, now, "申请费 1000 港元", nil)
	c := noteSourceCheck(&row, 3, now, "申请费 2000 港元", nil)
	if a.Status != "baseline" || a.ActorID != 0 || b.Status != "unchanged" || b.Digest != a.Digest || b.ActorID != 3 || c.Status != "changed" || c.PreviousDigest != a.Digest || !strings.Contains(c.Difference, "1000") || !strings.Contains(c.Difference, "2000") {
		t.Fatal(a, b, c)
	}
	if !envPolicySettings().usablePolicySource(row, 4) || envPolicySettings().usablePolicySource(row, 3) {
		t.Fatal("修订号失效")
	}
	d := noteSourceCheck(&row, 0, now.Add(time.Hour), "", errPolicyFetch)
	if d.Status != "failed" || d.Digest != "" || row.Digest != c.Digest || !row.CheckedAt.Equal(now) || row.Material != "申请费 2000 港元" || envPolicySettings().usablePolicySource(row, 4) {
		t.Fatal("失败不能延长时效或清空候选记录")
	}
}

func TestPolicySourceProposal(t *testing.T) {
	const material = "资料说明 第一节 2025-01-01 申请人须提交证明。"
	const raw = `{"title":"提交证明","conditions":"申请时","exceptions":"","conclusion":"申请人须提交证明。","example":"","counterexample":"","effective_on":"2025-01-01","valid_from":"2025-01-01","valid_until":"2027-01-01","source_title":"资料说明","authority":"测试机构","language":"中文","issued_on":"","section":"第一节","quote":"申请人须提交证明。","gap":"请补充例外。"}`
	scope := examplePolicy().Scope
	parse := func(input string) (dto.PolicyProposal, error) {
		return parsePolicyProposal(input, material, testPolicyURL, scope, "2026-12-20")
	}
	out, err := parse(raw)
	if err != nil || out.Draft.Scope != scope || out.Draft.Sources[0].URL != testPolicyURL || out.Draft.CheckedAt != "" || out.Draft.ReviewDueAt != "" || len(out.Gaps) < 2 || out.Draft.ValidUntil != "" || out.Draft.ValidFrom == "" || out.Calls != 1 {
		t.Fatal(out, err)
	}
	for _, invalid := range []string{raw + "{}", strings.ReplaceAll(raw, "申请人须提交证明", "申请人无须提交证明"), strings.Replace(raw, `"quote"`, `"quote":"申请人","quote"`, 1), strings.Replace(raw, `"quote"`, `"Quote"`, 1), strings.Replace(raw, `"quote"`, `"url":"https://www.gov.hk/","quote"`, 1), strings.Replace(raw, `"gap"`, `"checked_at":"2026-12-20","gap"`, 1), strings.Replace(raw, `"title"`, `"title":null,"extra"`, 1)} {
		if _, err := parse(invalid); err == nil {
			t.Errorf("错误模型格式被接受 %s", invalid)
		}
	}
	svc := New(dryRunServiceRepos(t), &config.Config{})
	for _, in := range []dto.PolicyExtract{
		{Scope: scope, Budget: 2, Material: material}, {Scope: scope, Budget: 1, Material: "姓名：张三"}, {Scope: scope, Budget: 1, Material: "<b>网页</b>"},
		{Scope: scope, Budget: 1, SourceID: 8, SourceRevision: 4, Material: material}, {Scope: scope, Budget: 1, SourceID: 8},
		{Scope: scope, Budget: 1}, {Budget: 1, Material: material},
	} {
		if _, err := svc.ExtractPolicyDraft(t.Context(), 1, in); err == nil {
			t.Fatalf("无效输入进入模型 %+v", in)
		}
	}
}

func TestPolicyImpactSavedPages(t *testing.T) {
	r := examplePolicy()
	old := writingVersion(1, r)
	r.Conclusion = "受养人可直接工作。"
	r.ValidFrom = "2025-01-01"
	versions := []repository.VersionState{old, writingVersion(2, r)}
	page := model.Page{ID: 4, Title: "进修受养人", PageType: "default"}
	saved := fmt.Sprintf("%x", page.ReviewDigest())
	base := model.PagePolicyRef{PolicyID: 7, PageID: 4, Version: 1, Scope: r.Scope, Quote: page.Title, SavedDigest: saved}
	history := base
	history.EventDate, history.Historical = "2024-01-01", true
	stale := base
	stale.Stale = true
	ordinary := model.PagePolicyRef{PageID: 4, SavedDigest: saved}
	check := func(want string, refs ...model.PagePolicyRef) {
		t.Helper()
		items := classifyPolicyPages(repository.PolicyReviewsQuery{Today: "2026-12-20"}, []model.Page{page}, refs, versions)
		if len(items) != 1 || items[0].Status != want || items[0].Reason == "" {
			t.Fatalf("want %s got %+v", want, items)
		}
	}
	check("untracked")
	check("unchanged", ordinary)
	check("historical", history)
	check("revise", history, base)
	check("review", base, stale)
	page.Content = "手动改稿"
	check("review", base)
	check("review", ordinary)
}
