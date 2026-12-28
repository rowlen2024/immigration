package correctionengine

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"
)

// 仅在部署验收时显式运行。使用服务端实际页面传输和 PDF 解析器，无模型调用、数据库连接或凭据。
func TestOfficialRead(t *testing.T) {
	if os.Getenv("CHECK_CORRECTION_SOURCES") != "1" {
		t.Skip("未启用官网连通性检查")
	}
	for _, v := range []struct {
		target, quote string
		page          int
	}{
		{"https://www.info.gov.hk/gia/general/202603/02/P2026022700713p.htm", "所有申請預計將為香港帶來約950億港元的投資金額", 0},
		{"https://www.immd.gov.hk/hks/services/visas/TTPS.html", "每位申请人根据高才通计划只可获批此项「初次逗留安排」一次。", 0},
		{"https://www.newcies.gov.hk/media/jvkfl4uq/scheme-rule-en.pdf", "within 14 calendar days after the date of notification", 19},
	} {
		u, _ := url.Parse(v.target)
		t.Run(u.Host, func(t *testing.T) {
			t.Parallel()
			timeout := 10 * time.Second
			if v.page > 0 {
				timeout = 17 * time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), timeout)
			defer cancel()
			doc, err := fetch(ctx, v.target)
			if err != nil {
				t.Fatal(err)
			}
			src, ok := evidence(doc, v.target, v.quote)
			if !ok || src.Page != v.page {
				t.Fatalf("无法定位短引。正文 %d 字节，PDF 共 %d 页，匹配页 %d", len(doc.Text), len(doc.Pages), src.Page)
			}
			t.Logf("已定位短引。正文 %d 字节，PDF 共 %d 页，匹配页 %d", len(doc.Text), len(doc.Pages), src.Page)
		})
	}
}
