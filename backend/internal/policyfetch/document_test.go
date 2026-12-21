package policyfetch

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestRejectShell(t *testing.T) {
	for _, s := range []string{
		"<form><label>姓名</label><input value='名字'><button>查询</button></form>",
		"<main><form><input type=password>账号登录验证</form></main>",
		"<h1>Loading...</h1>",
		"<title>Maintenance</title><p>Temporary maintenance. Come back tomorrow.</p>",
		"<title>登录 - 申请系统</title><p>请提供身份</p>",
		"<meta http-equiv='refresh' content='0;url=https://www.gov.hk/'><p>稍后</p>",
		"<main>To use this website please enable JavaScript.</main>",
		"<p style='visibility:hidden'>不要采集</p><div aria-hidden=true>不要采集</div>",
		"<iframe src='x'>Stream</iframe><script>document.write('text')</script>",
	} {
		d, e := Parse(t.Context(), "", "text/html", []byte(s))
		if e == nil || d.Text != "" || len(d.Links) > 0 {
			t.Errorf("接纳了空壳或受限页 %s", s)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, e := Fetch(ctx, "https://www.gov.hk/", nil); e == nil || !strings.Contains(Failure(e), "取消") {
		t.Fatal(e)
	}
}

func TestDirectoryOverflow(t *testing.T) {
	var html strings.Builder
	for i := range MaxDirectoryLinks + 10 {
		fmt.Fprintf(&html, "<a href='/notices/%d'>公告 %d</a>", i, i)
	}
	d, err := Parse(t.Context(), "https://www.gov.hk/notices/", "text/html", []byte(html.String()))
	if err != nil || len(d.Links) != MaxDirectoryLinks+1 || Failure(DirectoryOverflow) != "栏目链接超过 500 条，请选取更具体的栏目" {
		t.Fatal(len(d.Links), err)
	}
}

func TestPDFValidation(t *testing.T) {
	for _, input := range []string{"<html>Fake PDF</html>", "%PDF-1.6\ntruncated"} {
		if _, e := Parse(t.Context(), "", "application/pdf", []byte(input)); e != invalidPDF {
			t.Fatal("错误接受假 PDF", e)
		}
	}
	for _, input := range []string{"\f\f", "1\n\f2\n\f", "Policy handbook incomplete", "Official digital publication 1\fOfficial digital publication 2\fOfficial digital publication 3\nPrinted electronically\f"} {
		if _, e := pdfText(input); e == nil {
			t.Fatal("错误接受无内容、缺失页分隔或仅页码 PDF")
		}
	}
	d, err := pdfText("第一条规则中详细描述各项申请需求与所需的纸质证明文件。\n\f\f第三条说明。\f")
	if err != nil || len(d.Pages) != 3 || d.Pages[1] != "" || !strings.Contains(d.Text, "【第 3 页】\n第三条说明。") {
		t.Fatal(d, err)
	}
	var b pdfBuffer
	if _, err := b.Write(make([]byte, TextBytes+1)); err != tooLarge || !b.overflow {
		t.Fatal("未限制解析输出")
	}
}

func TestPDFToText(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("本机没有 pdftotext，请在安装 Poppler 的环境复测")
	}
	// 一页纯文本 PDF，交叉引用偏移由实际字节数生成。
	page := "BT /F1 12 Tf 40 740 Td (Government policy notice for official publication) Tj ET\n"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(page), page),
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for _, n := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", start)
	d, err := Parse(t.Context(), "", "application/pdf", []byte(b.String()))
	if err != nil || len(d.Pages) != 1 || d.Text != "【第 1 页】\nGovernment policy notice for official publication" {
		t.Fatal(d, err)
	}
}
