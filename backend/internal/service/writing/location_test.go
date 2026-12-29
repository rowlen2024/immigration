//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策主张位置识别测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func TestWritingPositionScope(t *testing.T) {
	scope := policy.Scope{Jurisdiction: "示例区", Program: "青岚计划", Topic: "申请费", SubjectType: "申请人", EventType: "当前"}
	check := policy.Check{ID: "K7V1", Version: 1, Conclusion: "申请人须缴1000港元。未成年者除外。", Conditions: "申请人", Exceptions: "未成年者除外", Sources: []policy.Source{{Quote: "申请人须缴1000港元。未成年者除外。"}}}
	proof := writingProof{scope: scope, check: check, ref: writingReference{Key: 7}}
	other := policy.Scope{Jurisdiction: "另一区", Program: "丹枫计划", SubjectType: "配偶"}
	w := writingWork{
		title:  "示例区青岚计划与另一区丹枫计划对比",
		proofs: []writingProof{proof},
		scopes: []repository.WritingScope{{
			PolicyID: 8,
			Scope:    other,
		}},
		candidate: []dto.WritingBlock{
			{
				ID:   "B1",
				Kind: "heading",
				Text: "示例区青岚计划",
			}, {
				ID:   "B2",
				Kind: "paragraph",
				Text: check.Conclusion,
			},
			{
				ID:   "B3",
				Kind: "paragraph",
				Text: check.Conclusion,
			}, {
				ID:   "B4",
				Kind: "heading",
				Text: "另一区丹枫计划",
			}, {
				ID:   "B5",
				Kind: "paragraph",
				Text: check.Conclusion,
			},
		},
	}
	for _, ref := range []string{"B2.S1", "B2.S2"} {
		if n := len(w.verifyPositions(nil)[ref]); n != 1 {
			t.Fatalf("同章 %s: %d", ref, n)
		}
	}
	verified := w.verifyPositions(nil)
	if len(verified["B3.S1"]) != 1 || len(verified["B5.S1"]) != 0 {
		t.Fatal("章节范围错误", verified)
	}
	w.checks = []dto.WritingCheck{{Ref: "B5.S1", Status: "supported", EvidenceIDs: []string{check.ID}}}
	if quote := w.proofQuote(proof); quote != "" {
		t.Fatal("错误章节仍保存引用", quote)
	}
	w.checks[0].Ref = "B2.S1"
	if quote := w.proofQuote(proof); !strings.Contains(quote, "示例区青岚计划\n"+check.Conclusion) {
		t.Fatal("保存上下文不完整", quote)
	}
	for _, heading := range []string{"示例区青岚计划配偶", "另一区青岚计划", "示例区丹枫计划", "申请费用"} {
		w.candidate[0].Text = heading
		if len(w.verifyPositions(nil)["B2.S1"]) != 0 {
			t.Errorf("错误范围通过 %s", heading)
		}
	}
	w.candidate[0].Text = "示例区青岚计划"
	w.candidate[1].Text = "申请人须缴1000港元。"
	if len(w.verifyPositions(nil)["B2.S1"]) != 0 {
		t.Fatal("省略例外")
	}
}

// TestWritingPositionEventAndHeading 验证政策时点只在当前章节中生效。
func TestWritingPositionEventAndHeading(t *testing.T) {
	scope := policy.Scope{Jurisdiction: "香港", Program: "高才通", Topic: "申请费", SubjectType: "申请人", EventType: "提交申请"}
	proof := writingProof{scope: scope, ref: writingReference{Key: 7, EventDate: "2025-01-01", Historical: true},
		check: policy.Check{ID: "K7V1", Version: 1, Conclusion: "申请人须缴1000港元。", Conditions: "申请人", Exceptions: "无", Sources: []policy.Source{{Quote: "申请人须缴1000港元。"}}}}
	w := writingWork{
		title:  "香港 TTPS 费用",
		proofs: []writingProof{proof},
		candidate: []dto.WritingBlock{
			{
				ID:   "B1",
				Kind: "heading",
				Text: "2025-01-01 提交申请",
			},
			{
				ID:   "B2",
				Kind: "paragraph",
				Text: proof.check.Conclusion,
			}, {
				ID:   "B3",
				Kind: "heading",
				Text: "其他情况",
			}, {
				ID:   "B4",
				Kind: "paragraph",
				Text: proof.check.Conclusion,
			},
		},
	}
	verified := w.verifyPositions(nil)
	if len(verified["B2.S1"]) != 1 || len(verified["B4.S1"]) != 0 {
		t.Fatal("时点跨章节借用", verified)
	}
	w.checks = []dto.WritingCheck{{Ref: "B2.S1", Status: "supported", EvidenceIDs: []string{proof.check.ID}}}
	if quote := w.proofQuote(proof); !strings.Contains(quote, proof.ref.EventDate) || !strings.Contains(quote, "TTPS") {
		t.Fatal("保存时点缺失", quote)
	}
	w.title += " 2025-01-01"
	w.candidate[0].Text = "2024-01-01 提交申请"
	if quote := w.proofQuote(proof); quote != "" {
		t.Fatal("章节和标题日期冲突", quote)
	}
}

