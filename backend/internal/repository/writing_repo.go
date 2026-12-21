package repository

import (
	"context"
	"errors"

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
	Version      uint64 `json:"version,omitempty"`
	policy.Scope `gorm:"embedded"`
}

// 小库在请求内建立全文索引。一次读取同一时刻的发布、替代和撤回状态，
// 不以计划名过滤，也不从不完整集合选证。草稿不在版本表中。
func (r *PolicyRepo) WritingCatalogue() ([]VersionState, error) {
	const limit = 4096
	var rows []VersionState
	err := r.versions().
		Order("v.policy_id,v.version DESC").Limit(limit + 1).Find(&rows).Error
	if err == nil && len(rows) > limit {
		return nil, errors.New("已发布政策超过写作索引容量，无法完整检索")
	}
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
