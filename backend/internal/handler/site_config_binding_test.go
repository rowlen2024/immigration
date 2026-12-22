package handler

import (
	"net/http/httptest"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// TestSiteTrackingIDs 验证统计标识可以独立留空，不接受脚本、网址或带空格的标识。
func TestSiteTrackingIDs(t *testing.T) {
	for _, sample := range []struct {
		// google 是提交的 GA4 衡量标识。
		google string
		// baidu 是提交的百度站点标识。
		baidu string
		// valid 表示两个标识是否都符合输入约定。
		valid bool
	}{
		{
			valid: true,
		},
		{
			google: "G-012xyZ",
			baidu:  "023aBc",
			valid:  true,
		},
		{
			google: "G-",
		},
		{
			google: " G-123",
		},
		{
			google: "https://example.com",
		},
		{
			baidu: "123 ",
		},
		{
			baidu: "<script>",
		},
	} {
		values := service.SiteConfig{
			PublicSiteConfig: dto.PublicSiteConfig{
				GATrackingID:  sample.google,
				BaiduTongjiID: sample.baidu,
			},
		}
		if err := validateSiteValues(&values); (err == nil) != sample.valid {
			t.Fatalf("统计标识 %q 和 %q 校验结果错误，%v", sample.google, sample.baidu, err)
		}
	}
}

// TestSiteConfigNotificationEmailBinding 验证设置入口接受空值和合法邮箱，拒绝非法原始输入。
func TestSiteConfigNotificationEmailBinding(t *testing.T) {
	tests := []struct {
		// email 是提交给网站设置入口的原始邮箱值。
		email string
		// valid 表示该值是否符合设置接口契约。
		valid bool
	}{
		{
			email: "",
			valid: true,
		},
		{
			email: "Ops.Team+leads@example.com",
			valid: true,
		},
		{
			email: "not-an-email",
			valid: false,
		},
		{
			email: " operations@example.com",
			valid: false,
		},
		{
			email: "operations@example.com ",
			valid: false,
		},
		{
			email: "operations@example.com\r\nBcc: other@example.com",
			valid: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = makePostRequest("/api/v1/admin/site-config", map[string]string{
				"notification_email": tt.email,
			})
			var cfg service.SiteConfig
			err := c.ShouldBindJSON(&cfg)
			if (err == nil) != tt.valid {
				t.Fatalf("邮箱绑定结果不符合契约：%q，%v", tt.email, err)
			}
			if cfg.NotificationEmail != tt.email {
				t.Fatalf("入口不应规范化原始邮箱：%q", cfg.NotificationEmail)
			}
		})
	}
}
