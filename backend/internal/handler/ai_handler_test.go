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
	// 用短时限复现默认写入超时，避免每次测试都等待模型响应上限。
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
		{`{"action":"disable"}`, &dto.AISettingsChange{}, true},
		{`{"action":"disable","token":"x"}`, &dto.AISettingsChange{}, false},
		{`{"version":1}`, &dto.AIConnection{}, false},
		{`{"reviewed":false,"REVIEWED":true}`, &dto.AISkillPublish{}, false},
		{`{"dependencies":{"writing-seo":1,"writing-seo":2}}`, &dto.AISkillPublish{}, false},
		{`{"dependencies":{"writing-seo":2},"test_ids":["one"]}`, &dto.AISkillPublish{}, true},
		{`{"token":null}`, &dto.AIConnection{}, false},
		{`{"provider":"openai","use_proxy":true}`, &dto.AIConnection{}, true},
		{`{"use_proxy":false,"action":"apply"}`, &dto.AISettingsChange{}, true},
		{`{"use_proxy":false,"action":"disable"}`, &dto.AISettingsChange{}, false},
		{`{"use_proxy":null}`, &dto.AIConnection{}, false},
		{`{"use_proxy":true,"use_proxy":false}`, &dto.AIConnection{}, false},
		{`{"proxy_url":"http://example.org"}`, &dto.AIConnection{}, false},
		{`{"sub2api_internal_base_url":"http://10.0.0.1/v1"}`, &dto.AIConnection{}, false},
		{`{"model_settings_version":1}`, &dto.AIWritingTrial{}, false},
		{`{"subject":"主题","id":5}`, &seo.Input{}, false},
		{`{"subject":"主题","page_type":"news"}`, &seo.Input{}, true},
		{`{"category_id":1,"context_revision":"v1"}`, &dto.WritingInput{}, true},
		{`{"seo":{"body":"原文"}}`, &dto.WritingInput{}, true},
		{`{"project_ids":[1]}`, &dto.WritingInput{}, false},
		{`{"brief":"材料"}`, &dto.WritingInput{}, false},
		{`{"sample":{"category_id":1}}`, &dto.AIWritingTrial{}, false},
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

func TestAISkillDraftSize(t *testing.T) {
	for _, tc := range []struct {
		text   string
		status int
	}{
		{strings.Repeat("核对本页材料。", 4000) + "末条要求", http.StatusOK},
		{strings.Repeat("x", 1<<20), http.StatusRequestEntityTooLarge},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		body := `{"action":"save","active_version":1,"draft_revision":0,"rules":{"markdown":"` + tc.text + `"}}`
		c.Request = httptest.NewRequest("PUT", "/", strings.NewReader(body))
		var req dto.AIDraftRequest
		ok := aiRead(c, &req, "active_version", "draft_revision", "action")
		if w.Code != tc.status || ok != (tc.status == http.StatusOK) {
			t.Fatalf("技能草稿请求大小 %d，响应 %d", len(body), w.Code)
		}
		if ok && (req.Rules == nil || req.Rules.Markdown != tc.text) {
			t.Fatal("长文档被截断")
		}
	}
}

// 政策纠错由服务端准备材料，客户端不能替换标题、正文或提交外部结果。
func TestCorrectionRequest(t *testing.T) {
	h := &Handler{}

	// input 是发起纠错所需的请求号和底稿版本。
	const input = `"client_request_id":"test","base_revision":"base"`
	// reject 检查请求会在调用业务服务前被拒绝。
	reject := func(handle gin.HandlerFunc, body string) {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{
			Key:   "id",
			Value: "1",
		}}
		c.Set("permissions", []string{"pages:read", "pages:write", "ai:seo", "ai:body"})
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(body))
		handle(c)
		if w.Code != http.StatusBadRequest {
			t.Errorf("政策纠错参数 %s 应返回 400，实际 %d", body, w.Code)
		}
	}
	// 纠错技能测试只接受引用，拒绝额外正文、建议、引文和发布凭证。
	for _, field := range []string{"lines", "content", "findings", "sources", "test_ids"} {
		reject(h.TestPolicySkill, `{"client_request_id":"test","active_version":1,"draft_revision":2,"mode":"draft","task_id":3,"`+field+`":[]}`)
	}
	reject(h.StartCorrection, `{"base_revision":"test"}`)
	reject(h.StartCorrection, `{`+input+`,"title":"另一个标题"}`)
	reject(h.StartCorrection, `{`+input+`,"content":"另一篇文章"}`)
	reject(h.StartCorrection, `{`+input+`,"project_ids":[1]}`)
	for _, action := range []gin.HandlerFunc{h.CorrectionDraft, h.CorrectionSave} {
		reject(action, `{"base_revision":"base"}`)
		reject(action, `{"finding_ids":[1]}`)
		reject(action, `{"base_revision":"base","finding_ids":[1],"content":"外部内容"}`)
		reject(action, `{"base_revision":"base","finding_ids":[1],"status":"published"}`)
		reject(action, `{"base_revision":"base","finding_ids":[1],"finding_ids":[2]}`)
	}
}

func TestWritingEditorOptionalPermissions(t *testing.T) {
	h := &Handler{}
	for _, extra := range []string{`"category_id":1,"context_revision":"demo"`, `"page_id":42,"base_revision":"demo"`} {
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

// TestAIReplyPageInput 验证 SEO 采用保存和普通页面编辑返回相同的输入错误。
func TestAIReplyPageInput(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	err := fmt.Errorf("%w，缺少底稿版本，请刷新页面后重新编辑", page.ErrPageInput)
	aiReply(c, nil, err)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), err.Error()) {
		t.Fatalf("页面错误未返回给编辑器 %d %s", w.Code, w.Body.String())
	}
}
