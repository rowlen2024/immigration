//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  从监测全文中按定位词或适用范围截取完整且安全的模型材料
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
)

// ModelCharacters 是单份入模材料的字数上限，不限制官网监测全文。
const ModelCharacters = 12000

// 监测可读取整页；只有白名单校验通过的完整段落能送入模型。
// 有定位词时以其所在段落为中心，找不到时禁止静默替换成其他章节。
func ModelExcerpt(raw, anchor string, scope policy.Scope) string {
	anchor = QuoteText(anchor)
	// 先检查全文。短文、同段重复或另一处在被过滤的段落里也不能跳过歧义检查。
	if anchor != "" {
		text := QuoteText(raw)
		if first := strings.Index(text, anchor); first < 0 || first != strings.LastIndex(text, anchor) {
			return ""
		}
	}
	if Text(raw, ModelCharacters) {
		return raw
	}
	segments := strings.FieldsFunc(raw, func(c rune) bool { return c == '\n' || c == '\r' })
	terms := SearchTerms(Normalize(strings.Join([]string{scope.Jurisdiction, scope.Program, scope.Topic, scope.SubjectType}, " ")))
	// 无定位词时至少要命中适用范围，不能仅因为它是第一个安全段落就入模。
	pivot, best := -1, 0
	for i, s := range segments {
		if !Text(s, ModelCharacters) {
			continue
		}
		if anchor != "" {
			if strings.Contains(QuoteText(s), anchor) {
				pivot = i
			}
			continue
		}
		value := Normalize(s)
		n := 0
		for _, term := range terms {
			if ContainsTerm(value, term) {
				n++
			}
		}
		if n > best {
			pivot, best = i, n
		}
	}
	if pivot < 0 {
		return ""
	}
	lo, hi := pivot, pivot+1
	used := utf8.RuneCountInString(segments[pivot])
	for distance := 1; distance < len(segments); distance++ {
		before, after := lo, hi
		for _, i := range []int{pivot - distance, pivot + distance} {
			if i < 0 || i >= len(segments) || i != lo-1 && i != hi {
				continue
			}
			segment := segments[i]
			cost := utf8.RuneCountInString(segment) + 1
			if used+cost > ModelCharacters || !Text(segment, ModelCharacters) {
				continue
			}
			used += cost
			lo = min(lo, i)
			hi = max(hi, i+1)
		}
		if before == lo && after == hi {
			break
		}
	}
	material := strings.Join(segments[lo:hi], "\n")
	if !Text(material, ModelCharacters) {
		return ""
	}
	return material
}
