//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策目录回放测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"fmt"
	"slices"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 仅读取现行清单，在核验日模拟发布，不向服务灌入数据或调用模型。
func replayWritingCatalogue(t *testing.T) (writingWork, []repository.VersionState, string) {
	t.Helper()
	var versions []repository.VersionState
	var today string
	for i, item := range readPolicySeeds(t) {
		v := policytest.Version(1, *item.Draft, evidence.ScopeIndex(item.Draft.Scope))
		v.PolicyID = uint64(i + 1)
		versions = append(versions, v)
		today = max(today, item.Draft.CheckedAt)
	}
	var w writingWork
	w.indexWritingVersions(versions, today)
	return w, versions, today
}

func TestWritingCatalogueReplay(t *testing.T) {
	w, versions, _ := replayWritingCatalogue(t)
	for _, mode := range []string{"create", "optimize"} {
		var first, found int
		for _, v := range versions {
			w.in = dto.WritingInput{Subject: v.Snapshot.Title, Mode: mode}
			if mode == "optimize" {
				w.in.Subject = "资料核对"
				w.original = [][]dto.WritingBlock{{{ID: "B1", Kind: "heading", Text: v.Snapshot.Title}}}
			}
			rows := w.rankScopes(w.scopes)
			n := slices.IndexFunc(rows, func(row repository.WritingScope) bool { return row.PolicyID == v.PolicyID && row.Version == v.Version })
			if n < 0 {
				t.Errorf("%s 未召回 %s", mode, v.Snapshot.Title)
				continue
			}
			found++
			if n == 0 {
				first++
			}
		}
		t.Logf("%s 标题候选 %d/%d，首位 %d", mode, found, len(versions), first)
	}
}

