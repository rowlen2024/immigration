package correction

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/snapshot"
)

// 沿用曾经导致整篇被拒的旧稿样本。逐项核对模型看到的副本和最终 HTML，
// 不能靠丢掉联系方式、表格、图文标记或改写原始正文来使预检通过。
func checkLegacyDocument(t *testing.T, raw string) (*document, []string, []string) {
	t.Helper()
	d, err := parse("旧稿", raw)
	if err != nil {
		t.Fatal(err)
	}
	masked, limits, err := d.masked()
	if err != nil {
		t.Fatal(err)
	}
	after, html, err := d.apply(nil)
	if err != nil || html != raw || !slices.Equal(d.lines, after) {
		t.Fatal("空改稿丢失原文或标记", err)
	}
	return d, masked[1:], limits
}

func TestLegacyLongArticleAndEmbeddedMedia(t *testing.T) {
	raw := strings.Repeat(`<p><strong> 传言三：材料如何准备？</strong></p>`, 4) +
		`<p> <strong>补充说明</strong></p>` +
		strings.Repeat(`<img src="/uploads/private.jpg" alt="不发送图片描述">`, 6) +
		strings.Repeat(`<p class="legacy">正文保留 30 万数字与单位。</p>`, 84)
	_, lines, _ := checkLegacyDocument(t, raw)
	if len(lines) != 89 || strings.TrimSpace(lines[0]) != "传言三：材料如何准备？" || strings.TrimSpace(lines[4]) != "补充说明" || lines[88] != "正文保留 30 万数字与单位。" ||
		strings.Contains(strings.Join(lines, ""), "图片描述") {
		t.Fatal("89 段正文或图片属性处理有误")
	}
	for _, v := range []string{
		strings.Repeat("行", 3999) + "。完整下一句。",
		strings.Repeat("甲", 4001), strings.Repeat("甲", 3999) + "。但有例外。",
	} {
		_, lines, _ := checkLegacyDocument(t, "<p>"+v+"</p>")
		if len(lines) != 1 || lines[0] != v {
			t.Fatal("旧版单段长度限制不应截断原稿")
		}
	}
	_, lines, _ = checkLegacyDocument(t, strings.Repeat("<p>内容</p>", 577)+"<p>Q: 如何申请？</p><p>A: 准备资料。</p>")
	if len(lines) != 579 || lines[577] != "Q: 如何申请？" || lines[578] != "A: 准备资料。" {
		t.Fatal("问答段落顺序或旧版分批边界错误")
	}
}

func TestLegacyTablesAndUnsafeText(t *testing.T) {
	head := `<tr><td><p><span>&nbsp;</span></p></td><td><strong>材料</strong></td><td><b>时限</b></td></tr>`
	row := `<tr><td>甲</td><td>受雇 / 自雇</td><td>30 天</td></tr>`
	for _, body := range []string{
		head + row, strings.Replace(head, "<strong>材料</strong>", "材<strong>料</strong>", 1) + row,
		strings.Replace(head, "&nbsp;", "<img>", 1) + row, head + strings.Replace(row, "30 天", "10 ｜ 30 天", 1),
		head + strings.Replace(row, "甲", "", 1), head + strings.Replace(row, "<td>甲</td>", "", 1),
		`<tr><td>甲</td><td>乙</td></tr><tr><td colspan="2">合并</td></tr>` + row,
		`<tr><td><table><tr><td>内嵌表格</td></tr></table></td></tr>` + row,
	} {
		raw := "<table>" + body + "</table>"
		d, lines, _ := checkLegacyDocument(t, raw)
		n := len(lines)
		if n < 2 || lines[n-2] != "受雇 / 自雇" || !strings.Contains(lines[n-1], "30 天") {
			t.Fatal("表格列错位")
		}
		_, html, err := d.apply([]ce.Finding{{Line: n, Quote: "30 天", Fix: "20 天"}})
		if err != nil || html != strings.Replace(raw, "30 天", "20 天", 1) {
			t.Fatal("修改越过单元格边界", err)
		}
	}
	article := `<table><tr><td>计划</td><td>期限</td></tr><tr><td>甲</td><td>一年</td></tr></table>` +
		`<p>查询 555-012-3456</p><p><a href="https://example.org">https://example.org</a></p><p>文号 AB-2024-17</p>`
	_, lines, limits := checkLegacyDocument(t, article)
	if len(lines) != 7 || lines[0] != "计划" || lines[4] != hidden || lines[5] != "【网址已隐藏】" || lines[6] != hidden || len(limits) < 2 {
		t.Fatal("应仅跳过无法处理的段落")
	}
	for _, text := range []string{"555", "example", "AB-2024-17", "查询"} {
		if strings.Contains(strings.Join(limits, ""), text) {
			t.Fatal("限制说明泄露了原始资料")
		}
	}
}

