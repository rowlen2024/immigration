package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// The preview can only see explicitly submitted plain-text blocks. Failing
// decoding here must never reach lookup, business material or model services.
func TestV14FactRequestWhitelist(t *testing.T) {
	const fields = `"page_type":"default","subject":"香港进修","blocks":[{"id":"B1","kind":"paragraph","heading":"","text":"受养人可以工作吗？"}]`
	const valid = fields + `,"partial":false`
	h := &Handler{}
	for name, body := range map[string]string{
		"missing partial":   fields,
		"lookup":            valid + `,"page_id":1`,
		"raw document":      valid + `,"html":"<div>正文</div>"`,
		"wrong scene":       valid + `,"scene":"seo-category"`,
		"legacy context":    valid + `,"policy_context":{}`,
		"review context":    valid + `,"review_revision":"token"`,
		"forged evidence":   valid + `,"hints":[{"fact_ref":"B1.S1.F1","evidence_ids":["K1V1"]}]`,
		"forged conclusion": valid + `,"hints":[{"fact_ref":"B1.S1.F1","conclusion":"可就业"}]`,
		"duplicate field":   valid + `,"hints":[{"fact_ref":"B1.S1.F1","topic":"就业","topic":"父母"}]`,
		"null field":        valid + `,"hints":[null]`,
		"body limit":        valid + `,"hints":[]` + strings.Repeat(" ", 64<<10),
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/admin/pages/fact-matches", strings.NewReader("{"+body+"}"))
			h.FactMatches(c)
			if w.Code != http.StatusBadRequest {
				t.Errorf("got %d", w.Code)
			}
		})
	}
}
