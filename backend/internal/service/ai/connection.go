//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  复用连接目标、可见字段、技能规则和请求协议
//
//  Date: 2026-12-22
//  Author: mixlinker

package ai

import (
	"regexp"
	"strings"
	"time"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/snapshot"
)

// MaxTimeoutSeconds 为单次模型请求允许的最长等待秒数。
const MaxTimeoutSeconds = 480

// ValidTimeout 判断配置的请求秒数是否在允许范围内。
func ValidTimeout(seconds int) bool {
	return seconds >= 1 && seconds <= MaxTimeoutSeconds
}

// Target 返回用于加解密和校验凭据绑定关系的渠道标识。
func Target(m model.AISettings) string { return m.Provider + "|" + m.Protocol + "|" + m.BaseURL }

// ConnectionIdentity 供试连凭证、执行中的任务和设置变更共用。限额和超时不改变连接。
func ConnectionIdentity(m model.AISettings) [32]byte {
	if len(m.TokenCipher) == 0 {
		m.TokenCipher = nil
	}
	parts := []any{m.Enabled, Target(m), m.UseProxy, m.Model, m.TokenCipher}
	// 未显式配置时保留升级前的连接指纹。
	if m.ReasoningEffort != "" {
		parts = append(parts, m.ReasoningEffort)
	}
	return snapshot.Digest(parts)
}

// SameConnection 比较实际的连接和凭据。
func SameConnection(a, b model.AISettings) bool {
	return ConnectionIdentity(a) == ConnectionIdentity(b)
}

// Request 将试连和正式调用使用的连接信息组装成网关请求。
func Request(m model.AISettings, token, system, user string, policyOutput bool) aigateway.Request {
	return aigateway.Request{
		Provider:        m.Provider,
		BaseURL:         m.BaseURL,
		UseProxy:        m.UseProxy,
		Model:           m.Model,
		ReasoningEffort: m.ReasoningEffort,
		Token:           token,
		System:          system,
		User:            user,
		PolicyOutput:    policyOutput,
		Timeout:         time.Duration(m.TimeoutSeconds) * time.Second,
	}
}

// aiCredentialPattern 识别可能误填到公开配置的凭据，保留模型名称中的版本日期。
var aiCredentialPattern = regexp.MustCompile(`(?i)(?:^|[./:@])(?:(?:sk|rk|pk|ghp|gho|glpat)[_-][a-z0-9_-]{8,}|bearer[a-z0-9._~-]{8,}|eyJ[\w-]+\.[\w-]+\.[\w-]+)`)

// CheckVisibleSettings 拒绝在可见的模型名称和地址中暴露凭据。
func CheckVisibleSettings(m model.AISettings, token string) error {
	if !aigateway.ValidReasoningEffort(m.ReasoningEffort) {
		return ErrBadRequest
	}
	if aiCredentialPattern.MatchString(m.Model) || aiCredentialPattern.MatchString(m.BaseURL) ||
		(token != "" && (strings.Contains(m.Model, token) || strings.Contains(m.BaseURL, token))) {
		return &Error{
			Code:    422,
			Message: "请从模型 ID 和地址中移除凭据",
		}
	}
	return nil
}

// ErrCorrectionSkill 表示任务绑定的技能版本无法按当前核查协议执行。
var ErrCorrectionSkill = &Error{
	Code:    422,
	Message: "政策纠错技能版本缺失、规则损坏或协议不兼容，请检查版本记录。",
}

// CorrectionRules 核对从数据库重新读取的政策文档和协议版本。
func CorrectionRules(v model.AISkillVersion) (string, error) {
	if v.SuiteVersion != 0 || v.Rules.Markdown == "" || ValidateRules(v.Rules) != nil {
		return "", ErrCorrectionSkill
	}
	return v.Rules.Markdown, nil
}

// ValidateRules 核对草稿及持久化技能版本的文本约束。
func ValidateRules(r seo.Rules) error {
	if r.Markdown != "" {
		if strings.TrimSpace(r.Markdown) == "" {
			return &Error{
				Code:    400,
				Message: "请填写 Markdown 规则",
			}
		}
		if seo.Sensitive(r.Markdown) || strings.ContainsRune(r.Markdown, '\x00') {
			return ErrBlocked
		}
		return nil
	}
	text := strings.Join([]string{r.Steps, r.Requirements, r.PositiveExample, r.NegativeExample}, "\n")
	if strings.TrimSpace(r.Steps) == "" || strings.TrimSpace(r.Requirements) == "" {
		return &Error{
			Code:    400,
			Message: "请填写判断步骤和文案要求",
		}
	}
	if seo.Sensitive(text) || strings.ContainsAny(text, "<>\x00") {
		return ErrBlocked
	}
	return nil
}

// ExecutionRules 还原旧版本的完整指令。保留存储的四字段或 Markdown 原件，编辑器和模型看到相同的规则。
func ExecutionRules(v model.AISkillVersion) seo.Rules {
	if v.LegacyInstructions == nil {
		return v.Rules
	}
	doc := v.Rules.Document()
	doc.Markdown += "\n\n" + *v.LegacyInstructions
	return doc
}
