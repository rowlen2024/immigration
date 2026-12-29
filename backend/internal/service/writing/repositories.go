//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  SEO 任务使用的页面仓储和采用保存事务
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

// BindRepositories 在同一事务内核对底稿并保存采用 SEO 建议的页面。
func BindRepositories(repo *repository.Repository, deps Dependencies) Dependencies {
	deps.Page = func(ctx context.Context, id uint64) (model.Page, error) {
		return repo.Page.WritingPage(ctx, id, false)
	}
	deps.Transaction = func(ctx context.Context, save func(SaveTx) error) error {
		return repo.Tx(func(tx *repository.Repository) error {
			return save(SaveTx{
				LockPage: func(id uint64) (model.Page, error) {
					return tx.Page.WritingPage(ctx, id, true)
				},
				Pages: page.New(tx.Page, tx.Nav, tx.PublicVersion),
			})
		})
	}
	return deps
}
