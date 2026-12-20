package repository

import (
	"context"

	"gorm.io/gorm/clause"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
)

func (r *AIRepo) WritingProjects(ids []uint64) ([]AIProjectMaterial, error) {
	var rows []AIProjectMaterial
	err := r.db.Table("projects").Select("id,name,country,tagline,target_crowd").Where("status=1 AND deleted_at IS NULL AND id IN ?", ids).Order("id").Limit(12).Scan(&rows).Error
	return rows, err
}

// 模型仅能从已发布的范围中选择。后续再取完整版本、撤回与冲突集合。
type WritingScope struct {
	PolicyID     uint64 `json:"key"`
	policy.Scope `gorm:"embedded"`
}

func (r *PolicyRepo) WritingScopes(terms string) ([]WritingScope, error) {
	var rows []WritingScope
	err := r.db.Table("ai_policy_versions v").Distinct("v.policy_id,v.jurisdiction,v.program,v.topic,v.subject_type,v.event_type").
		Where("INSTR(?,v.program)>0 AND NOT "+withdrawnQuery, terms).
		Order("v.policy_id DESC,v.topic,v.subject_type,v.event_type,v.jurisdiction,v.program").Limit(48).Find(&rows).Error
	return rows, err
}

func (r *PageRepo) WritingPage(ctx context.Context, id uint64, lock bool) (model.Page, error) {
	var p model.Page
	q := r.db.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.First(&p, id).Error
	return p, err
}

func (r *PageRepo) ReplaceWritingRefs(id uint64, refs []model.PagePolicyRef) error {
	if err := r.db.Where("page_id=?", id).Delete(&model.PagePolicyRef{}).Error; err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	return r.db.Create(&refs).Error
}
