package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPolicyDiagnosisRejectsAmbiguousRequests(t *testing.T) {
	h := &Handler{}
	router := gin.New()
	router.GET("/policies", h.Policies)
	router.GET("/policies/:id/diagnosis", h.PolicyDiagnosis)
	router.POST("/sources/:id/reanalyze", h.ReanalyzePolicySource)
	router.POST("/knowledge/:id/retry", h.RetryPolicy)
	router.POST("/knowledge/:id/confirm", h.ConfirmPolicy)
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/policies?source_id=0", ""},
		{"GET", "/policies?source_id=-1", ""},
		{"GET", "/policies?source_id=1&source_id=2", ""},
		{"GET", "/policies/0/diagnosis", ""},
		{"POST", "/sources/2/reanalyze", `{"revision":1,"enabled":true}`},
		{"POST", "/knowledge/3/retry", `{"version":1,"revision":2,"paused":false}`},
		{"POST", "/knowledge/3/confirm", `{"version":1,"revision":2,"reviewed":true,"reason":"已看原文"}`},
		{"POST", "/knowledge/3/confirm", `{"version":1,"revision":2,"token":"x","reviewed":true,"reviewed":false,"reason":"已看原文"}`},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != 400 {
			t.Fatalf("%s: %d", tc.path, w.Code)
		}
	}
}
