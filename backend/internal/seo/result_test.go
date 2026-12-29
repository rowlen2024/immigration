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
	expectStatus(t, in, modelAnswer("标题", "描述", "伪造引用"), "needs_review")
	expectStatus(t, in, modelAnswer("标题", "描述"), "needs_review")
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
	expectStatus(t, in, answer, "needs_review")
	in.Body += "\n" + quote + "。"
	_, updated := Prompt(in, "seo-page", Rules{}, Rules{})
	if strings.Contains(original, quote) || !strings.Contains(updated, quote) {
		t.Fatal("试跑材料未随本次正文更新")
	}
	expectStatus(t, in, answer, "suggested")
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
	expectStatus(t, in, strings.Replace(tagged, "E2", "E1", 1), "needs_review")
	expectStatus(t, in, modelAnswer("首次申请费用与材料清单", "首次申请费用和材料。", "首次申请的费用"), "needs_review")
	in.Title, in.Description = "", ""
	r = expectStatus(t, in, raw, "suggested")
	if r.Apply.Title.Allowed || !r.Apply.Description.Allowed {
		t.Fatalf("fallback policy %+v", r.Apply)
	}
	in.Title, in.Description = r.Suggestion.Title, r.Suggestion.Description
	expectStatus(t, in, raw, "keep")
	in.Title = "{site_name} - 海岬计划"
	expectStatus(t, in, raw, "needs_review")
}

func TestApplyClassRestriction(t *testing.T) {
	in := Input{
		PageType:    "default",
		Subject:     "云港计划",
		Title:       "云港计划甲类续签初审需要多久？",
		Description: "材料齐全后预计 6–8 周完成初审，补件时间另计",
		Body:        "云港计划甲类续签在材料齐全后，预计 6–8 周完成初审，补件时间另计。乙类未公布初审时间。",
	}
	title := "云港计划续签初审时间说明"
	desc := "甲类续签在材料齐全后预计 ６－８ 周完成初审，补件时间另计。"
	quote := "甲类续签在材料齐全后，预计 6–8 周完成初审，补件时间另计"
	r := expectStatus(t, in, modelAnswer(title, desc, quote), "suggested")
	if r.Apply.Title.Allowed || !strings.Contains(r.Apply.Title.Reason, "甲类") || !r.Apply.Description.Allowed {
		t.Fatalf("scope lost in title-only change: %+v", r.Apply)
	}
	for _, wrong := range []string{
		"乙类最快6周获批", "保证获批", "甲类续签在材料齐全后预计 6–8 周获批，补件时间另计。",
		strings.Replace(desc, "甲类", "乙类", 1), strings.Replace(desc, "预计", "", 1),
		strings.Replace(desc, "６－８", "６", 1), strings.Replace(desc, "周", "个工作日", 1),
		strings.Replace(desc, "补件时间另计", "包含补件时间", 1), strings.Replace(desc, "材料齐全后", "递交后", 1),
	} {
		expectStatus(t, in, modelAnswer(title, wrong, quote), "needs_review")
	}
}

func TestNewsDatesAndEvents(t *testing.T) {
	in := Input{
		PageType:    "news",
		Subject:     "青岚计划公告",
		Title:       "青岚计划最新通知",
		Description: "近期有新安排。",
		Body:        "青岚计划本次延期仅涉及预约登记。正式申请仍于 5 月 31 日截止。",
	}
	answer := func(title string) string {
		return modelAnswer(title, "此次调整仅涉及预约登记。准备正式递交申请的读者，仍需留意 5 月 31 日的截止时间。", "延期仅涉及预约登记", "正式申请仍于 5 月 31 日截止")
	}
	good := answer("青岚计划预约登记延期，正式申请仍于 5 月 31 日截止")
	expectStatus(t, in, good, "suggested")
	for _, title := range []string{"正式申请延期至5月31日", "预约登记仍于5月31日截止", "青岚计划正式申请仍于2025年5月31日截止", "青岚计划正式申请延期，预约不变"} {
		expectStatus(t, in, answer(title), "needs_review")
	}
	in.Title = "正式申请延期"
	expectStatus(t, in, good, "needs_review")
	in.Title = ""
	in.Body = "正式申请延期至 6 月 15 日，预约登记仍于 5 月 31 日截止。"
	expectStatus(t, in, modelAnswer("青岚计划正式申请延期至6月15日", "预约登记仍于5月31日截止。", in.Body), "suggested")
	in.Body = "5 月 10 日发布通知。6 月 1 日起，甲类续签改用新版申请表。此前已提交的申请无需重填。"
	title := "云港计划甲类续签自6月1日起改用新版申请表"
	desc := "5 月 10 日的通知明确，甲类续签从 6 月 1 日起使用新版申请表。此前已提交的申请无需重填。"
	in.Subject = "云港计划申请表更新"
	expectStatus(t, in, modelAnswer(title, desc, in.Body), "suggested")
	expectStatus(t, in, modelAnswer(strings.Replace(title, "6月1日", "5月10日", 1), desc, in.Body), "needs_review")
}

