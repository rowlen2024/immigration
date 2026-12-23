//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策提取入口的实际装配、预算和材料互斥校验
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"testing"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/identity"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy"
	"mygo-immigration/backend/internal/service/policy/extraction"
	"mygo-immigration/backend/internal/servicetest"
)

// TestPolicySourceProposalInput 通过实际装配的草稿入口拒绝异常预算、材料和版本组合。
func TestPolicySourceProposalInput(t *testing.T) {
	// material 是已脱敏的合成原文。
	const material = "资料说明 第一节 2025-01-01 申请人须提交证明。"
	scope := policytest.Example().Scope
	repos := servicetest.DryRun(t)
	rbac := identity.NewRBACService(repos.RBAC, repos.User)
	svc := extraction.New(New(repos.AI, &config.Config{}), rbac.HasPermission, policy.New(repos.Policies).DraftSource)
	for _, in := range []dto.PolicyExtract{
		{
			Scope:    scope,
			Budget:   2,
			Material: material,
		},
		{
			Scope:    scope,
			Budget:   1,
			Material: "姓名：张三",
		},
		{
			Scope:    scope,
			Budget:   1,
			Material: "<b>网页</b>",
		},
		{
			Scope:          scope,
			Budget:         1,
			SourceID:       8,
			SourceRevision: 4,
			Material:       material,
		},
		{
			Scope:    scope,
			Budget:   1,
			SourceID: 8,
		},
		{
			Scope:  scope,
			Budget: 1,
		},
		{
			Budget:   1,
			Material: material,
		},
	} {
		if _, err := svc.Extract(t.Context(), 1, in); err == nil {
			t.Fatalf("无效输入进入模型 %+v", in)
		}
	}
}
