//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策范围索引与写作检索词匹配
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"slices"
	"strings"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"regexp"
)

var policyAliases = [][]string{
	{"香港", "中国香港", "香港特别行政区"},
	{"高才通", "高端人才通行证计划", "TTPS"},
	{"专才", "输入内地人才计划", "ASMTP"},
	{"优才", "优秀人才入境计划", "QMAS"},
	{"新CIES", "新资本投资者入境计划", "新 CIES"},
	{"进修", "来港就读", "在港就读"},
	{"续签", "延长逗留期限", "延期逗留"},
	{"就业", "受雇", "就业权限", "工作权", "在港工作", "香港工作", "可以工作"},
	{"美国", "美利坚合众国"},
	{"EB-5", "EB5"},
}

// ScopeIndex 仅对精确别名统一索引，原快照保留审核时的用词。
func ScopeIndex(scope policy.Scope) policy.Scope {
	for _, field := range []*string{&scope.Jurisdiction, &scope.Program, &scope.Topic, &scope.SubjectType} {
		for _, group := range policyAliases {
			if slices.ContainsFunc(group, func(alias string) bool { return strings.EqualFold(alias, *field) }) {
				*field = group[0]
				break
			}
		}
	}
	return scope
}

// Terms 扩展用于政策检索的同义词和别名。
func Terms(text string) string {
	normalized := policy.SearchText(text)
	terms := []string{text}
	if normalized != text {
		terms = append(terms, normalized)
	}
	// 仅扩展检索同义词，保留不同身份和规范键的边界。
	if policy.ChangeJob(normalized) {
		terms = append(terms, "换工作")
	}
	for _, group := range [][]string{
		{"子女", "孩子"}, {"父母", "双亲"}, {"进修", "保证人持学生签证", "保证人以学生签证", "持学生签证来港", "学生签证的受养人"},
		{"就业", "从事雇佣", "在港受聘"}, {"续签", "延长逗留", "续期申请"},
	} {
		if slices.ContainsFunc(group, func(word string) bool { return strings.Contains(normalized, word) }) {
			terms = append(terms, group[0])
		}
	}
	for _, group := range policyAliases {
		for _, word := range group {
			if policy.ContainsTerm(normalized, word) {
				terms = append(terms, group...)
				break
			}
		}
	}
	return strings.Join(terms, "\n")
}

// Approved 判断版本是否已通过人工审核或受信的系统核验。
func Approved(v model.PolicyVersion) bool {
	return !v.Blocked && (v.ReviewerID != 0 || v.EditorID == 0 && v.SystemVerified)
}

// Archived 判断版本是否已由后继版本替代或已到期。
func Archived(v model.PolicyVersion, today string) bool {
	return v.Replaced || v.ValidUntil != "" && v.ValidUntil <= today
}

// 统一全半角和代码连接符。只规范英数字代码内部的连字符，年份与日期保持原样。
var writingCode = regexp.MustCompile(`[A-Z]+[ \t]*[-‐‑‒–—−][ \t]*[0-9]+[A-Z]*`)

// Normalize 统一检索词使用的字符宽度、大小写和型号连接符。
func Normalize(text string) string {
	text = strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			return r - '！' + '!'
		}
		return r
	}, text)
	return writingCode.ReplaceAllStringFunc(strings.ToUpper(policy.SearchText(text)), func(s string) string {
		return strings.Map(func(c rune) rune {
			if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
				return c
			}
			return -1
		}, s)
	})
}

// 只追加规范词，不把全称中嵌入的地名或身份误当作原文限定。
// 例如某计划全称可含申请人的来源地，它并非办理地。
var writingAliases = func() *strings.Replacer {
	var pairs []string
	for _, group := range policyAliases {
		for _, name := range group[1:] {
			if strings.HasSuffix(name, "计划") || strings.HasSuffix(name, "特别行政区") {
				pairs = append(pairs, Normalize(name), Normalize(group[0]))
			}
		}
	}
	return strings.NewReplacer(pairs...)
}()

// SearchText 展开段落中的检索词并保留各行的边界。
func SearchText(text string) string {
	raw := writingAliases.Replace(Normalize(text))
	var terms []string
	for _, line := range strings.Split(raw, "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(Terms(line), "\n")
		terms = append(terms, line)
		for _, word := range parts[1:] {
			if !slices.ContainsFunc(policyAliases, func(group []string) bool { return slices.Contains(group[1:], word) }) {
				terms = append(terms, Normalize(word))
			}
		}
	}
	return strings.Join(terms, "\n")
}

// 段落已统一大小写。先排除不含关键词的段落，命中后仍要核对独立代码边界。
func ContainsTerm(terms, name string) bool {
	if strings.ContainsAny(name, "-‐‑‒–—−abcdefghijklmnopqrstuvwxyz") {
		name = Normalize(name)
	}
	return strings.Contains(terms, name) && policy.ContainsTerm(terms, name)
}

var (
	writingSearchNoise = regexp.MustCompile(`申请人|申请|如何|哪些|需要|能否|是否|什么|怎么|多少|办理|可以|情况|要求|建议|政策|影响|准备|条件|规定|计划|项目|相关|材料|资料|问题|说明|应该|为什么|不能|只有|为何|以及|或者`)
	writingSearchSpan  = regexp.MustCompile(`[\p{Han}]{2,}|[A-Z0-9]+(?:-[A-Z0-9]+)*`)
)

// 中文检索只在同一个连续片段内取相邻字，型号或代码始终整词匹配。
// 不拼接标题与简报的边界，不用数字或疑问词作为独立的相关性依据。
func SearchTerms(focus string) []string {
	var terms []string
	seen := make(map[string]bool)
	for _, span := range writingSearchSpan.FindAllString(writingSearchNoise.ReplaceAllString(focus, " "), -1) {
		if span[0] < 128 {
			if len(span) >= 2 && strings.ContainsAny(span, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") && !seen[span] {
				terms = append(terms, span)
				seen[span] = true
			}
			continue
		}
		runes := []rune(span)
		for i := 1; i < len(runes); i++ {
			word := string(runes[i-1 : i+1])
			if strings.ContainsAny(word, "的了是与和及在有能会吗为不该要对到后前时上下") || seen[word] {
				continue
			}
			terms = append(terms, word)
			seen[word] = true
		}
	}
	return terms
}

// WithoutAliases 去除已识别的范围别名，避免在事项匹配时重复计分。
func WithoutAliases(text, name string) string {
	for _, group := range policyAliases {
		if group[0] == name {
			for _, alias := range group[1:] {
				text = strings.ReplaceAll(text, Normalize(alias), " ")
			}
		}
	}
	return text
}
