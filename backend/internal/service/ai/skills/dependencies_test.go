//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证 SEO 任务依赖的技能及顺序
//
//  Date: 2026-12-22
//  Author: mixlinker

package skills

import (
	"slices"
	"testing"
)

// TestDependencies 核对 SEO 任务所需的两项技能及顺序。
func TestDependencies(t *testing.T) {
	want := []string{"writing-common", "writing-seo"}
	if got := SEO(); !slices.Equal(got, want) {
		t.Errorf("SEO 依赖 %v，期望 %v", got, want)
	}
}
