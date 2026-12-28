//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策事项的本地跨语言检索

package writing

import (
	"slices"

	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 只给 BM25 增加完整词组的共同索引词，不改地区、计划、身份、事件及原文。
// 例如英语 annual income 能找到“全年收入”，不会据此认定金额或条件相符。
var writingTopicPhrases = [][]string{
	{"全年收入", "年度收入", "ANNUAL INCOME"},
	{"工作经验", "工作經驗", "WORK EXPERIENCE"},
	{"学士学位", "學士學位", "BACHELOR'S DEGREE", "BACHELOR DEGREE"},
	{"净资产", "淨資產", "NET ASSETS", "NET ASSET"},
	{"投资组合", "投資組合", "INVESTMENT PORTFOLIO"},
	{"原则上批准", "原則上批准", "APPROVAL IN PRINCIPLE", "APPROVAL-IN-PRINCIPLE"},
	{"逗留期限", "LIMIT OF STAY", "PERIOD OF STAY"},
	{"续签", "延长逗留", "延長逗留", "EXTENSION OF STAY"},
	{"最低投资额", "最低投資額", "MINIMUM INVESTMENT AMOUNT"},
	{"调整身份", "調整身份", "ADJUSTMENT OF STATUS"},
	{"优先日", "優先日", "PRIORITY DATE"},
	{"申请费", "申請費", "APPLICATION FEE"},
	{"办理时间", "處理時間", "处理时间", "PROCESSING TIME"},
}

func writingLexicalTerms(text string) []string {
	terms := evidence.SearchTerms(text)
	terms = slices.DeleteFunc(terms, func(s string) bool {
		switch s {
		case "移民", "签证", "身份", "合规", "递交", "通过", "取得", "咨询", "规定", "入境",
			"THE", "OF", "OR", "AND", "TO", "AT", "AN", "IN", "ON", "FOR", "WITH", "AS", "IS", "BY", "BE", "IT", "THAT", "THIS", "ARE", "FROM", "NOT", "MAY", "WILL", "CAN", "MUST":
			return true
		}
		return false
	})
	for _, group := range writingTopicPhrases {
		if slices.ContainsFunc(group, func(s string) bool { return evidence.ContainsTerm(text, s) }) {
			terms = append(terms, "#"+group[0])
		}
	}
	for _, class := range writingClasses(text) {
		// A 类、A类共享一个词，但类别本身不构成完整事项。
		terms = append(terms, "类别/"+class)
	}
	return terms
}
