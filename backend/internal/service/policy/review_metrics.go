package policy

import (
	"context"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
)

// ReviewMetrics 以北京时间的自然日为准，首尾日期均计入，最长一年。
func (s *Service) ReviewMetrics(ctx context.Context, from, to string) (dto.ReviewMetrics, error) {
	var result dto.ReviewMetrics
	zone := time.FixedZone("UTC+8", 8*3600)
	start, e1 := time.ParseInLocation(time.DateOnly, from, zone)
	last, e2 := time.ParseInLocation(time.DateOnly, to, zone)
	if e1 != nil || e2 != nil || start.Year() < 1 || last.Before(start) || last.Sub(start) >= 366*24*time.Hour {
		return result, ai.ErrBadRequest
	}
	err := s.repo.ForRequest(ctx).Transaction(func(tx *repository.PolicyRepo) error {
		var err error
		result, err = tx.ReviewMetrics(start.UnixMilli(), last.AddDate(0, 0, 1).UnixMilli())
		return err
	})
	return result, err
}