func TestFeesAndCategory(t *testing.T) {
	in := Input{
		Subject: "创业移民项目",
		Body:    "本页从经营经验、资金安排和日常经营参与度等方面比较项目。",
	}
	expectStatus(t, in, modelAnswer("创业移民项目如何比较", "从经营经验和资金安排比较不同项目。", "经营经验、资金安排"), "suggested")
	expectStatus(t, in, modelAnswer("所有项目均要求经营经验", "这些项目都需要资金。", "经营经验、资金安排"), "needs_review")
	in.Body = "甲类申请费每人 500 美元。乙类申请费按户另计。"
	for _, s := range []string{"甲类申请费每户500美元", "甲类申请费每人500欧元", "甲类服务费每人500美元", "乙类申请费每人500美元"} {
		expectStatus(t, in, modelAnswer("比较申请费", s, in.Body), "needs_review")
	}
	in.Body = "请警惕声称包过的骗局。"
	expectStatus(t, in, modelAnswer("如何识别包过骗局", "请警惕声称包过的骗局。", "警惕声称包过的骗局"), "suggested")
	expectStatus(t, in, modelAnswer("高效办理，包过", "报名即可办理。", "警惕声称包过的骗局"), "needs_review")
}

func TestCategoryDifferences(t *testing.T) {
	in := Input{
		Subject:     "海岛项目",
		Title:       "海岛项目概况",
		Description: "欢迎了解海岛项目。",
		Body:        "海岛项目可按办理流程和材料要求进行比较。各项目的申请条件不同。",
	}
	title := "海岛项目办理流程与材料要求"
	for _, desc := range []string{
		"各项目申请条件相同，办理流程和材料要求一致。",
		"各项目申请条件一致。", "各项目申请条件都完全一样。",
		"各项目采用相同的申请条件。", "各项目的材料要求没有差异。",
	} {
		expectStatus(t, in, modelAnswer(title, desc, in.Body), "needs_review")
	}
	expectStatus(t, in, modelAnswer("海岛项目准入条件相同", "可比较各项目的材料要求。", in.Body), "needs_review")
	for _, desc := range []string{"各项目申请条件不尽相同。", "了解各项目的申请条件是否一致。", "各项目的申请条件不一样。", "各项目不采用相同的申请条件。"} {
		expectStatus(t, in, modelAnswer(title, desc, in.Body), "suggested")
	}
	in.Body = "各项目的办理流程相同，申请条件不一致。"
	expectStatus(t, in, modelAnswer("海岛项目申请条件", "各项目的办理流程一致，申请条件有差异。", in.Body), "suggested")
	expectStatus(t, in, modelAnswer("海岛项目申请条件", "各项目的申请条件相同。", in.Body), "needs_review")
	in.Description = "各项目的申请条件相同。"
	expectStatus(t, in, keepReply, "needs_review")
	in.Body = "各项目的办理流程相同，可进一步比较申请条件。"
	r := expectStatus(t, in, modelAnswer("海岛项目申请条件", "各项目的办理流程一致，可进一步比较申请条件。", in.Body), "suggested")
	if r.Apply.Title.Allowed || !r.Apply.Description.Allowed {
		t.Fatalf("title-only change leaves incorrect description: %+v", r.Apply)
	}
}
