//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  标题中的编辑年份与地区泛称

package writing

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

var (
	writingGuideTitle       = regexp.MustCompile(`攻略|指南|手册|手冊`)
	writingGuideDate        = regexp.MustCompile(`^[\s年版]*(?:[0-9一二三四五六七八九十初底末至起前后./-]|第.{0,2}季|[上下]半年)|截至|截止|生效|获批|遞交|递交|實施|实施|當時|歷史|舊規|過渡期`)
	writingResidenceOutcome = regexp.MustCompile(`(?:取得|获得|获批|拿到?|拥有)(?:当地|终身|长期|永久)?永居`)
)

// 只将当年攻略标题最前面的年份视作版本标识。正文、办理事件、具体月份和
// 其他年份仍按原有时点检查，不能由攻略年份推测任意一天。
func writingTitleTimeHint(title string) bool {
	if !writingTimeHint.MatchString(title) {
		return false
	}
	rest, current := strings.CutPrefix(strings.TrimSpace(title), evidence.Day(time.Now())[:4])
	return !current || !writingGuideTitle.MatchString(rest) || writingGuideDate.MatchString(rest) || writingTimeHint.MatchString(rest)
}

func writingScopeMentions(terms string, names [3][]string, scopes []policy.Scope) [3][]string {
	var mentioned [3][]string
	for i, group := range names {
		for _, name := range group {
			if evidence.ContainsTerm(terms, name) {
				mentioned[i] = append(mentioned[i], name)
			}
		}
	}
	if len(mentioned[2]) == 1 {
		mentioned[0] = slices.DeleteFunc(mentioned[0], func(program string) bool {
			return writingRegionalLabel(terms, mentioned[2][0], program, scopes)
		})
	}
	return mentioned
}

// 类别有时也被其他记录写作对象。当前记录将该类别列为条件时，
// 类别本身不构成另一种身份，也不能代替人员身份作自动补证。
func (p writingPassage) scopeNames(i int, want string, title writingPassage, classes []string) []string {
	for _, group := range [][]string{p.names[i], title.names[i]} {
		if len(group) == 0 {
			continue
		}
		if i != 1 || len(classes) == 0 || slices.ContainsFunc(group, func(name string) bool {
			return name == want || !slices.Contains(classes, name)
		}) {
			return group
		}
	}
	return nil
}

func writingGeneralProgram(program string) bool {
	switch program {
	case "投资移民", "购房移民", "投资入籍", "捐款入籍", "黄金签证", "人才计划", "永居":
		return true
	}
	return false
}

// “地区+投资移民”或“本地计划+永居”可能恰是别处的计划名。
// 必须明示地区，且每一处泛称均紧随本地区名或具体计划。这里不会添加计划。
func writingRegionalLabel(terms, region, program string, scopes []policy.Scope) bool {
	if !writingGeneralProgram(program) || region == "" || !strings.Contains(terms, program) || !evidence.ContainsTerm(terms, region) {
		return false
	}
	rest := strings.ReplaceAll(terms, region+program, " ")
	for _, s := range scopes {
		if s.Jurisdiction != region {
			continue
		}
		if s.Program == program {
			return false
		}
		if s.Program != "" && !writingGeneralProgram(s.Program) && evidence.ContainsTerm(terms, s.Program) {
			rest = strings.ReplaceAll(rest, s.Program+program, " ")
		}
	}
	// 已有完整的本地计划名时，其他句子里的“获得永居”是结果，
	// 只能排除这类动宾短语，仍保留独立的计划名或点名其他地区的说法。
	if program == "永居" && rest != terms {
		rest = writingResidenceOutcome.ReplaceAllString(rest, " ")
	}
	return !strings.Contains(rest, program)
}
