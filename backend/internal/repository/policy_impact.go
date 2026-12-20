package repository

import (
	"errors"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// ImpactVersions 先按曾经出现的范围找出相关编号，再完整载入每个编号的所有
// 版本。只连接当前范围会漏掉撤回、改换范围或未来才生效的后继版本。
func (r *PolicyRepo) ImpactVersions(ids []uint64) ([]VersionState, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	related := r.db.Table("ai_policy_versions a").Select("DISTINCT b.policy_id").
		Joins("JOIN ai_policy_versions b ON a.jurisdiction=b.jurisdiction AND a.program=b.program AND a.topic=b.topic AND a.subject_type=b.subject_type AND a.event_type=b.event_type").
		Where("a.policy_id IN ?", ids)
	const limit = 2048
	var rows []VersionState
	err := r.db.Table("ai_policy_versions v").Select("v.*, "+withdrawnQuery+" AS withdrawn, "+replacedQuery+" AS replaced").
		Where("v.policy_id IN (?)", related).Order("v.policy_id,v.version").Limit(limit + 1).Find(&rows).Error
	if err == nil && len(rows) > limit {
		return nil, errors.New("政策版本集合过大，无法完整复查")
	}
	return rows, err
}

type PolicyReviewsQuery struct {
	PolicyID, Version uint64
	Status            string
	Page, Size        int
	Today             string
}

type classifyPolicyPages func([]model.Page, []model.PagePolicyRef, []VersionState) []dto.PolicyPageReview

// 隔离查询未关联的历史文章，避免把它们误归到某一具体政策。审批期间
// 使用同一事务快照，版本、撤回、引用和总数始终对应同一时刻。
func (r *PolicyRepo) ReviewPages(q PolicyReviewsQuery, classify classifyPolicyPages) (dto.PolicyList[dto.PolicyPageReview], error) {
	out := dto.PolicyList[dto.PolicyPageReview]{Items: []dto.PolicyPageReview{}}
	offset := (q.Page - 1) * q.Size
	pages := func() *gorm.DB { return r.db.Model(&model.Page{}).Where("page_type IN ('default','news')") }
	refs := r.db.Model(&model.PagePolicyRef{}).Select("1").Where("page_id=pages.id")
	load := func(rows []model.Page) ([]dto.PolicyPageReview, error) {
		if len(rows) == 0 {
			return nil, nil
		}
		ids := make([]uint64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		links, err := r.ReviewRefs(ids, q.PolicyID, q.Version)
		if err != nil {
			return nil, err
		}
		var policies []uint64
		seen := map[uint64]bool{}
		for _, link := range links {
			if link.PolicyID != 0 && !seen[link.PolicyID] {
				policies = append(policies, link.PolicyID)
				seen[link.PolicyID] = true
			}
		}
		versions, err := r.ImpactVersions(policies)
		if err != nil {
			return nil, err
		}
		return classify(rows, links, versions), nil
	}
	const fields = "id,page_type,title,content,meta_title,meta_description,updated_at"
	if q.PolicyID != 0 {
		refs = refs.Where("policy_id=?", q.PolicyID)
		if q.Version != 0 {
			refs = refs.Where("version=?", q.Version)
		}
		db := pages().Where("EXISTS (?)", refs)
		if err := db.Count(&out.Total).Error; err != nil {
			return out, err
		}
		var rows []model.Page
		if err := db.Select(fields).Order("updated_at DESC,id DESC").Offset(offset).Limit(q.Size).Find(&rows).Error; err != nil {
			return out, err
		}
		items, err := load(rows)
		out.Items = append(out.Items, items...)
		return out, err
	}
	// 只读取引用已失效、超过复核日、事件日已过、已撤回或有后继版本
	// 的文章。再按时点和实际正文区分需要修订、历史保留及无需修改。
	if q.Status != "untracked" {
		changed := r.db.Table("page_policy_refs f").Select("1").Where("f.page_id=pages.id").
			Joins("LEFT JOIN ai_policy_versions v ON v.policy_id=f.policy_id AND v.version=f.version").
			Where("f.stale OR (f.policy_id<>0 AND (v.version IS NULL OR v.review_due_at<=? OR (v.valid_until<>'' AND v.valid_until<=COALESCE(NULLIF(f.event_date,''),?)) OR (NOT f.historical AND f.event_date<>'' AND f.event_date<?) OR "+withdrawnQuery+" OR EXISTS (SELECT 1 FROM ai_policy_versions n WHERE n.policy_id=f.policy_id AND n.version>f.version AND n.valid_from<=COALESCE(NULLIF(f.event_date,''),?))))", q.Today, q.Today, q.Today, q.Today)
		db := pages().Where("EXISTS (?)", changed)
		var rows []model.Page
		err := db.Select(fields).FindInBatches(&rows, 32, func(_ *gorm.DB, _ int) error {
			items, err := load(rows)
			if err != nil {
				return err
			}
			for _, item := range items {
				if item.Status != "review" && item.Status != "revise" || q.Status != "" && item.Status != q.Status {
					continue
				}
				if out.Total >= int64(offset) && len(out.Items) < q.Size {
					out.Items = append(out.Items, item)
				}
				out.Total++
			}
			return nil
		}).Error
		if err != nil {
			return out, err
		}
	}
	if q.Status == "" || q.Status == "untracked" {
		db := pages().Where("NOT EXISTS (?)", refs)
		var count int64
		if err := db.Count(&count).Error; err != nil {
			return out, err
		}
		if count > 0 && len(out.Items) < q.Size {
			var rows []model.Page
			err := db.Select("id,title,page_type,updated_at").Order("updated_at DESC,id DESC").
				Offset(max(0, offset-int(out.Total))).Limit(q.Size - len(out.Items)).Find(&rows).Error
			if err != nil {
				return out, err
			}
			out.Items = append(out.Items, classify(rows, nil, nil)...)
		}
		out.Total += count
	}
	return out, nil
}

// 取单页的全部引用，不能只按原政策挑一条作为该页的判定。
func (r *PolicyRepo) ReviewRefs(ids []uint64, policyID, version uint64) ([]model.PagePolicyRef, error) {
	var rows []model.PagePolicyRef
	db := r.db.Where("page_id IN ?", ids)
	if policyID != 0 {
		db = db.Where("policy_id=?", policyID)
	}
	if version != 0 {
		db = db.Where("version=?", version)
	}
	err := db.Order("page_id, id").Find(&rows).Error
	return rows, err
}
