//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作审校测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"encoding/json"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
)

func exampleReviewWork() writingWork {
	return writingWork{in: dto.WritingInput{Mode: "create", Scene: "seo-page", Subject: "参观记录", PartCount: 1}, title: "参观记录", candidate: [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: "把笔记整理成提纲。"}}}}
}

func TestWritingRequiredAnswers(t *testing.T) {
	const topic = "春山计划的申请费用和办理时间"
	if missing := writingAnswerRequirements(topic, "申请人应提供材料清单。"); len(missing) != 2 {
		t.Fatalf("材料结论不能替代费用或时长 %+v", missing)
	}
	if len(writingAnswerRequirements(topic, "2020年发布的缴费表列有金额和期限。")) != 2 {
		t.Fatal("仅提到年份或字段名不能替代实际答案")
	}
	if missing := writingAnswerRequirements(topic, "不另收费。"); len(missing) != 1 || !strings.Contains(missing[0], "时长") {
		t.Fatalf("应只指出时长缺口 %+v", missing)
	}
	if missing := writingAnswerRequirements(topic, "申请费为三百元。", "受理后五个工作日内办结。"); len(missing) != 0 {
		t.Fatalf("两项均已有回答 %+v", missing)
	}
	if len(writingAnswerRequirements("学员能否申请", "申请人须提供材料清单。")) == 0 {
		t.Fatal("提到申请人不等于回答资格")
	}
	if len(writingAnswerRequirements("如何安排家庭旅行时间和费用")) != 0 {
		t.Fatal("不应将生活建议当政策问题")
	}
}

func TestWritingClaimResolutionRequiresMatchingEvidence(t *testing.T) {
	w := exampleReviewWork()
	w.proofs = []writingProof{{check: policy.Check{ID: "K1", Topic: "费用", Conclusion: "不可以办理。"}}}
	w.checks = []dto.WritingCheck{{Ref: "B1.S2", EvidenceIDs: []string{"K1"}, Status: "supported"}}
	if w.resolvedClaim("B1.S1 可以办理。") || w.resolvedClaim("B1.S1 申请期限是十天。") || w.resolvedClaim("B2.S1 不可以办理。") {
		t.Fatal("相反结论、另一事项或不同段落不得抵消缺口")
	}
	if !w.resolvedClaim("B1.S1 不可以办理。") {
		t.Fatal("应接受同一块已核实的完整答案")
	}
	w.checks[0].Status = "unverified"
	if w.resolvedClaim("B1.S1 不可以办理。") || len(w.verifiedAnswers()) != 0 {
		t.Fatal("未核实的文字不能充当回答")
	}
}

func TestWritingQuestionAndReviewContext(t *testing.T) {
	w := exampleReviewWork()
	w.in.Subject = "申请费用和办理时间如何计算"
	w.in.PartCount = 3
	w.candidate = append(w.candidate,
		[]dto.WritingBlock{{ID: "B2", Kind: "paragraph", Text: "核对资料的顺序。"}},
		[]dto.WritingBlock{{ID: "B3", Kind: "paragraph", Text: "最后保存核对结果。"}})
	w.original = w.candidate
	w.issues = []string{"未补交凭证"}
	for _, stage := range []string{"plan", "create", "optimize", "revise", "review", "recheck"} {
		_, prompt := w.prompt(Step{
			Stage: stage,
			Part:  2,
		}, seo.Rules{}, seo.Rules{})
		var fields struct {
			Needs    []string        `json:"answer_requirements"`
			Context  []reviewContext `json:"context"`
			Concerns string          `json:"draft_concerns"`
		}
		if json.Unmarshal([]byte(prompt), &fields) != nil || len(fields.Needs) != 2 {
			t.Fatalf("%s 未传递原始问题的两个维度", stage)
		}
		if stage == "review" || stage == "recheck" {
			var ctx []string
			for _, c := range fields.Context {
				ctx = append(ctx, c.Text)
			}
			joined := strings.Join(ctx, "\n")
			if strings.Count(joined, "把笔记整理成提纲。") != 1 || strings.Count(joined, "最后保存核对结果。") != 1 ||
				strings.Contains(joined, "核对资料的顺序。") || fields.Concerns != w.issues[0] {
				t.Fatalf("跨批摘要重复或缺失 %+v", fields)
			}
		}
	}
}

