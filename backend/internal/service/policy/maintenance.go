//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  维护任务的配置、知识库和事务装配
//
//  Date: 2026-12-23
//  Author: mixlinker

package policy

import (
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/knowledge"
	"mygo-immigration/backend/internal/service/policy/maintenance"
)

// Automation 提取当前配置中影响本次自动维护授权的字段。
func (cfg policySettings) Automation() maintenance.Authorization {
	return maintenance.Authorization{
		Enabled:         cfg.autoEnabled(),
		Revision:        cfg.Revision,
		ModelDailyLimit: cfg.ModelDailyLimit,
		TrustedURL:      cfg.trustedURL,
	}
}

// newMaintenance 由政策服务装配仓储、知识库和共享的发布规则。
func newMaintenance(repo *repository.PolicyRepo) maintenance.Workflow[policySettings] {
	return maintenance.Workflow[policySettings]{
		Request: repo.ForRequest,
		Settings: func(r *repository.PolicyRepo) (policySettings, error) {
			return loadPolicySettings(r, true)
		},
		Library: func(r *repository.PolicyRepo, now time.Time, urls []string) (policySettings, maintenance.Library, error) {
			cfg, err := loadPolicySettings(r, true)
			if err != nil {
				return cfg, maintenance.Library{}, err
			}
			lib, err := knowledge.Read(r, cfg.knowledgeAccess(), now, true, urls)
			return cfg, lib, err
		},
		NewSource: func(cfg policySettings, row *model.PolicySource, now time.Time) maintenance.Library {
			return knowledge.Single(cfg.knowledgeAccess(), row, now)
		},
		Index:         indexPolicy,
		DatabaseError: policyError,
	}
}

// ActiveAutomation 在调用模型前读取当前授权，防止沿用关闭或更新前的设置。
func ActiveAutomation(r *repository.PolicyRepo) (maintenance.Authorization, error) {
	cfg, err := loadPolicySettings(r, false)
	return cfg.Automation(), err
}
