//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  按段落与原文检索政策测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

func TestWritingCatalogueAlternatives(t *testing.T) {
	r := policytest.Example()
	r.Scope = retrievalScope(1, "绿荫交流计划", "行李托管", "交流生").Scope
	r.Title = "携带乐器时须办理的手续"
	r.Conditions = "交流生自行携带琴盒"
	r.Exceptions = "管弦乐团除外"
	r.Conclusion = r.Conditions + "须登记，" + r.Exceptions + "。"
	v := policytest.Version(1, r, evidence.ScopeIndex(r.Scope))
	w := exampleReviewWork()
	w.indexWritingVersions([]repository.VersionState{v}, "2026-12-20")
	row := w.scopes[0]
	for _, tc := range []struct {
		text    string
		allowed bool
	}{
		{r.Title, true}, {"甲区交流生的管弦乐团可以携带琴盒吗", false},
		{"绿荫交流计划管弦乐团能否自行携带琴盒", true},
	} {
		w.in.Subject = tc.text
		result := w.searchWritingScopes(w.scopes, false)
		if !slices.Contains(result.catalogue, row) || len(result.automatic) != 0 || slices.Contains(result.allowed[writingReference{Key: row.PolicyID}], row) != tc.allowed {
			t.Errorf("全文候选与适用范围 %s: %+v", tc.text, result)
		}
	}
	other := v
	other.PolicyID = 9
	other.Jurisdiction, other.Snapshot.Jurisdiction = "乙区", "乙区"
	w.indexWritingVersions([]repository.VersionState{other, v}, "2026-12-20")
	for _, title := range []string{r.Title, "绿荫交流计划交流生行李托管", "甲区绿荫交流计划交流生2023年行李托管"} {
		w.in.Subject = title
		if lookup := w.searchWritingScopes(w.scopes, false); len(lookup.allowed) != 0 || len(lookup.automatic) != 0 {
			t.Fatalf("同名或指定年份未消歧 %s: %+v", title, lookup)
		}
	}
	w.in.Subject = "甲区绿荫交流计划交流生行李托管"
	w.title = "乙区绿荫交流计划交流生行李托管"
	w.candidate = [][]dto.WritingBlock{{{Text: r.Conclusion}}}
	original := w.searchWritingScopes(w.scopes, false)
	draft := w.searchWritingScopes(w.scopes, true)
	if refs, _ := original.addAutomatic(draft.automatic, nil, nil, nil); len(refs) != 0 {
		t.Fatal("模型自行添加其他地区")
	}
}

func TestWritingDateAndReferenceIsolation(t *testing.T) {
	r := policytest.Example()
	r.Scope = retrievalScope(1, "北岸计划", "报名费", "学员").Scope
	r.EventType = "报名递交"
	v := policytest.Version(1, r, evidence.ScopeIndex(r.Scope))
	w := exampleReviewWork()
	w.in.Subject = "甲区北岸计划学员报名费"
	w.original = [][]dto.WritingBlock{{{Text: "报名递交。"}, {Text: "2022-03-01 旅游。"}}}
	w.indexWritingVersions([]repository.VersionState{v}, "2026-12-20")
	if x := w.searchWritingScopes(w.scopes, false); len(x.allowed) != 0 {
		t.Fatalf("跨句借用日期：%+v", x.allowed)
	}
	w.original = [][]dto.WritingBlock{{{Text: "2022-03-01 报名递交，报名费如何支付？"}}}
	x := w.searchWritingScopes(w.scopes, false)
	ref := writingReference{Key: v.PolicyID, EventDate: "2022-03-01", Historical: true}
	if len(x.allowed[ref]) != 1 {
		t.Fatalf("明确事件日未能匹配 %+v", x)
	}
	w.plan.References = []writingReference{{Key: v.PolicyID, EventDate: "2022-03-01"}}
	if p, gaps, err := w.resolvePlanProofs(unusedVersions{t: t}); err != nil || len(p) > 0 || len(gaps) == 0 {
		t.Fatalf("非历史模式不应通过 %v %v %v", p, gaps, err)
	}
}

