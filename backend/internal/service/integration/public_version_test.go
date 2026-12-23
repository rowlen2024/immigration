//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证应用完整装配后的各业务版本前缀
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"testing"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/servicetest"
)

// TestPublicVersionRegistration 核对跨模块公开版本键的登记范围。
func TestPublicVersionRegistration(t *testing.T) {
	svc := service.New(servicetest.DryRun(t), &config.Config{})
	for _, prefix := range []string{
		"public:projects:list", "public:project-regions", "public:project:", "public:compare:",
		"public:project-categories:list", "public:project-categories:detail:",
		"public:faqs:list", "public:faqs:projects", "public:cases:list", "public:case:",
		"public:pages:list", "public:page:", "public:lawyers:list", "public:testimonials:list",
		"public:site-config", "public:home", "public:navigation:",
	} {
		if svc.PublicVersion[prefix] == nil {
			t.Errorf("缺少公开数据版本注册 %q", prefix)
		}
	}
}
