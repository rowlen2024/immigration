package repository

import (
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
)

// 来源计数和关联列表共用当前发布版本。保留编辑中或暂停引用的已发布依据，
// 排除撤回版本。按原件地址精确匹配，同一政策引用多个 PDF 页只计一次。
func (r *PolicyRepo) sourcePolicies() *gorm.DB {
	return r.db.Table("ai_policy_versions v").
		Joins("JOIN ai_policies p ON p.id=v.policy_id AND p.current_version=v.version").
		Joins(`JOIN JSON_TABLE(v.snapshot,'$.sources[*]' COLUMNS(url VARCHAR(1500) PATH '$.url')) refs ON TRUE`).
		Joins("JOIN ai_policy_sources s ON s.url=CAST(SUBSTRING_INDEX(refs.url,'#',1) AS BINARY)").
		Where("NOT " + withdrawnQuery)
}

func (r *PolicyRepo) LinkedPolicyCounts(ids []uint64) (map[uint64]int64, error) {
	out := make(map[uint64]int64, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID    uint64
		Total int64
	}
	err := r.sourcePolicies().Where("s.id IN ?", ids).
		Select("s.id, COUNT(DISTINCT v.policy_id) AS total").Group("s.id").Scan(&rows).Error
	for _, row := range rows {
		out[row.ID] = row.Total
	}
	return out, err
}

// ReanalysisRequests 只查询当前来源页的人工重跑记录，不混用抓取冷却时间。
func (r *PolicyRepo) ReanalysisRequests(ids []uint64, since time.Time) (map[uint64]bool, error) {
	out := make(map[uint64]bool)
	if len(ids) == 0 {
		return out, nil
	}
	var recent []uint64
	err := r.db.Model(&model.PolicySourceCheck{}).
		Where("source_id IN ? AND status='reanalyze' AND checked_at>?", ids, since).
		Distinct("source_id").Pluck("source_id", &recent).Error
	for _, id := range recent {
		out[id] = true
	}
	return out, err
}

func (r *PolicyRepo) SourceParents(ids []uint64) (map[uint64]model.PolicySource, error) {
	out := make(map[uint64]model.PolicySource)
	if len(ids) == 0 {
		return out, nil
	}
	var parents []model.PolicySource
	err := r.db.Omit("material", "confirmed_material").Where("id IN ?", ids).Find(&parents).Error
	for _, row := range parents {
		out[row.ID] = row
	}
	return out, err
}

// BlockStart 从最近一次成功核验后找第一次阻断。多份来源相继变化会分别记录。
func (r *PolicyRepo) BlockStart(id, version uint64) (model.PolicyEvent, error) {
	var event model.PolicyEvent
	last := r.db.Model(&model.PolicyEvent{}).Select("COALESCE(MAX(id),0)").
		Where("policy_id=? AND version=? AND action IN ('verify','auto_verify')", id, version)
	err := r.db.Where("policy_id=? AND version=? AND action='auto_block' AND id>(?)", id, version, last).
		Order("id ASC").Limit(1).Find(&event).Error
	return event, err
}

func (r *PolicyRepo) RecentPolicyRetry(id, version uint64, since time.Time) (bool, error) {
	var count int64
	err := r.db.Model(&model.PolicyEvent{}).Where("policy_id=? AND version=? AND action='retry' AND event_at>?", id, version, since).Count(&count).Error
	return count != 0, err
}
