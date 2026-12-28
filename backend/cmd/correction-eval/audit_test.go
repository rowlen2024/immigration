//go:build correction_eval

package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
)

func TestStagedCopy(t *testing.T) {
	raw := []string{"政策适用期为2026年。咨询电话 400-000-0000", "�正文", "续签约 30\x1e40%"}
	s := sample{Title: "测试", Lines: raw}
	if err := s.prepare(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.Lines[0], "2026年") || !strings.Contains(s.Lines[0], "【联系方式已隐藏】") ||
		strings.Contains(s.Lines[0], "400-") || !strings.Contains(raw[0], "400-") {
		t.Fatal("未隔离脱敏与原文")
	}
	for _, v := range s.Lines[1:] {
		if !strings.Contains(v, "【字符损坏】") {
			t.Fatal("不可猜测损坏字符的原意")
		}
	}
	for _, text := range []string{"【联系方式已隐藏】", "授权码=示例凭据", "<img src=x>"} {
		x := sample{Title: "测试", Lines: []string{text}}
		if x.prepare() == nil {
			t.Fatal("接受了不安全输入")
		}
	}
}

func TestStagedMaterialBinding(t *testing.T) {
	s := sample{Created: "2026-02-22", Updated: "2026-02-22", SHA: "v1"}
	if s.validateStep("discover") != nil || s.validateStep("deepen") == nil {
		t.Fatal("未按步骤分离输入")
	}
	s.Packet = json.RawMessage(`{"sha":"v2","items":[{}]}`)
	if s.validateStep("discover") == nil || s.validateStep("verify") == nil {
		t.Fatal("首轮包含提示或复核了过期底稿")
	}
	s.Packet = json.RawMessage(`{"sha":"v1","items":[]}`)
	if s.validateStep("deepen") != nil || s.validateStep("verify") == nil {
		t.Fatal("空候选不能提交终审")
	}
	s.Packet = json.RawMessage(`{"sha":"v1","items":[{}]}`)
	if s.validateStep("verify") != nil {
		t.Fatal("复核材料无效")
	}
}

func TestDirectMaterialBinding(t *testing.T) {
	s := sample{Created: "2026-02-22", Updated: "2026-02-22", SHA: "v1"}
	if s.validateStep("direct") != nil || s.validateStep("edit") == nil {
		t.Fatal("直接纠错不得接收旧答案，校稿必须有初稿")
	}
	s.Packet = json.RawMessage(`{"sha":"v1","items":[{"id":1}]}`)
	if s.validateStep("direct") == nil || s.validateStep("edit") != nil {
		t.Fatal("初稿未隔离")
	}
	s.SHA = "v2"
	if s.validateStep("edit") == nil {
		t.Fatal("校稿底稿已过期")
	}
}

func TestEditCopyRedactsDraft(t *testing.T) {
	data, err := editCopy(json.RawMessage(`{"sha":"v1","draft":{"1":"咨询 400-000-0000","2":"授权码=示例凭据"}}`))
	if err != nil || !strings.Contains(data.Draft["1"], "【联系方式已隐藏】") || len(data.Draft) != 1 {
		t.Fatal("校稿副本必须再次脱敏")
	}
}

func TestVerifyPublishedCopy(t *testing.T) {
	p := model.Page{Title: "旅行政策", Content: "<p>原文 <b>第一段</b></p><p>第二段</p>"}
	s := sample{Title: p.Title, SHA: fmt.Sprintf("%x", sha256.Sum256([]byte(p.Content))), Lines: []string{"原文第一段", "第二段"}}
	if err := s.verify(p); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []sample{
		{Title: p.Title, SHA: s.SHA, Lines: []string{"原文第一段"}},
		{Title: "其他标题", SHA: s.SHA, Lines: s.Lines},
		{Title: p.Title, SHA: "invalid", Lines: s.Lines},
		{Title: p.Title, SHA: s.SHA, Lines: []string{"第二段", "原文第一段"}},
	} {
		if bad.verify(p) == nil {
			t.Fatal("未拒绝与底稿不符的输入")
		}
	}
}

func TestDecodeResearch(t *testing.T) {
	if (action{Type: "search"}).usable() || (action{Type: "open_page"}).usable() || (action{}).usable() {
		t.Fatal("空工具调用不能算完成联网")
	}
	a, err := decode([]byte(`{"model":"example","status":"completed","output":[{"type":"web_search_call","status":"failed","action":{"type":"search"}},{"type":"web_search_call","status":"completed","action":{"type":"search","sources":[{"url":"https://www.un.org/"}]}},{"type":"web_search_call","status":"completed","action":{"type":"open_page","url":"https://www.un.org/"}},{"type":"message","content":[{"type":"output_text","text":"{}","annotations":[{"url":"https://www.un.org/"}]}]}],"usage":{"total_tokens":42}}`))
	if err != nil || a.Tokens != 42 || a.Text != "{}" || len(a.Tools) != 2 || len(a.Tools[0].Sources) != 1 || len(a.Refs) != 1 {
		t.Fatalf("解析失败 %v", err)
	}
	if _, err := decode([]byte(`{"output":[]}`)); err == nil {
		t.Fatal("接受了空响应")
	}
}

func TestDecisions(t *testing.T) {
	if !completeDecisions(`{"decisions":[{"id":2,"keep":false},{"id":1,"keep":true}]}`, 2) {
		t.Fatal("应接受乱序复核")
	}
	for _, v := range []string{`{}`, `{"decisions":[{"id":1,"keep":true},{"id":1,"keep":false}]}`, `{"decisions":[{"id":1},{"id":2,"keep":true}]}`} {
		if completeDecisions(v, 2) {
			t.Fatal("未拒绝重复或缺失决定")
		}
	}
}
