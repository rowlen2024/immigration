//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策核验和引用影响测试使用的合成材料
//
//  Date: 2026-12-22
//  Author: mixlinker

package policytest

import (
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

// Example 提供含有来源和适用范围的合成政策。
func Example() policy.Rule {
	return policy.Rule{
		Scope: policy.Scope{
			Jurisdiction: "香港",
			Program:      "进修",
			SubjectType:  "受养人",
			Topic:        "就业",
			EventType:    "当前",
		},
		Title:          "进修受养人就业条件",
		Conditions:     "保证人以来港就读身份逗留。",
		Exceptions:     "事先取得许可。",
		Conclusion:     "受养人须先获得许可方可受雇。",
		ValidFrom:      "2020-01-01",
		CheckedAt:      "2021-01-01",
		ReviewDueAt:    "2099-01-01",
		Example:        "就读期间",
		Counterexample: "雇佣签证",
		Sources: []policy.Source{{
			Authority: "入境处",
			Title:     "合成测试",
			Section:   "入境指南",
			Quote:     "合成测试短引",
			URL:       "https://www.immd.gov.hk/hks/",
			Language:  "中文",
		}},
	}
}

// Version 按调用方提供的范围索引和版本号生成已复核的政策版本。
func Version(n uint64, r policy.Rule, scope policy.Scope) repository.VersionState {
	return repository.VersionState{
		PolicyVersion: model.PolicyVersion{
			PolicyID:     7,
			Version:      n,
			ReviewerID:   20,
			EditorID:     19,
			Supersedes:   n - 1,
			Jurisdiction: scope.Jurisdiction,
			Program:      scope.Program,
			Topic:        scope.Topic,
			SubjectType:  scope.SubjectType,
			EventType:    scope.EventType,
			Snapshot:     r,
			ValidFrom:    r.ValidFrom,
			ValidUntil:   r.ValidUntil,
			ReviewDueAt:  r.ReviewDueAt,
			PublishedAt:  time.Date(2022, 2, 2, 0, 0, 0, 0, time.UTC),
		},
	}
}
