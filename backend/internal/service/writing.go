//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  应用级写作依赖装配和页面事务适配
//
//  Date: 2026-12-22
//  Author: mixlinker

package service

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/writing"
)

// writingDependencies 绑定写作所用的运行配置、账号权限、项目材料和事务。
func writingDependencies(repo *repository.Repository, models *AIService, permissions func(uint64) ([]string, error), now func() time.Time) writing.Dependencies {
	return writing.Dependencies{
		Models: writing.Models{
			Settings: func(ctx context.Context) (model.AISettings, error) {
				return repo.AI.ForRequest(ctx).Settings(false)
			},
			Skills:   models.activeWritingSkills,
			Generate: models.generate,
			Complete: models.complete,
			RetryAt:  models.limits.RetryAt,
		},
		ActiveUser:  models.ActiveUser,
		Permissions: permissions,
		Page: func(ctx context.Context, id uint64) (model.Page, error) {
			return repo.Page.WritingPage(ctx, id, false)
		},
		Category: models.CategoryPreview,
		Projects: func(ctx context.Context, ids []uint64) ([]repository.AIProjectMaterial, error) {
			return repo.AI.ForRequest(ctx).WritingProjects(ids)
		},
		Policies: func(ctx context.Context) writing.Policies {
			return repo.Policies.ForRequest(ctx)
		},
		EmbeddingModel: func(ctx context.Context) (string, error) {
			cfg, err := loadPolicySettings(repo.Policies.ForRequest(ctx), false)
			return cfg.EmbedModel, err
		},
		QueueResearch: func(ctx context.Context, questions []string) {
			queuePolicyResearch(repo.Policies.ForRequest(ctx), questions)
		},
		Transaction: func(ctx context.Context, save func(writing.SaveTx) error) error {
			return repo.Tx(func(tx *repository.Repository) error {
				return save(writing.SaveTx{
					LockPolicies: tx.Policies.LockRelease,
					LockPage: func(id uint64) (model.Page, error) {
						return tx.Page.WritingPage(ctx, id, true)
					},
					Versions:    tx.Policies.ForRequest(ctx),
					Pages:       NewPageService(tx.Page, tx.Nav),
					ReplaceRefs: tx.Page.ReplaceWritingRefs,
				})
			})
		},
		AdoptionTime: now,
	}
}
