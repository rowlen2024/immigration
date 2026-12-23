//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  应用组装向模型调用服务传递网关预设的回归测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package integration

import (
	"testing"

	"mygo-immigration/backend/internal/config"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/servicetest"
)

// TestApplicationAISettingsMySQL 验证网页和监测任务共用的服务读取本次启动配置，且重新组装不会沿用旧预设。
func TestApplicationAISettingsMySQL(t *testing.T) {
	db := servicetest.Open(t)
	repos := repository.New(db)
	defer repository.SetDefaultDB(nil)
	// check 通过应用统一入口读取网关能力，不发起外部请求。
	check := func(cfg *config.Config, wantProxy bool) {
		t.Helper()
		services := service.New(repos, cfg)
		got, err := services.AI.Settings(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if got.ProxyAvailable != wantProxy || got.Sub2APIInternalBaseURL != cfg.Sub2APIInternalBaseURL {
			t.Fatalf("应用组装后网关预设不一致，代理可用=%t，内网预设=%q", got.ProxyAvailable, got.Sub2APIInternalBaseURL)
		}
	}
	check(&config.Config{
		OpenAIProxyURL:         "http://proxy.example:7890",
		Sub2APIInternalBaseURL: "http://10.0.0.1:18080/v1",
	}, true)
	check(&config.Config{}, false)
}
