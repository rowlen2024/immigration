package repository

import (
	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// updateProjectItem 仅更新已存在的记录。只有独立案例管理允许不限定项目并修改归属。
func updateProjectItem(db *gorm.DB, projectID *uint64, id uint64, item any) error {
	query := db.Model(item).Where("id = ?", id)
	omit := []string{"id", "created_at", "deleted_at", clause.Associations}
	if projectID != nil {
		query = query.Where("project_id = ?", *projectID)
		omit = append(omit, "project_id")
	}
	// 显式选择零值字段，避免 Save 在未命中时按主键补插或覆盖其他项目的记录。
	result := query.Session(&gorm.Session{}).Select("*").Omit(omit...).Updates(item)
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}
	// MySQL 同值更新可能返回零行，按原归属复查，区分重复提交与记录不存在。
	return query.Select("id").Take(&id).Error
}

// deleteProjectItem 按路径中的两个编号硬删除有效子项，已软删记录留给项目级清理。
func deleteProjectItem(db *gorm.DB, projectID, id uint64, item any) error {
	result := db.Unscoped().Where("project_id = ? AND id = ? AND deleted_at IS NULL", projectID, id).Delete(item)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

type RequirementRepo struct {
	db *gorm.DB
}

func (r *RequirementRepo) FindByProjectID(projectID uint64) ([]model.Requirement, error) {
	var items []model.Requirement
	err := r.db.Where("project_id = ?", projectID).Order("sort_order asc").Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *RequirementRepo) Create(item *model.Requirement) error {
	return r.db.Create(item).Error
}

// Update 仅更新当前项目的申请要求。
func (r *RequirementRepo) Update(item *model.Requirement) error {
	return updateProjectItem(r.db, &item.ProjectID, item.ID, item)
}

// Delete 仅删除当前项目的申请要求。
func (r *RequirementRepo) Delete(projectID, id uint64) error {
	return deleteProjectItem(r.db, projectID, id, &model.Requirement{})
}

func (r *RequirementRepo) DeleteByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.Requirement{}).Error
}

type CostItemRepo struct {
	db *gorm.DB
}

func (r *CostItemRepo) FindByProjectID(projectID uint64) ([]model.CostItem, error) {
	var items []model.CostItem
	err := r.db.Where("project_id = ?", projectID).Order("sort_order asc").Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *CostItemRepo) Create(item *model.CostItem) error {
	return r.db.Create(item).Error
}

// Update 仅更新当前项目的费用项。
func (r *CostItemRepo) Update(item *model.CostItem) error {
	return updateProjectItem(r.db, &item.ProjectID, item.ID, item)
}

// Delete 仅删除当前项目的费用项。
func (r *CostItemRepo) Delete(projectID, id uint64) error {
	return deleteProjectItem(r.db, projectID, id, &model.CostItem{})
}

func (r *CostItemRepo) DeleteByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.CostItem{}).Error
}

type TimelinePhaseRepo struct {
	db *gorm.DB
}

func (r *TimelinePhaseRepo) FindByProjectID(projectID uint64) ([]model.TimelinePhase, error) {
	var items []model.TimelinePhase
	err := r.db.Where("project_id = ?", projectID).Order("sort_order asc").Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *TimelinePhaseRepo) Create(item *model.TimelinePhase) error {
	return r.db.Create(item).Error
}

// Update 仅更新当前项目的流程阶段。
func (r *TimelinePhaseRepo) Update(item *model.TimelinePhase) error {
	return updateProjectItem(r.db, &item.ProjectID, item.ID, item)
}

// Delete 仅删除当前项目的流程阶段。
func (r *TimelinePhaseRepo) Delete(projectID, id uint64) error {
	return deleteProjectItem(r.db, projectID, id, &model.TimelinePhase{})
}

func (r *TimelinePhaseRepo) DeleteByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.TimelinePhase{}).Error
}

type ProjectAdvantageRepo struct {
	db *gorm.DB
}

func (r *ProjectAdvantageRepo) FindByProjectID(projectID uint64) ([]model.ProjectAdvantage, error) {
	var items []model.ProjectAdvantage
	err := r.db.Where("project_id = ?", projectID).Order("sort_order asc").Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *ProjectAdvantageRepo) Create(item *model.ProjectAdvantage) error {
	return r.db.Create(item).Error
}

// Update 仅更新当前项目的项目优势。
func (r *ProjectAdvantageRepo) Update(item *model.ProjectAdvantage) error {
	return updateProjectItem(r.db, &item.ProjectID, item.ID, item)
}

// Delete 仅删除当前项目的项目优势。
func (r *ProjectAdvantageRepo) Delete(projectID, id uint64) error {
	return deleteProjectItem(r.db, projectID, id, &model.ProjectAdvantage{})
}

func (r *ProjectAdvantageRepo) DeleteByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.ProjectAdvantage{}).Error
}

// MilestoneRepo handles milestone data access.
type MilestoneRepo struct {
	db *gorm.DB
}

func (r *MilestoneRepo) DeleteByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.Milestone{}).Error
}
