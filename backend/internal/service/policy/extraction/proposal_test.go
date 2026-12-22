//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策提取输出字段、引文和待人工核验信息测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package extraction

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/internal/policytest"
)

// proposalMaterial 是包含明确日期与引文的输入原文。
const proposalMaterial = "资料说明 第一节 2025-01-01 申请人须提交证明。"

// proposalReply 是包含一项原文未支持日期的候选结果。
const proposalReply = `{"title":"提交证明","conditions":"申请时","exceptions":"","conclusion":"申请人须提交证明。","example":"","counterexample":"","effective_on":"2025-01-01","valid_from":"2025-01-01","valid_until":"2027-01-01","source_title":"资料说明","authority":"测试机构","language":"中文","issued_on":"","section":"第一节","quote":"申请人须提交证明。","gap":"请补充例外。"}`

// TestPolicySourceProposal 确保模型不能添加字段、指派来源或指定核验日期。
func TestPolicySourceProposal(t *testing.T) {
	raw, material := proposalReply, proposalMaterial
	rule := policytest.Example()
	scope := rule.Scope
	parse := func(input string) (dto.PolicyProposal, error) {
		return parseProposal(input, material, rule.Sources[0].URL, scope, "2026-12-20")
	}
	out, err := parse(raw)
	if err != nil || out.Draft.Scope != scope || out.Draft.Sources[0].URL != rule.Sources[0].URL || out.Draft.CheckedAt != "" || out.Draft.ReviewDueAt != "" || len(out.Gaps) < 2 || out.Draft.ValidUntil != "" || out.Draft.ValidFrom == "" || out.Calls != 1 {
		t.Fatal(out, err)
	}
	for _, invalid := range []string{raw + "{}", strings.ReplaceAll(raw, "申请人须提交证明", "申请人无须提交证明"), strings.Replace(raw, `"quote"`, `"quote":"申请人","quote"`, 1), strings.Replace(raw, `"quote"`, `"Quote"`, 1), strings.Replace(raw, `"quote"`, `"url":"https://www.gov.hk/","quote"`, 1), strings.Replace(raw, `"gap"`, `"checked_at":"2026-12-20","gap"`, 1), strings.Replace(raw, `"title"`, `"title":null,"extra"`, 1)} {
		if _, err := parse(invalid); err == nil {
			t.Errorf("错误模型格式被接受 %s", invalid)
		}
	}
}
