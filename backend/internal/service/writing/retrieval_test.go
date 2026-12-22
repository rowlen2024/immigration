//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作政策召回测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
)

func retrievalScope(key uint64, program, topic, subject string) repository.WritingScope {
	return repository.WritingScope{PolicyID: key, Scope: policy.Scope{
		Jurisdiction: "甲区", Program: program, Topic: topic, SubjectType: subject, EventType: "当前",
	}}
}

func TestWritingRankScopes(t *testing.T) {
	main := retrievalScope(1, "松涛计划", "申请费", "申请人")
	other := retrievalScope(2, "松涛计划", "住宿证明", "申请人")
	wrongRegion := main
	wrongRegion.Jurisdiction, wrongRegion.PolicyID = "乙区", 3
	wrongRole := retrievalScope(4, "松涛计划", "申请费", "配偶")
	wrongProgram := retrievalScope(5, "云海计划", "申请费", "申请人")
	weak := retrievalScope(6, "松涛计划", "体检预约", "申请人")
	w := writingWork{in: dto.WritingInput{Subject: "甲区松涛计划申请人的申请费如何支付"}, original: [][]dto.WritingBlock{
		{{Text: "附录"}},
		{{Text: "还需要核对住宿证明。"}},
	}, scopes: []repository.WritingScope{wrongRegion, wrongRole, wrongProgram, other, weak, main}}
	full := slices.Clone(w.scopes)
	got := w.rankScopes(w.scopes)
	if !slices.Equal(got, []repository.WritingScope{main, other}) || !slices.Equal(full, w.scopes) {
		t.Fatalf("题目应优先，裁剪不能改变完整范围：%+v / %+v", got, w.scopes)
	}
	w.plan.References = []writingReference{{Key: weak.PolicyID}}
	if _, _, err := w.resolvePlanProofs(unusedVersions{t: t}); err != ai.ErrConflict {
		t.Fatalf("未展示的候选编号不应可用：%v", err)
	}
	w.in.Subject = "甲区松涛计划申请人的来信"
	w.original = nil
	if got := w.rankScopes(full); len(got) != 0 {
		t.Fatalf("仅计划、地区和身份命中：%+v", got)
	}
}

func TestWritingRankScopeBoundaries(t *testing.T) {
	proof := retrievalScope(1, "SK-4", "档案转移", "子女")
	w := writingWork{scopes: []repository.WritingScope{proof}}
	for _, tc := range []struct {
		title                string
		catalogue, automatic int
	}{
		{"甲区SK-40孩子的档案转移", 0, 0},
		{"甲区sk-4孩子的档案转移", 1, 1},
		{"甲区SK-4子女的档案如何转移", 1, 0},
		{"甲区SK-4的档案转移", 1, 0},
		{"SK-4子女的档案转移", 1, 0},
		{"2024-11-02甲区SK-4子女的档案转移", 1, 0},
	} {
		w.in.Subject = tc.title
		ranked, automatic := w.selectWritingScopes(w.scopes, false)
		if len(ranked) != tc.catalogue || len(automatic) != tc.automatic {
			t.Errorf("%s：候选 %d，自动补证 %d", tc.title, len(ranked), len(automatic))
		}
	}
	w.scopes[0].EventType = "档案提交"
	if ranked, automatic := w.selectWritingScopes(w.scopes, false); len(ranked) != 1 || len(automatic) != 0 {
		t.Fatal("具体事件有原文日期时只供选择")
	}
	w.in.Subject = "甲区SK-4子女的档案转移"
	if len(w.rankScopes(w.scopes)) != 0 {
		t.Fatal("缺少日期仍提供具体事件")
	}
}

func TestWritingScopeNameAndReader(t *testing.T) {
	w := writingWork{in: dto.WritingInput{Subject: "甲区就业计划申请人的资料"}}
	row := retrievalScope(1, "就业计划", "就业", "申请人")
	if got := w.rankScopes([]repository.WritingScope{row}); len(got) > 0 {
		t.Fatalf("计划名称内的字样不能重复算作事项：%+v", got)
	}
	w.in.Subject = "甲区就业计划的就业规定"
	w.in.Reader = "配偶"
	other := retrievalScope(2, "就业计划", "就业", "配偶")
	ranked, automatic := w.selectWritingScopes([]repository.WritingScope{row, other}, false)
	if !slices.Equal(ranked, []repository.WritingScope{other, row}) || len(automatic) > 0 {
		t.Fatalf("读者身份只能影响排序：%+v / %+v", ranked, automatic)
	}
}

