//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  复用政策材料与模型审核输出的文本边界
//
//  Date: 2026-12-22
//  Author: mixlinker

package seo

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 仅排除中文单位前的单个数值比较符，标签、残缺标签和其他尖括号仍拒绝。
var materialComparison = regexp.MustCompile(`[\p{Han}][<>]\d{1,4}(?:天|个月|年|周|岁|小时|元|%|％)`)

// ValidMaterialText 检查政策材料、纠错和 SEO 优化共用的纯文字、长度和敏感信息约束，保留原值。
func ValidMaterialText(s string, max int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || Sensitive(s) {
		return false
	}
	if strings.ContainsAny(s, "<>") && strings.ContainsAny(materialComparison.ReplaceAllString(s, ""), "<>") {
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
