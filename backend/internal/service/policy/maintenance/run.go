//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策维护和新公告入库共用的任务领取与重试规则
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
)

// NextAttempt 计算下一次领取时间，以指针写入允许为空的任务时间列。
func NextAttempt(now time.Time, delay time.Duration) *time.Time {
	at := now.Add(delay)
	return &at
}

// Claim 绑定本轮材料摘要并领取十五分钟租约，同份材料连续三次失败后等待更新或人工处理。
func Claim(run *model.PolicyRun, digest string, dailyLimit int, now time.Time) bool {
	if run.AttemptDigest != digest {
		*run = model.PolicyRun{AttemptDigest: digest}
	}
	if run.Attempts >= 3 {
		if run.Status != "attention" {
			run.Status, run.Reason = "attention", "相同材料多次无法核实，等待来源更新或人工处理"
		}
		run.NextAttemptAt = NextAttempt(now, 7*24*time.Hour)
		return false
	}
	if dailyLimit == 0 {
		Retry(run, ai.ErrDisabled, now)
		return false
	}
	token := uuid.New()
	run.LeaseToken = fmt.Sprintf("%x", token[:])
	run.Status, run.Reason = "waiting", "系统正在提取并独立核对官方原文"
	run.NextAttemptAt = NextAttempt(now, 15*time.Minute)
	return true
}

// Retry 释放租约并写入下次尝试时间，额度和模型不可用不消耗内容校验次数。
func Retry(run *model.PolicyRun, err error, now time.Time) {
	run.LeaseToken = ""
	run.Status, run.Reason = "retrying", "尚未从原文确认适用范围、条件或证据，系统将重试"
	switch {
	case errors.Is(err, ai.ErrDisabled):
		run.Reason = "自动模型未启用或配置不可用，将自动重新检查"
		run.NextAttemptAt = NextAttempt(now, 6*time.Hour)
	case errors.Is(err, ai.ErrRateLimited):
		run.Reason = "模型调用额度暂不可用，将错峰重试"
		run.NextAttemptAt = NextAttempt(now, time.Hour)
	default:
		run.Attempts++
		run.NextAttemptAt = NextAttempt(now, time.Duration(run.Attempts)*24*time.Hour)
		if run.Attempts >= 3 || errors.Is(err, ai.ErrConflict) {
			run.Attempts = 3
			run.Status, run.Reason = "attention", "多次无法核实官方依据，请检查原文、时点与适用范围"
			if errors.Is(err, ai.ErrConflict) {
				run.Reason = "与现有资料冲突，无法确定替代关系"
			}
			run.NextAttemptAt = NextAttempt(now, 7*24*time.Hour)
		}
	}
}
