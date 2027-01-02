package repository

import (
	"context"
	"strings"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type OperationLogRepo struct {
	db *gorm.DB
}

func (r *OperationLogRepo) Create(ctx context.Context, entry *model.OperationLog) error {
	return r.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Discard}).Create(entry).Error
}

// 用 MySQL 的自然月计算月末边界，列表与分批清理使用相同口径。
const operationCutoff = "DATE_SUB(?, INTERVAL 3 MONTH)"

func (r *OperationLogRepo) DeleteExpired(ctx context.Context, now time.Time, limit int) (int64, error) {
	res := r.db.WithContext(ctx).Exec("DELETE FROM operation_logs WHERE created_at < "+operationCutoff+" ORDER BY created_at, id LIMIT ?", now, limit)
	return res.RowsAffected, res.Error
}

func (r *OperationLogRepo) List(ctx context.Context, f dto.OperationLogQuery) ([]model.OperationLog, int64, error) {
	q := r.db.WithContext(ctx).Model(&model.OperationLog{}).Where("created_at >= "+operationCutoff, time.Now())
	if f.From != nil {
		q = q.Where("created_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("created_at < ?", *f.To)
	}
	if f.Module != "" {
		q = q.Where("target = ?", f.Module)
	}
	if f.Action != "" {
		q = q.Where("action = ?", f.Action)
	}
	if f.Result != "" {
		// 旧网站设置只在保存成功时写日志。
		q = q.Where("COALESCE(details->>'$.result', IF(target='site_settings' AND action='update','success','')) = ?", f.Result)
	}
	if op := strings.TrimSpace(f.Operator); op != "" {
		q = q.Where("LOCATE(?, details->>'$.operator' COLLATE utf8mb4_0900_ai_ci) > 0 OR CAST(operator_id AS CHAR) = ?", op, strings.TrimPrefix(op, "#"))
	}
	if key := strings.TrimSpace(f.Keyword); key != "" {
		q = q.Where("LOCATE(?, details->>'$.object' COLLATE utf8mb4_0900_ai_ci) > 0 OR LOCATE(?, ip) > 0 OR CAST(target_id AS CHAR) = ?", key, key, strings.TrimPrefix(key, "#"))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.OperationLog
	err := q.Order("created_at DESC, id DESC").Limit(f.PerPage).Offset((f.Page - 1) * f.PerPage).Find(&rows).Error
	return rows, total, err
}