func TestWritingScopeLocality(t *testing.T) {
	first := retrievalScope(1, "云海计划", "通行证", "配偶")
	second := retrievalScope(2, "松涛计划", "住宿证明", "子女")
	cross := retrievalScope(3, "松涛计划", "通行证", "子女")
	extra := retrievalScope(4, "白沙计划", "旅行证", "申请人")
	w := writingWork{in: dto.WritingInput{Subject: "甲区云海计划与松涛计划对比"}, scopes: []repository.WritingScope{cross, first, second, extra}}
	w.original = [][]dto.WritingBlock{
		{{Kind: "heading", Text: "云海计划配偶"}},
		{{Kind: "paragraph", Text: "如何领取通行证？"}, {Kind: "heading", Text: "松涛计划"}, {Kind: "table_row", ID: "B4", TableHeader: "B4", Text: "子女"}},
		{{Kind: "table_row", ID: "B5", TableHeader: "B4", Text: "住宿证明"}, {Kind: "paragraph", Text: "办理流程"}},
	}
	ranked, automatic := w.selectWritingScopes(w.scopes, false)
	if !slices.Equal(ranked, []repository.WritingScope{first, second}) || !slices.Equal(ranked, automatic) {
		t.Fatalf("跨批章节与表头：%+v / %+v", ranked, automatic)
	}
	w.title, w.candidate = w.in.Subject, slices.Clone(w.original)
	w.candidate = append(w.candidate, []dto.WritingBlock{{Kind: "heading", Text: "甲区白沙计划申请人旅行证"}})
	_, automatic = w.selectWritingScopes(w.scopes, true)
	if !slices.Equal(automatic, ranked) {
		t.Fatalf("模型新增的计划不能扩大原文范围：%+v", automatic)
	}
	w.candidate = [][]dto.WritingBlock{{{Kind: "paragraph", Text: "配偶通行证"}}}
	if _, automatic = w.selectWritingScopes(w.scopes, true); len(automatic) != 0 {
		t.Fatalf("标题涉及多个计划，位置不明确：%+v", automatic)
	}
}

func TestWritingScopeCatalogueLimit(t *testing.T) {
	w := writingWork{in: dto.WritingInput{Subject: "甲区青叶计划申请人的资料"}}
	for i := 1; i <= 48; i++ {
		topic := fmt.Sprintf("材料%02d", i)
		w.scopes = append(w.scopes, retrievalScope(uint64(i), "青叶计划", topic, "申请人"))
		w.in.References += topic + "\n"
	}
	w.in.Subject += "材料48"
	got := w.rankScopes(w.scopes)
	if len(got) != writingCatalogueLimit || got[0] != w.scopes[47] || !slices.Equal(got[1:], w.scopes[:len(got)-1]) {
		t.Fatalf("未优先保留题目且稳定裁剪：%+v", got)
	}
	w.in.Subject = "甲区青叶计划申请人"
	w.in.References = strings.Repeat("材料无误\n", 4)
	if len(w.rankScopes(w.scopes)) != 0 {
		t.Fatal("复合事项不能任意拆分编号")
	}
}

func TestWritingScopeHints(t *testing.T) {
	fee := retrievalScope(1, "星帆计划", "申请费", "申请人")
	eligibility := retrievalScope(2, "星帆计划", "申请资格", "申请人")
	file := retrievalScope(3, "星帆计划", "档案转移", "申请人")
	other := retrievalScope(4, "星帆计划", "体检预约", "申请人")
	w := writingWork{scopes: []repository.WritingScope{other, file, fee, eligibility}}
	for _, tc := range []struct {
		subject, brief string
		want           []repository.WritingScope
	}{
		{"星帆计划", "", []repository.WritingScope{eligibility, fee}},
		{"甲区星帆计划申请指南", "", []repository.WritingScope{eligibility, fee}},
		{"星帆计划要多少钱", "", []repository.WritingScope{fee}},
		{"甲区星帆计划申请人", "怎么转出档案", []repository.WritingScope{file}},
		{"星帆计划来信", "", nil},
		{"星帆计划", "如何预约住宿", nil},
		{"星帆计划", "住宿要多少钱", nil},
		{"星帆计划", "只有姓名和申请编号", nil},
		{"星帆计划", "去年的申请要多少钱", nil},
		{"2025年星帆计划", "要多少钱", nil},
		{"2025 星帆计划", "申请要多少钱", nil},
		{"星帆计划", "2025-01-05需要多少钱", nil},
	} {
		w.in.Subject, w.in.Brief = tc.subject, tc.brief
		ranked, automatic := w.selectWritingScopes(w.scopes, false)
		if !slices.Equal(ranked, tc.want) || len(automatic) > 0 {
			t.Errorf("%s / %s：候选 %+v，自动补证 %+v", tc.subject, tc.brief, ranked, automatic)
		}
		if proofs, _, err := w.resolvePlanProofs(unusedVersions{t: t}); err != nil || len(proofs) > 0 {
			t.Fatalf("模型未选择却尝试补证：%+v，%v", proofs, err)
		}
		w.title = tc.subject
		w.candidate = [][]dto.WritingBlock{{{Text: tc.brief}}}
		if ranked, automatic = w.selectWritingScopes(w.scopes, true); len(ranked) > 0 || len(automatic) > 0 {
			t.Errorf("起稿后不能靠提示词补证：%+v / %+v", ranked, automatic)
		}
	}
}

