package seo

import (
	"regexp"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

var (
	quotedClaim = regexp.MustCompile(`误区|传言|谣言|误以为|有人说|举例|案例|例如|[？?]|(?:听说|假设|假如|据说)`)
	otherRight  = regexp.MustCompile(`子女.{0,10}(?:读书|上学|就读|入学)|学费|学额|永居|居港|续签`)
)

func scopeFitsSentence(before string, p policy.Check) bool {
	s := policy.SearchText(compact(before))
	subject := policy.SearchText(compact(p.SubjectType))
	if !policy.ContainsTerm(s, subject) && !(subject == "子女" && strings.Contains(s, "孩子")) && !(subject == "父母" && strings.Contains(s, "双亲")) {
		return false
	}
	// A quote, a second entitlement or a mixed sponsor cannot be replaced
	// just because a sentence happens to contain a topic and a role.
	if quotedClaim.MatchString(s) || strings.Contains(s, "非"+subject) || strings.Contains(s, "不是"+subject) || strings.Contains(s, "非受养人") {
		return false
	}
	if subject == "申请人" && (strings.Contains(s, "附属申请人") || strings.Contains(s, "副申请人")) {
		return false
	}
	if conflictingProgram(s, p) {
		return false
	}
	if p.Topic == "就业" && (otherRight.MatchString(s) || policy.ChangeJob(s)) {
		return false
	}
	if policy.ChangeJob(p.Topic) && !policy.ChangeJob(s) {
		return false
	}
	if p.Topic == "CSPA" && !policy.ContainsTerm(s, "CSPA") {
		return false
	}
	if p.EventType != "" && p.EventType != "当前" {
		// The event selected for matching may differ from one discussed elsewhere.
		// An isolated date (or the same date with an exclusive boundary) is unsafe.
		conditions := strings.TrimRight(compact(p.Conditions), "。")
		if conditions == "" || !strings.Contains(s, conditions) || !strings.Contains(s, compact(p.EventType)) {
			return false
		}
	}
	return true
}

func conflictingProgram(s string, p policy.Check) bool {
	context := policy.SearchText(compact(p.Program + p.Conditions))
	for _, group := range [][]string{
		{"专才", "输入内地人才计划", "ASMTP"}, {"优才", "优秀人才入境计划", "QMAS"}, {"高才通", "高端人才通行证计划", "TTPS"},
		{"新CIES", "新资本投资者入境计划"}, {"进修", "来港就读", "学生签证"}, {"EB-5", "EB5"}, {"EB-1A", "EB1A"}, {"EB-1C", "EB1C"}, {"NIW"},
	} {
		if hasTerm(s, group) && !hasTerm(context, group) {
			return true
		}
	}

	return false
}

func coversPolicyTerms(p policy.Check) bool {
	for _, term := range []string{p.Conditions, p.Exceptions} {
		if term != "" && term != "无" && !strings.Contains(compact(p.Conclusion), strings.TrimRight(compact(term), "。")) {
			return false
		}
	}
	return true
}

func hasTerm(text string, terms []string) bool {
	for _, t := range terms {
		if policy.ContainsTerm(text, t) {
			return true
		}
	}
	return false
}
