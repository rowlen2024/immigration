//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策版本测试样例
//
//  Date: 2026-12-22
//  Author: mixlinker

package policy

import (
	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// indexedPolicyVersion 为跨服务集成测试生成已索引的版本。
func indexedPolicyVersion(n uint64, r domain.Rule) repository.VersionState {
	return policytest.Version(n, r, evidence.ScopeIndex(r.Scope))
}

// examplePolicy 提供跨服务集成测试的合成政策。
func examplePolicy() domain.Rule {
	return policytest.Example()
}