func TestWritingServerExplainsReviewOverride(t *testing.T) {
	w := exampleReviewWork()
	w.candidate[0][0].Text = "配偶自动获得工作许可。"
	if assessAsContext(t, &w, "review") == OK || len(w.checks) != 2 {
		t.Fatal("未核实的工作权利不能通过")
	}
	check := w.checks[1]
	if check.Status != "unverified" || !strings.Contains(check.Reason, "核对") || strings.Contains(check.Reason, "资料整理") {
		t.Fatalf("拦截理由与最终判断不一致 %+v", check)
	}
}

func TestWritingEvidenceReasonIdentifiesGap(t *testing.T) {
	u := coverageUnit{text: "参与者可以入场。"}
	c := policy.Check{ID: "K1", Version: 1, Conclusion: "出示门票即可入场。", Exceptions: "无"}
	for _, message := range []string{"来源原文", "资料结论未覆盖", "所在段落与已核结论不一致", ""} {
		switch message {
		case "资料结论未覆盖":
			c.Sources = []policy.Source{{Quote: "门票说明"}}
		case "所在段落与已核结论不一致":
			c.Conditions = "出示门票"
		case "":
			u.text = c.Conclusion
		}
		got := coverageEvidenceIssue(u, u.text, []string{"K1"}, []policy.Check{c})
		if got != "" && message == "" || !strings.Contains(got, message) {
			t.Fatalf("原因应含 %q，实际 %q", message, got)
		}
	}
}

func TestWritingCompactReviewBinding(t *testing.T) {
	step := Step{
		Stage: "review",
		Part:  1,
	}
	work := exampleReviewWork()
	_, tag := work.reviewUnits(step)
	_, msg := work.prompt(step, seo.Rules{}, seo.Rules{})
	if !strings.Contains(msg, tag) || strings.Count(msg, "把笔记整理成提纲。") != 1 {
		t.Fatal("原文应只发一次")
	}
	valid := `{"batch":"` + tag + `","context":[1,2],"supported":[],"unverified":[],"issues":[],"next":"complete"}`
	result, err := work.parseReview(step, valid)
	if err != nil || result != OK || len(work.checks) != 2 || work.coverage.Assessed != 2 {
		t.Fatalf("%+v %v", work.coverage, err)
	}
	for _, bad := range []string{
		strings.Replace(valid, tag, "bad", 1),
		strings.Replace(valid, "1,2", "1", 1),
		strings.Replace(valid, "1,2", "1,2,2", 1),
		strings.Replace(valid, "1,2", "1,3", 1),
		strings.Replace(valid, "1,2", "1,0", 1),
		strings.Replace(valid, `"issues":[]`, `"issues":["未解"],"issues":[]`, 1),
		strings.Replace(valid, `"issues":[]`, `"issues":null`, 1),
		strings.Replace(valid, `"issues":[]`, `"issues":[{"why":true}]`, 1),
		strings.Replace(valid, `"issues":[]`, `"issues":[{"reason":"https://example.org"}]`, 1),
		strings.Replace(valid, `"next"`, `"extra"`, 1),
	} {
		w := exampleReviewWork()
		if r, e := w.parseReview(step, bad); e == nil && r == OK {
			t.Errorf("错误通过 %s", bad)
		}
	}
	work.candidate[0][0].Text = "内容改了。"
	if r, e := work.parseReview(step, valid); e == nil && r == OK {
		t.Fatal("旧稿响应不能对应新稿")
	}
	if _, e := work.parseReview(Step{
		Stage: "recheck",
		Part:  1,
	}, valid); e == nil {
		t.Fatal("首审不可用作复审")
	}
}

func TestWritingIssueObjectsRemainBlocking(t *testing.T) {
	w := exampleReviewWork()
	_, tag := w.reviewUnits(Step{Stage: "review", Part: 1})
	raw := `{"batch":"` + tag + `","context":[1,2],"next":"complete","issues":[{"refs":["B1.S1"],"reason":"缺少对比","missing":"两次差异","auto_fix":false},"核对范围"]}`
	r, err := w.parseReview(Step{
		Stage: "review",
		Part:  1,
	}, raw)
	if err != nil || r != Fixable || len(w.issues) != 2 || !strings.Contains(w.issues[0], "两次差异") || !strings.Contains(w.issues[0], "B1.S1") {
		t.Fatalf("问题丢失 %+v %v", w.issues, err)
	}
	if _, _, err := w.decodeReview(Step{Stage: "review", Part: 1}, `{"checks":[],"issues":[]}`); err == nil {
		t.Fatal("无批次的旧回复不能进入审核")
	}

}

