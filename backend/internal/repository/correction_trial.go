//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策纠错技能测试的可选文章摘要查询
//
//  Date: 2026-12-30
//  Author: mixlinker

package repository

// TrialArticle 是搜索阶段允许读取的文章摘要。
type TrialArticle struct {
	// ID 是文章编号。
	ID uint64 `json:"id"`
	// Title 是已保存的文章标题。
	Title string `json:"title"`
	// PageType 只包含普通页面和新闻。
	PageType string `json:"page_type"`
	// Status 包括尚未发布的已保存状态。
	Status string `json:"status"`
}

// TrialArticles 在正式纠错的权限范围内按编号或标题分页，不读取正文。
func (r *CorrectionRepo) TrialArticles(projects bool, id uint64, title string, page, size int) ([]TrialArticle, int64, error) {
	q := r.visiblePages(projects)
	if id != 0 {
		q = q.Where("pages.id=?", id)
	} else if title != "" {
		q = q.Where("LOCATE(?, pages.title)>0", title)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	rows := []TrialArticle{}
	err := q.Select("pages.id, pages.title, pages.page_type, pages.status").Order("pages.id DESC").Offset((page - 1) * size).Limit(size).Scan(&rows).Error
	return rows, count, err
}
