//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作策划阶段的可选引用和办理日
//
//  Date: 2026-12-25
//  Author: mixlinker

package writing

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/policytest"
)

func TestWritingReferenceOptions(t *testing.T) {
	if rows, options := (writingSearch{}).referenceOptions(""); rows == nil || options == nil || len(rows)+len(options) != 0 {
		t.Fatal("无候选时应返回两个空数组")
	}
	first := retrievalScope(9, "晴川计划", "报到", "学员")
	second := retrievalScope(2, "青松计划", "报名", "学员")
	first.EventType, second.EventType = "报到日", "报名日"
	other := first
	other.Version = 2
	noDate := retrievalScope(5, "青松计划", "材料", "学员")
	search := writingSearch{
		catalogue: []repository.WritingScope{first, other, noDate, second},
		allowed: map[writingReference][]repository.WritingScope{
			{Key: noDate.PolicyID, EventDate: "2022-02-01", Historical: true}: {noDate},
		},
	}
	var days []string
	var want []writingReference
	for i := 1; i <= 15; i++ {
		day := fmt.Sprintf("2022-03-%02d", i)
		days = append(days, day)
		for _, row := range []repository.WritingScope{first, second} {
			ref := writingReference{Key: row.PolicyID, EventDate: day, Historical: true}
			search.allowed[ref] = []repository.WritingScope{row}
			want = append(want, ref)
		}
	}
	w := exampleReviewWork()
	w.in.Mode, w.in.References, w.lookup = "review", strings.Join(days, " "), &search
	rows, options := search.referenceOptions(w.article())
	if !slices.Equal(rows, []repository.WritingScope{first, second}) || !slices.Equal(options, want[:24]) {
		t.Fatalf("目录应精确到版本，按目录顺序轮取原文中存在的办理日 %v %v", rows, options)
	}
	_, raw := w.prompt(Step{Stage: "plan", Part: 1}, seo.Rules{}, seo.Rules{})
	var prompt struct {
		Rows    []repository.WritingScope `json:"catalogue"`
		Options []writingReference        `json:"reference_options"`
	}
	if err := json.Unmarshal([]byte(raw), &prompt); err != nil || !slices.Equal(prompt.Rows, rows) || !slices.Equal(prompt.Options, options) {
		t.Fatalf("提示词与服务端可选集合不一致 %v %+v", err, prompt)
	}
	w.plan.References = []writingReference{want[24]}
	if proofs, gaps, err := w.resolveReviewPlan(unusedVersions{t}); err != nil || len(proofs)+len(w.plan.References) != 0 || len(gaps) != 0 {
		t.Fatalf("不能使用未展示的日期组合 %v %v %v", proofs, gaps, err)
	}
}

func TestWritingReviewPlanRejectsUnlistedCombinations(t *testing.T) {
	row := retrievalScope(7, "晴川计划", "报到", "学员")
	row.EventType = "报到日"
	valid := writingReference{Key: row.PolicyID, EventDate: "2022-01-02", Historical: true}
	lookup := &writingSearch{
		catalogue: []repository.WritingScope{row},
		allowed:   map[writingReference][]repository.WritingScope{valid: {row}},
	}
	for _, ref := range []writingReference{
		{Key: 9999},
		{Key: row.PolicyID, Historical: true},
		{Key: row.PolicyID, EventDate: valid.EventDate},
		{Key: row.PolicyID, EventDate: "2022-01-03", Historical: true},
		{Key: row.PolicyID, EventDate: "2022-01-04", Historical: true},
	} {
		w := exampleReviewWork()
		w.in.Mode, w.in.References, w.lookup = "review", "2022-01-02 报到。2022-01-03 参观。", lookup
		w.plan.References = []writingReference{ref}
		var err error
		w.proofs, w.gaps, err = w.resolveReviewPlan(unusedVersions{t})
		if err != nil || len(w.proofs)+len(w.plan.References) != 0 || len(w.gaps) != 0 || strings.Contains(strings.Join(w.gaps, ""), "9999") {
			t.Fatalf("非法组合应剔除 %v %v %v", ref, w.gaps, err)
		}
		if assessAsContext(t, &w, "review") != OK {
			t.Fatal("无政策主张不应因无效检索建议待补证")
		}
	}
	for _, mode := range []string{"optimize", "create"} {
		w := exampleReviewWork()
		w.in.Mode, w.lookup = mode, lookup
		w.plan.References = []writingReference{{Key: 9999}}
		if _, _, err := w.resolveReviewPlan(unusedVersions{t}); err != ai.ErrConflict {
			t.Fatalf("不能放宽 %s 的引用校验 %v", mode, err)
		}
	}
}

func TestWritingReviewPlanKeepsVerifiedReference(t *testing.T) {
	rule := policytest.Example()
	row := retrievalScope(7, "晴川计划", "报名", "学员")
	row.Version = 1
	rule.Scope = row.Scope
	rule.Title, rule.Conditions, rule.Exceptions = "晴川计划报名", "学员报名时", "旁听者除外"
	rule.Conclusion = "晴川计划学员报名时须出示学员证，旁听者除外。"
	rule.Sources[0].Quote = rule.Conclusion
	store := &adoptionStore{version: policytest.Version(row.Version, rule, row.Scope)}
	valid := writingReference{Key: row.PolicyID}
	w := exampleReviewWork()
	w.in.Mode, w.in.Subject = "review", "甲区晴川计划学员报名"
	w.lookup = &writingSearch{
		catalogue: []repository.WritingScope{row},
		allowed:   map[writingReference][]repository.WritingScope{valid: {row}},
	}
	w.plan.References = []writingReference{{Key: 9999}, valid}
	proofs, gaps, err := w.resolveReviewPlan(store)
	if err != nil || len(proofs) != 1 || proofs[0].ref != valid || len(gaps) != 0 || !slices.Equal(w.plan.References, []writingReference{valid}) {
		t.Fatalf("合法项未保留或无效项进入下轮 %v %v %v", proofs, gaps, err)
	}
	store.version.PolicyID++ // 仓储替身拒绝与预期不符的版本查询。
	if _, _, err := w.resolveReviewPlan(store); err == nil {
		t.Fatal("不能把仓储错误当作模型误选")
	}
}

func TestWritingAutomaticDoesNotDuplicateEligibleRow(t *testing.T) {
	row := retrievalScope(7, "晴川计划", "报名", "学员")
	now := writingReference{Key: row.PolicyID}
	past := writingReference{Key: row.PolicyID, EventDate: "2022-01-02", Historical: true}
	search := writingSearch{allowed: map[writingReference][]repository.WritingScope{now: {row}, past: {row}}}
	refs, rows := search.addAutomatic([]repository.WritingScope{row}, []writingReference{past}, []repository.WritingScope{row}, nil)
	if !slices.Equal(refs, []writingReference{past, now}) || !slices.Equal(rows, []repository.WritingScope{row}) {
		t.Fatalf("当前和指定事件日可共用一行，不能构造重复候选 %v %v", refs, rows)
	}
}
