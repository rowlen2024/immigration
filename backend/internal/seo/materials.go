package seo

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
)

type Materials struct {
	Rebuild        bool
	Partial        bool
	Projects       []ProjectMaterial
	Policies       []policy.Check
	Facts          []policy.Fact
	ReviewRevision string `json:"-"`
	ReviewMode     string `json:"-"`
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

// Only send reviewed facts and short source quotes. The UI obtains URLs from
// verified server records, never from generated text.
func policyMaterials(checks []policy.Check) []policy.Check {
	var out []policy.Check
	for _, item := range checks {
		sources := item.Sources
		item.Sources = nil
		for _, s := range sources {
			item.Sources = append(item.Sources, policy.Source{Quote: s.Quote, Section: s.Section, Authority: s.Authority})
		}
		out = append(out, item)
	}
	return out
}

func shortQuote(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 120 {
		return string([]rune(s)[:120])
	}
	return s
}

// Only verify explicit whole-month arithmetic. A policy clock or a date
// calculation cannot be reconstructed from ages in years alone.
var ageCalculation = regexp.MustCompile(`([0-9]{1,2})\s*岁\s*([0-9]{1,2})\s*个月\s*(?:减去|减|[-－−])\s*([0-9]{1,3})\s*个月\s*[,，]?\s*(?:得到|等于|为|[＝=])\s*(([0-9]{1,2})\s*岁\s*([0-9]{1,2})\s*个月)`)

type correction struct{ before, after, reason, quote string }

// WritingCalculation 仅处理可以独立复算的整月算式，不推断政策适用时点。
func WritingCalculation(text string) (string, bool) {
	for _, fix := range arithmetic(text) {
		i := strings.LastIndex(fix.quote, fix.before)
		if i >= 0 {
			text = strings.Replace(text, fix.quote, fix.quote[:i]+fix.after+fix.quote[i+len(fix.before):], 1)
		}
	}
	match := ageCalculation.FindStringSubmatchIndex(text)
	if match == nil || match[0] != 0 || strings.Trim(text[match[1]:], "。 .") != "" {
		return text, false
	}
	n := func(i int) int { value, _ := strconv.Atoi(text[match[2*i]:match[2*i+1]]); return value }
	return text, n(2) < 12 && n(6) < 12 && n(1)*12+n(2)-n(3) == n(5)*12+n(6)
}

func arithmetic(s string) []correction {
	var out []correction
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
		out = append(out, correction{value(4), actual, fmt.Sprintf("整月例算有误。%d个月减%d个月得%d个月，应为%s，原文为%s。", start, n(3), end, actual, value(4)), value(0)})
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
	var out []Issue
	for _, c := range arithmetic(text) {
		out = append(out, Issue{"arithmetic", field, id, shortQuote(c.quote), c.reason, true})
	}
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
	scope := in.Subject + "\n" + in.Excerpt
	out := auditText(scope, "subject", "", in.Subject)
	for _, f := range fragments(in.Excerpt) {
		out = append(out, auditText(scope, "excerpt", f.ID, f.Text)...)
	}
	if in.Extra == nil || !in.Extra.Rebuild {
		for _, f := range []struct{ k, v string }{{"title", in.Title}, {"description", in.Description}} {
			out = append(out, auditText(scope, f.k, "", f.v)...)
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func checkOutput(in Input, t, d string) string {
	scope := in.Subject + "\n" + in.Excerpt
	if found := auditText(scope, "", "", t+"。"+d); len(found) > 0 {
		return found[0].Reason
	}
	if in.Extra != nil && in.Extra.ReviewRevision != "" {
		if len(additionalRisks(t+"。"+d)) > 0 {
			return "标题或描述含未获支持的结果或承诺。"
		}
		evidence := boundChecks(in.Excerpt, in.Extra.Facts)
		for _, field := range []string{t, d} {
			if reason := checkFieldClaims(in, field, evidence); reason != "" {
				return reason
			}
		}
	} else if in.Extra != nil && len(in.Extra.Policies) > 0 {
		for _, field := range []string{t, d} {
			if reason := checkPolicyClaims(in.Excerpt, field, in.Extra.Policies); reason != "" {
				return reason
			}
		}
	}
	return ""
}

// A reference to a whole article alone does not establish that the cited
// policy covers this particular sentence.
func mentionsRule(sentence string, p policy.Check) bool {
	if utf8.RuneCountInString(p.Topic) >= 2 && strings.Contains(compact(sentence), compact(p.Topic)) {
		return true
	}
	for _, concepts := range [][]string{
		{"就业", "受雇", "工作", "雇佣"}, {"换雇主", "转换雇主"}, {"父母", "双亲"}, {"学费", "资助学额"},
		{"指定账户"}, {"净资产审查"}, {"永久居留", "永居"}, {"超龄", "年龄"}, {"续签", "延期逗留"}, {"入籍", "国籍"},
	} {
		contains := func(s string) bool {
			for _, c := range concepts {
				if strings.Contains(s, c) {
					return true
				}
			}
			return false
		}
		if contains(sentence) && contains(p.Topic) {
			return true
		}
	}
	return false
}

var policyAssertion = regexp.MustCompile(`(?:须|不得|不能|有权|可以|允许|无需|无须|禁止|必须|一律|只需|仅限|自动|一定|可直接|才可|不受|享有|有效期|生效|截止|未满|年满|最高|最低)`)

var (
	policyRight    = regexp.MustCompile(`可(?:获|申请|领取|工作|就业|入境|入读|享受|在港|在香港)|不必|免于|豁免|准予|不获接纳|不予计入`)
	policyQuestion = regexp.MustCompile(`能否|可否|是否|如何|怎样|怎么|何时|哪些|什么|有何|哪里|哪种|谁能|为何`)
	policyUnits    = regexp.MustCompile(`[^。！？!?\r\n]+[。！？!?]?`)
	policySpelling = strings.NewReplacer("日或以后", "日或之后", "日及以后", "日或之后", "“", "\"", "”", "\"")
)

// “核对签证有效期、逗留条件”列出待查项目，没有声称某一具体期限。
var reviewTerm = regexp.MustCompile(`(?:核对|核实|检查|查验|确认)(?:电子)?(?:签证|证件|护照|文件)?有效期(?:[、,。]|$)`)

func hasClaim(s string) bool {
	return policyAssertion.MatchString(reviewTerm.ReplaceAllString(s, "")) || policyRight.MatchString(s) || figure.MatchString(s)
}

// 保留句界、否定和例外，避免把“不得”后的部分句子或跨段文字当成肯定依据。
func policyStatements(text string) string {
	var out strings.Builder
	out.WriteString("。")
	for _, part := range policyUnits.FindAllString(text, -1) {
		s := strings.TrimSuffix(compact(part), "。")
		if s != "" {
			out.WriteString(policySpelling.Replace(s))
			out.WriteString("。")
		}
	}
	return out.String()
}

func openPolicyQuestion(part string) bool {
	if !strings.HasSuffix(part, "?") || figure.MatchString(part) || strings.ContainsAny(part, ",;:") {
		return false
	}
	if q := policyQuestion.FindStringIndex(part); q != nil {
		return !hasClaim(part[:q[0]])
	}
	return strings.HasSuffix(part, "吗?")
}

func checkPolicyClaims(excerpt, text string, checks []policy.Check) string {
	return checkFieldClaims(Input{Excerpt: excerpt}, text, checks)
}

func checkFieldClaims(in Input, text string, checks []policy.Check) string {
	if unboundClaim(in, text, checks) != "" {
		return "政策断言未能在正文及审核结论中完整定位，请保留条件和例外，或只概括本页要解答的问题。"
	}
	return ""
}

// Unverified material is only used inside this package, never echoed in diagnostics.
func unboundClaim(in Input, text string, checks []policy.Check) string {
	source, output := policyStatements(in.Excerpt), policyStatements(reviewedCodes(in, text))
	for _, p := range checks {
		rule := policyStatements(p.Conclusion)
		if rule == "。" || !coversPolicyTerms(p) || !mentionsRule(p.Conclusion, p) || !strings.Contains(source, rule) {
			continue
		}
		output = strings.ReplaceAll(output, policyStatements(reviewedCodes(in, p.Conclusion)), "。")
	}
	for _, part := range strings.Split(output, "。") {
		if in.Extra != nil && policy.IsGuided(in.Extra.ReviewMode) {
			if hasClaim(checklistValidity.ReplaceAllString(part, "")) || implicitClaim.MatchString(part) || guideOutcome.MatchString(part) ||
				in.Extra.ReviewMode == policy.Clause && seoLegalClaim.MatchString(part) {
				return part
			}
		} else if hasClaim(part) && !openPolicyQuestion(part) {
			return part
		}
	}
	return ""
}