// 问题人工另拟，不从标题、正例或结论拼接。模拟模型只取首行并完整引用，
// 分开统计召回、选材权限、最终位置绑定，不能据此推断真实模型选材率。
func TestWritingQuestionReplay(t *testing.T) {
	cases := []struct{ ask, program, topic string }{
		{"香港 TTPS 申请人入境后想换新工作，需要再报批吗？", "高才通", "换工作"},
		{"香港高才通申请人准备以创业经营业务的方式续签，需要什么条件？", "高才通", "续签"},
		{"香港高才通申请人的全年收入如何核算，哪些收入来源可计？", "高才通", "全年收入"},
		{"香港高才通申请人怎样走顶尖人才延期路径？", "高才通", "顶尖人才"},
		{"中国香港 QMAS 申请人已有成就计分制资格，首次可以逗留几年？", "优才", "成就计分制"},
		{"香港优才申请人按综合计分制进一步延期要做什么？", "优才", "进一步延期"},
		{"香港专才申请人首次抵港，需要何时登记身份证？", "专才", "身份证"},
		{"香港 ASMTP 申请人想了解强积金何时可豁免。", "专才", "强积金"},
		{"香港新 CIES 申请人净资产要连续持有多长时间？", "新CIES", "净资产"},
		{"香港新资本投资者入境计划申请人怎样分配投资组合？", "新CIES", "投资组合"},
		{"申请人已取得香港新CIES原则上批准，这等于正式批准吗？", "新CIES", "原则上批准"},
		{"美国 EB1A 申请人如何证明自己具备杰出人才资格？", "EB-1A", "杰出人才"},
		{"美国 Ｏ－１ 申请人属于杰出人才，谁来提出申请？", "O1", "杰出人才"},
		{"美国 NIW 申请人怎样证明国家利益豁免的资格？", "NIW", "国家利益豁免"},
		{"新加坡 EP 申请人的薪资门槛和 COMPASS 哪个先看？", "EP", "薪资"},
		{"葡萄牙黄金签证投资者选择基金时能否投向房地产？", "黄金签证", "基金"},
		{"英国创新创始人申请人已经拿到背书，还要满足哪些要求？", "创新创始人", "背书"},
		{"土耳其投资入籍申请人选择银行存款，要锁定多少年？", "投资入籍", "存款"},
		{"西班牙非盈利居留申请人可以在当地工作吗？", "非盈利居留", "工作"},
		{"泰国精英签证持卡人每次入境允许停留多久？", "精英签证", "停留"},
	}
	w, versions, today := replayWritingCatalogue(t)
	for _, mode := range []string{"create", "optimize"} {
		var recalled, first, selected, bound, approved, wrong int
		for _, tc := range cases {
			w.in = dto.WritingInput{Subject: tc.ask, Mode: mode, PartCount: 1}
			if mode == "optimize" {
				w.in.Subject = "读者来信"
				w.original = [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: tc.ask}}}
			}
			got := w.searchWritingScopes(w.scopes, false)
			n := slices.IndexFunc(got.catalogue, func(row repository.WritingScope) bool { return row.Program == tc.program && row.Topic == tc.topic })
			if n < 0 {
				t.Errorf("%s 未召回 %s", mode, tc.ask)
				continue
			}
			recalled++
			if n == 0 {
				first++
			}
			row := got.catalogue[0]
			ref := writingReference{Key: row.PolicyID}
			if !slices.Contains(got.allowed[ref], row) {
				t.Errorf("%s 无法选材 %s 首位 %+v 允许 %+v", mode, tc.ask, row, got.allowed)
				continue
			}
			v, match := evidence.Match(evidence.Set{
				Versions: versions,
				Complete: true,
			}, evidence.Query{
				Scope: row.Scope,
				Text:  w.article(),
			}, today)
			if v == nil || row.PolicyID != v.PolicyID || row.Version != v.Version {
				t.Errorf("%s 复验不符 %s: %s", mode, tc.ask, match.Reason)
				continue
			}
			selected++
			w.questions = got.questions
			w.checks, w.issues, w.gaps, w.essential = nil, nil, nil, nil
			w.proofs = []writingProof{{
				ref:   ref,
				scope: row.Scope,
				check: match.Check,
			}}
			w.title = fmt.Sprintf("%s %s %s的相关规定", row.Jurisdiction, row.Program, row.SubjectType)
			w.candidate = [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: v.Snapshot.Conclusion}}}
			if x := w.verifiedByPosition(1)["B1.S1"]; len(x) != 1 || x[0].ID != match.Check.ID {
				t.Errorf("%s 位置不符 %s", mode, tc.ask)
				continue
			}
			if row.Program != tc.program || row.Topic != tc.topic {
				t.Errorf("错引 %s 取到 %+v", tc.ask, row)
				wrong++
				continue
			}
			bound++
			var report writingReport
			for _, unit := range coverageUnits(w.body(1)) {
				c := writingAssessment{Ref: unit.ref, Text: unit.text, Verdict: "context"}
				if unit.ref != "H1" {
					c.Verdict = "supported"
					c.EvidenceIDs = []string{match.Check.ID}
				}
				report.Checks = append(report.Checks, c)
			}
			_, tag := w.reviewUnits(Step{Stage: "review", Part: 1})
			raw, _ := marshalTestReport(tag, report)
			out, err := w.parseReview(Step{
				Stage: "review",
				Part:  1,
			}, string(raw))
			if err != nil || out != OK {
				t.Logf("需人工 %s: %v %v %+v", tc.ask, err, w.issues, w.checks)
				continue
			}
			page := model.Page{ID: 1, Title: w.title, Content: v.Snapshot.Conclusion}
			refs := w.pageRefs(&page)
			if len(refs) != 1 || refs[0].PolicyID != v.PolicyID || refs[0].Version != v.Version || refs[0].Quote == "" {
				t.Fatal("引用丢失")
			}
			if list := evidence.ClassifyPages(repository.PolicyReviewsQuery{Today: today}, []model.Page{page}, refs, versions); len(list) != 1 || list[0].Status != evidence.Unchanged {
				t.Fatalf("引用复验失败 %+v", list)
			}
			approved++
		}
		if bound*100 < 95*len(cases) || approved*10 < 9*len(cases) {
			t.Error("独立问题回放未达到引用与审核目标")
		}
		t.Logf("%s 另拟问题 %d，候选 %d，首位 %d，模拟选材通过 %d，原句位置绑定 %d，误引 %d，审核及引用复验通过 %d", mode, len(cases), recalled, first, selected, bound, wrong, approved)
	}
}
