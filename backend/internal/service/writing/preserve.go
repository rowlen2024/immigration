//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原始底稿保留检查
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// writingPairs 保存审校分句所需的成对引号和括号。
var writingPairs = map[rune]rune{
	'“': '”',
	'‘': '’',
	'（': '）',
	'(': ')',
	'「': '」',
	'『': '』',
	'"': '"',
}

// 审核时可把已完整的年龄、金额或年限条件和下一项独立要求拆开。
var opinionStart = regexp.MustCompile(`^\s*(?:因此|所以|由此|基于此|因而)?(?:我们|我|笔者|个人)(?:认为|觉得|建议|倾向于|更看好|预计|看来)`)

var numericThreshold = regexp.MustCompile(`(?:年满|须满|至少|不低于|不少于|不得超过|不超过|最低|上限|下限|门槛为|≥|≤)[0-9.,]+(?:万|亿)?(?:周岁|岁|港元|港币|美元|欧元|年|个月|天|%)$`)
var separateRequirement = regexp.MustCompile(`^\s*(?:无犯罪|无不良|另须|另需|还须|还需|同时须|且须|并须|不得|无配额|配偶须|子女须|雇主须|须提交|申请人另|须具备)`)

// writingSentences 按审校口径拆分新稿，保留每句的原始标点与顺序。
func writingSentences(text string) []string {
	var out []string
	start := 0
	// 保留句末标点，跳过无内容的换行。
	add := func(end int) {
		if sentence := strings.TrimSpace(text[start:end]); sentence != "" {
			out = append(out, sentence)
		}
		start = end
	}
	// 引用的误解、括号内的例外和小数不能被标点截断。
	var closing []rune
	for i, r := range text {
		if n := len(closing); n > 0 && r == closing[n-1] {
			closing = closing[:n-1]
		} else if end, ok := writingPairs[r]; ok {
			closing = append(closing, end)
		} else if len(closing) == 0 && strings.ContainsRune("。！？!?；;\n", r) {
			add(i + utf8.RuneLen(r))
		} else if len(closing) == 0 && (r == '，' || r == ',') {
			end := i + utf8.RuneLen(r)
			if opinionStart.MatchString(text[end:]) && strings.TrimSpace(text[start:i]) != "" ||
				separateRequirement.MatchString(text[end:]) && numericThreshold.MatchString(coverageText(text[start:i])) {
				add(end)
			}
		}
	}
	add(len(text))
	return out
}
