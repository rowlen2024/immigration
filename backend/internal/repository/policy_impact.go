package repository

import (
	"errors"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// ImpactVersions 先按曾经出现的范围找出相关编号，再完整载入每个编号的所有
// 版本。只连接当前范围会漏掉撤回、改换范围或未来才生效的后继版本。
func (r *PolicyRepo) ImpactVersions(policyID uint64) ([]VersionState, error) {
	related := r.db.Table("ai_policy_versions a").Select("DISTINCT b.policy_id").
		Joins("JOIN ai_policy_versions b ON a.jurisdiction=b.jurisdiction AND a.program=b.program AND a.topic=b.topic AND a.subject_type=b.subject_type AND a.event_type=b.event_type").
		Where("a.policy_id=?", policyID)
	const limit = 2048
	var rows []VersionState
	err := r.versions().
		Where("v.policy_id IN (?)", related).Order("v.policy_id,v.version").Limit(limit + 1).Find(&rows).Error
	if err == nil && len(rows) > limit {
		return nil, errors.New("政策版本集合过大，无法完整复查")
	}
	return rows, err
}

type PolicyReviewsQuery struct {
	PolicyID, Version uint64
	Page, Size        int
}

type classifyPolicyPages func([]model.Page, []model.PagePolicyRef, []VersionState) []dto.PolicyPageReview

// ReviewPages 只查询引用指定政策的文章，计数和分页使用相同的可见范围。
func (r *PolicyRepo) ReviewPages(q PolicyReviewsQuery, classify classifyPolicyPages) (dto.PolicyList[dto.PolicyPageReview], error) {
	out := dto.PolicyList[dto.PolicyPageReview]{Items: []dto.PolicyPageReview{}}
	offset := (q.Page - 1) * q.Size
	refs := r.db.Model(&model.PagePolicyRef{}).Select("1").Where("page_id=pages.id AND policy_id=?", q.PolicyID)
	// 影响分类需要正文及搜索文案来核对引用时的版本。
	const fields = "id,page_type,title,content,meta_title,meta_description,updated_at"
	if q.Version != 0 {
		refs = refs.Where("version=?", q.Version)
	}
	db := r.db.Model(&model.Page{}).Where("page_type IN ('default','news')").Where("EXISTS (?)", refs)
	if err := db.Count(&out.Total).Error; err != nil {
		return out, err
	}
	var rows []model.Page
	if err := db.Select(fields).Order("updated_at DESC,id DESC").Offset(offset).Limit(q.Size).Find(&rows).Error; err != nil {
		return out, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	links, err := r.reviewRefs(ids, q)
	if err != nil {
		return out, err
	}
	// 影响查询限定一项政策，仍需载入相同范围内的后继版本。
	versions, err := r.ImpactVersions(q.PolicyID)
	if err != nil {
		return out, err
	}
	out.Items = classify(rows, links, versions)
	return out, nil
}

// reviewRefs 只加载本页文章中与影响查询范围一致的历史政策引用。
func (r *PolicyRepo) reviewRefs(ids []uint64, q PolicyReviewsQuery) ([]model.PagePolicyRef, error) {
	var rows []model.PagePolicyRef
	db := r.db.Where("page_id IN ? AND policy_id=?", ids, q.PolicyID)
	if q.Version != 0 {
		db = db.Where("version=?", q.Version)
	}
	err := db.Order("page_id, id").Find(&rows).Error
	return rows, err
}
