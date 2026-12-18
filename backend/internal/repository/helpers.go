package repository

import (
	"time"

	"gorm.io/gorm"
)

const pinnedListOrder = "is_pinned desc, sort_order asc, id desc"

// 项目、文章和案例的列表及选项共享同一排序。调用方先限定可见范围、筛选条件和返回列。
func findPinnedList[T any](query *gorm.DB, page, perPage int) ([]T, int64, error) {
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page > 0 && perPage > 0 {
		query = query.Offset((page - 1) * perPage).Limit(perPage)
	}
	var rows []T
	if err := query.Order(pinnedListOrder).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// CountByModel returns the total count of rows for the given model type.
func CountByModel[T any](db *gorm.DB) (int64, error) {
	var c int64
	err := db.Model(new(T)).Count(&c).Error
	return c, err
}

// CountByModelRange returns the count of rows created between start (inclusive) and end (exclusive).
func CountByModelRange[T any](db *gorm.DB, start, end time.Time) (int64, error) {
	var c int64
	err := db.Model(new(T)).Where("created_at >= ? AND created_at < ?", start, end).Count(&c).Error
	return c, err
}

// PluckUploadsByColumn returns non-empty column values containing /uploads/ references (unscoped).
func PluckUploadsByColumn[T any](db *gorm.DB, column string) ([]string, error) {
	var urls []string
	err := db.Unscoped().Model(new(T)).
		Where(column+" LIKE ?", "%/uploads/%").
		Pluck(column, &urls).Error
	return urls, err
}
