package repository

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	err := r.versions().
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
	// PageIDs 指定需要核对的文章，省略时查询整个清单。
	PageIDs []uint64
	// Published 为真时，统计和分类均仅考虑已发布的文章。
	Published bool
}

type classifyPolicyPages func([]model.Page, []model.PagePolicyRef, []VersionState) []dto.PolicyPageReview

// reviewPages 限定待复查清单和确认操作为未删除的普通页面及新闻。
func (r *PolicyRepo) reviewPages() *gorm.DB {
	return r.db.Model(&model.Page{}).Where("page_type IN ('default','news')")
}

// LockReviewPage 在政策发布锁之后锁定当前页面，与编辑和整稿采用串行。
func (r *PolicyRepo) LockReviewPage(id uint64) (model.Page, error) {
	var page model.Page
	err := r.reviewPages().Clauses(clause.Locking{Strength: "UPDATE"}).First(&page, id).Error
	return page, err
}

// ReviewData 载入查询范围内的全部引用与相关政策版本，清单及实际确认使用同一套依据。
func (r *PolicyRepo) ReviewData(ids []uint64, policyID, version uint64) ([]model.PagePolicyRef, []VersionState, error) {
	links, err := r.ReviewRefs(ids, policyID, version)
	if err != nil {
		return nil, nil, err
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
	return links, versions, err
}

// SaveSEOReview 仅更新已确认的整稿摘要和失效标记，在同一事务中记录复核人。
func (r *PolicyRepo) SaveSEOReview(page model.Page, actor uint64) error {
	if err := r.db.Model(&model.PagePolicyRef{}).Where("page_id=?", page.ID).Updates(map[string]any{
		"saved_digest": fmt.Sprintf("%x", page.ReviewDigest()),
		"stale":        false,
	}).Error; err != nil {
		return err
	}
	if err := r.AddReviewEvent(model.ArticleReviewEvent{
		PageID: page.ID, ActorID: actor, Digest: fmt.Sprintf("%x", page.ReviewDigest()),
		Action: "seo", Result: "approved",
	}); err != nil {
		return err
	}
	return r.db.Create(&model.OperationLog{
		OperatorID: &actor,
		Action:     "confirm_seo",
		Target:     "pages",
		TargetID:   &page.ID,
	}).Error
}

// 隔离查询未关联的历史文章，避免把它们误归到某一具体政策。审批期间
// 使用同一事务快照，版本、撤回、引用和总数始终对应同一时刻。
func (r *PolicyRepo) ReviewPages(q PolicyReviewsQuery, classify classifyPolicyPages) (dto.PolicyList[dto.PolicyPageReview], error) {
	out := dto.PolicyList[dto.PolicyPageReview]{Items: []dto.PolicyPageReview{}}
	offset := (q.Page - 1) * q.Size
	refs := r.db.Model(&model.PagePolicyRef{}).Select("1").Where("page_id=pages.id")
	// 每条查询都从相同的文章范围开始，避免已引用和未建记录的条件相互污染。
	pages := func() *gorm.DB {
		db := r.reviewPages()
		if len(q.PageIDs) > 0 {
			db = db.Where("pages.id IN ?", q.PageIDs)
		}
		if q.Published {
			db = db.Where("pages.status = ?", "published")
		}
		return db
	}
	load := func(rows []model.Page) ([]dto.PolicyPageReview, error) {
		if len(rows) == 0 {
			return nil, nil
		}
		ids := make([]uint64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		links, versions, err := r.ReviewData(ids, q.PolicyID, q.Version)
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
			Joins(policyMaintenanceJoin).
			Where(`f.stale OR (f.policy_id<>0 AND (v.version IS NULL OR `+unavailablePolicyVersion+`
				OR `+effectivePolicyDue+`<=?
				OR (v.valid_until<>'' AND v.valid_until<=COALESCE(NULLIF(f.event_date,''),?))
				OR (NOT f.historical AND f.event_date<>'' AND f.event_date<?)
				OR `+withdrawnQuery+` OR EXISTS (SELECT 1 FROM ai_policy_versions n
					WHERE n.policy_id=f.policy_id AND n.version>f.version AND n.valid_from<=COALESCE(NULLIF(f.event_date,''),?))))`, q.Today, q.Today, q.Today, q.Today)
		db := pages().Where("EXISTS (?)", changed)
		var rows []model.Page
		// 人工复核必须绑定完整编辑底稿，包括状态、封面、标签和排序。
		err := db.FindInBatches(&rows, 32, func(_ *gorm.DB, _ int) error {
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
