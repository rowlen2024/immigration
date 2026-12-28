package writing

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 模型判断语义蕴含，服务只接受本批原句和已核结论中可复现的定位。
// 正反方向、门槛、单位及数字单独检查，不能用词汇相似分签发凭证。
var (
	claimValue         = regexp.MustCompile(`(?:[$¥€£])?[0-9]+(?:\.[0-9]+)?(?:万亿|万|亿|千)?(?:个工作日|工作日|个月|周岁|小时|平方米|港元|美元|欧元|英镑|人民币|日元|加元|澳元|年|月|日|天|岁|元|%)?`)
	claimBoundary      = regexp.MustCompile(`[。！？!?；;\n]`)
	claimTerms         = strings.NewReplacer("周岁", "岁", "港币", "港元", "美金", "美元", "美圆", "美元", "個月", "个月", "個", "个", "年滿", "年满", "％", "%", "不低于", "至少", "不少于", "至少", "不得少于", "至少", "不小于", "至少", "最低", "至少", "≥", "至少", "达到", "至少", "不高于", "至多", "不超过", "至多", "不得超过", "至多", "最高", "至多", "≤", "至多", "不可", "不能", "不得", "不能", "无法", "不能", "不可以", "不能", "不须", "无需", "不必", "无需", "无须", "无需", "不需要", "无需")
	negativeRule       = regexp.MustCompile(`不能|无需|不(?:得|予|可|包括|适用|满足|具备|含|计入|享|接受|允许|符合|受理)|禁止|不准|不具|不得|并非|免于|免交`)
	certainty          = regexp.MustCompile(`一律|统一|无条件|只需|仅需|只要|必然|保证|一定(?:能|会)|绝不|自动|均可|即可|永久锁定`)
	truncatedQualifier = regexp.MustCompile(`(?:禁止|不可|不得|无需|无须|仅限|不能|不|严禁|除非|至少|至多|不低于|不高于|未满|超过|不超过|须满|低于|年满|[<>≤≥])$`)
	upperBound         = regexp.MustCompile(`至多|上限|以内|以下|不多于`)
	lowerBound         = regexp.MustCompile(`至少|下限|以上|须满|年满`)
	numericGrouping    = regexp.MustCompile(`([0-9]),([0-9]{3})([^0-9]|$)`)
)

var genericClaimTerm = regexp.MustCompile(`申请人|申请|香港|内地|签证|高才通|以及|办理|必须|需要|计划|条件|符合|提交|提供|要求|规定|年内|港元|美元`)

// 只转换带明确时间单位的一至九十九。不换算金额，不推断日期。
var shortDuration = regexp.MustCompile(`[零〇一二两三四五六七八九十百千万亿0-9]+(?:个工作日|工作日|个月|年|天|岁)`)
var smallNumeral = regexp.MustCompile(`^([一二两三四五六七八九]?)(十?)([一二三四五六七八九]?)(个工作日|工作日|个月|年|天|岁)$`)

func normalizeDuration(v string) string {
	m := smallNumeral.FindStringSubmatch(v)
	if m == nil || m[2] == "" && m[3] != "" {
		return v
	}
	digit := func(s string) int {
		if s == "" {
			return 0
		}
		if s == "两" {
			return 2
		}
		return slices.Index([]rune("零一二三四五六七八九"), []rune(s)[0])
	}
	n := digit(m[1])
	if m[2] != "" {
		n = max(1, n)*10 + digit(m[3])
	}
	return strconv.Itoa(n) + m[4]
}

func claimText(s string) string {
	s = shortDuration.ReplaceAllStringFunc(claimTerms.Replace(coverageText(s)), normalizeDuration)
	for {
		clean := numericGrouping.ReplaceAllString(s, "$1$2$3")
		if clean == s {
			return s
		}
		s = clean
	}
}

