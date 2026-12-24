//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证各业务场景绑定的技能及顺序
//
//  Date: 2026-12-22
//  Author: mixlinker

package skills

import (
	"slices"
	"testing"
)

// TestDependencies 核对每种写作模式和政策提取、核验共用的技能清单。
func TestDependencies(t *testing.T) {
	for mode, want := range map[string][]string{
		"create":   {"writing-common", "writing-create", "writing-review", "writing-revise", "writing-seo"},
		"optimize": {"writing-common", "writing-optimize", "writing-review", "writing-revise", "writing-seo"},
		"review":   {"writing-common", "writing-optimize", "writing-review", "writing-seo"},
		"seo":      {"writing-common", "writing-seo"},
	} {
		if got := Writing(mode); !slices.Equal(got, want) {
			t.Errorf("写作模式 %s 依赖 %v，期望 %v", mode, got, want)
		}
	}
	want := []string{"writing-common", "writing-review"}
	if got := Policy(); !slices.Equal(got, want) {
		t.Errorf("政策流程依赖 %v，期望 %v", got, want)
	}
}