func TestLegacyRichTextVisibility(t *testing.T) {
	raw := `<div class="legacy"><h4 id="anchor">标题</h4><p>查阅<a href="https://example.org">办法</a> &amp; <em>示例</em><br>下一行</p>
        <blockquote><span style="color:red; display:inline; opacity:1">摘要</span></blockquote><ol><li><p>清单</p></li><li>办理环节</li></ol>
        <iframe src="https://example.org">不外发</iframe><video controls>不外发</video><p>问：何时？</p><p>答：稍后。</p></div>`
	_, lines, _ := checkLegacyDocument(t, raw)
	if !slices.Equal(lines, []string{"标题", "查阅办法 & 示例", "下一行", "摘要", "清单", "办理环节", "问：何时？", "答：稍后。"}) {
		t.Fatal("富文本结构、实体或媒体处理错误")
	}
	for _, off := range []string{
		`<p hidden>不公开</p>`, `<span style="display: none !important">不公开</span>`,
		`<p style="opacity:0">不公开</p>`, `<span aria-hidden="true">不公开</span>`,
		`<section inert>不公开</section>`, `<script>不公开</script>`,
		`<table><tr><td hidden>不公开</td></tr></table>`,
		`<div hidden><div>不公开</div>不公开</div>`,
	} {
		_, lines, limits := checkLegacyDocument(t, "<p>前文</p>"+off+"<p>后文</p>")
		if len(limits) == 0 || !slices.Equal(lines, []string{"前文", "后文"}) {
			t.Fatal("需要隐藏指定内容并保留相邻段落")
		}
	}
}

func TestLegacyContactIsolation(t *testing.T) {
	body := `<p>提交期为 15 天，见 https://example.org/files/2026?lang=zh。申请费 30 万。</p>` +
		`<p>咨询电话：400-123-4567 / 138-0013-8000；电邮 user@example.org。</p>` +
		`<p>电话查询系统（852）1234 5678，办结后 30 天内取件。</p>` +
		`<p>致电<strong>400‑123‑4567</strong>，地址：示例市测试区中心大厦 12 楼 301。</p>` +
		`<p>https://www.example.org/查询/1234/</p>` +
		`<p>请见 www.example.org/faq/一般事项第2题。</p>` +
		`<p>查阅 https://example.org/guide,2026年标准为 30 万。</p>`
	d, lines, _ := checkLegacyDocument(t, body)
	want := []string{
		"提交期为 15 天，见 【网址已隐藏】。申请费 30 万。",
		"咨询电话：【联系方式已隐藏】 / 【联系方式已隐藏】；电邮 【联系方式已隐藏】。",
		"电话查询系统【联系方式已隐藏】，办结后 30 天内取件。",
		"致电【联系方式已隐藏】，地址：【联系方式已隐藏】。", "【网址已隐藏】", "请见 【网址已隐藏】一般事项第2题。", "查阅 【网址已隐藏】,2026年标准为 30 万。",
	}
	if !slices.Equal(lines, want) {
		t.Fatal("脱敏副本未正确区分政策数字与联系方式")
	}
	_, html, err := d.apply([]ce.Finding{{Line: 3, Quote: "30 天内取件", Fix: "20 天内取件"}})
	if err != nil || html != strings.Replace(body, "30 天内取件", "20 天内取件", 1) {
		t.Fatal("修改期限不得改变联系信息", err)
	}
	first := model.Page{ID: 9, PageType: "news", Title: "入学申请 www.example.org", Content: body}
	changed := first
	changed.Content = strings.Replace(first.Content, "4567", "4568", 1)
	if snapshot.Page(first) == snapshot.Page(changed) {
		t.Fatal("联系方式变动必须改变底稿版本")
	}
}

