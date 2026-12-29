package handler

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// PUT 整体替换配置，不能将漏传的开关、额度或白名单当作主动清空。
func TestPolicySettingsRequiresAllFields(t *testing.T) {
	fields := map[string]any{
		"revision":          0,
		"source_urls":       []string{},
		"source_prefixes":   []string{},
		"monitor_enabled":   false,
		"auto_review":       false,
		"model_daily_limit": 0,
	}
	check := func(field string, body map[string]any) {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/", bytes.NewReader(b))
		(&Handler{}).SavePolicySettings(c)
		if w.Code != 400 {
			t.Errorf("配置字段 %s 未被拒绝，状态码 %d", field, w.Code)
		}
	}
	for key := range fields {
		body := maps.Clone(fields)
		delete(body, key)
		check(key, body)
	}
	fields["updated_by"] = 2
	check("updated_by", fields)
}
