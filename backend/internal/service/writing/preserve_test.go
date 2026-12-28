//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原始底稿保留检查测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
)

func preserveFixture(original, proposed string) (writingWork, writingDraft) {
	blocks := []dto.WritingBlock{{ID: "B1", Kind: "paragraph", Text: original}}
	w := writingWork{
		in:       dto.WritingInput{Mode: "optimize", Subject: "登记安排", PartCount: 1},
		original: [][]dto.WritingBlock{blocks}, candidate: make([][]dto.WritingBlock, 1),
	}
	d := writingDraft{ArticleTitle: w.in.Subject, Blocks: slices.Clone(blocks)}
	d.Blocks[0].Text = proposed
	return w, d
}

func TestPreserveOriginalReview(t *testing.T) {
	w, draft := preserveFixture("申请人必须在登记后15天内领取凭证。", "凭证何时领取？请核对最新公告。")
	for _, stage := range []string{"optimize", "revise"} {
		raw, _ := json.Marshal(draft)
		if err := w.parseDraft(Step{
			Stage: stage,
			Part:  1,
		}, string(raw)); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(w.original[0], w.candidate[0]) || len(w.issues) == 0 || !strings.Contains(w.issues[0], "B1") {
			t.Fatalf("%s 丢失原文或待核说明：%+v %v", stage, w.candidate, w.issues)
		}
		report := writingReport{}
		for _, u := range coverageUnits(w.body(1)) {
			report.Checks = append(report.Checks, writingAssessment{Ref: u.ref, Text: u.text, Verdict: "context", Reason: "普通说明。"})
		}

		review := "review"
		if stage == "revise" {
			review = "recheck"
		}
		_, tag := w.reviewUnits(Step{Stage: review, Part: 1})
		raw, _ = marshalTestReport(tag, report)
		outcome, err := w.parseReview(Step{
			Stage: review,
			Part:  1,
		}, string(raw))
		if err != nil || outcome == OK || w.coverage.Status != "missing_evidence" {
			t.Fatalf("%s 模型自报普通说明不能放行：%v，%+v，%v", review, outcome, w.coverage, err)
		}
	}
}

func TestPreserveOriginalEdits(t *testing.T) {
	for _, tc := range []struct {
		before, after, want string // want 为空表示保留改写。
	}{
		{"本人不得委托他人代领。", "是否可以委托代领？请向窗口确认。", "本人不得委托他人代领。"},
		{"凭证在当日作废。", "凭证何时作废？", "凭证在当日作废。"},
		{"登记费为80元。", "是否要交80元？", "登记费为80元。"},
		{"有效期为3年，延期不得超过6个月。", "有效期为3年，延期视情况而定。", "有效期为3年，延期不得超过6个月。"},
		{"已登记的材料按编号归档。", "原稿未核实，建议暂不写入正文。", "已登记的材料按编号归档。"},
		{"保证通过！登记费为20元。", "收费请查阅窗口公告。", "登记费为20元。"},
		{"我们保证通过，3天拿证。", "请携带回执。", ""},
		{"需要携带什么？", "哪些材料需要随身携带？", ""},
		{"登记费为2,500元。", "登记费用是 2500 元。", ""},
		{"至少30天。", "不少于30天。", ""},
		{"领取期限是10天。", "领取期限是多久？10天。", ""},
		{"申请人必须提交原件。", "要交原件吗？申请人须提交原件。", ""},
		{"8岁1个月减3个月等于7岁9个月。", "8岁1个月减3个月等于7岁10个月。", ""},
	} {
		t.Run(tc.after, func(t *testing.T) {
			w, d := preserveFixture(tc.before, tc.after)
			issues := w.preserveOriginal(Step{
				Stage: "optimize",
				Part:  1,
			}, &d)
			if tc.want == "" {
				if d.Blocks[0].Text != tc.after || len(issues) != 0 {
					t.Fatalf("不应回填：%+v %v", d, issues)
				}
			} else if d.Blocks[0].Text != tc.want || len(issues) != 1 {
				t.Fatalf("应回填 %q 并待核：%+v %v", tc.want, d, issues)
			}
		})
	}
}

