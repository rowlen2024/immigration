//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  共享 AI 输入校验与类目可见材料
//
//  Date: 2026-12-22
//  Author: mixlinker

package ai

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/seo"
)

// CategoryPreview 记录按已发布项目生成的类目预览。
type CategoryPreview struct {
	// Revision 绑定类目项目范围和对应的当前版本。
	Revision string `json:"context_revision"`
	// Items 为可用于建议的项目摘要。
	Items []seo.ProjectMaterial `json:"items"`
	// Partial 标记项目数量或展示字符受到限制。
	Partial bool `json:"partial"`
}

// ValidateInput 将建议与试跑的输入问题转换为请求错误。
func ValidateInput(in seo.Input, scene string) error {
	if msg, unsafe := seo.Validate(in, scene); msg != "" {
		if unsafe {
			return &Error{
				Code:    422,
				Message: msg,
			}
		}
		return &Error{
			Code:    400,
			Message: msg,
		}
	}
	if !SafeText(strings.Join([]string{in.Subject, in.Title, in.Description, in.Body}, "\n")) {
		return ErrBlocked
	}
	return nil
}

var tableSeparators = strings.NewReplacer(" / ", "\n", " ｜ ", "\n")

// SafeText 用于已做长度检查的材料。合并单元格后再扫一次，防止联系方式或密钥被分隔符拆开。
func SafeText(value string) bool {
	if !seo.ValidMaterialText(value, len(value)) {
		return false
	}
	if strings.Contains(value, " / ") || strings.Contains(value, " ｜ ") {
		return seo.ValidMaterialText(tableSeparators.Replace(value), len(value))
	}
	return true
}

// safePrompt 在预占额度前复查组装后的用户消息。逐项检查解码后的文字，不把 JSON
// 转义或相邻字段当成正文。跨字段拼接的风险在装配材料时另行检查。
func safePrompt(user string) bool {
	var fields map[string]any
	if err := json.Unmarshal([]byte(user), &fields); err != nil || fields == nil {
		return false
	}
	return safeValue(fields)
}

func safeValue(value any) bool {
	switch v := value.(type) {
	case string:
		return SafeText(v)
	case map[string]any:
		for _, item := range v {
			if !safeValue(item) {
				return false
			}
		}
	case []any:
		for _, item := range v {
			if !safeValue(item) {
				return false
			}
		}
	}
	return true
}

// Clip 按字符数限制展示文字，保留完整字符。
func Clip(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n])
}
