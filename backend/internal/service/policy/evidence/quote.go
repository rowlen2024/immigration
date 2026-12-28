//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策原文的唯一短引核验、页码复算与上下文摘录
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
)

// 只折叠排版空白，不丢弃小数点、货币符号、否定词或数字间隔。
func QuoteText(s string) string {
	// 逐段拼接，避免为长篇原文的每个词分配索引和字符串切片。
	var text strings.Builder
	text.Grow(len(s))
	for word := range strings.FieldsSeq(s) {
		if text.Len() > 0 {
			text.WriteByte(' ')
		}
		text.WriteString(word)
	}
	return text.String()
}

// Excerpt 只接受全文唯一的短引，并按字符截取前后文。
func Excerpt(body, quote string) (string, string) {
	normalized := QuoteText(body)
	q := QuoteText(quote)
	i := strings.Index(normalized, q)
	if q == "" || i < 0 {
		return "missing", ""
	}
	if i != strings.LastIndex(normalized, q) {
		return "ambiguous", ""
	}
	// 从命中位置向两侧解码，避免把整篇原文再复制成字符数组。
	start, end := i, i+len(q)
	for n := 0; n < 95 && start > 0; n++ {
		_, size := utf8.DecodeLastRuneInString(normalized[:start])
		start -= size
	}
	for n := 0; n < 110 && end < len(normalized); n++ {
		_, size := utf8.DecodeRuneInString(normalized[end:])
		end += size
	}
	if value := normalized[start:end]; Text(value, 600) {
		// 返回的摘录不应持有整篇原文。
		return "ok", strings.Clone(value)
	}
	if Text(quote, 600) {
		return "ok", quote
	}
	return "missing", ""
}

// 使用采集器标注的物理页，不能把目录或相邻页的命中算到引用页。
// 全文中有重复短引时，页码本身也不能代替对上下文的审核。
func SourceExcerpt(body string, src policy.Source) (string, string) {
	_, fragment, hasFragment := strings.Cut(src.URL, "#")
	if !hasFragment {
		return Excerpt(policyfetch.PolicyText(body), src.Quote)
	}
	n, err := strconv.Atoi(strings.TrimPrefix(fragment, "page="))
	if err != nil || n < 1 || policyfetch.ResourceURL(src.URL) == "" {
		return "missing", ""
	}
	marker := fmt.Sprintf("【第 %d 页】\n", n)
	_, page, ok := strings.Cut("\n"+body, "\n"+marker)
	if !ok || strings.Contains(page, "\n"+marker) {
		return "missing", ""
	}
	page, _, _ = strings.Cut(page, "\n【第 ")
	if status, _ := Excerpt(page, src.Quote); status == "missing" {
		return "missing", ""
	}
	return Excerpt(body, src.Quote)
}

// 从整份快照复算页码。不能沿用旧稿页码，也不能信任模型生成的定位。
func LocateQuote(body string, src *policy.Source) bool {
	if !strings.HasPrefix(body, "【第 1 页】\n") {
		return true
	}
	if status, _ := Excerpt(body, src.Quote); status != "ok" {
		return false
	}
	for i, page := range strings.Split(body, "\n【第 ") {
		_, text, ok := strings.Cut(page, "】\n")
		if !ok || !strings.Contains(text, src.Quote) {
			continue
		}
		located := *src
		located.URL = src.URL + "#page=" + strconv.Itoa(i+1)
		if status, _ := SourceExcerpt(body, located); status != "ok" || !OfficialSource(located.URL) {
			return false
		}
		src.URL = located.URL
		return true
	}
	return false
}
