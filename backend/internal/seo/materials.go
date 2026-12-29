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

var riskRules = []struct {
	code         string
	scope, claim *regexp.Regexp
	reason       string
}{
	{"study_employment", regexp.MustCompile(`进修|就读身份|学生签证|来港就读`), regexp.MustCompile(`(?:配偶|受养人).{0,30}(?:可(?:以)?(?:直接)?在(?:香港|港)(?:工作|从事雇佣|就业|受雇)|(?:无须|无需|不必).{0,9}(?:工作签证|许可)|一律不得就业|绝对禁止工作)`), "请核实保证人为就读身份时，受养人就业是否须事先获许可，并区分在港就读。"},
	{"parent_scope", regexp.MustCompile(`父母`), regexp.MustCompile(`(?:非永居不能|永居才可|唯一能带上父母|除非你已经是永久居民|父母须在保证人取得永久居民|只有永居|必须(?:取得|是)永居)`), "请核实父母担保范围。留意永久居民以外不受逗留期限约束的香港居民，以及内地居民适用限制。"},
	{"job_change", regexp.MustCompile(`专才|换雇主|转换雇主`), regexp.MustCompile(`获批.{0,18}(?:才|再).{0,12}离职|必须.{0,8}离职|由新雇主重新提出一次专才申请`), "请分别核实转换工作前的审批要求和离职时点，不能把建议顺序写成统一义务。"},
	{"tuition", regexp.MustCompile(`学费|资助学额`), regexp.MustCompile(`(?:学费|差额)(?:一律|都|每年)?(?:高出|相差|差|为)(?:十几|十余|[0-9]+)万|(?:续签|签证).{0,12}(?:会中断居港记录|居港记录.{0,6}清零)`), "请核实学费差额是否因院校而异，并区分保证人签证状态与居港记录认定。"},
}
var quotedWarning = regexp.MustCompile(`误区|谣言|不要相信|并非|不可写|不能说|错误说法|错误示例|不应|不代表|并不意味着`)

func auditText(scope, field, id, text string) []Issue {
	out := arithmeticIssues(field, id, text)
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。！!；;\n\r", r) }) {
		for _, rule := range riskRules {
			if !rule.scope.MatchString(scope) {
				continue
			}
			for _, m := range rule.claim.FindAllStringIndex(part, -1) {
				prefix := part[:m[0]]
				if k := strings.LastIndexAny(prefix, "？?"); k >= 0 {
					_, w := utf8.DecodeRuneInString(prefix[k:])
					prefix = prefix[k+w:]
				}
				if quotedWarning.MatchString(prefix) || strings.ContainsAny(part[m[1]:], "？?") {
					continue
				}
				if rule.code == "study_employment" && strings.Contains(prefix, "事先") && (strings.Contains(prefix, "许可") || strings.Contains(prefix, "获批")) {
					continue
				}
				out = append(out, Issue{rule.code, field, id, part[m[0]:m[1]], rule.reason, true})
				break
			}
		}
	}
	return out
}

func draftIssues(in Input) []Issue {
	scope := in.Subject + "\n" + in.Body
	out := auditText(scope, "subject", "", in.Subject)
	for _, f := range fragments(in.Body) {
		out = append(out, auditText(scope, "body", f.ID, f.Text)...)
	}
	for _, f := range []struct{ k, v string }{{"title", in.Title}, {"description", in.Description}} {
		out = append(out, auditText(scope, f.k, "", f.v)...)
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func checkOutput(in Input, t, d string) string {
	scope := in.Subject + "\n" + in.Body
	if found := auditText(scope, "", "", t+"。"+d); len(found) > 0 {
		return found[0].Reason
	}
	return ""
}
