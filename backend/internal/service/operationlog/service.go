package operationlog

import (
	"context"
	"log/slog"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

type Service struct {
	repo *repository.OperationLogRepo
}

func New(repo *repository.OperationLogRepo) *Service {
	return &Service{repo: repo}
}

// Record 在业务处理结束后独立写入。限制等待时间，不改变原请求的状态及响应。
func (s *Service) Record(entry *model.OperationLog) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.repo.Create(ctx, entry); err != nil {
		slog.Warn("写入操作日志失败", "module", entry.Target, "action", entry.Action, "error", err)
	}
}

func (s *Service) List(ctx context.Context, f dto.OperationLogQuery) ([]dto.OperationLogItem, int64, error) {
	rows, total, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.OperationLogItem, 0, len(rows))
	for _, row := range rows {
		info := row.Details
		if row.Target == "site_settings" && row.Action == "update" && info.Result == "" {
			info.Result = "success"
		}
		items = append(items, dto.OperationLogItem{
			ID: row.ID, CreatedAt: row.CreatedAt, OperatorID: row.OperatorID, Operator: info.Operator,
			Module: row.Target, Action: row.Action, TargetID: row.TargetID, Object: info.Object,
			Result: info.Result, IP: row.IP, Client: info.Client,
		})
	}
	return items, total, nil
}

// RunCleanup 启动时立即清理，随后每 24 小时执行一次，取消服务时停止。
func (s *Service) RunCleanup(ctx context.Context) {
	const batch = 500
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		now := time.Now()
		for ctx.Err() == nil {
			n, err := s.repo.DeleteExpired(ctx, now, batch)
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("清理过期操作日志失败", "error", err)
				}
				break
			}
			if n < batch {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
