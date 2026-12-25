package repository

import (
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
)

// ReviewMetrics 先按 UTC 毫秒范围命中时间索引，再按东八区日历分组。
// 跨日重复的文章只计一次，不能用按日去重数相加来推算总数。
func (r *PolicyRepo) ReviewMetrics(start, end int64) (dto.ReviewMetrics, error) {
	out := dto.ReviewMetrics{Days: []dto.DailyReviews{}}
	query := func() *gorm.DB {
		return r.db.Table("article_review_events e").
			Joins("JOIN pages p ON p.id=e.page_id AND p.deleted_at IS NULL AND p.status='published' AND p.page_type IN ('default','news')").
			Where("e.created_at>=? AND e.created_at<?", start, end)
	}
	const counts = `COUNT(CASE WHEN e.action<>'seo' THEN 1 END) AS attempts,
 COUNT(DISTINCT CASE WHEN e.action<>'seo' THEN e.page_id END) AS articles,
 COUNT(CASE WHEN e.action<>'seo' AND e.result='approved' THEN 1 END) AS approved,
 COUNT(CASE WHEN e.result='evidence' THEN 1 END) AS evidence,
 COUNT(CASE WHEN e.result='revise' THEN 1 END) AS revise,
 COUNT(CASE WHEN e.action='seo' THEN 1 END) AS seo`
	if err := query().Select(counts).Scan(&out.Total).Error; err != nil {
		return out, err
	}
	const day = "DATE_FORMAT(DATE_ADD('1970-01-01', INTERVAL FLOOR((e.created_at+28800000)/86400000) DAY), '%Y-%m-%d')"
	err := query().Select(day + " AS date, " + counts).Group("date").Order("date DESC").Scan(&out.Days).Error
	return out, err
}