func TestWritingSearchPerQuestion(t *testing.T) {
	w := exampleReviewWork()
	w.in.Subject = "甲区青叶计划学员"
	for i := 1; i <= 66; i++ {
		w.scopes = append(w.scopes, retrievalScope(uint64(i), "青叶计划", fmt.Sprintf("批次%d登记", i), "学员"))
		w.in.Brief += fmt.Sprintf("批次%d登记、", i)
	}
	row := retrievalScope(90, "青叶计划", "申请费用", "学员")
	w.scopes = append(w.scopes, row)
	w.original = [][]dto.WritingBlock{{{ID: "B1", Text: "申请费用是多少？"}}}
	got := w.searchWritingScopes(w.scopes, false)
	if !slices.Contains(got.catalogue[:2], row) || !slices.Contains(got.automatic, row) {
		t.Fatalf("后文问题未保留名额 %+v", got.catalogue)
	}
	w.questions = got.questions
	if !strings.Contains(strings.Join(w.questionDiagnostics(false), ""), "未选") || len(w.researchQuestions()) == 0 {
		t.Fatal("未选和补证问题未定位")
	}
	check := policy.Check{ID: "K90V1", Version: 1, Conclusion: "申请费用为10元。"}
	w.proofs = []writingProof{{writingReference{Key: row.PolicyID}, row.Scope, check}}
	if !strings.Contains(strings.Join(w.questionDiagnostics(true), ""), "尚未核实回答") || len(w.researchQuestions()) != 0 {
		t.Fatal("已选未答不应重复进入补证")
	}
	w.checks = []dto.WritingCheck{{Status: "supported", EvidenceIDs: []string{check.ID}}}
	if gaps := w.questionDiagnostics(true); len(gaps) != 0 {
		t.Fatal(gaps)
	}
	w.in.Subject = "签证申请的官方收费标准是什么？"
	w.questions = w.searchWritingScopes(nil, false).questions
	if gaps := w.questionDiagnostics(true); len(gaps) == 0 || !strings.Contains(gaps[0], "未召回") || len(w.researchQuestions()) == 0 {
		t.Fatal(gaps)
	}
	w.in.Subject, w.in.Brief, w.original = "如何整理一次家庭旅行记录", "", nil
	w.questions = w.searchWritingScopes(nil, false).questions
	if len(w.researchQuestions()) != 0 {
		t.Fatal("实务建议不应触发待补")
	}
}

func TestWritingVersionAppliesAtEachQuestion(t *testing.T) {
	r := policytest.Example()
	r.Scope = retrievalScope(1, "北岸计划", "报名费", "学员").Scope
	r.EventType = "报名递交"
	old := policytest.Version(1, r, evidence.ScopeIndex(r.Scope))
	old.Replaced = true
	r.ValidFrom = "2024-01-01"
	now := policytest.Version(2, r, evidence.ScopeIndex(r.Scope))
	w := exampleReviewWork()
	w.in.Subject = "甲区北岸计划学员申请记录"
	w.original = [][]dto.WritingBlock{{
		{ID: "B1", Text: "2022-05-01 报名递交，报名费是多少？"},
		{ID: "B2", Text: "2024-01-01 报名递交，报名费是多少？"},
	}}
	w.indexWritingVersions([]repository.VersionState{now, old}, "2026-12-20")
	x := w.searchWritingScopes(w.scopes, false)
	for i, day := range []string{"2022-05-01", "2024-01-01"} {
		rows := x.allowed[writingReference{Key: old.PolicyID, Historical: true, EventDate: day}]
		if len(rows) != 1 || rows[0].Version != uint64(i+1) {
			t.Fatalf("版本边界错误 %s: %+v", day, rows)
		}
	}
	now.Withdrawn = true
	w.indexWritingVersions([]repository.VersionState{now, old}, "2026-12-20")
	x = w.searchWritingScopes(w.scopes, false)
	if len(x.allowed[writingReference{Key: old.PolicyID, Historical: true, EventDate: "2024-01-01"}]) > 0 {
		t.Fatal("撤回新版使旧版重新生效")
	}
}

