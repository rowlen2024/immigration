package seo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Materials struct {
	Partial  bool
	Projects []ProjectMaterial
}

type ProjectMaterial struct {
	Ref         string `json:"ref"`
	Name        string `json:"name"`
	Country     string `json:"country"`
	Tagline     string `json:"tagline"`
	TargetCrowd string `json:"target_crowd"`
}

func (p ProjectMaterial) Text() string {
	return strings.Join([]string{p.Name, p.Country, p.Tagline, p.TargetCrowd}, "。")
}

func (p ProjectMaterial) Safe() bool {
	return validText(p.Name, 128) && plain(p.Text(), 700) && !Sensitive(p.Text()) && !Sensitive(p.Name+p.Country+p.Tagline+p.TargetCrowd)
}

type ContextBasis struct {
	Ref   string `json:"ref"`
	Quote string `json:"quote"`
}

// 只在已引用的完整项目名中忽略签证代号。末尾的汉字须为名称的一部分，
// 以免把紧随数字的金额或期限当成项目编号的一部分。
var programCode = regexp.MustCompile(`(?:L-?1[AB]?|O-?1[AB]?|EB-?[1-5]|H-?1B)(?:签证|杰出人才|移民|人才|跨国)`)

func maskProgramCode(text, name string) string {
	if name == "" || !strings.Contains(text, name) {
		return text
	}
	masked := programCode.ReplaceAllStringFunc(name, func(match string) string {
		return figure.ReplaceAllString(match, "号")
	})
	return strings.ReplaceAll(text, name, masked)
}

type Issue struct {
	Code     string `json:"code"`
	Field    string `json:"field"`
	Segment  string `json:"segment"`
	Quote    string `json:"quote"`
	Reason   string `json:"reason"`
	Blocking bool   `json:"blocking"`
}

func shortQuote(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 120 {
		return string([]rune(s)[:120])
	}
	return s
}

// 只核对明确的整月算式，不能从周岁反推办理日期。
var ageCalculation = regexp.MustCompile(`([0-9]{1,2})\s*岁\s*([0-9]{1,2})\s*个月\s*(?:减去|减|[-－−])\s*([0-9]{1,3})\s*个月\s*[,，]?\s*(?:得到|等于|为|[＝=])\s*(([0-9]{1,2})\s*岁\s*([0-9]{1,2})\s*个月)`)

// arithmeticIssues 按原文位置报告 SEO 材料中的整月算式错误。
func arithmeticIssues(field, id, s string) []Issue {
	var out []Issue
	for _, idx := range ageCalculation.FindAllStringSubmatchIndex(s, -1) {
		if idx[0] > 0 && strings.ContainsAny(s[idx[0]-1:idx[0]], "0123456789.") {
			continue
		}
		value := func(i int) string { return s[idx[i*2]:idx[i*2+1]] }
		n := func(i int) int { num, _ := strconv.Atoi(value(i)); return num }
		start := n(1)*12 + n(2)
		end := start - n(3)
		if n(2) > 11 || n(6) > 11 || end < 0 || end == 12*n(5)+n(6) {
			continue
		}
		actual := fmt.Sprintf("%d岁%d个月", end/12, end%12)
		out = append(out, Issue{
			Code:     "arithmetic",
			Field:    field,
			Segment:  id,
			Quote:    shortQuote(value(0)),
			Reason:   fmt.Sprintf("整月例算有误。%d个月减%d个月得%d个月，应为%s，原文为%s。", start, n(3), end, actual, value(4)),
			Blocking: true,
		})
	}
	return out
}

// draftArithmeticIssues 按主题、正文段落和原有 SEO 字段的顺序定位整月算式错误。
func draftArithmeticIssues(in Input) []Issue {
	out := arithmeticIssues("subject", "", in.Subject)
	for _, f := range fragments(in.Body) {
		out = append(out, arithmeticIssues("body", f.ID, f.Text)...)
	}
	out = append(out, arithmeticIssues("title", "", in.Title)...)
	out = append(out, arithmeticIssues("description", "", in.Description)...)
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}
