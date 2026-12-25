package repository

import (
	"mygo-immigration/backend/internal/model"
)

// AddReviewEvent 由持有文章锁的业务事务调用。仅允许追加历史。
func (r *PolicyRepo) AddReviewEvent(event model.ArticleReviewEvent) error {
	return r.db.Create(&event).Error
}

// LatestReviewEvents 每篇最多读两条，候选稿审查不能遮住已有正式通过时间。
func (r *PolicyRepo) LatestReviewEvents(pageIDs []uint64) (map[uint64]model.ArticleReviewEvent, map[uint64]model.ArticleReviewEvent, error) {
	latest := map[uint64]model.ArticleReviewEvent{}
	approved := map[uint64]model.ArticleReviewEvent{}
	ids := r.db.Model(&model.ArticleReviewEvent{}).Select("MAX(id)").Group("page_id, (result = 'approved')")
	if len(pageIDs) > 0 {
		ids = ids.Where("page_id IN ?", pageIDs)
	}
	var events []model.ArticleReviewEvent
	err := r.db.Model(&model.ArticleReviewEvent{}).Select("id,page_id,digest,action,result,created_at").
		Where("id IN (?)", ids).Order("id ASC").Find(&events).Error
	for _, e := range events {
		latest[e.PageID] = e
		if e.Result == "approved" {
			approved[e.PageID] = e
		}
	}
	return latest, approved, err
}

// PublishedReviewPages 按给定编号的首次出现顺序返回可复查的已发布稿件。
func (r *PolicyRepo) PublishedReviewPages(ids []uint64) ([]model.Page, error) {
	var rows []model.Page
	if err := r.reviewPages().Where("status = ? AND id IN ?", "published", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint64]model.Page, len(rows))
	for _, p := range rows {
		byID[p.ID] = p
	}
	ordered := make([]model.Page, 0, len(rows))
	for _, id := range ids {
		if p, ok := byID[id]; ok {
			ordered = append(ordered, p)
			delete(byID, id)
		}
	}
	return ordered, nil
}

// ArticleHistory 展示已发布文章的审查历史。底稿摘要只用于服务端比对。
func (r *PolicyRepo) ArticleHistory(id uint64, page, size int) (model.Page, []model.ArticleReviewEvent, int64, error) {
	var p model.Page
	if err := r.reviewPages().Select("id,page_type,title,content,meta_title,meta_description").
		Where("status = ? AND id = ?", "published", id).First(&p).Error; err != nil {
		return p, nil, 0, err
	}
	query := r.db.Model(&model.ArticleReviewEvent{}).Where("page_id=?", id)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return p, nil, 0, err
	}
	var rows []model.ArticleReviewEvent
	err := query.Order("id DESC").Limit(size).Offset((page - 1) * size).Find(&rows).Error
	return p, rows, total, err
}