func TestWritingEventAndIdentityAmbiguity(t *testing.T) {
	first := retrievalScope(1, "青岚计划", "申请费", "申请人")
	second := retrievalScope(2, "青岚计划", "申请费", "配偶")
	w := exampleReviewWork()
	w.in.Subject = "甲区青岚计划申请费"
	if x := w.searchWritingScopes([]repository.WritingScope{first, second}, false); len(x.allowed) > 0 {
		t.Fatalf("对象未消歧 %+v", x.allowed)
	}
	second.SubjectType = first.SubjectType
	first.EventType, second.EventType = "首次申请", "续期申请"
	w.in.Subject = "甲区青岚计划申请人首次申请"
	w.original = [][]dto.WritingBlock{{{ID: "B1", Text: "2023-10-10 续期申请的申请费是多少？"}}}
	x := w.searchWritingScopes([]repository.WritingScope{first, second}, false)
	if len(x.allowed) != 1 || len(x.allowed[writingReference{Key: 2, EventDate: "2023-10-10", Historical: true}]) != 1 {
		t.Fatalf("本句事件冲突 %+v", x.allowed)
	}
	scopes := []policy.Scope{first.Scope, second.Scope}
	if locationMatches(first.Scope, scopes, "2023-10-10", w.in.Subject, "2023-10-10 续期申请", "") {
		t.Fatal("审核借用总标题事件")
	}
}

func TestWritingQuestionExclusion(t *testing.T) {
	first := retrievalScope(1, "青岚计划", "申请费", "申请人")
	second := retrievalScope(2, "青岚计划", "申请费", "配偶")
	dated := first
	dated.EventType = "受理"
	for _, tc := range []struct {
		subject string
		rows    []repository.WritingScope
		field   string
	}{
		{"甲区青岚计划申请费是多少？", []repository.WritingScope{first, second}, "适用对象"},
		{"甲区青岚计划申请人受理时申请费是多少？", []repository.WritingScope{dated}, "办理日期"},
		{"甲区青岚计划申请人2024-12-31申请费是多少？", []repository.WritingScope{dated}, "办理事件"},
	} {
		w := exampleReviewWork()
		w.in.Subject = tc.subject
		x := w.searchWritingScopes(tc.rows, false)
		w.questions = x.questions
		gaps := strings.Join(w.questionDiagnostics(true), "")
		if len(x.allowed) != 0 || !strings.Contains(gaps, tc.field) {
			t.Errorf("未定位 %s 的 %s 缺口，实际 %s", tc.subject, tc.field, gaps)
		}
	}
}

func TestWritingReviewAllSources(t *testing.T) {
	w := exampleReviewWork()
	const url = "https://www.example.invalid/"
	sources := []policy.Source{{URL: url, Section: "第二条", Quote: "首条短引"}, {URL: url, Section: "附录", Quote: "关于例外的另一条短引"}}
	w.proofs = []writingProof{{check: policy.Check{ID: "K1V1", Sources: sources}}}
	for _, stage := range []string{"review", "recheck"} {
		_, text := w.prompt(Step{
			Stage: stage,
			Part:  1,
		}, seo.Rules{}, seo.Rules{})
		if strings.Contains(text, url) || !strings.Contains(text, sources[0].Quote) || !strings.Contains(text, sources[1].Quote) || w.proofs[0].check.Sources[1].URL != url {
			t.Fatal("多来源短引或资料脱敏异常")
		}
	}
}

