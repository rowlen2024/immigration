//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策检索术语和适用范围匹配测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"testing"

	domain "mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

func TestPolicySearchTerms(t *testing.T) {
	for _, tc := range []struct {
		text, word string
		match      bool
	}{
		{"香港專才轉換僱主", "换工作", true}, {"美国eb‑5随行孩子", "子女", true},
		{"美国eb‑5随行孩子", "EB-5", true}, {"美国EB-50项目", "EB-5", false},
		{"香港xTTPS会员", "高才通", false}, {"香港TTPS受養人", "高才通", true},
		{"香港高才通雇主提供工作证明", "换工作", false}, {"香港进修的配偶", "受养人", false},
		{"香港学生签证的受养人能否从事雇佣工作", "就业", true},
		{"香港高才通的子女另办学生签证", "进修", false},
	} {
		if domain.ContainsTerm(evidence.Terms(tc.text), tc.word) != tc.match {
			t.Errorf("%q -> %q", tc.text, tc.word)
		}
	}
}