func TestWritingCompactReviewRiskAndBatches(t *testing.T) {
	w := exampleReviewWork()
	w.in.PartCount = 2
	w.candidate[0][0].Text = "办理许可必须提交健康证明。"
	w.candidate = append(w.candidate, []dto.WritingBlock{{ID: "B2", Kind: "paragraph", Text: "附录另存。"}})
	step := Step{
		Stage: "review",
		Part:  1,
	}
	_, tag := w.reviewUnits(step)
	for _, payload := range []string{
		`"context":[1,2]`,
		`"context":[1],"supported":[{"n":2,"evidence_ids":["invented"]}]`,
	} {
		trial := w
		if r, err := trial.parseReview(step, `{"batch":"`+tag+`",`+payload+`,"issues":[],"next":"complete"}`); err != nil || r != Fixable {
			t.Fatalf("无证断言被放行 %v %v", r, err)
		}
	}
	r, err := w.parseReview(step, `{"batch":"`+tag+`","context":[1],"unverified":[{"n":2,"reason":"缺少资料"}],"issues":["未覆盖要求"],"next":"evidence"}`)
	if r != Fixable || err != nil {
		t.Fatal("不能漏审后续批次")
	}
	step.Part++
	_, tag = w.reviewUnits(step)
	r, err = w.parseReview(step, `{"batch":"`+tag+`","context":[1,2],"issues":[],"next":"complete"}`)
	if err != nil || r != Blocked || w.coverage.Total != 3 || w.coverage.Assessed != 3 {
		t.Fatalf("未保留前批缺证 %+v %v", w.coverage, err)
	}
}

func TestWritingGeneratedLabelAndContext(t *testing.T) {
	for _, s := range []string{"旅行联系地址：如何填写不同语言的通信地址？", "储蓄账户：请先逐项核对本月明细。", "电子联系方式：请先逐项整理常用邮箱、工作电话。"} {
		if !seo.Sensitive(s) || seo.Sensitive(writingProseTitle(s)) {
			t.Errorf("普通小标题被拦 %q", s)
		}
	}
	for _, s := range []string{"储蓄账户：1234567890", "账户：李某", "通信地址：新海路19号", "储蓄账户：example_test", "储蓄账户：张某某先生", "邮寄地址：甲市乙区星湖路九号怎么填写？"} {
		if !seo.Sensitive(writingProseTitle(s)) {
			t.Errorf("敏感信息漏拦 %q", s)
		}
	}
	for _, c := range []struct {
		s  string
		ok bool
	}{
		{"假设书架预算为800元。", true},
		{"建议把工作笔记整理成提纲。", true},
		{"假设办理许可的费用为800元。", false},
		{"假设每位申请人均可获批。", false},
		{"建议先核对合同，申请人可以免税。", false},
		{"假设只需支付800元就能获批。", false},
	} {
		in := coverageSample(c.s)
		if (checkWritingCoverage(in, contextReviews(in), nil).status == "no_policy") != c.ok {
			t.Errorf("判断错误 %s", c.s)
		}
	}
}

func testBatch(user string) string {
	var v struct{ Batch string }
	if err := json.Unmarshal([]byte(user), &v); err != nil {
		panic(err)
	}
	return v.Batch
}

func marshalTestReport(tag string, report writingReport) ([]byte, error) {
	issues := []string(report.Issues)
	if issues == nil {
		issues = []string{}
	}
	var ctx []int
	var supported, pending []map[string]any
	for i, row := range report.Checks {
		switch row.Verdict {
		case "context":
			ctx = append(ctx, i+1)
		case "supported":
			supported = append(supported, map[string]any{"n": i + 1, "evidence_ids": row.EvidenceIDs})
		case "unverified":
			pending = append(pending, map[string]any{"n": i + 1, "reason": row.Reason})
		default:
			panic("unexpected verdict")
		}
	}
	return json.Marshal(map[string]any{"batch": tag, "context": ctx, "supported": supported, "unverified": pending, "issues": issues, "next": "complete"})
}
