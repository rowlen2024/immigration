package handler

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFactEditorsRejectMixedAndUnauthorisedInput(t *testing.T) {
	h := &Handler{}
	const body = `{"page_type":"news","subject":"主题","blocks":[],"partial":false,`
	for _, tc := range []struct {
		call    gin.HandlerFunc
		payload string
		code    int
	}{
		{h.FactMatches, body + `"policy_id":8}`, 400},
		{h.FactMatches, body + `"review_mode":""}`, 400},
		{h.FactMatches, body + `"review_mode":"legacy"}`, 400},
		{h.FactMatches, body + `"table_layouts":[]}`, 400},
		{h.FactMatches, body + `"review_mode":"guided","review_mode":"guided"}`, 400},
		{h.FactMatches, body + `"review_mode":"guided","table_layouts":[{"rows":["B1"]}]}`, 400},
		{h.FactMatches, body + `"review_mode":"guided","table_layouts":[{"row_block_ids":[null]}]}`, 400},
		{h.FactMatches, body + `"review_mode":"clause","actor":{"target":"applicant"}}`, 400},
		{h.FactMatches, body + `"review_mode":"clause","span":{"start_utf16":0,"end_utf16":1}}`, 400},
		{h.FactMatches, body + `"review_mode":"clause","review_mode":"guided"}`, 400},
		{h.FactMatches, body + `"hints":[{"conclusion":"client"}]}`, 400},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("permissions", []string{"pages:write", "ai:seo"})
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(tc.payload))
		tc.call(c)
		if w.Code != tc.code {
			t.Fatalf("%s: %v", tc.payload, w.Code)
		}
	}
}
