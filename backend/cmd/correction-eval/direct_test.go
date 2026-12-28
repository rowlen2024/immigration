//go:build correction_eval

package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func editFixture() editMaterial {
	return editMaterial{
		SHA: "v1", Ready: true,
		Items: []editProposal{{
			ID: 2, Line: 1, Quote: "原文", Fix: "改句", Basis: "法规", Problem: "日期有误", Priority: "优先改",
			Sources: []editSource{{Status: "matched", ID: 3, Via: "direct", Excerpt: "法规", URL: "https://example.gov/law"}},
		}},
	}
}

func TestEditCopyAllowlist(t *testing.T) {
	v, err := editCopy(json.RawMessage(`{"sha":"v1","items":[{"id":2,"line":0,"quote":"原文","fix":"改句","basis":"规则","problem":"缺少时间","priority":"优先改","additional":"不外发","sources":[{"status":"matched","id":3,"via":"direct","excerpt":"实际正文","url":"https://example.gov/","extra":"不外发"}]}],"ready":true,"draft":{"0":"改句","不外发":"任意"}}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(v)
	if err != nil || strings.Contains(string(out), "不外发") || len(v.Items) != 1 || v.Items[0].Sources[0].ID != 3 {
		t.Fatal("遗漏必要信息或外发了额外字段")
	}
}

func TestEditCopyRejectsSensitiveProposals(t *testing.T) {
	for i, mutate := range []func(*editProposal){
		func(p *editProposal) { p.Quote = "请咨询 400-000-0000" },
		func(p *editProposal) { p.Fix = "请联系 example@example.org" },
		func(p *editProposal) { p.Problem = "请留下授权码=示例" },
		func(p *editProposal) { p.Basis = "【联系方式已隐藏】" },
		func(p *editProposal) { p.Priority = "优先改，补充资料" },
		func(p *editProposal) { p.Sources[0].Excerpt = "电子邮件 example@example.org" },
		func(p *editProposal) { p.Sources[0].Excerpt = "电话 400-000-0000" },
		func(p *editProposal) { p.Sources[0].Via = "来源不明" },
		func(p *editProposal) { p.Sources[0].Status = "http_404" },
	} {
		m := editFixture()
		mutate(&m.Items[0])
		buf, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if sent, err := editCopy(buf); err == nil || len(sent.Items) != 0 {
			t.Errorf("第 %d 项不应复用初稿", i)
		}
	}
}

func TestEditCopyEvidenceBinding(t *testing.T) {
	for _, test := range []struct {
		id, proof int
		ready, ok bool
	}{
		{2, 4, true, false}, // 候选重号
		{4, 3, true, false}, // 证据跨候选重号
		{4, 0, true, false}, // 仍有缺口却标记取证完成
		{4, 0, false, true},
		{4, 4, true, true},
	} {
		m := editFixture()
		second := editFixture().Items[0]
		second.ID = test.id
		second.Sources[0].ID = test.proof
		if test.proof == 0 {
			second.Sources[0] = editSource{URL: "https://example.gov/other", Status: "http_403"}
		}
		m.Items = append(m.Items, second)
		m.Ready = test.ready
		buf, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := editCopy(buf); (err == nil) != test.ok {
			t.Errorf("校稿绑定异常 %+v", test)
		}
	}
}

func TestEditLinks(t *testing.T) {
	for _, raw := range []string{
		"http://example.gov/law", "https://user:pass@example.gov/",
		"https://example.gov/path?token=example", "https://example.gov/path?api%5fkey%3Dexample",
		"https://example.gov/path?contact=example%40example.org", "https://example.gov/400-000-0000/",
		"https://example.gov/path#password=example", "https://example.gov/path/%2523",
	} {
		if editLinkOK(raw) {
			t.Error("校稿资料含有无效链接或敏感参数")
		}
	}
}

func TestEditCopyPublicMaterial(t *testing.T) {
	m := editFixture()
	m.Items[0].Sources = []editSource{
		{ID: 1, Via: "direct", Status: "matched", URL: "https://example.gov.tr/turk-vatandasligi", Excerpt: "Resmî Gazete'de yayımlanan 500.000 Amerikan Doları"},
		{ID: 2, Via: "indexed", Status: "matched", URL: "https://eur-lex.europa.eu/legal-content/EN/?uri=CELEX%3A02016R0679-20160504", Excerpt: "公告 > 正文 2026 年"},
		{ID: 3, Via: "direct", Status: "matched", URL: "https://example.gov/202612/02/P2026120100518p.pdf#page=3", Excerpt: "審查申請 234 1 567 2 123 3 456"},
		{ID: 4, Via: "direct", Status: "matched", URL: "https://icp.gov.ae/en/services-details/?serviceid=ab1234567890cdef01234567", Excerpt: "发证机关"},
	}
	buf, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := editCopy(buf)
	if err != nil {
		t.Fatal("合法外文、公报编号、数字表格或面包屑被拦截")
	}
	if !reflect.DeepEqual(m, checked) {
		t.Fatal("初稿内容或证据发生变化")
	}
}
