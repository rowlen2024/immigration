//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策提取调用计量和模型配置版本复验
//
//  Date: 2026-12-23
//  Author: mixlinker

package assistant

import (
	"context"

	"mygo-immigration/backend/internal/service/ai"
)

// ExtractPolicy 使用政策专用提示词和当前编辑的调用额度，不依赖 SEO 技能。
func (s *Service) ExtractPolicy(ctx context.Context, uid uint64, system, user string, parse func(string) (string, error)) (string, error) {
	cfg, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return "", err
	}
	run := ai.Call{
		User:     uid,
		Scene:    "policy-extract",
		Settings: cfg,
	}
	id, err := s.executor(ctx).CompletePolicy(ctx, run, system, user, parse)
	if err != nil {
		return "", err
	}
	if err := s.recheckPolicyRun(ctx, run); err != nil {
		return "", err
	}
	return id, nil
}

// recheckPolicyRun 在模型响应返回后复查本次绑定的模型配置版本，防止在途变更后采纳旧结果。
func (s *Service) recheckPolicyRun(ctx context.Context, run ai.Call) error {
	cfg, err := s.repo.ForRequest(ctx).Settings(false)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return ai.ErrDisabled
	}
	if cfg.Version != run.Settings.Version {
		return ai.ErrConflict
	}
	return nil
}