func TestLegacyUnsafeFragments(t *testing.T) {
	for _, fragment := range []string{
		"数量 555-012-3456", "文号 AB-2024-17", "估计 52\x1d54%", "申请人姓名：王某某",
		"电话 1380013\x1e8000", "sk\x1eabcdefghi", "https://example.org/52\x1e54%",
		"密钥：secretvalue", "https://example.org/?api_key=private123", "https://example.org/?name=某某",
		"已填写【网址已隐藏】", "有\ufffd效日期",
	} {
		_, safe, limits := checkLegacyDocument(t, "<p>其他公开政策</p><p>"+fragment+"</p>")
		if len(safe) != 2 || safe[1] != hidden || len(limits) == 0 || strings.Contains(strings.Join(limits, ""), fragment) {
			t.Fatal("未能隔离单个无法安全发送的段落")
		}
	}
	for n, fragment := range []string{
		"<p>sk-abc</p><p>defghijkl</p>", "<p>电话 138<strong>0013</strong></p><p>8000</p>",
		"<table><tr><td>1380013</td><td>8000</td></tr></table>",
	} {
		body := "<p>其他公开资料</p>" + fragment
		d, err := parse("办理要求", body)
		if err != nil {
			t.Fatal(err)
		}
		safe, limits, err := d.masked()
		if n == 0 {
			if err == nil {
				t.Fatal("跨段密钥不得外发")
			}
			continue
		}
		if err != nil || !slices.Equal(safe, []string{"办理要求", "其他公开资料", hidden, hidden}) || len(limits) == 0 {
			t.Errorf("拆开的电话应同时隐藏两段并保留其他政策，合成样本 %d", n)
		}
		if _, got, err := d.apply(nil); err != nil || got != body {
			t.Fatal("隐藏片段不得改动文章")
		}
	}
}

func TestLegacyPriceTableNextToDate(t *testing.T) {
	body := `<table><tr><td>申请费用</td><td>$123,456</td></tr><tr><td>2026-01-01 至 2026-12-31</td><td>$2,345</td></tr></table>`
	_, lines, limits := checkLegacyDocument(t, body)
	if len(limits) != 0 || !slices.Equal(lines, []string{"申请费用", "$123,456", "2026-01-01 至 2026-12-31", "$2,345"}) {
		t.Fatal("金额与下一行的日期不应拼成联系电话")
	}
}

// MYGO_REVIEW_FIXTURE 仅离线回放既有原稿的解析与脱敏，不访问数据库或模型，不输出正文。
func TestLegacyArticleFixture(t *testing.T) {
	src := os.Getenv("MYGO_REVIEW_FIXTURE")
	if src == "" {
		t.Skip("未提供本地样本")
	}
	file, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var sample struct {
		Pages []struct {
			ID                 uint64
			Title, Body, Scene string
		}
	}
	if err := json.NewDecoder(file).Decode(&sample); err != nil || len(sample.Pages) == 0 {
		t.Fatal("样本不可用", err)
	}
	seen := map[uint64]bool{}
	var parseErrors, blocked, damaged []uint64
	var skipped, tables, urls, contacts, accepted int
	for _, p := range sample.Pages {
		if p.ID == 0 || seen[p.ID] || p.Scene != "seo-page" && p.Scene != "seo-news" {
			t.Fatal("编号或类型异常", p.ID)
		}
		seen[p.ID] = true
		d, err := parse(p.Title, p.Body)
		if err != nil {
			parseErrors = append(parseErrors, p.ID)
			continue
		}
		safe, limits, err := d.masked()
		if err != nil {
			blocked = append(blocked, p.ID)
			continue
		}
		lines, html, err := d.apply(nil)
		if err != nil || !slices.Equal(lines, d.lines) || html != p.Body || len(safe) != len(lines) {
			t.Fatalf("空改动丢失底稿 #%d", p.ID)
		}
		accepted++
		if strings.Contains(strings.ToLower(p.Body), "<table") {
			tables++
		}
		if len(limits) != 0 {
			skipped++
		}
		joined := strings.Join(safe, "\n")
		if strings.Contains(joined, "【联系方式已隐藏】") {
			contacts++
		}
		if strings.Contains(joined, "【网址已隐藏】") {
			urls++
		}
		if strings.Contains(joined, "【字符损坏】") {
			damaged = append(damaged, p.ID)
		}
	}
	t.Logf("底稿 %d 可预检 %d 含表格 %d 有未发送内容 %d 网址脱敏 %d 联系方式脱敏 %d 损坏字符 %d", len(seen), accepted, tables, skipped, urls, contacts, len(damaged))
	t.Logf("结构或长度异常 %v 无法安全分离的稿件 %v", parseErrors, blocked)
	if accepted == 0 {
		t.Fatal("没有可预检的样本")
	}
}
