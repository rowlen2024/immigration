package correction

import (
	"slices"
	"strings"
	"testing"

	ce "mygo-immigration/backend/internal/correctionengine"
)

func TestArticleKeepsMarkupAndMaskedContacts(t *testing.T) {
	body := `<p><img src="/assets/a.jpg">入学条件为<strong>三</strong>年 &amp; 有效证件，联系电话：13812345678</p><table><tr><td>签证</td><td>10年有效</td></tr></table>`
	d, err := parse("申请指南", body)
	if err != nil {
		t.Fatal(err)
	}
	lines, limits, err := d.masked()
	if err != nil || len(limits) > 0 || len(lines) != 4 || !strings.Contains(lines[1], "【联系方式已隐藏】") || strings.Contains(strings.Join(lines, ""), "1381234") {
		t.Fatal(lines, limits, err)
	}
	edits := []ce.Finding{{Line: 3, Quote: "10年", Fix: "五年"}, {Line: 1, Quote: "三年", Fix: "两年"}, {Line: 0, Quote: "申请", Fix: "办理"}}
	after, raw, e := d.apply(edits)
	if e != nil || after[0] != "办理指南" || after[3] != "五年有效" || !strings.Contains(raw, `<img src="/assets/a.jpg">`) || !strings.Contains(raw, "<strong>两</strong>年 &amp;") || !strings.Contains(raw, "13812345678") {
		t.Fatal(raw, e)
	}
	if !slices.Equal(d.lines, []string{"申请指南", "入学条件为三年 & 有效证件，联系电话：13812345678", "签证", "10年有效"}) {
		t.Fatal(d.lines)
	}
	for _, bad := range []ce.Finding{
		{Line: 1, Quote: "13812345678", Fix: "123"},
		{Line: 1, Quote: "联系电话：", Fix: "代码为"},
		{Line: 1, Quote: "三", Fix: "<em>两</em>"},
		{Line: 3, Quote: "10年", Fix: "13812345678"},
		{Line: 0, Quote: "申请", Fix: strings.Repeat("过", 256)},
		{Line: 10, Quote: "签证", Fix: "签注"},
	} {
		if _, _, e := d.apply([]ce.Finding{bad}); e == nil {
			t.Errorf("越界改动 %+v", bad)
		}
	}
	if _, _, e := d.apply(append(edits, edits[0])); e == nil {
		t.Fatal("不得重复修改")
	}
}

func TestCorrectionPreservesLinkTargets(t *testing.T) {
	for _, tc := range []struct{ before, quote, fix, want string }{
		{`申请需<a href="/rules">满18岁</a>且居住`, "申请需满18岁", "申请需满21岁", `申请需<a href="/rules">满21岁</a>且居住`},
		{`申请需<a href="/rules">满<strong>十八</strong>岁</a>且居住`, "申请需满十八岁且居住", "申请需满二十岁且居住", `申请需<a href="/rules">满<strong>二十</strong>岁</a>且居住`},
		{`详情见<a href="/rules">规则</a>第十条`, "规则第十条", "规则第七条", `详情见<a href="/rules">规则</a>第七条`},
		{`<a href="/a">入学</a><a href="/b">三年</a>`, "入学三年", "入学五年", `<a href="/a">入学</a><a href="/b">五年</a>`},
		{`<a href="/a">申请条件</a>需满足`, "申请条件", "申请年龄条件", `<a href="/a">申请年龄条件</a>需满足`},
		{`<a href="/a">常见问题</a>逗留期`, "逗留期", "首次逗留期", `<a href="/a">常见问题</a>首次逗留期`},
		{`提交申请<a href="/a">常见问题</a>`, "提交申请", "提交申请表", `提交申请表<a href="/a">常见问题</a>`},
		{`查阅<a href="/a">申请细则</a>时`, "查阅申请细则时", "查阅细则时", `查阅<a href="/a">细则</a>时`},
		{`<a href="/a"><img src="a.jpg"></a>年满十岁`, "年满十岁", "年满十五岁", `<a href="/a"><img src="a.jpg"></a>年满十五岁`},
	} {
		d, err := parse("标题", "<p>"+tc.before+"</p>")
		if err != nil {
			t.Fatal(err)
		}
		_, got, err := d.apply([]ce.Finding{{Line: 1, Quote: tc.quote, Fix: tc.fix}})
		if err != nil || got != "<p>"+tc.want+"</p>" {
			t.Errorf("改动 %s → %s 不应改变链接范围，得到 %s，%v", tc.quote, tc.fix, got, err)
		}
	}
}

