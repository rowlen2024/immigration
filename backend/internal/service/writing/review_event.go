package writing

import (
	"context"
	"fmt"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/snapshot"
)

// 审查事件仅保存服务端已汇总的数字，未覆盖和待补证不能混为一类。
func (w *writingWork) completeReview() bool {
	c := w.coverage
	return c != nil && c.Total > 0 && c.Total == c.Assessed && c.Total == len(w.checks) &&
		(c.Status == "no_policy" || c.Status == "supported" || c.Status == "missing_evidence")
}

// recordApproval 与引用写入使用同一事务，沿用引用绑定的已保存整稿摘要。
func (w *writingWork) recordApproval(tx SaveTx, uid, pageID uint64, action string, refs []model.PagePolicyRef) error {
	if len(refs) == 0 || !w.completeReview() || w.coverage.Status == "missing_evidence" || tx.AddReviewEvent == nil {
		return ai.ErrConflict
	}
	if err := tx.ReplaceRefs(pageID, refs); err != nil {
		return err
	}
	return tx.AddReviewEvent(model.ArticleReviewEvent{
		PageID: pageID, ActorID: uid, Digest: refs[0].SavedDigest,
		Action: action, Result: "approved", Total: w.coverage.Total, Assessed: w.coverage.Assessed,
	})
}

// recordPendingReview 只在最终待核结论产生时执行。保留已保存稿的摘要，不修改页面和审核凭证。
func (s *Service) recordPendingReview(ctx context.Context, uid uint64, w *writingWork, expires time.Time) error {
	if w.in.PageID == 0 || w.in.Mode == "seo" || !w.completeReview() {
		return nil
	}
	if s.deps.Transaction == nil {
		return ai.ErrConflict
	}
	event := model.ArticleReviewEvent{
		PageID: w.in.PageID, ActorID: uid, Action: "candidate", Result: "revise",
		Total: w.coverage.Total, Assessed: w.coverage.Assessed,
	}
	if w.fromDatabase {
		event.Action = "original"
	}
	for _, check := range w.checks {
		if check.Status == "unverified" {
			event.Missing++
		}
	}
	// 还可能有影响整篇的依据缺口，此时逐句缺证数可为零。
	if event.Missing > 0 || w.coverage.Status == "missing_evidence" || len(w.gaps) > 0 {
		event.Result = "evidence"
	}
	// 任务正在等待返回付费结果，额外的记录操作不能长时间等待其他编辑者释放页面锁。
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return s.deps.Transaction(ctx, func(tx SaveTx) error {
		if len(w.proofs) > 0 {
			if err := tx.LockPolicies(); err != nil {
				return err
			}
		}
		page, err := tx.LockPage(w.in.PageID)
		if err != nil || page.ID != w.in.PageID || snapshot.Page(page) != w.in.BaseRevision ||
			(w.fromDatabase && !w.matchesOriginalReview(page)) {
			return ai.ErrConflict
		}
		if err := w.revalidate(tx.Versions); err != nil {
			return err
		}
		if !time.Now().Before(expires) || tx.AddReviewEvent == nil {
			return ai.ErrConflict
		}
		event.Digest = fmt.Sprintf("%x", page.ReviewDigest())
		return tx.AddReviewEvent(event)
	})
}