func TestWritingCategoryAndRole(t *testing.T) {
	for _, tc := range []struct{ program, role, class string }{
		{"松涛计划", "主申请人", "D类"},
		{"白帆交流项目", "学员", "R类"},
		{"青庭助学项目", "学生", "EV2类"},
	} {
		t.Run(tc.program, func(t *testing.T) {
			main := retrievalScope(1, tc.program, "报名费", tc.role)
			category := retrievalScope(2, tc.program, "报到", tc.class)
			category.EventType = "入学"
			dependent := retrievalScope(3, tc.program, "报名费", "受养人")
			prefix := tc.role + "按" + tc.program + tc.class + "报名"
			text := prefix + "时须缴报名费。金额为五十元。未成年人除外。"
			check := policy.Check{ID: "K1V1", Version: 1, Conclusion: text, Conditions: prefix, Exceptions: "未成年人除外", Sources: []policy.Source{{Quote: text}}}
			proof := writingProof{scope: main.Scope, ref: writingReference{Key: main.PolicyID}, check: check}
			w := writingWork{
				title: "甲区" + tc.program, proofs: []writingProof{proof},
				scopes:      []repository.WritingScope{main, category, dependent},
				searchHints: map[repository.WritingScope]writingHint{main: {conclusion: text}, category: {}, dependent: {}},
				candidate: []dto.WritingBlock{
					{ID: "B1", Kind: "heading", Text: tc.class + "报名费"},
					{ID: "B2", Kind: "paragraph", Text: text},
				},
			}
			w.in.Subject, w.in.References = w.title, tc.class+"报名费"+text
			search := w.searchWritingScopes(w.scopes, false)
			if !slices.Contains(search.allowed[proof.ref], main) || !slices.Contains(search.automatic, main) {
				t.Fatalf("明确类别和角色的同一事项未召回 %+v", search)
			}
			got := w.verifyPositions(nil)
			for _, ref := range []string{"B2.S1", "B2.S2", "B2.S3"} {
				if len(got[ref]) != 1 || got[ref][0].ID != check.ID {
					t.Fatalf("完整结论未绑定 %s", ref)
				}
			}
			w.checks = []dto.WritingCheck{{Ref: "B2.S2", Status: "supported", EvidenceIDs: []string{check.ID}}}
			if !strings.Contains(w.proofQuote(proof), tc.class+"报名费\n"+text) {
				t.Fatal("凭据丢失类别限定或整段原文")
			}
			for _, heading := range []string{"Z类报名费", "Ｚ 類报名费", tc.class + "与Z类报名费", tc.class + "受养人报名费", "2024-03-01 " + tc.class} {
				w.candidate[0].Text = heading
				if quote := w.proofQuote(proof); quote != "" {
					t.Errorf("错误分类、身份或时点通过 %q", heading)
				}
			}
			w.candidate[0].Text = "报名费"
			w.title = "甲区" + tc.program + tc.class + "和Z类如何报名"
			if len(w.verifyPositions(nil)["B2.S1"]) != 1 {
				t.Fatal("多类别总标题下不能排除明确写明适用类别的原句")
			}
			w.title = w.in.Subject
			w.candidate[0].Text = "Z类报名费"
			w.in.References = w.candidate[0].Text + text
			if search = w.searchWritingScopes(w.scopes, false); slices.Contains(search.allowed[proof.ref], main) || slices.Contains(search.automatic, main) {
				t.Fatal("冲突类别仍可选用")
			}
			w.candidate[0].Text = tc.class + "报名费"
			w.candidate[1].Text = strings.ReplaceAll(text, tc.class, "")
			w.proofs[0].check.Conclusion = w.candidate[1].Text
			w.proofs[0].check.Conditions = tc.role
			if len(w.verifyPositions(nil)["B2.S1"]) != 0 {
				t.Fatal("不能从其他事项的类别推定该角色自动适用")
			}
		})
	}
}