func TestPreserveOriginalSections(t *testing.T) {
	w, d := preserveFixture("登记有效期为10天。", "登记有效期是多久？")
	w.original[0] = append(w.original[0],
		dto.WritingBlock{ID: "B2", Kind: "list_item", Text: "领取时带上回执。"},
		dto.WritingBlock{ID: "B3", Kind: "heading", Text: "补领"},
		dto.WritingBlock{ID: "B4", Kind: "paragraph", Text: "补领期限为10天。"},
		dto.WritingBlock{ID: "B5", Kind: "faq", Text: "问答原文含10天。", ReadOnly: true},
	)
	d.Blocks = append(d.Blocks, w.original[0][1:]...)
	d.Blocks[1].Text = "带上回执。登记有效期为10天。"
	d.Blocks[3].Text = "请确认补领期限。"
	d.ArticleTitle = "登记安排（待核稿）"
	issues := w.preserveOriginal(Step{
		Stage: "optimize",
		Part:  1,
	}, &d)
	if d.Blocks[0].Text != "登记有效期是多久？" || d.Blocks[3] != w.original[0][3] || d.Blocks[4] != w.original[0][4] ||
		d.ArticleTitle != w.in.Subject || len(issues) != 2 || strings.Contains(strings.Join(issues, ""), "B1") {
		t.Fatalf("重排、标题或跨节处理错误：%+v %v", d, issues)
	}
}

func TestPreserveOriginalProof(t *testing.T) {
	const updated = "登记期限为12天。"
	for _, tc := range []struct {
		title, topic, condition, source string
		valid                           bool
	}{
		{"甲地登记计划的申请人", "登记期限", "无", updated, true},
		{"乙地登记计划的申请人", "登记期限", "无", updated, false},
		{"甲地登记计划的申请人", "登记期限", "须本人提交", updated, false},
		{"甲地登记计划的申请人", "登记期限", "无", "", false},
		{"甲地登记计划的申请人", "补领期限", "无", updated, false},
	} {
		w, d := preserveFixture("登记期限为10天。", updated)
		d.ArticleTitle = tc.title
		w.proofs = []writingProof{{
			scope: policy.Scope{Jurisdiction: "甲地", Program: "登记计划", SubjectType: "申请人", Topic: tc.topic},
			check: policy.Check{ID: "P1", Version: 1, Topic: tc.topic, Conclusion: updated, Conditions: tc.condition, Exceptions: "无", Sources: []policy.Source{{Quote: tc.source}}},
		}}
		issues := w.preserveOriginal(Step{
			Stage: "revise",
			Part:  1,
		}, &d)
		if (d.Blocks[0].Text == updated) != tc.valid || (len(issues) == 0) != tc.valid || w.candidate[0] != nil {
			t.Fatalf("证据判断或草稿隔离错误：%+v %+v %v", tc, d, issues)
		}
		if tc.valid {
			w.original[0][0].Text += "费用为80元。"
			if pending := w.preserveOriginal(Step{
				Stage: "revise",
				Part:  1,
			}, &d); len(pending) == 0 || !strings.Contains(d.Blocks[0].Text, "80元") {
				t.Fatal("一条期限证据不能覆盖同段丢失的费用")
			}
		}
	}
}

func TestPreserveOriginalMovedAnswer(t *testing.T) {
	w, d := preserveFixture("办理期限为10天。", "办理期限是多久？")
	w.original[0] = append(w.original[0], dto.WritingBlock{ID: "B2", Kind: "list_item", Text: "费用为80元。"})
	d.Blocks = append(d.Blocks, dto.WritingBlock{ID: "B2", Kind: "list_item", Text: "办理期限为10天。"})
	if pending := w.preserveOriginal(Step{
		Stage: "optimize",
		Part:  1,
	}, &d); len(pending) != 1 || !slices.Equal(d.Blocks, w.original[0]) {
		t.Fatalf("恢复费用时不能丢失已移动的期限：%+v %v", d, pending)
	}
}
