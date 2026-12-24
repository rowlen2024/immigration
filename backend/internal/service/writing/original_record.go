//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原文审核通过后的记录与事务内复核
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"context"
	"slices"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// matchesOriginalReview 用锁定的原始 HTML 重新分批，核对实际受审的标题、段落、表头及顺序。
func (w *writingWork) matchesOriginalReview(page model.Page) bool {
	if page.ID != w.in.PageID || snapshot.Page(page) != w.in.BaseRevision ||
		page.PageType != writingPageType(w.in.Scene) || page.Title != w.title || w.title != w.in.Subject {
		return false
	}
	parts, err := originalReviewParts(page.Content)
	if err != nil || len(parts) == 0 || len(parts) != w.in.PartCount || len(parts) != len(w.candidate) {
		return false
	}
	for i, part := range parts {
		if !slices.Equal(part, w.candidate[i]) {
			return false
		}
	}
	return true
}

// RecordOriginalReview 仅记录数据库原稿的整篇核验结果，不采用 SEO 建议或保存页面。
func (s *Service) RecordOriginalReview(ctx context.Context, uid uint64, id string, rev uint64) error {
	t, err := s.lockWriting(ctx, uid, id)
	if err != nil {
		return err
	}
	defer t.Unlock()
	f, w := t.Flow, &t.Work
	// 正文全部通过后才进入 SEO。仅最后的 SEO 调用失败时仍可保留正文审核结果。
	c := w.coverage
	if !w.fromDatabase || w.in.Mode != "review" || w.in.PageID == 0 || f.Revision != rev ||
		!f.Approved || f.Stage != "seo" || (f.State != "done" && f.State != "failed") ||
		c == nil || (c.Status != "supported" && c.Status != "no_policy") ||
		c.Total == 0 || c.Assessed != c.Total || len(w.checks) != c.Total {
		return ai.ErrConflict
	}
	if _, err := s.writingRun(ctx, uid, w, f.Stage); err != nil {
		return err
	}
	// 响应丢失后的重试或单独重试 SEO 不能再次覆盖该页的引用。
	if t.Saved {
		return nil
	}
	err = s.deps.Transaction(ctx, func(tx SaveTx) error {
		// 与整稿采用使用相同的加锁顺序，锁内复查等待期间可能发生的撤回和改稿。
		if len(w.proofs) > 0 {
			if err := tx.LockPolicies(); err != nil {
				return err
			}
		}
		page, err := tx.LockPage(w.in.PageID)
		if err != nil || !w.matchesOriginalReview(page) {
			return ai.ErrConflict
		}
		if err := w.revalidate(tx.Versions); err != nil {
			return err
		}
		refs := w.pageRefs(&page)
		// 不允许把已用依据丢失的稿件降为无政策主张的审核记录。
		if len(refs) == 0 || (refs[0].PolicyID == 0) != (c.Status == "no_policy") || !time.Now().Before(t.Expires) {
			return ai.ErrConflict
		}
		if err := tx.ReplaceRefs(page.ID, refs); err != nil {
			return err
		}
		if !time.Now().Before(t.Expires) {
			return ai.ErrConflict
		}
		return nil
	})
	if err != nil {
		return err
	}
	t.Saved = true
	return nil
}