func TestWritingScopeHintBoundaries(t *testing.T) {
	current := retrievalScope(1, "SK-4", "申请费", "申请人")
	other := retrievalScope(2, "SK-4", "申请费", "配偶")
	region := retrievalScope(3, "SK-4", "申请费", "申请人")
	region.Jurisdiction = "乙区"
	event := retrievalScope(4, "SK-4", "申请费", "申请人")
	event.EventType = "提交申请"
	changed := retrievalScope(1, "SK-4", "办理费用", "申请人")
	main := retrievalScope(5, "SK-4", "体检预约", "申请人")
	numbered := retrievalScope(6, "SK-4", "批次22申请费", "申请人")
	second := retrievalScope(7, "云帆计划", "申请费", "申请人")
	w := writingWork{scopes: []repository.WritingScope{other, region, event, current, changed, main, numbered, second}}
	w.in.Subject = "甲区sk-4申请人体检预约、申请要多少钱"
	ranked, automatic := w.selectWritingScopes(w.scopes, false)
	if !slices.Equal(ranked, []repository.WritingScope{main, current}) || !slices.Equal(automatic, []repository.WritingScope{main}) {
		t.Fatalf("强匹配优先，同编号不应同时扩展范围：%+v / %+v", ranked, automatic)
	}
	w.in.Subject = "甲区SK-4申请人的申请费是多少，要多少钱"
	ranked, automatic = w.selectWritingScopes(w.scopes, false)
	if !slices.Equal(ranked, []repository.WritingScope{current}) || !slices.Equal(ranked, automatic) {
		t.Fatalf("不能借同编号的命中带入改版后的事项：%+v / %+v", ranked, automatic)
	}
	for _, subject := range []string{"甲区SK-40申请人要多少钱", "SK-4与云帆计划要多少钱", "甲区乙区SK-4要多少钱", "SK-4配偶和申请人要多少钱"} {
		w.in.Subject = subject
		if got := w.rankScopes(w.scopes); len(got) > 0 {
			t.Errorf("%s：计划代码或范围不明确仍补位 %+v", subject, got)
		}
	}
}

func TestWritingScopeHintLimit(t *testing.T) {
	w := writingWork{in: dto.WritingInput{Subject: "春叶计划"}}
	for i, topic := range []string{"审批时间", "申请费", "申请流程", "申请材料", "申请条件"} {
		w.scopes = append(w.scopes, retrievalScope(uint64(i+1), "春叶计划", topic, "申请人"))
	}
	got := w.rankScopes(w.scopes)
	want := []repository.WritingScope{w.scopes[4], w.scopes[3], w.scopes[2], w.scopes[1]}
	if !slices.Equal(got, want) {
		t.Fatalf("基础事项没有按优先级限制补位数量：%+v", got)
	}
	w.plan.References = []writingReference{{Key: w.scopes[0].PolicyID}}
	if _, _, err := w.resolvePlanProofs(unusedVersions{t: t}); err != ai.ErrConflict {
		t.Fatalf("未展示的补位项不应可用：%v", err)
	}
}

func BenchmarkWritingScopeHints(b *testing.B) {
	w := writingWork{in: dto.WritingInput{Subject: "春叶计划申请要多少钱"}}
	for i := 1; i <= 48; i++ {
		w.scopes = append(w.scopes, retrievalScope(uint64(i), "春叶计划", "申请费", fmt.Sprintf("身份%d", i)))
	}
	for b.Loop() {
		w.rankScopes(w.scopes)
	}
}

func BenchmarkWritingScopeSelection(b *testing.B) {
	w := writingWork{in: dto.WritingInput{Subject: "甲区青叶计划申请人的资料"}}
	for i := 1; i <= 48; i++ {
		topic := fmt.Sprintf("第%d次材料评估", i)
		w.scopes = append(w.scopes, retrievalScope(uint64(i), "青叶计划", topic, "申请人"))
	}
	for i := 1; i <= 24; i++ {
		var batch []dto.WritingBlock
		for j := 1; j <= 24; j++ {
			batch = append(batch, dto.WritingBlock{Kind: "paragraph", Text: fmt.Sprintf("第%d次材料评估", i) + strings.Repeat("准备资料。", 30)})
		}
		w.original = append(w.original, batch)
	}
	b.ResetTimer()
	for b.Loop() {
		w.rankScopes(w.scopes)
	}
}