func TestWritingClassInExceptionCannotOverrideConditions(t *testing.T) {
	row := retrievalScope(1, "云台计划", "报名费", "学员")
	condition := "学员按M类报名"
	text := condition + "须缴费。P类学员除外。"
	classes := proofClasses(row.Scope, text, condition)
	if classIssue(classes, "", "P类报名费") == "" || classIssue(classes, "", "M类报名费") != "" {
		t.Fatal("例外类别扩大了适用条件")
	}
}

func TestWritingRejectedPositionExplained(t *testing.T) {
	base := retrievalScope(1, "白帆计划", "资料", "主申请人")
	other := retrievalScope(2, "白帆计划", "资料", "受养人")
	proof := func(row repository.WritingScope, id string) writingProof {
		text := row.SubjectType + "须提交登记表。"
		return writingProof{scope: row.Scope, check: policy.Check{ID: id, Version: 1, Conclusion: text, Exceptions: "无", Conditions: row.SubjectType, Sources: []policy.Source{{Quote: text}}}}
	}
	for _, tc := range []struct {
		heading, text string
		ids, want     []string
	}{
		{"受养人", "主申请人须提交登记表。", []string{"K1V1"}, []string{"K1V1", "适用对象", "受养人", "主申请人"}},
		{"主申请人", "受养人须提交登记表。", []string{"K2V1"}, []string{"K2V1", "适用对象", "受养人", "主申请人"}},
		{"资料", "主申请人须提交登记表。", []string{"K1V1", "K2V1"}, []string{"K2V1", "与已核结论不一致"}},
		{"资料", "主申请人须提交登记表。", []string{"unrecognized"}, []string{"不在本次适用依据"}},
		{"2024-01-01 资料", "主申请人须提交登记表。", []string{"K1V1"}, []string{"K1V1", "办理日期"}},
	} {
		w := exampleReviewWork()
		w.title = "甲区白帆计划"
		w.proofs = []writingProof{proof(base, "K1V1"), proof(other, "K2V1")}
		w.candidate = []dto.WritingBlock{{
			ID:   "B1",
			Kind: "heading",
			Text: tc.heading,
		}, {
			ID:   "B2",
			Kind: "paragraph",
			Text: tc.text,
		}}
		var report writingReport
		for _, unit := range coverageUnits(w.body()) {
			c := writingAssessment{Ref: unit.ref, Text: unit.text, Verdict: "context", Reason: "整理资料"}
			if unit.ref == "B2.S1" {
				c.Verdict, c.EvidenceIDs = "supported", tc.ids
			}
			report.Checks = append(report.Checks, c)
		}
		_, tag := w.reviewUnits(Step{Stage: "review"})
		raw, err := marshalTestReport(tag, report)
		if err != nil {
			t.Fatal(err)
		}
		if result, err := w.parseReview(Step{Stage: "review"}, string(raw)); err != nil || result == OK || len(w.checks) != 3 {
			t.Fatalf("审核结果异常 %v %v", result, err)
		}
		c := w.checks[2]
		if c.Status != "unverified" || len(c.EvidenceIDs) != 0 || strings.Contains(c.Reason, "unrecognized") {
			t.Fatalf("误放行或泄漏未选中编号 %+v", c)
		}
		for _, part := range tc.want {
			if !strings.Contains(c.Reason, part) {
				t.Errorf("%s 的原因应包含 %s，实际 %s", tc.heading, part, c.Reason)
			}
		}
	}
}