func TestCorrectionUnsafeLinkOnlyWithdrawsAffectedFinding(t *testing.T) {
	for _, tc := range []struct{ before, quote, fix string }{
		{`申请需<a href="/a">满十八岁</a>方可`, "申请需满十八岁", "年满二十岁"},
		{`<a href="/a">十八岁</a>以下可申请`, "十八岁以下", "未成年人"},
		{`<a href="/a">资格</a><a href="/b">期限</a>`, "资格期限", "居住年限"},
		{`资格<a id="rules"></a>期限`, "资格期限", "居住年限"},
		{`需<a href="/a">提交</a>材料`, "需提交材料", "需材料"},
		{`需<a href="/a"> 提交 </a>材料`, "需 提交 材料", "需   材料"},
		{`<a href="/a">办理</a>条件`, "办理条件", "办理年龄条件"},
		{`<a href="/a">办理</a><a href="/b">条件</a>`, "办理条件", "办理年龄条件"},
	} {
		body := "<p>" + tc.before + "</p><p>期限为三年</p>"
		d, err := parse("标题", body)
		if err != nil {
			t.Fatal(err)
		}
		proof := []ce.Source{{URL: "https://www.gov.hk/"}}
		res := d.vetted(ce.Result{Findings: []ce.Finding{
			{Line: 1, Quote: tc.quote, Fix: tc.fix, Sources: proof, Boundary: "办理资格未确认"},
			{Line: 2, Quote: "三年", Fix: "两年", Sources: proof},
		}})
		if !res.Partial || len(res.Limits) != 2 || !strings.Contains(res.Limits[0], "链接") || !strings.Contains(res.Limits[1], "办理资格未确认") || len(res.Findings) != 1 || res.Findings[0].Line != 2 {
			t.Errorf("%s → %s 未提示并撤回跨链接修改，%+v", tc.quote, tc.fix, res)
			continue
		}
		_, html, err := d.apply(res.Findings)
		if err != nil || html != strings.Replace(body, "三年", "两年", 1) {
			t.Errorf("无法安全改写链接时需保留其他建议，%v", err)
		}
	}
}
func TestArticleSafeSegmentsAndAmbiguity(t *testing.T) {
	raw := `<p>甲甲甲</p><div hidden><div>例子</div>私密备注</div><p>正文</p><p>咨询 abc@example.org</p><script>never()</script>`
	d, e := parse("标题", raw)
	if e != nil {
		t.Fatal(e)
	}
	lines, limits, e := d.masked()
	if e != nil || len(lines) != 4 || len(limits) == 0 || strings.Contains(strings.Join(lines, ""), "@") || strings.Contains(strings.Join(lines, ""), "私密") {
		t.Fatal(lines, limits, e)
	}
	if _, _, e = d.apply([]ce.Finding{{Line: 1, Quote: "甲甲", Fix: "乙"}}); e == nil {
		t.Fatal("重叠重复原句不得应用")
	}
	after, body, e := d.apply([]ce.Finding{{Line: 2, Quote: "正文", Fix: "修订稿"}})
	if e != nil || body != strings.Replace(raw, "正文", "修订稿", 1) || after[2] != "修订稿" {
		t.Fatal(body, e)
	}
}
func TestFindingRejectsUnsafeSubset(t *testing.T) {
	d, _ := parse("标题", "<p>首付三成，五年后续期。</p>")
	proof := []ce.Source{{URL: "https://www.gov.hk/"}}
	res := d.vetted(ce.Result{Findings: []ce.Finding{
		{Line: 1, Quote: "首付三成", Fix: "首付四成", Sources: proof},
		{Line: 1, Quote: "三成", Fix: "五成", Sources: proof},
		{Line: 1, Quote: "五年", Fix: "三年"},
	}})
	if !res.Partial || len(res.Findings) != 1 || len(res.Limits) != 2 {
		t.Fatal(res)
	}
}
