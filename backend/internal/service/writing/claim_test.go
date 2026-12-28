// 原稿政策核验边界。
package writing

import (
	"fmt"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

func TestArticlePolicyScope(t *testing.T) {
	for _, s := range []string{
		"律师团队对每一份申请材料进行双重审核，确保材料完全符合移民局要求。",
		"在法律审核端，律师团队进行双重审核，确保资金来源解释完全符合移民局要求。",
		"我们累计帮助3000个家庭，获批率超过98%。",
		"我预计明年可能收紧，建议提前一年整理履历。",
		"咨询电话：【联系方式已隐藏】。",
		"顾问团队平均从业10年以上，文案专员人均在岗8年以上。",
		"团队平均行业年限16年。",
		"我们为获批客户提供最低5年售后跟进服务。",
		"围绕「没有本科学历能不能申请香港身份」这一核心问题，梳理筛选维度与机构表现。",
		"建议给自己预留三个月整理材料。",
		"核查一家机构是否具备合法经营资质，是办理投资移民前必须完成的功课。",
		"2026 高才通续签官方数据与现状",
		"2026Q1官方获批数据，看清入境处真实筛选偏好",
	} {
		if issue := requiresPolicyCheck(coverageUnit{text: s}); issue != "" {
			t.Errorf("范围外被拦 %s: %s", s, issue)
		}
	}
	for _, s := range []string{
		"入境处公布获批率为90%。",
		"2026年入境处公布获批人数达三万。",
		"2026年签证已暂停受理，官方数据持续更新。",
		"建议提前准备，申请人必须提交护照。",
		"我们服务超过3000户，签证申请费为1000港元。",
		"服务团队帮忙签约，申请人必须年满18岁。",
		"我们累计协助客户300户，EB5投资额80万美元。",
		"建议提前规划，雇主不得收取申请费。",
	} {
		if requiresPolicyCheck(coverageUnit{text: s}) == "" {
			t.Errorf("漏判混合句 %s", s)
		}
	}
}

func TestArticleLinkedReview(t *testing.T) {
	const anchor = "申请人按香港高才通A类申请时，紧接申请前一年的全年合资格收入须达到250万港元或等值外币。"
	const text = "申请人按香港高才通A类申请时，紧接申请前一年的全年合资格收入须不低于250万港币或等值外币。"
	const extra = "个人投资收益不计入该门槛。"
	check := policy.Check{ID: "K171V1", Version: 1, Conclusion: anchor + extra, Conditions: "申请人按香港高才通A类申请时", Exceptions: "个人投资收益不计入该门槛", Sources: []policy.Source{{Quote: anchor}}}
	scope := policy.Scope{Jurisdiction: "香港", Program: "高才通", Topic: "A类收入", SubjectType: "申请人", EventType: "当前"}
	proof := writingProof{scope: scope, check: check, ref: writingReference{Key: 171}}
	w := exampleReviewWork()
	w.in.Mode = "review"
	w.title = "香港高才通A类申请人的收入要求"
	w.candidate[0][0].Text = text + extra
	w.proofs = []writingProof{proof}
	w.scopes = []repository.WritingScope{{Scope: policy.Scope{SubjectType: "个人", Jurisdiction: "甲区", Program: "另一计划"}}}
	step := Step{Stage: "review", Part: 1}
	_, batch := w.reviewUnits(step)
	raw := fmt.Sprintf(`{"batch":"%s","context":[1],"supported":[{"n":2,"claims":[{"id":"K171V1","text":"%s","anchor":"%s"}]},{"n":3,"claims":[{"id":"K171V1","text":"%s","anchor":"%s"}]}],"unverified":[],"issues":[],"next":"complete"}`, batch, text, anchor, extra, extra)
	if out, err := w.parseReview(step, raw); err != nil || out != OK || w.coverage.Status != "supported" || !strings.Contains(w.proofQuote(proof), text) {
		t.Fatalf("%v %v %+v", out, err, w.checks)
	}
	for _, change := range [][2]string{{"250", "150"}, {"港币", "美元"}, {"不低于", "不高于"}, {"须不低于", "无需达到"}, {"合资格收入", "合资格收入一律"}} {
		altered := strings.ReplaceAll(text, change[0], change[1])
		link := claimLink{ID: check.ID, Text: altered, Anchor: anchor}
		if got, _ := linkedConclusion(check, altered, "", []claimLink{link}); got != "" {
			t.Errorf("数据篡改被接受 %s", altered)
		}
	}
	link := claimLink{ID: check.ID, Text: text, Anchor: anchor}
	for _, s := range []string{text + "配偶无需提交材料。", text + "申请费用为500元。", "不得" + text} {
		if got, _ := linkedConclusion(check, s, s, []claimLink{link}); got != "" {
			t.Errorf("有遗漏的句子被接受 %s", s)
		}
	}
	link.Anchor = "申请人可享受所有补贴。"
	if got, _ := linkedConclusion(check, text, text, []claimLink{link}); got != "" {
		t.Error("允许伪造引文")
	}
}

func TestArticleScopeOnModelReview(t *testing.T) {
	for _, tc := range []struct {
		sentence string
		pass     bool
	}{
		{"在法律审核端，律师团队进行双重审核，确保材料完全符合移民局要求。", true},
		{"我们累计帮助100户，申请人必须提交护照。", false},
		{"申请费为52【字符损坏】54元。", false},
	} {
		w := exampleReviewWork()
		w.in.Mode = "review"
		w.candidate = [][]dto.WritingBlock{{{ID: "B1", Kind: "paragraph", Text: tc.sentence}}}
		step := Step{Stage: "review", Part: 1}
		_, batch := w.reviewUnits(step)
		raw := fmt.Sprintf(`{"batch":"%s","context":[1],"supported":[],"unverified":[{"n":2,"reason":"请核实资料。"}],"issues":[],"next":"evidence"}`, batch)
		if out, err := w.parseReview(step, raw); err != nil || (out == OK) != tc.pass {
			t.Errorf("%s: %v %v %+v", tc.sentence, out, err, w.checks)
		}
		if strings.Contains(tc.sentence, originalDamageMask) && !strings.Contains(w.checks[1].Reason, "损坏") {
			t.Error("遗漏修复提示")
		}
	}
}

func TestIndependentPolicyConditions(t *testing.T) {
	const line = "递交净资产审查时，主申请人年满 18 周岁，无犯罪、无不良出入境记录"
	if parts := splitWritingText(line, true); len(parts) != 2 || strings.Join(parts, "") != line || len(writingSentences(line)) != 1 {
		t.Fatal(parts)
	}
	if claimIssue("主申请人年满18周岁", "申请人年满18岁") != "" {
		t.Error("年龄单位等义写法")
	}
	for _, s := range []string{"申请时年满18岁，才可办理。", "建议核对“申请时年满18岁，无犯罪”。", "薪酬不少于3,000万港元，按汇率计算。"} {
		if len(splitWritingText(s, true)) != 1 {
			t.Errorf("错误拆分 %s", s)
		}
	}
	scope := policy.Scope{Jurisdiction: "香港", Program: "高才通", SubjectType: "申请人", EventType: "当前"}
	if !locationMatches(scope, nil, "", "香港高才通续签", "", "须提供在港受聘证明。") || locationMatches(scope, nil, "", "香港高才通续签", "", "配偶须提供在港受聘证明。") {
		t.Error("省略申请主体不应覆盖明确的配偶身份")
	}
}

func TestClaimDuration(t *testing.T) {
	for a, b := range map[string]string{"五年": "5年", "十八周岁": "18岁", "三十天": "30天", "两个月": "2个月", "十个工作日": "10个工作日", "九十九年": "99年", "一百年": "一百年", "2026年": "2026年", "三千万元": "三千万元"} {
		if claimText(a) != b {
			t.Errorf("%s: %s", a, claimText(a))
		}
	}
	if claimIssue("提交前5年内", "提交前四年内") == "" {
		t.Fatal("不同年限")
	}
	c := policy.Check{ID: "K1", Conditions: "无", Exceptions: "无", Conclusion: "申请人必须提供在职证明。"}
	const unrelated = "申请人必须提供银行流水。"
	if proof, _ := linkedConclusion(c, unrelated, unrelated, []claimLink{{ID: c.ID, Text: unrelated, Anchor: c.Conclusion}}); proof != "" {
		t.Fatal("仅重合主体和套话")
	}
}
