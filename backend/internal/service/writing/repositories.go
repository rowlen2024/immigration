//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作任务使用的页面、项目、政策仓储和采用保存事务
//
//  Date: 2026-12-23
//  Author: mixlinker

package writing

import (
	"context"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/page"
)

// BindRepositories 让底稿、选证与采用事务始终使用同一组仓储，页面及引用一起提交。
func BindRepositories(repo *repository.Repository, deps Dependencies) Dependencies {
	deps.Page = func(ctx context.Context, id uint64) (model.Page, error) {
		return repo.Page.WritingPage(ctx, id, false)
	}
	deps.Projects = func(ctx context.Context, ids []uint64) ([]repository.AIProjectMaterial, error) {
		return repo.AI.ForRequest(ctx).WritingProjects(ids)
	}
	deps.Policies = func(ctx context.Context) Policies {
		return repo.Policies.ForRequest(ctx)
	}
	deps.Transaction = func(ctx context.Context, save func(SaveTx) error) error {
		return repo.Tx(func(tx *repository.Repository) error {
			policies := tx.Policies.ForRequest(ctx)
			return save(SaveTx{
				LockPolicies: policies.LockRelease,
				LockPage: func(id uint64) (model.Page, error) {
					return tx.Page.WritingPage(ctx, id, true)
				},
				Versions:       policies,
				Pages:          page.New(tx.Page, tx.Nav, tx.PublicVersion),
				ReplaceRefs:    tx.Page.ReplaceWritingRefs,
				AddReviewEvent: policies.AddReviewEvent,
			})
		})
	}
	return deps
}
