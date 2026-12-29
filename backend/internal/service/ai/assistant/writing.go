//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 任务依赖装配和页面事务适配
//
//  Date: 2026-12-22
//  Author: mixlinker

package assistant

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/writing"
)

// WritingDependencies 绑定 SEO 任务所用的运行配置、账号权限、项目材料和事务。
func WritingDependencies(repo *repository.Repository, models *Service, permissions func(uint64) ([]string, error), now func() time.Time) writing.Dependencies {
	return writing.BindRepositories(repo, writing.Dependencies{
		Models: writing.Models{
			Settings: func(ctx context.Context) (model.AISettings, error) {
				return repo.AI.ForRequest(ctx).Settings(false)
			},
			Skills:   models.activeWritingSkills,
			Generate: models.generate,
			RetryAt:  models.limits.RetryAt,
		},
		ActiveUser:   models.ActiveUser,
		Permissions:  permissions,
		Category:     models.CategoryPreview,
		AdoptionTime: now,
	})
}
