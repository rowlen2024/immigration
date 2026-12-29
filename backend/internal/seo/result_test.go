package seo

import (
	"encoding/json"
	"strings"
	"testing"
)

func modelAnswer(title, description string, quotes ...string) string {
	refs := []Basis{}
	for _, quote := range quotes {
		refs = append(refs, Basis{
			Source: "body",
			Quote:  quote,
		})
	}
	raw, _ := json.Marshal(map[string]any{
		"status": "suggested", "reason": "说明文中可核对的内容。", "focus": "读者需要核对什么？",
		"suggestion": Suggestion{title, description}, "basis": refs, "warnings": []string{},
	})
	return string(raw)
}

func expectStatus(t *testing.T, in Input, raw, status string) Result {
	t.Helper()
	r, err := Parse(in, raw)
	if err != nil || r.Status != status {
		t.Fatalf("want %s, got %+v, %v", status, r, err)
	}
	if status == "suggested" {
		if r.Suggestion == nil || r.Apply == nil || !r.Apply.Both.Allowed {
			t.Fatal("invalid application permissions")
		}
		var model struct{ Suggestion Suggestion }
		if err := json.Unmarshal([]byte(raw), &model); err != nil || *r.Suggestion != model.Suggestion {
			t.Fatalf("候选文案被改写: %+v", r.Suggestion)
		}
		for _, issue := range r.Issues {
			if issue.Blocking {
				t.Fatalf("事实提示阻断了人工选择: %+v", issue)
			}
		}
	} else if r.Suggestion != nil || r.Apply != nil {
		t.Fatal("non-suggestion exposed model draft or application controls")
	}
	if r.Basis == nil || r.Warnings == nil {
		t.Fatal("expected stable JSON arrays")
	}
	return r
}

func TestParseRejectsInvalidModelData(t *testing.T) {
	in := Input{
		PageType: "default",
		Body:     "核对工作证明。",
	}
	raw := modelAnswer("申请材料", "核对工作证明。", "工作证明")
	expectStatus(t, in, raw, "suggested")
	for _, invalid := range []string{
		"", "null", "{}", "[]", raw + raw, raw + "...", raw[:len(raw)-1],
		strings.Replace(raw, `"suggested"`, `"published"`, 1),
		strings.Replace(raw, `"suggested"`, `"keep"`, 1),
		strings.Replace(raw, `"source":"body"`, `"source":"external"`, 1),
		strings.Replace(raw, `"warnings":[]`, `"warnings":null`, 1),
		strings.Replace(raw, `"basis":`, `"request_id":"spoof","basis":`, 1),
		strings.Replace(raw, `"title":`, `"Title":`, 1),
		strings.Replace(raw, `"title":`, `"title":"a","title":`, 1),
		strings.Replace(raw, `"title":`, `"apply":{},"title":`, 1),
		strings.Replace(raw, `"quote":`, `"extra":true,"quote":`, 1),
		modelAnswer("错误", "<b>正文</b>", "核对"),
		modelAnswer(strings.Repeat("字", 129), "说明", "核对"),
		modelAnswer("标题", strings.Repeat("字", 513), "核对"),
		modelAnswer("标题", "联系 user@example.com", "核对"),
		strings.Replace(raw, "说明文中可核对的内容。", "微信：abc12345", 1),
	} {
		if r, err := Parse(in, invalid); err == nil || r.Suggestion != nil {
			t.Fatalf("accepted invalid model data: %.120s", invalid)
		}
	}
	for _, status := range []string{"keep", "needs_input", "needs_review"} {
		expectStatus(t, in, `{"status":"`+status+`","reason":"核实原稿","focus":"","basis":[],"warnings":[]}`, status)
	}
	mixed := modelAnswer("标题", "描述", "伪造引用", "工作证明")
	result := expectStatus(t, in, mixed, "suggested")
	if len(result.Basis) != 1 || result.Basis[0].Quote != "工作证明" || len(result.Issues) != 1 {
		t.Fatalf("未剔除无效引文或丢弃了后续有效引文: %+v", result)
	}
	if _, err := Parse(in, modelAnswer("标题", "描述", "伪造引用", "联系 user@example.com")); err == nil {
		t.Fatal("无效引文之后仍须校验敏感内容")
	}
	expectStatus(t, in, modelAnswer("标题", "描述"), "suggested")
	expectStatus(t, in, strings.Replace(raw, "suggested", "needs_review", 1), "suggested")
}

