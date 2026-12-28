//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  定义模型和写作任务的安全错误
//
//  Date: 2026-12-22
//  Author: mixlinker

package ai

import (
	"context"
	"errors"

	"mygo-immigration/backend/internal/aigateway"
)

// Error 携带模型调用和任务流程共用的响应码与安全提示。
type Error struct {
	// Code 是 HTTP 错误码。
	Code int
	// Message 不含原始请求和上游响应。
	Message string
}

// Error 返回可直接展示的错误消息。
func (e *Error) Error() string { return e.Message }

// callFailure 在 GatewayError 合并错误码之前区分上游失败和本地结果校验失败。
// 日志与用户提示均只使用固定值，不能拼入 err.Error()、代理地址或模型输出。
func callFailure(err error, received bool) (string, string) {
	if received {
		var review ReviewFailure
		if errors.As(err, &review) {
			if info, ok := reviewFailures[review]; ok {
				return info.code, info.message
			}
		}
		if errors.Is(err, ErrBlocked) {
			return "output_blocked", "模型返回的内容未通过安全或长度校验，请检查材料是否需要脱敏或精简。"
		}
		return "output_invalid", "模型已回复，但结果格式或结构不符合本步要求。若反复失败，请联系管理员检查模型输出设置。"
	}
	switch {
	case errors.Is(err, aigateway.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return "timeout", "模型请求超时，请稍后重试。"
	case errors.Is(err, aigateway.ErrBusy):
		return "rate_limit", "模型服务限制了本次调用，请稍后重试。"
	case errors.Is(err, aigateway.ErrAuth):
		return "auth", "模型服务未授权本次请求，请联系管理员检查模型凭据和访问权限。"
	case errors.Is(err, aigateway.ErrTarget):
		return "target", "无法确认模型服务地址，请联系管理员检查渠道配置。"
	case errors.Is(err, aigateway.ErrHandshake):
		return "proxy_tls", "代理线路连续两次在建立安全连接时中断，本步材料尚未发往模型。请联系管理员检查代理出口。"
	case errors.Is(err, aigateway.ErrTransport):
		return "transport", "模型服务连接或读取失败，请稍后重试。若持续失败，请联系管理员检查网络和代理。"
	case errors.Is(err, aigateway.ErrRejected):
		return "rejected", "模型服务未接受请求，请联系管理员检查模型和请求参数。"
	case errors.Is(err, aigateway.ErrUpstream):
		return "upstream", "模型服务暂时出错，请稍后重试。"
	case errors.Is(err, aigateway.ErrTruncated):
		return "truncated", "模型输出达到长度上限，未收到完整结果。请精简补充材料或联系管理员检查输出限制。"
	default:
		return "response_invalid", "未收到可用的模型响应，请联系管理员检查模型服务和接口协议。"
	}
}

var (
	// ErrConflict 表示快照或操作版本冲突。
	ErrConflict = &Error{
		Code:    409,
		Message: "版本已变更，请重新加载并核对修改",
	}
	// ErrBadRequest 表示输入参数无效。
	ErrBadRequest = &Error{
		Code:    400,
		Message: "参数不完整或格式不正确",
	}
	// ErrDisabled 表示模型未启用或缺少必要配置。
	ErrDisabled = &Error{
		Code:    503,
		Message: "文案助手未启用或配置不完整，可继续手动编辑",
	}
	// ErrRateLimited 表示调用频率或额度超限。
	ErrRateLimited = &Error{
		Code:    429,
		Message: "调用过于频繁或已达今日上限，请稍后手动重试",
	}
	// ErrNotFound 表示请求的资源不存在。
	ErrNotFound = &Error{
		Code:    404,
		Message: "技能或版本不存在",
	}
	// ErrBlocked 表示输入包含敏感或不安全内容。
	ErrBlocked = &Error{
		Code:    422,
		Message: "请移除敏感信息或不安全内容",
	}
)

// GatewayError 将网关内部错误转换为可安全返回的提示。
func GatewayError(err error) error {
	switch {
	case errors.Is(err, aigateway.ErrAuth), errors.Is(err, aigateway.ErrVault):
		return &Error{
			Code:    503,
			Message: "模型凭据不可用，请联系管理员检查连接和密钥卷",
		}
	case errors.Is(err, aigateway.ErrTarget):
		return &Error{
			Code:    422,
			Message: "请检查模型渠道和基址。Sub2API 仅支持公网地址或服务器预设的内网地址，OpenAI 仅支持官方 HTTPS 地址",
		}
	case errors.Is(err, aigateway.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return &Error{
			Code:    504,
			Message: "模型响应超时，请稍后重试",
		}
	case errors.Is(err, aigateway.ErrBusy):
		return ErrRateLimited
	default:
		return &Error{
			Code:    502,
			Message: "未得到有效的模型结果，请检查模型和协议",
		}
	}
}
