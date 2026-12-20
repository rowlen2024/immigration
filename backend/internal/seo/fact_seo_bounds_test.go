package seo

import (
	"testing"

	"mygo-immigration/backend/internal/policy"
)

func TestV14SEOContiguousPolicy(t *testing.T) {
	f := pairedFacts().Review.Facts[0]
	const exception = "不得把人才计划的就业安排套用于此。"
	p := &f.Checks[0]
	f.Quote = p.Conclusion
	p.Conclusion += exception
	p.Exceptions = exception
	in := Input{
		PageType: "news", Subject: "香港进修受养人就业", Excerpt: "核对说明。" + p.Conclusion + "其他事项。",
		Extra: &Materials{ReviewRevision: "ticket", Rebuild: true, Facts: []policy.Fact{f}, Policies: f.Checks},
	}
	const title = "受养人就业如何核对？"
	if issue := checkOutput(in, title, p.Conclusion); issue != "" {
		t.Fatalf("完整结论被拦截: %s", issue)
	}
	r := Result{Suggestion: &Suggestion{Title: title, Description: p.Conclusion}}
	refs := fieldFacts(r, in.Excerpt, in.Extra.Facts)
	if len(refs.Title) != 0 || len(refs.Description) != 1 || refs.Description[0] != f.FactRef {
		t.Fatalf("字段事实定位异常: %+v", refs)
	}
	if checkOutput(in, title, f.Quote) == "" || checkOutput(in, f.Quote, exception) == "" {
		t.Fatal("缺失或跨字段拼接例外")
	}
	for _, source := range []string{
		f.Quote, exception, exception + f.Quote, f.Quote + "\n" + exception,
		f.Quote + "\r" + exception, f.Quote + "另有问题。" + exception,
		f.Quote + p.Conclusion, "并非" + p.Conclusion,
	} {
		page := in
		page.Excerpt = source
		if checkOutput(page, title, p.Conclusion) == "" {
			t.Fatalf("无法定位连续完整结论: %q", source)
		}
	}
	for _, role := range []string{"question", "quote", "refutation"} {
		in.Extra.Facts[0].Role = role
		if checkOutput(in, title, p.Conclusion) == "" {
			t.Fatalf("非原文断言获准引用: %s", role)
		}
	}
	in.Extra.Facts[0].Role = "assertion"
	in.Extra.Facts[0].Quote = exception
	if checkOutput(in, title, p.Conclusion) == "" {
		t.Fatal("第二句被当成首句")
	}
}

func TestV14SEOChecklistAndClaims(t *testing.T) {
	in := Input{
		PageType: "page", Subject: "香港专才首次赴港准备",
		Excerpt: "出发前核对签证有效期、赴港签注。抵港后准备办理香港身份证登记。",
		Extra:   &Materials{Rebuild: true, ReviewRevision: "ticket"},
	}
	if issue := checkOutput(in, "出发前要核对哪些证件？", "梳理赴港前的证件核对和抵港后的办理顺序。"); issue != "" {
		t.Fatal(issue)
	}
	for _, claim := range []string{"赴港前必须下载电子签证。", "签证有效期为三年。", "无须办理赴港签注。"} {
		if checkOutput(in, "香港专才赴港准备", claim) == "" {
			t.Fatalf("unverified claim allowed: %s", claim)
		}
	}
}

func TestV14SEOProgramCode(t *testing.T) {
	in := Input{
		PageType: "news", Subject: "美国EB5投资移民子女年龄",
		Excerpt: "美国EB5投资移民子女年龄。介绍随行子女超龄判断和资料核对。",
		Extra:   &Materials{Rebuild: true, ReviewRevision: "ticket"},
	}
	raw := `{"status":"suggested","focus":"子女超龄","reason":"便于查阅","basis":[{"source":"excerpt","segment":"E1","quote":"介绍随行子女超龄判断和资料核对。","supports":"超龄"}],"suggestion":{"title":"EB-5 子女超龄如何判断？","description":"核对 EB5 随行子女年龄与相关资料。"},"warnings":[]}`
	out, err := Parse(in, raw)
	if err != nil || out.Status != "suggested" || out.Apply == nil || !out.Apply.Both.Allowed || out.Suggestion == nil ||
		out.Suggestion.Title != "EB-5 子女超龄如何判断？" || out.Suggestion.Description != "核对 EB5 随行子女年龄与相关资料。" {
		t.Fatalf("项目导读未通过或改写了输出: %+v %v", out, err)
	}
	for _, text := range []string{"EB-5年龄核对", "美国EB‑5随行子女年龄", "eb5 子女超龄如何判断？"} {
		if issue := checkOutput(in, text, ""); issue != "" {
			t.Fatalf("项目编号误报: %q %s", text, issue)
		}
	}
	for _, text := range []string{
		"EB-50 子女超龄如何判断？", "XEB-5", "EB-5 岁", "EB-5.0", "EB-5A", "EB-5万元", "EB-5 年",
		"EB-5 子女年龄未满21岁", "EB-5 申请费为5万元", "EB-5 子女可以申请", "EB-5随行子女是否未满21岁？",
	} {
		if checkOutput(in, text, "") == "" {
			t.Fatalf("误放行其他数字或政策断言: %q", text)
		}
	}
	if checkPolicyClaims(in.Excerpt, "EB-5 子女超龄如何判断？", nil) == "" {
		t.Fatal("旧协议行为变化")
	}
	for _, source := range []string{"美国投资移民", "EB-50 其他", "XEB-5", "EB-5岁"} {
		in.Excerpt = source
		if checkOutput(in, "EB-5 子女超龄如何判断？", "") == "" {
			t.Fatalf("原文没有该项目: %q", source)
		}
	}
}