// TestBodyBasisUsesOnlyCurrentInput 验证引文必须出现在本次提交的正文中。
func TestBodyBasisUsesOnlyCurrentInput(t *testing.T) {
	const quote = "预约时请核对姓名和证件号码"
	in := Input{
		PageType: "default",
		Subject:  "青溪展馆预约",
		Body:     "展馆通过线上系统受理预约。",
	}
	answer := modelAnswer("青溪展馆预约须知", quote+"。", quote)
	_, original := Prompt(in, "seo-page", Rules{}, Rules{})
	if got := expectStatus(t, in, answer, "suggested"); len(got.Basis) != 0 {
		t.Fatal("不得把缺失的原句展示为依据")
	}
	in.Body += "\n" + quote + "。"
	_, updated := Prompt(in, "seo-page", Rules{}, Rules{})
	if strings.Contains(original, quote) || !strings.Contains(updated, quote) {
		t.Fatal("试跑材料未随本次正文更新")
	}
	if got := expectStatus(t, in, answer, "suggested"); len(got.Basis) != 1 {
		t.Fatal("未展示当前原文引文")
	}
}

func TestParseReferenceAndFallback(t *testing.T) {
	in := Input{
		PageType:    "default",
		Subject:     "海岬计划办事指南",
		Title:       "海岬计划",
		Description: "了解更多。",
		Body:        "首次申请的费用与材料请参阅另一篇文章。\n本文仅介绍受雇人员续签时，如何核对在职证明和工资记录上的姓名及起止日期。",
	}
	raw := modelAnswer("海岬计划续签指南", "核对在职证明和工资记录上的姓名及起止日期。", "核对在职证明和工资记录")
	tagged := strings.Replace(raw, `"quote":`, `"segment":"E2","supports":"核对在职证明","quote":`, 1)
	r := expectStatus(t, in, tagged, "suggested")
	data, _ := json.Marshal(r)
	if strings.Contains(string(data), "segment") || strings.Contains(string(data), "supports") {
		t.Fatal("exposed hidden model fields")
	}
	if got := expectStatus(t, in, strings.Replace(tagged, "E2", "E1", 1), "suggested"); len(got.Basis) != 0 {
		t.Fatal("段号不匹配的引文不得展示")
	}
	in.Title, in.Description = "", ""
	r = expectStatus(t, in, raw, "suggested")
	if !r.Apply.Title.Allowed || !r.Apply.Description.Allowed {
		t.Fatal("空字段也应允许单独采用", r.Apply)
	}
	in.Title, in.Description = r.Suggestion.Title, r.Suggestion.Description
	expectStatus(t, in, raw, "keep")
}

func TestSEOFieldChoices(t *testing.T) {
	in := Input{PageType: "default", Title: "原题", Description: "原描述"}
	for _, tc := range []struct {
		title, description           string
		allowTitle, allowDescription bool
	}{
		{"原题", "新描述", false, true},
		{"新题", "原描述", true, false},
		{"新题", "新描述", true, true},
	} {
		r := expectStatus(t, in, modelAnswer(tc.title, tc.description), "suggested")
		if r.Apply.Title.Allowed != tc.allowTitle || r.Apply.Description.Allowed != tc.allowDescription {
			t.Fatalf("单项采用与实际变化不符: %+v", r.Apply)
		}
	}

	in.Title += " | {site_name}"
	for _, title := range []string{"新题", "新题 | {site_name} {site_name}"} {
		r, err := Parse(in, modelAnswer(title, "新描述"))
		if err != nil || r.Suggestion == nil || r.Apply == nil || r.Apply.Title.Allowed ||
			!r.Apply.Description.Allowed || r.Apply.Both.Allowed || r.Apply.Title.Reason == "" {
			t.Fatalf("标题模板不符时仍应能单独采用描述: %+v, %v", r, err)
		}
	}
	expectStatus(t, in, modelAnswer("新题 | {site_name}", "新描述"), "suggested")
}
