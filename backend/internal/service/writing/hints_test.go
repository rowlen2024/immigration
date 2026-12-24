//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策候选范围与倒排索引测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

func TestWritingHintUsesCurrentVerifiedCatalogueOnly(t *testing.T) {
	const day = "2026-12-20"
	row := retrievalScope(7, "春山计划", "行李管理", "学员")
	r := policytest.Example()
	r.Scope, r.Title, r.Conclusion = row.Scope, "春山计划学员携带乐器的限制", "须将琴盒交给随队老师。"
	v := policytest.Version(1, r, evidence.ScopeIndex(r.Scope))
	w := exampleReviewWork()
	w.in.Subject = "甲区春山计划学员可以携带乐器吗"
	w.scopes = []repository.WritingScope{row}
	w.indexWritingVersions([]repository.VersionState{v}, day)
	row.Version = 1
	shown, automatic := w.selectWritingScopes(w.scopes, false)
	if len(shown) != 1 || len(automatic) != 0 || w.searchHints[row].title != r.Title {
		t.Fatalf("标题只能用于候选排序，目录 %+v，自动 %+v", shown, automatic)
	}
	_, message := w.prompt(Step{
		Stage: "plan",
		Part:  1,
	}, seo.Rules{}, seo.Rules{})
	if !strings.Contains(message, r.Title) || strings.Contains(message, r.Conclusion) || strings.Contains(message, r.Sources[0].Quote) {
		t.Fatal("策划只能看到已核目录和标题")
	}
	if proofs, _, err := w.resolvePlanProofs(unusedVersions{t: t}); err != nil || len(proofs) != 0 {
		t.Fatal("未选择的弱相关候选不能充当依据")
	}

	withdrawn, replaced, overdue, conflict, stale := v, v, v, v, v
	withdrawn.Withdrawn, replaced.Replaced = true, true
	overdue.ReviewDueAt, overdue.Snapshot.ReviewDueAt = day, day
	conflict.PolicyID, conflict.Snapshot.Conclusion = 8, "禁止携带乐器。"
	stale.Topic = "其他"
	for _, vs := range [][]repository.VersionState{nil, {withdrawn}, {replaced}, {overdue}, {stale}, {v, conflict}} {
		w.indexWritingVersions(vs, day)
		if len(w.searchHints) != 0 || len(w.rankScopes(w.scopes)) > 0 {
			t.Errorf("无效版本进入了标题检索 %+v", w.searchHints)
		}
	}
}

func TestWritingHintTimeAndPrivateCost(t *testing.T) {
	w := exampleReviewWork()
	row := retrievalScope(7, "春山计划", "费用", "学员")
	w.scopes = []repository.WritingScope{row}
	w.searchHints = map[repository.WritingScope]writingHint{row: {title: "学员申请费用"}}
	w.in.Subject = "甲区春山计划学员申请时的住宿费用"
	if got, auto := w.selectWritingScopes(w.scopes, false); len(got)+len(auto) != 0 {
		t.Fatal("私人花费被当作官方收费")
	}
	w.in.Subject = "去年甲区春山计划学员的申请费用"
	if got, auto := w.selectWritingScopes(w.scopes, false); len(got) != 1 || len(auto) > 0 {
		t.Fatal("历史事件不可自动引用现行版本")
	}
	w.plan.References = []writingReference{{Key: 7}}
	if proofs, gaps, err := w.resolvePlanProofs(unusedVersions{t: t}); err != nil || len(proofs) != 0 || len(gaps) == 0 {
		t.Fatal("未注明事件日期时必须保留缺口")
	}
}

func TestWritingUnmatchedReferencesStayOutOfEvidence(t *testing.T) {
	w := exampleReviewWork()
	w.lookup = &writingSearch{catalogue: []repository.WritingScope{
		retrievalScope(7, "春山计划", "学费", "学员"),
		retrievalScope(9, "春山计划", "注册", "学员"),
	}}
	w.plan.References = []writingReference{{Key: 7}, {Key: 9}}
	proofs, gaps, err := w.resolvePlanProofs(unusedVersions{t: t})
	if err != nil || len(proofs) != 0 || len(gaps) != 1 || !strings.Contains(gaps[0], "7、9") || !strings.Contains(gaps[0], "同一句") {
		t.Fatalf("未匹配的目录只能合并为待核提示，不能选为证据：%v %v %v", proofs, gaps, err)
	}
}
