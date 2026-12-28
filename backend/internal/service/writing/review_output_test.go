//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  正文审核回复中的文号消歧与拒绝边界

package writing

import (
	"errors"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

const noticeSentence = "ABC公告ZZ-2024-17，说明了场馆开放安排。"

func noticeReviewWork() writingWork {
	w := exampleReviewWork()
	w.in.Mode = "review"
	w.candidate[0][0].Text = noticeSentence
	w.original = [][]dto.WritingBlock{{w.candidate[0][0]}}
	return w
}

func TestWritingReviewNoticeFeedback(t *testing.T) {
	w := noticeReviewWork()
	step := Step{Stage: "review", Part: 1}
	units, tag := w.reviewUnits(step)
	raw := `{"batch":"` + tag + `","context":[1],"unverified":[{"n":2,"reason":"缺少ZZ-2024-17全文。"}],"issues":["请核对ZZ-2024-17的日期。"],"next":"evidence"}`
	outcome, err := w.parseReview(step, raw)
	if err != nil || outcome != Blocked || len(w.checks) != 2 || w.coverage == nil || w.coverage.Status != "missing_evidence" || w.coverage.Assessed != 2 {
		t.Fatalf("未保留完整的待补证结论 %v %v %+v", err, outcome, w.coverage)
	}
	c := w.checks[1]
	if c.Status != "unverified" || c.Reason != "缺少原文所引文件全文。" || len(w.issues) != 1 || w.issues[0] != "请核对原文所引文件的日期。" {
		t.Fatalf("核验原因或整篇意见丢失 %+v %v", c, w.issues)
	}
	if c.Quote != units[1].Text || w.candidate[0][0].Text != noticeSentence || w.original[0][0].Text != noticeSentence {
		t.Fatal("处理意见不能改动原句或底稿")
	}
}

func TestWritingReviewNoticeBoundaries(t *testing.T) {
	w := noticeReviewWork()
	w.in.PartCount = 2
	w.candidate = append(w.candidate, []dto.WritingBlock{{ID: "B2", Kind: "paragraph", Text: "DEF公告YY-2024-11，另有通知。"}})
	w.original = w.candidate
	step := Step{Stage: "review", Part: 1}
	_, tag := w.reviewUnits(step)
	base := `{"batch":"` + tag + `","context":[1],"unverified":[{"n":2,"reason":"须查原件"}],"issues":["请核对ZZ-2024-17。"],"next":"evidence"}`
	for _, tc := range []struct {
		name, from, to string
		want           ai.ReviewFailure
	}{
		{"未见文号", "ZZ-2024-17", "ZZ-2024-18", ai.ReviewIssueRisk},
		{"扩展尾号", "ZZ-2024-17", "ZZ-2024-17-8", ai.ReviewIssueRisk},
		{"空格尾号", "ZZ-2024-17", "ZZ-2024-17 8", ai.ReviewIssueRisk},
		{"全角尾号", "ZZ-2024-17", "ZZ-2024-17（８）", ai.ReviewIssueRisk},
		{"其他批次", "ZZ-2024-17", "YY-2024-11", ai.ReviewIssueRisk},
		{"附带电话", "ZZ-2024-17", "ZZ-2024-17，123-456-7890", ai.ReviewIssueRisk},
		{"附带密钥", "须查原件", "ZZ-2024-17，密钥=example", ai.ReviewReasonRisk},
		{"密钥前缀", "须查原件", "sk-ZZ-2024-17", ai.ReviewReasonRisk},
		{"证件语境", "须查原件", "核对护照号码ZZ-2024-17", ai.ReviewReasonRisk},
		{"超长意见", "请核对ZZ-2024-17。", strings.Repeat("甲", 501), ai.ReviewIssues},
		{"文号不能缩短超长意见", "请核对", strings.Repeat("甲", 491), ai.ReviewIssues},
		{"遮挡前已超长", "须查原件", strings.Repeat("甲", 491) + "ZZ-2024-17", ai.ReviewReasonRisk},
		{"伪造批号", tag, "wrong", ai.ReviewBatch},
		{"批外位置", `"n":2`, `"n":3`, ai.ReviewPosition},
		{"重复字段", `"issues":`, `"issues":[],"issues":`, ai.ReviewKeys},
		{"依据编号", `"context":[1]`, `"supported":[{"n":1,"evidence_ids":["ZZ-2024-17"]}]`, ai.ReviewEvidence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trial := w
			outcome, err := trial.parseReview(step, strings.Replace(base, tc.from, tc.to, 1))
			if !errors.Is(err, tc.want) || outcome != Failed || trial.coverage != nil {
				t.Fatalf("未按原因拒绝本批回复 %v %v", outcome, err)
			}
		})
	}
}

func TestWritingPlanNoticeFeedback(t *testing.T) {
	const raw = `{"question":"ZZ-2024-17何时生效？","outline":["核对ZZ-2024-17的适用范围。"],"references":[]}`
	for _, titleOnly := range []bool{false, true} {
		w := noticeReviewWork()
		if titleOnly {
			w.in.Subject, w.original = noticeSentence, nil
		}
		w.candidate = nil
		if err := w.parsePlan(raw); err != nil || w.plan.Question != "原文所引文件何时生效？" || len(w.plan.Outline) != 1 || w.plan.Outline[0] != "核对原文所引文件的适用范围。" {
			t.Fatalf("未按提交材料处理文号 %+v %v", w.plan, err)
		}
		for _, unsafe := range []string{"ZZ-2024-19", "护照ZZ-2024-17", "ZZ-2024-17，密钥=example"} {
			if err := w.parsePlan(strings.Replace(raw, "ZZ-2024-17", unsafe, 1)); err == nil {
				t.Fatal("策划回复中未授权的编号或敏感内容被放行")
			}
		}
	}
}