func claimIssue(text, anchor string) string {
	x, y := claimText(text), claimText(anchor)
	amounts := claimValue.FindAllString(y, -1)
	for _, v := range claimValue.FindAllString(x, -1) {
		if !slices.Contains(amounts, v) {
			return "原句数值或单位与所引条款不一致，请核对金额、币种、日期及起算条件。"
		}
	}
	if upperBound.MatchString(x) && lowerBound.MatchString(y) && !upperBound.MatchString(y) ||
		lowerBound.MatchString(x) && upperBound.MatchString(y) && !lowerBound.MatchString(y) ||
		negativeRule.MatchString(x) != negativeRule.MatchString(y) {
		return "原句的否定关系或门槛方向与引文不一致，请核对适用限制。"
	}
	if certainty.MatchString(x) && !certainty.MatchString(y) {
		return "原句将有限条件扩大为确定结论，请核对适用对象与例外。"
	}
	return ""
}

// 整体复用采用确定性核验。改写须逐项绑定，不能在一句中只摘有利的数字。
// 同一事实需要多份证据时，允许相同的原文片段对应多个不同的依据。
func linkedConclusion(c policy.Check, sentence, block string, links []claimLink) (string, string) {
	if len(links) == 0 {
		return coverageConclusion(c, sentence, block), ""
	}
	if !coverageComplete(c) {
		return "", "资料结论未覆盖适用条件和例外，请先补齐资料。"
	}
	found := false
	rest := sentence
	for _, link := range links {
		text, anchor := strings.TrimSpace(link.Text), strings.TrimSpace(link.Anchor)
		if utf8.RuneCountInString(text) < 2 || !strings.Contains(sentence, text) {
			return "", "政策主张未定位到送审原句。"
		}
		rest = strings.Replace(rest, text, " ", 1)
		if link.ID != c.ID {
			continue
		}
		if utf8.RuneCountInString(anchor) < 4 || !strings.Contains(c.Conclusion, anchor) {
			return "", "未能在所选版本的政策结论中定位支持该主张的原文。"
		}
		// 不允许从禁止条款截取肯定片段或从例外中截取一般规则。
		for _, source := range []struct{ full, part string }{{sentence, text}, {c.Conclusion, anchor}} {
			prefix, _, _ := strings.Cut(source.full, source.part)
			if truncatedQualifier.MatchString(strings.TrimSpace(prefix)) {
				return "", "引用截断了原文的否定或门槛条件。"
			}
		}
		if c.Exceptions != "无" && strings.HasSuffix(strings.Trim(c.Exceptions, "。"), "除外") && !strings.Contains(block, c.Exceptions) && !strings.Contains(sentence, c.Exceptions) {
			return "", "原文未说明适用条款明确排除的对象，请核对例外。"
		}
		if issue := claimIssue(text, anchor); issue != "" {
			return "", issue
		}
		terms := evidence.SearchTerms(genericClaimTerm.ReplaceAllString(evidence.SearchText(text), " "))
		source := claimText(anchor)
		if !strings.Contains(c.Conclusion, text) && !slices.ContainsFunc(terms, func(term string) bool {
			return utf8.RuneCountInString(term) >= 2 && !claimValue.MatchString(term) && strings.Contains(source, claimText(term))
		}) {
			return "", "主张与引文缺少可核对的共同事项，请核实引用范围。"
		}
		found = true
	}
	if !found {
		return "", ""
	}
	for _, tail := range claimBoundary.Split(rest, -1) {
		if requiresPolicyCheck(coverageUnit{text: strings.TrimSpace(tail), kind: "paragraph"}) != "" || coverageQuantity.MatchString(coverageText(tail)) && !outsidePolicy(coverageText(tail)) {
			return "", "本句仍有未绑定的政策断言，需逐项核对。"
		}
	}
	return sentence, ""
}

func claimScopeIssue(scope policy.Scope, scopes []policy.Scope, text string, classes []string) string {
	local := evidence.SearchText(text)
	if issue := classIssue(classes, "", local); issue != "" {
		return issue
	}
	for _, s := range scopes {
		for i, other := range writingScopeNames(s) {
			if i == 1 && other == "个人" && !strings.Contains(strings.ReplaceAll(local, "个人投资收益", ""), other) {
				continue
			}
			if i == 0 && writingRegionalLabel(local, scope.Jurisdiction, other, scopes) {
				continue
			}
			if !writingScopeOverlap(scope, i, other, classes) && evidence.ContainsTerm(local, other) {
				return "原句另有" + writingScopeFields[i] + "「" + other + "」，请分开核对各项条件。"
			}
		}
	}
	return ""
}
