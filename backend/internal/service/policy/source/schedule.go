//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策来源的检查计划、重试间隔与材料时效
//
//  Date: 2026-12-22
//  Author: mixlinker

package source

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"time"

	"mygo-immigration/backend/internal/model"
)

const (
	// DefaultHours 是重建知识库时的默认周检周期，单位为小时。
	DefaultHours = 7 * 24
	// CheckGap 是全站自动采集任务共用的最小领取间隔。
	CheckGap = 5 * time.Minute
)

// Interval 将来源的检查周期按既有的一天至三十天范围换算成时长。
func Interval(hours int) time.Duration {
	return time.Duration(max(24, min(hours, 720))) * time.Hour
}

// FirstCheck 仅在登记、启用和调整计划时错峰。重启沿用数据库中的时间。
// 有基线的资源从上次尝试满一天起分散，未抓取的资源在首日内分散。
func FirstCheck(row model.PolicySource, now time.Time) time.Time {
	earliest, latest := now.Add(CheckGap), now.Add(24*time.Hour)
	if row.AttemptedAt != nil {
		start := row.AttemptedAt.Add(24 * time.Hour)
		end := row.AttemptedAt.Add(Interval(row.IntervalHours))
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

// RetryDelay 根据来源最近一次错误和连续失败次数确定下一次检查的等待时间。
func RetryDelay(row model.PolicySource) time.Duration {
	interval := Interval(row.IntervalHours)
	if strings.Contains(row.LastError, "403") || strings.Contains(row.LastError, "404") {
		return interval
	}
	return min(24*time.Hour<<min(max(1, row.FailureCount)-1, 5), interval)
}

// Recent 判断来源能否用于手动确认、抽取或展示待补原文，最多使用七天。
func Recent(row model.PolicySource, now time.Time) bool {
	return RecentForMaintenance(row, now) && now.Sub(*row.CheckedAt) <= min(7*24*time.Hour, Interval(row.IntervalHours)+15*time.Minute)
}

// RecentForMaintenance 判断维护任务能否使用最近一次成功采集的结果，含错峰与调度时间。
func RecentForMaintenance(row model.PolicySource, now time.Time) bool {
	if row.CheckedAt == nil || row.CheckedAt.After(now) || row.AttemptedAt == nil || row.AttemptedAt.After(*row.CheckedAt) || row.Status == "failed" || row.Status == "unchecked" {
		return false
	}
	return !now.After(MaintenanceUntil(row))
}

// MaintenanceUntil 返回已检查来源用于维护的最后有效时刻，包含错峰及调度宽限。
func MaintenanceUntil(row model.PolicySource) time.Time {
	return row.CheckedAt.Add(Interval(row.IntervalHours) + CheckGap + 15*time.Minute)
}

// Confirmed 判断当前原件是否与人工或自动确认的基线一致。
func Confirmed(row model.PolicySource) bool {
	return row.ConfirmedAt != nil && row.Digest != "" && row.ConfirmedDigest == row.Digest && row.Difference == ""
}
