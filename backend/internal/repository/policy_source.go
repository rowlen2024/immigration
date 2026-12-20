package repository

import (
	"time"

	"mygo-immigration/backend/internal/model"
)

func (r *PolicyRepo) Sources(page, size int) ([]model.PolicySource, int64, error) {
	q := r.db.Model(&model.PolicySource{})
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.PolicySource
	err := q.Omit("material", "digest").Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, count, err
}

func (r *PolicyRepo) Source(id uint64) (model.PolicySource, error) {
	var row model.PolicySource
	err := r.db.First(&row, id).Error
	return row, err
}

func (r *PolicyRepo) AddSource(row *model.PolicySource) error {
	return r.db.Create(row).Error
}

// 配置保存、领取检查和完成检查都校验同一个修订号。网络请求不持有事务，
// 运行时的配置修改会使迟到结果失效，避免重新打开已停用的自动监测。
func (r *PolicyRepo) UpdateSource(row *model.PolicySource, columns ...string) (bool, error) {
	db := r.db.Model(row).Where("revision=?", row.Revision-1).Select(append(columns, "revision")).Updates(row)
	return db.RowsAffected == 1, db.Error
}

func (r *PolicyRepo) DueSources(now time.Time) ([]model.PolicySource, error) {
	var rows []model.PolicySource
	err := r.db.Select("id", "revision").Where("enabled AND next_check_at<=?", now).
		Order("next_check_at, id").Limit(12).Find(&rows).Error
	return rows, err
}

func (r *PolicyRepo) RecordSourceCheck(row *model.PolicySourceCheck) error {
	return r.db.Create(row).Error
}
