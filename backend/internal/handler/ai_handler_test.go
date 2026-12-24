package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"

	"mygo-immigration/backend/internal/service/page"
)

func TestAIWriteDeadline(t *testing.T) {
	// A short server default reproduces the old connection cutoff without
	// making every test run wait 15 seconds for a model response.
	router := gin.New()
	router.POST("/model", func(c *gin.Context) {
		extendAIWriteDeadline(c)
		time.Sleep(200 * time.Millisecond)
		c.String(http.StatusGatewayTimeout, "timeout")
	})
	server := httptest.NewUnstartedServer(router)
	server.Config.WriteTimeout = 100 * time.Millisecond
	server.Start()
	defer server.Close()
	res, err := server.Client().Post(server.URL+"/model", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("expected a complete 504 response, got %d", res.StatusCode)
	}
}

func TestPolicyKnowledgeMaintenanceFields(t *testing.T) {
	body, err := json.Marshal(dto.PolicyKnowledgeItem{Paused: true})
	if err != nil {
		t.Fatal(err)
	}
	var item map[string]any
	if err := json.Unmarshal(body, &item); err != nil {
		t.Fatal(err)
	}
	if _, exists := item["auto_until"]; exists || item["paused"] != true {
		t.Fatalf("知识库维护字段不符合契约 %s", body)
	}
}

func TestAIBinding(t *testing.T) {
	for _, tc := range []struct {
		body string
		out  any
		ok   bool
	}{
		{`{"action":"disable","version":1}`, &dto.AISettingsChange{}, true},
		{`{"action":"disable","version":1,"token":"x"}`, &dto.AISettingsChange{}, false},
		{`{"version":1,"version":2}`, &dto.AIConnection{}, false},
		{`{"reviewed":false,"REVIEWED":true}`, &dto.AISkillPublish{}, false},
		{`{"dependencies":{"seo-page":1,"seo-page":2}}`, &dto.AISkillPublish{}, false},
		{`{"dependencies":{"seo-page":1},"test_ids":["one"]}`, &dto.AISkillPublish{}, true},
		{`{"version":1,"token":null}`, &dto.AIConnection{}, false},
		{`{"version":1,"provider":"openai","use_proxy":true}`, &dto.AIConnection{}, true},
		{`{"version":1,"use_proxy":false,"action":"apply"}`, &dto.AISettingsChange{}, true},
		{`{"version":1,"use_proxy":false,"action":"disable"}`, &dto.AISettingsChange{}, false},
		{`{"version":1,"use_proxy":null}`, &dto.AIConnection{}, false},
		{`{"version":1,"use_proxy":true,"use_proxy":false}`, &dto.AIConnection{}, false},
		{`{"version":1,"proxy_url":"http://example.org"}`, &dto.AIConnection{}, false},
		{`{"version":1,"sub2api_internal_base_url":"http://10.0.0.1/v1"}`, &dto.AIConnection{}, false},
		{`{"subject":"主题","id":5}`, &seo.Input{}, false},
		{`{"subject":"主题","page_type":"news"}`, &seo.Input{}, true},
		{`{"category_id":1,"context_revision":"v1"}`, &dto.WritingInput{}, true},
		{`{"source_review":{"task_id":"demo","revision":"1"}}`, &dto.WritingInput{}, true},
		{`{"source_review":{"task_id":"demo","revision":"1","issues":["绕过审核"]}}`, &dto.WritingInput{}, false},
		{`{"source_review":{"task_id":"demo","revision":"1","revision":"2"}}`, &dto.WritingInput{}, false},
		{`{"source_review":null}`, &dto.WritingInput{}, false},
		{`{"policy_context":{"checks":[{"conclusion":"示例"}]}}`, &dto.WritingInput{}, false},
		{`{"scene":"seo-page","blocks":[{"id":"B1","kind":"paragraph","text":"检查","read_only":false}],"subject":"示例"}`, &dto.WritingInput{}, true},
		{`{"blocks":[{"id":"B1","id":"B2"}]}`, &dto.WritingInput{}, false},
		{`{"blocks":[{"id":"B1","Text":"覆盖"}]}`, &dto.WritingInput{}, false},
		{`{"blocks":[{"id":"B1","html":"x"}]}`, &dto.WritingInput{}, false},
		{`{"blocks":[{"id":"B1","heading":null}]}`, &dto.WritingInput{}, false},
		{`{"sample":{"category_id":1}}`, &struct {
			Sample seo.Input `json:"sample"`
		}{}, false},
		{`{"rules":{"steps":"x","model":"override"}}`, &dto.AIDraftRequest{}, false},
		{`{"reviewed":true,"items":[{"policy_id":1,"version":1,"revision":1,"token":"token"}]}`, &dto.PolicyVerifyInput{}, true},
		{`{"reviewed":true,"items":[{"policy_id":1,"version":1,"revision":1,"token":"token"}],"allow_auto":true}`, &dto.PolicyVerifyInput{}, false},
		{`{"subject":"hello"}{}`, &seo.Input{}, false},
		{`{"subject":"` + strings.Repeat("x", 65536) + `"}`, &seo.Input{}, false},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		if ok := aiRead(c, tc.out); ok != tc.ok || (!ok && w.Code != 400) {
			t.Errorf("unexpected binding for %T", tc.out)
		}
	}
}

// 原文审核由服务端准备材料，客户端不能替换标题、正文或冒用通过结果。
func TestOriginalReviewRequest(t *testing.T) {
	h := &Handler{}
	const input = `"client_request_id":"test","base_revision":"base"`
	for _, tc := range []struct {
		body   string
		record bool
		status int
	}{
		{`{"client_request_id":"test"}`, false, 400},
		{`{` + input + `,"blocks":[]}`, false, 400},
		{`{` + input + `,"subject":"另一个标题"}`, false, 400},
		{`{` + input + `,"content":"另一篇文章"}`, false, 400},
		{`{` + input + `,"project_ids":[1]}`, false, 403},
		{`{"revision":"1","body_approved":true}`, true, 400},
		{`{"revision":"1","page_id":2}`, true, 400},
		{`{"revision":"01"}`, true, 400},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: "1"}}
		c.Set("permissions", []string{"pages:read", "pages:write", "ai:seo", "ai:body"})
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		if tc.record {
			h.RecordOriginalReview(c)
		} else {
			h.StartOriginalReview(c)
		}
		if w.Code != tc.status {
			t.Errorf("原文审核参数 %s 应返回 %d，实际 %d", tc.body, tc.status, w.Code)
		}
	}
}

func TestWritingEditorOptionalPermissions(t *testing.T) {
	h := &Handler{}
	for _, extra := range []string{`"project_ids":[1]`, `"category_id":1,"context_revision":"demo"`, `"page_id":42,"base_revision":"demo"`} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("permissions", []string{"ai:seo", "projects:write", "pages:write"})
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(`{"client_request_id":"test","mode":"seo","subject":"测试","scene":"seo-page","budget":1,`+extra+"}"))
		h.StartWriting(c)
		if w.Code != http.StatusForbidden || !c.IsAborted() {
			t.Errorf("expected denied before query, got %d", w.Code)
		}
	}
}

// TestAIReplyPageInput 验证写作保存和普通页面编辑返回相同的输入错误。
func TestAIReplyPageInput(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	err := fmt.Errorf("%w，缺少底稿版本，请刷新页面后重新编辑", page.ErrPageInput)
	aiReply(c, nil, err)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), err.Error()) {
		t.Fatalf("页面错误未返回给编辑器 %d %s", w.Code, w.Body.String())
	}
}
