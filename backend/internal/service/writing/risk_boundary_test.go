//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  事实风险边界测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"testing"
	"time"
)

// 相同的整理建议，分别搭配实务问题、需要政策回答的题目和未获核实的陈述。
// 固定模型报普通说明，验证只有第一种情况可以直接进入 SEO 阶段。
func TestWritingReviewToSEO(t *testing.T) {
	const advice = "先把活动记录按时间整理好。建议给自己预留两周练习发音。一次失误不等于没有能力。"
	for _, tc := range []struct {
		name, title, body string
		approved          bool
	}{
		{"practice", "交流活动如何准备", advice, true},
		{"missing_answer", "签证的申请费用和办理时间", advice, false},
		{"entitlement", "交流活动如何准备", advice + "参加活动即可获得工作许可。", false},
		{"fee", "交流活动如何准备", advice + "申请费全免。", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := exampleReviewWork()
			w.in.Subject, w.title, w.candidate[0][0].Text = tc.title, tc.title, tc.body
			f, err := NewFlow("create", 1, 4)
			if err != nil {
				t.Fatal(err)
			}
			for _, stage := range []string{"plan", "create", "review"} {
				step, err := f.Begin(f.Revision, false, 0, time.Time{})
				if err != nil || step.Stage != stage || f.Charge(step) != nil {
					t.Fatalf("无法开始 %s", stage)
				}
				outcome := OK
				if stage == "review" {
					outcome = assessAsContext(t, &w, stage)
				}
				if err := f.Finish(step, outcome); err != nil {
					t.Fatal(err)
				}
			}
			if f.Approved != tc.approved || (f.Stage == "seo") != tc.approved {
				t.Fatalf("审核结果不符合预期 %+v %+v", f, w.checks)
			}
		})
	}
}

// 模拟模型把全文都判作 context。每组只改变正文中的一句话，既要拦下
// 没有依据的断言，也要保证标题、提问和不含政策结论的示例可以通过。
func TestWritingRiskBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		needsProof bool
	}{
		{"automatic_right", "配偶自动获得工作许可。", true},
		{"intake", "移民局已暂停受理新申请。", true},
		{"eligibility", "该签证只接收全职雇员的申请。", true},
		{"prerequisite", "提交雇佣合同是受理的前提。", true},
		{"fee_in_words", "官方申请费为七百五十镑。", true},
		{"currency_code", "每次递交另收 HKD 850。", true},
		{"promised_outcome", "签约后稳获批准。", false},
		{"disclaimer_then_promise", "我们不保证获批，但签约后确保下签。", false},
		{"advice_then_rule", "建议先整理履历，兼职经历同样计入申请年限。", true},
		{"example_then_waiver", "假设夫妻一同递表，随行子女免收申请费。", true},
		{"example_then_threshold", "假设你已工作三年，就自动取得永久居留权。", true},
		{"eligibility_in_question", "为什么配偶必须放弃原有国籍？", true},
		{"premise", "为什么签证可以自动续签？", true},
		{"embedded_premise", "你是否知道配偶可以直接入境？", true},
		{"standard", "云杉计划审理需30天。", true},
		{"quota", "云杉计划每批仅招收30人。", true},
		{"rights_in_title", "本计划配偶不能工作", true},
		{"conditional", "该居留许可仅适用于成年人。", true},
		{"status", "本计划现已接受申请。", true},
		{"residency", "签证批准后自动转为永久居民。", true},
		{"waiver", "申请费全免。", true},
		{"duration", "签证有效期自入境之日起算。", true},
		{"documents", "申请材料包括护照和无犯罪记录证明。", true},
		{"embedded", "建议先整理资料，因为配偶可以在本地工作。", true},
		{"promise_in_role", "我们保证人人都能下签。", false},
		{"promise_in_job", "我们保证人才签证通过。", false},
		{"estimate_then_rule", "建议预留两周做预算，主管机关要求一周内完成申请。", true},

		{"topic", "家庭团聚签证", false},
		{"question", "该签证是否只接收全职雇员的申请？", false},
		{"fee_question", "官方申请费是多少？", false},
		{"advice", "建议先核对申请费的缴费记录。", false},
		{"budget_example", "假设搬家预算为四千元，先列出各项支出。", false},
		{"disclaimer", "我们不保证获批。", false},
		{"personal_time", "建议给自己预留两周练习发音。", false},
		{"choice", "个人偏好不能替代实地观察。", false},
		{"method", "一份表格无法说明每一次选择的理由。", false},
		{"planning", "可以先把下周的安排记录下来。", false},
		{"negative", "一次失误不等于没有能力。", false},
		{"cost_question", "我能否自己整理住宿记录？", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := coverageSample(tc.text)
			got := checkWritingCoverage(in, contextReviews(in), nil)
			if got.total != 2 || got.assessed != got.total || len(got.missing) != 0 {
				t.Fatalf("标题和正文应均已审校: %+v", got)
			}
			if tc.needsProof {
				if got.status != "missing_evidence" || len(got.unverified) != 1 || got.unverified[0] != "B1.S1" {
					t.Errorf("未准确标出缺证断言 %q: %+v", tc.text, got)
				}
			} else if got.status != "no_policy" || len(got.unverified) != 0 {
				t.Errorf("误拦背景说明 %q: %+v", tc.text, got)
			}
		})
	}
}
