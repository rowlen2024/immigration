//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策维护和新公告入库共用的任务领取与重试规则
//
//  Date: 2026-12-22
//  Author: mixlinker

package maintenance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
)

// 维护任务只保留固定的诊断类别。禁止直接暴露上游错误、原文或模型原始回答。
var (
	errExtract     = errors.New("提取结果不完整，或无法确定适用范围")
	errEvidence    = errors.New("候选政策的引文、日期或数值与原件不符")
	errVerify      = errors.New("独立核对未通过，请对照原文核查条件、例外和适用期")
	errTermination = errors.New("无法确认整项政策已终止，请核对终止条款及日期")
)

func diagnostic(err error) string {
	for _, reason := range []error{errExtract, errEvidence, errVerify, errTermination} {
		if errors.Is(err, reason) {
			return reason.Error()
		}
	}
	switch {
	case errors.Is(err, ai.ErrBlocked):
		return "原文未通过材料安全或长度检查，请检查无关组件、联系方式和正文长度"
	case errors.Is(err, ai.ErrBadRequest):
		return "提取或核对结果不符合要求，请检查原文范围与证据"
	default:
		return "未能确认政策的适用范围、条件或证据"
	}
}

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
	run.Status = "retrying"
	var service *ai.Error
	switch {
	case errors.Is(err, ai.ErrDisabled):
		run.Reason = "自动模型未启用或配置不可用，将自动重新检查"
		run.NextAttemptAt = NextAttempt(now, 6*time.Hour)
	case errors.Is(err, ai.ErrRateLimited):
		run.Reason = "模型调用额度暂不可用，将错峰重试"
		run.NextAttemptAt = NextAttempt(now, time.Hour)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled),
		errors.As(err, &service) && service.Code >= 500:
		run.Reason = "模型服务暂不可用或响应超时，将自动重试"
		run.NextAttemptAt = NextAttempt(now, time.Hour)
	default:
		run.Reason = diagnostic(err)
		run.Attempts++
		run.NextAttemptAt = NextAttempt(now, time.Duration(run.Attempts)*24*time.Hour)
		if run.Attempts >= 3 || errors.Is(err, ai.ErrConflict) {
			run.Attempts = 3
			run.Status = "attention"
			if errors.Is(err, ai.ErrConflict) {
				run.Reason = "与现有资料冲突，无法确定替代关系"
			}
			run.NextAttemptAt = NextAttempt(now, 7*24*time.Hour)
		}
	}
}
