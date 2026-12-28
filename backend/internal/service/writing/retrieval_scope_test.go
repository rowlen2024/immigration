//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原文检索中的时间、地区与角色边界

package writing

import (
	"slices"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

func TestWritingGuideYearIsNotAnEvent(t *testing.T) {
	year := evidence.Day(time.Now())[:4]
	row := retrievalScope(7, "高才通", "续签", "申请人")
	row.Jurisdiction = "香港"
	w := exampleReviewWork()
	w.in.Mode = "review"
	w.in.Subject = year + " 香港高才通申请+续签完整官方攻略"
	w.original = [][]dto.WritingBlock{{{ID: "B1", Text: "申请人续签必须提交材料。"}}}
	rows := []repository.WritingScope{row}
	if got := w.searchWritingScopes(rows, false); !slices.Equal(got.automatic, rows) {
		t.Fatalf("当年攻略未正确区分标题年份与办理日 %+v", got)
	}
	for _, prefix := range []string{"2020年", "去年", year + " 年 9 月", year + "年3月5日", year + "年获批", year + "年过渡期", year + "年旧规"} {
		w.in.Subject = prefix + " 香港高才通申请+续签攻略"
		if got := w.searchWritingScopes(rows, false); len(got.allowed) > 0 {
			t.Errorf("遗漏时点 %s", prefix)
		}
	}
	w.in.Subject = year + " 年香港高才通官方指南"
	w.original[0][0].Text = year + "年申请人续签必须提交材料。"
	if got := w.searchWritingScopes(rows, false); len(got.allowed) > 0 {
		t.Fatal("正文中的办理年份被标题抹去")
	}
	event := row
	event.EventType = "获批"
	w.original[0][0].Text = "获批后申请人续签必须提交材料。"
	if got := w.searchWritingScopes([]repository.WritingScope{event}, false); len(got.allowed) > 0 {
		t.Fatal("凭攻略年份捏造了获批日")
	}
	w.original[0][0].Text = "2020-02-01获批后申请人续签必须提交材料。"
	ref := writingReference{Key: event.PolicyID, EventDate: "2020-02-01", Historical: true}
	if got := w.searchWritingScopes([]repository.WritingScope{event}, false); len(got.allowed[ref]) != 1 || len(got.automatic) > 0 {
		t.Fatal("明确的历史办理日未保留")
	}
}

func TestWritingRegionalLabelDoesNotSelectForeignProgram(t *testing.T) {
	main := retrievalScope(1, "新CIES", "净资产", "申请人")
	main.Jurisdiction = "香港"
	other := retrievalScope(2, "投资移民", "净资产", "申请人")
	other.Jurisdiction = "匈牙利"
	rows := []repository.WritingScope{other, main}
	w := exampleReviewWork()
	w.in.Subject = "香港投资移民｜新资本投资者入境计划"
	w.original = [][]dto.WritingBlock{{{ID: "B1", Text: "申请人净资产须达到指定金额。"}}}
	got := w.searchWritingScopes(rows, false)
	if !slices.Equal(got.automatic, []repository.WritingScope{main}) || len(got.allowed) != 1 {
		t.Fatalf("地区泛称误解为另一计划 %+v", got)
	}
	for _, title := range []string{"香港投资移民", "投资移民", "香港投资移民与匈牙利投资移民对比", "香港投资移民｜新CIES与投资移民"} {
		w.in.Subject = title
		if got := w.searchWritingScopes(rows, false); len(got.allowed) != 0 {
			t.Errorf("擅自补充或消除限定 %s %+v", title, got.allowed)
		}
	}
	w.in.Subject = "香港投资移民｜新CIES"
	other.Jurisdiction = "香港"
	if got := w.searchWritingScopes([]repository.WritingScope{main, other}, false); len(got.allowed) > 0 {
		t.Fatal("同地区同名的实际计划被作为泛称排除")
	}
	local := retrievalScope(3, "合格投资者", "持有期限", "申请人")
	foreign := retrievalScope(4, "永居", "持有期限", "申请人")
	foreign.Jurisdiction = "乙区"
	w.in.Subject = "取得永居的条件｜甲区合格投资者永居"
	w.original[0][0].Text = "申请人须核对持有期限。"
	got = w.searchWritingScopes([]repository.WritingScope{local, foreign}, false)
	if !slices.Equal(got.automatic, []repository.WritingScope{local}) || len(got.allowed) != 1 {
		t.Fatal("紧随明确本地计划的标签不应触发另一地区的计划")
	}
	w.in.Subject = "甲区合格投资者永居与永居对比"
	if got = w.searchWritingScopes([]repository.WritingScope{local, foreign}, false); len(got.allowed) > 0 {
		t.Fatal("另一处独立计划提及被吞掉")
	}
}

func TestWritingClassDoesNotReplaceRole(t *testing.T) {
	main := retrievalScope(7, "春山计划", "全年收入", "申请人")
	category := retrievalScope(8, "春山计划", "签证", "A类")
	w := exampleReviewWork()
	w.in.Subject = "甲区春山计划"
	w.searchHints = map[repository.WritingScope]writingHint{main: {conclusion: "A类申请人须核对全年收入。"}, category: {}}
	rows := []repository.WritingScope{category, main}
	for _, tc := range []struct {
		text          string
		offered, auto bool
	}{
		{"A类全年收入须达标。", true, false},
		{"A类申请人全年收入须达标。", true, true},
		{"B类申请人全年收入须达标。", false, false},
	} {
		w.original = [][]dto.WritingBlock{{{ID: "B1", Text: tc.text}}}
		got := w.searchWritingScopes(rows, false)
		if slices.Contains(got.allowed[writingReference{Key: main.PolicyID}], main) != tc.offered || slices.Contains(got.automatic, main) != tc.auto {
			t.Errorf("%s %+v", tc.text, got)
		}
	}
}

func TestWritingReviewQuestionsExcludeBusinessClaims(t *testing.T) {
	w := exampleReviewWork()
	w.in.Mode = "review"
	w.in.Subject = "甲区春山计划申请人的续签条件"
	w.original = [][]dto.WritingBlock{{
		{ID: "B1", Kind: "heading", Text: "政府公布续签规定"},
		{ID: "B2", Text: "本机构服务客户500名，续签成功率98%。"},
		{ID: "B3", Text: "我们服务过多名客户，申请人续签必须提交纳税证明。"},
	}}
	rows := []repository.WritingScope{retrievalScope(7, "春山计划", "续签", "申请人")}
	got := w.searchWritingScopes(rows, false)
	if slices.ContainsFunc(got.questions, func(q writingQuestionMatch) bool { return strings.HasPrefix(q.ref, "B2") }) {
		t.Fatal("经营信息被标题带入待核问题")
	}
	if !slices.ContainsFunc(got.questions, func(q writingQuestionMatch) bool { return strings.HasPrefix(q.ref, "B3") }) {
		t.Fatal("混合句的政策事实被过滤")
	}
	original := writingPassages(w.in.Subject, "", "", w.original, []policy.Scope{rows[0].Scope}, false)
	if !slices.ContainsFunc(original, func(p writingPassage) bool { return strings.HasPrefix(p.ref, "B2") }) {
		t.Fatal("改变了其他写作模式")
	}
}
