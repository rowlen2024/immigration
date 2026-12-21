package service

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"time"

	"mygo-immigration/backend/internal/model"
)

const (
	defaultPolicyHours = 7 * 24
	policyCheckGap     = 5 * time.Minute
)

func policyInterval(hours int) time.Duration {
	return time.Duration(max(24, min(hours, 720))) * time.Hour
}

// 仅在登记、启用和调整计划时错峰。重启沿用数据库中的时间。
// 有基线的资源从上次尝试满一天起分散，未抓取的资源在首日内分散。
func firstPolicyCheck(row model.PolicySource, now time.Time) time.Time {
	earliest, latest := now.Add(policyCheckGap), now.Add(24*time.Hour)
	if row.AttemptedAt != nil {
		start := row.AttemptedAt.Add(24 * time.Hour)
		end := row.AttemptedAt.Add(policyInterval(row.IntervalHours))
		if start.After(earliest) {
			earliest = start
		}
		if end.After(earliest) {
			latest = end
		} else if start.After(now) {
			return start
		}
	}
	if !latest.After(earliest) {
		return earliest
	}
	h := sha256.Sum256([]byte(row.URL))
	seconds := uint64(latest.Sub(earliest) / time.Second)
	return earliest.Add(time.Duration(binary.BigEndian.Uint64(h[:8])%max(1, seconds)) * time.Second)
}

func policyRetry(row model.PolicySource) time.Duration {
	interval := policyInterval(row.IntervalHours)
	if strings.Contains(row.LastError, "403") || strings.Contains(row.LastError, "404") {
		return interval
	}
	return min(24*time.Hour<<min(max(1, row.FailureCount)-1, 5), interval)
}
