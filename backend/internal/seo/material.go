//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  复用政策材料与模型审核输出的文本边界
//
//  Date: 2026-12-22
//  Author: mixlinker

package seo

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidMaterialText 检查政策和写作文案共用的纯文字、长度和敏感信息约束，保留原值。
func ValidMaterialText(s string, max int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || strings.ContainsAny(s, "<>") || Sensitive(s) {
		return false
	}
	if strings.Contains(strings.ToLower(s), "://") || strings.Contains(strings.ToLower(s), "www.") {
		return false
	}
	for _, ch := range s {
		if (unicode.IsControl(ch) && ch != '\n' && ch != '\t' && ch != '\r') || unicode.Is(unicode.Cf, ch) || ch == utf8.RuneError {
			return false
		}
	}
	return true
}