func TestWritingMissingSeparateFee(t *testing.T) {
	w := exampleReviewWork()
	w.in.Subject = "甲区北岸计划学员申请费和续签费分别是多少？"
	w.scopes = []repository.WritingScope{
		retrievalScope(1, "北岸计划", "申请费", "学员"),
		retrievalScope(2, "北岸计划", "续签费", "学员"),
	}
	w.questions = w.searchWritingScopes(w.scopes, false).questions
	w.proofs = []writingProof{{writingReference{Key: 1}, w.scopes[0].Scope, policy.Check{ID: "K1V1", Conclusion: "学员申请费100元。"}}}
	w.checks = []dto.WritingCheck{{Status: "supported", EvidenceIDs: []string{"K1V1"}}}
	if gaps := w.questionDiagnostics(true); len(gaps) != 1 || !strings.Contains(gaps[0], "续签费") {
		t.Fatalf("另一项已核金额抵消了遗漏 %v", gaps)
	}
}

func TestWritingLongComparisonOverflow(t *testing.T) {
	w := exampleReviewWork()
	w.in.Subject = "各项申请费对比"
	for i := 1; i <= 9; i++ {
		s := retrievalScope(uint64(i), fmt.Sprintf("学员计划%d", i), "申请费", "报名人")
		w.scopes = append(w.scopes, s)
		w.original = append(w.original, []dto.WritingBlock{{ID: fmt.Sprintf("B%d", i), Text: "甲区" + s.Program + "报名人申请费是多少？"}})
	}
	lookup := w.searchWritingScopes(w.scopes, false)
	w.questions, w.overLimit = lookup.questions, lookup.overLimit
	if !w.overLimit || !strings.Contains(strings.Join(w.questionDiagnostics(false), ""), "超过 8 项") || assessAsContext(t, &w, "review") == OK {
		t.Fatal("长稿未完整覆盖却允许采用", w.issues)
	}
}

func TestWritingQuestionPremiseAndOrder(t *testing.T) {
	for _, tc := range []struct{ question, answer string }{
		{"申请人已有报名资格，许可有效期为几年？", "许可期限为三年。"},
		{"申请补贴时收入门槛和居住条件的先后顺序？", "须先核对收入，之后核实居住情况。"},
	} {
		if len(writingAnswerRequirements(tc.question, tc.answer)) != 0 || len(writingAnswerRequirements(tc.question, "需要填写表格。")) == 0 {
			t.Errorf("未按实际问题检查 %s", tc.question)
		}
	}
}

type embeddingFixture func(*http.Request) (*http.Response, error)

func (f embeddingFixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWritingLocalEmbedding(t *testing.T) {
	w := exampleReviewWork()
	a := retrievalScope(1, "青山计划", "学费", "学员")
	b := retrievalScope(2, "青山计划", "期限", "学员")
	original := []repository.WritingScope{a, b}
	lookup := writingSearch{catalogue: slices.Clone(original), automatic: []repository.WritingScope{a}}
	var calls int
	body := "{\"embeddings\":[[0,1],[1,0],[0,1]]}"
	status := 200
	mock := embeddingFixture(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "http://127.0.0.1:11434/api/embed" || r.Header.Get("Authorization") != "" {
			t.Fatalf("错误目标 %s", r.URL)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for _, model := range []string{"", "https://example.invalid/", "test:cloud"} {
		w.rerankWriting(t.Context(), &lookup, model, mock)
	}
	if calls != 0 {
		t.Fatal("禁用或不允许的模型调用")
	}
	const localModel = "local-model"
	w.rerankWriting(t.Context(), &lookup, localModel, mock)
	if lookup.catalogue[0] != b || lookup.automatic[0] != a {
		t.Fatal("嵌入只能调整展示顺序")
	}
	lookup.catalogue = slices.Clone(original)
	status = 302
	w.rerankWriting(t.Context(), &lookup, localModel, mock)
	status, body = 200, "{\"embeddings\":[[0,0],[1,0],[0,1]]}"
	w.rerankWriting(t.Context(), &lookup, localModel, mock)
	if calls != 3 || !slices.Equal(lookup.catalogue, original) {
		t.Fatal("重定向或无效向量未回退")
	}
}
