//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策主张位置识别测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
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
	w := writingWork{title: "示例区青岚计划与另一区丹枫计划对比", proofs: []writingProof{proof}, scopes: []repository.WritingScope{{PolicyID: 8, Scope: other}}, candidate: [][]dto.WritingBlock{
		{{ID: "B1", Kind: "heading", Text: "示例区青岚计划"}, {ID: "B2", Kind: "paragraph", Text: check.Conclusion}},
		{{ID: "B3", Kind: "paragraph", Text: check.Conclusion}, {ID: "B4", Kind: "heading", Text: "另一区丹枫计划"}, {ID: "B5", Kind: "paragraph", Text: check.Conclusion}},
	}}
	for _, ref := range []string{"B2.S1", "B2.S2"} {
		if n := len(w.verifiedByPosition(1)[ref]); n != 1 {
			t.Fatalf("同章 %s: %d", ref, n)
		}
	}
	verified := w.verifiedByPosition(2)
	if len(verified["B3.S1"]) != 1 || len(verified["B5.S1"]) != 0 {
		t.Fatal("跨批章节范围错误", verified)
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
		w.candidate[0][0].Text = heading
		if len(w.verifiedByPosition(1)["B2.S1"]) != 0 {
			t.Errorf("错误范围通过 %s", heading)
		}
	}
	w.candidate[0][0].Text = "示例区青岚计划"
	w.candidate[0][1].Text = "申请人须缴1000港元。"
	if len(w.verifiedByPosition(1)["B2.S1"]) != 0 {
		t.Fatal("省略例外")
	}
}

func TestWritingPositionEventAndTable(t *testing.T) {
	scope := policy.Scope{Jurisdiction: "香港", Program: "高才通", Topic: "申请费", SubjectType: "申请人", EventType: "提交申请"}
	proof := writingProof{scope: scope, ref: writingReference{Key: 7, EventDate: "2025-01-01", Historical: true},
		check: policy.Check{ID: "K7V1", Version: 1, Conclusion: "申请人须缴1000港元。", Conditions: "申请人", Exceptions: "无", Sources: []policy.Source{{Quote: "申请人须缴1000港元。"}}}}
	w := writingWork{title: "香港 TTPS 费用", proofs: []writingProof{proof}, candidate: [][]dto.WritingBlock{
		{{ID: "B1", Kind: "table_row", TableHeader: "B1", Text: "2025-01-01 提交申请"}},
		{{ID: "B2", Kind: "table_row", TableHeader: "B1", Text: proof.check.Conclusion}, {ID: "B3", Kind: "paragraph", Text: proof.check.Conclusion}},
	}}
	verified := w.verifiedByPosition(2)
	if len(verified["B2.S1"]) != 1 || len(verified["B3.S1"]) != 0 {
		t.Fatal("时点跨行借用", verified)
	}
	w.checks = []dto.WritingCheck{{Ref: "B2.S1", Status: "supported", EvidenceIDs: []string{proof.check.ID}}}
	if quote := w.proofQuote(proof); !strings.Contains(quote, proof.ref.EventDate) || !strings.Contains(quote, "TTPS") {
		t.Fatal("保存时点缺失", quote)
	}
	w.title += " 2025-01-01"
	w.candidate[0][0].Text = "2024-01-01 提交申请"
	if quote := w.proofQuote(proof); quote != "" {
		t.Fatal("表头和标题日期冲突", quote)
	}
}
