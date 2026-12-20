package seo

import (
	"regexp"
	"strconv"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

// Clues to the writer's intent. Only a positive local check AND a model
// verdict of context may turn an unverified fact into an advisory.
var (
	personalAge       = regexp.MustCompile(`(?:孩子|小孩|子女|儿子|女儿|本人|我)(?:今年|现年|现在)?[0-9]{1,2}岁半?`)
	plannedStudy      = regexp.MustCompile(`(?:去|到|赴)(?:香港|港)(?:上|读|就读)(?:一|二|两|三|[1-3])年(?:中学|小学|高中|初中)`)
	ageReminder       = regexp.MustCompile(`(?:孩子|子女)(?:接近|快到|马上满)[0-9]{1,2}岁`)
	caution           = regexp.MustCompile(`(?:最忌讳(?:的)?是|不要|别)(?:“|「|")?(?:等等看|再等等|拖到最后|拖延)(?:”|」|")?[。!]?$`)
	scenario          = regexp.MustCompile(`(?:情况|情形|场景|案例)[一二三四五六七八九十\d]*:|假设|假如`)
	scenarioFacts     = regexp.MustCompile(`^(?:(?:已经|已)?有(?:香港|在港)?雇主|尚无(?:香港)?雇主|(?:尚未|不|暂不)符合(?:高才通|专才|优才)(?:申请)?条件)(?:,(?:但|且)?(?:尚未|不|暂不)符合(?:高才通|专才|优才)(?:申请)?条件)?[。]?$`)
	contextClaim      = regexp.MustCompile(`只要|除非|一旦|必然|必定|肯定|保证(?:可|能|会)|就(?:能|会|有|是|可)|即(?:可|能|属)|才(?:能|可)|无条件|都能|有资格|不失效|一概|已获准|享受|获批率|通过率|成功率|不需要|免签|固定|一切|全部|等同|不受限制|门槛为|锁定|锁龄成功`)
	attribution       = regexp.MustCompile(`有人说|有人称|听说|谣言|据说|有说法|传言|误区|误读|误解|以为|认为[:“「"]|(?:^|:|称|说|表示|写道|提到)[“「『"]`)
	explicitRejection = regexp.MustCompile(`(?:的说法|这种说法|这种理解|这个说法|此说法|该说法|这|以上观点|这一理解)?(?:并不属实|是错的|是错误的|不成立|不正确|属于误解|是误解|是谣言)[。!]?$`)
	endorsement       = regexp.MustCompile(`(?:但是|不过|其实|然而|因此|由此|可见|所以|实际(?:上)?|事实是|完全正确|基本成立|确实如此|我们赞同|我们认为)`)
)

// Only recognise a request to check something, never the proposed answer.
// The whole sentence, including its optional heading and list of intended
// uses, must have this shape. A qualification, amount or obligation in a
// subordinate clause keeps the original claim checks in force.
const (
	accountUse  = `(?:在港工作|领取工资|缴纳日常开支|进行家庭资金安排|在港生活|收取薪金)`
	ageInput    = `(?:孩子的出生年月|计划递案时间|选哪类项目|出生日期|申请日期)`
	sponsorFile = `(?:公司经营记录|本地雇员架构|审计报告|经营记录|雇佣资料)`
)

var (
	specificGuide = regexp.MustCompile(`开户|担保资质|签证公告|CSPA|律师`)
	bankingGuide  = regexp.MustCompile(`^(?:›?[0-9]{1,2}[.、])?(?:(?:银行)?开户:提前准备材料,不要把开户当作自动权益)?` +
		`(?:(?:香港)?(?:专才|高才通|优才)?获批后,)?(?:如(?:果)?(?:计划|打算)` + accountUse + `(?:[、或和]` + accountUse + `)*,)?` +
		`(?:可以|建议|请|可)?(?:提前|先)?(?:了解|核对|咨询)(?:香港|各家|有关)?银行的?开户(?:要求|材料|手续|安排|流程)。?$`)
	estimateGuide = regexp.MustCompile(`^(?:所以判断来不来得及,别拍脑袋,)?(?:把` + ageInput + `(?:[、和]` + ageInput + `)*摆在一起,)?` +
		`(?:请|让|建议请)律师(?:按|根据)(?:当月|最新)?签证公告(?:算一遍|估算|核算|核对)(?:CSPA年龄|子女年龄)(?:,再决定(?:节奏|安排))?。?$`)
	materialsGuide = regexp.MustCompile(`^(?:再|然后|我们会|建议)?(?:评估|核对)(?:新雇主的)?担保资质` +
		`(?:--` + sponsorFile + `(?:[、和]` + sponsorFile + `)*(?:的可提供性)?--)?` +
		`(?:在递交前)?(?:判断|评估)(?:这套)?材料是否(?:足以支撑|足以支持|可用于)(?:一次)?(?:独立的)?(?:专才)?申请。?$`)
)

// FactContextKind is the preview hint, not an eligibility decision. Recompute
// it on the original text during review, independently of the model's label.
func FactContextKind(quote, role string) string {
	q := compact(quote)
	if q == "" || !closedReviewText(q) {
		return "uncertain"
	}
	if role == "question" || strings.HasSuffix(q, "?") {
		if !strings.HasSuffix(q, "?") {
			return "uncertain"
		}
		// A reader's age and planned course are facts about their situation.
		// Retain thresholds, policy durations and any assertion in the premise.
		rest := personalAge.ReplaceAllString(plannedStudy.ReplaceAllString(q, ""), "")
		rest = strings.ReplaceAll(rest, "能不能", "能否")
		if (policyQuestion.MatchString(q) || strings.Contains(q, "能不能") || strings.HasSuffix(q, "吗?")) &&
			!claimInContext(rest) && !strings.ContainsAny(strings.TrimSuffix(q, "?"), "。;!?") {
			return "question"
		}
		return "mixed"
	}
	if role == "quote" || role == "refutation" || reportedView.MatchString(q) || attribution.MatchString(q) {
		if endorsement.MatchString(q) {
			return "mixed"
		}
		if explicitRejection.MatchString(q) && !strings.ContainsAny(q, "!?;") {
			return "refutation"
		}
		return "quotation"
	}
	if bankingGuide.MatchString(q) || estimateGuide.MatchString(q) || materialsGuide.MatchString(q) {
		return "guide"
	}
	if loc := scenario.FindStringIndex(q); loc != nil {
		if !claimInContext(q[:loc[0]]) && scenarioFacts.MatchString(q[loc[1]:]) {
			return "hypothesis"
		}
		return "mixed"
	}
	if caution.MatchString(q) && !claimInContext(ageReminder.ReplaceAllString(q, "")) {
		return "guide"
	}
	// Don't fall back to a generic checklist when a more specific check
	// rejected extra terms such as fees or compulsory documents.
	if !specificGuide.MatchString(q) && guideOnly.MatchString(q) && !claimInContext(q) && !conditionWords.MatchString(q) {
		return "guide"
	}
	return "claim"
}

func claimInContext(s string) bool {
	return hasClaim(s) || contextClaim.MatchString(s) || mandatory.MatchString(s) || promise.MatchString(s) ||
		expandedClaim.MatchString(s) || ageBoundary.MatchString(s) || commercialRate.MatchString(s)
}

func closedReviewText(s string) bool {
	var stack []rune
	for _, ch := range s {
		if n := len(stack); n > 0 && stack[n-1] == ch {
			stack = stack[:n-1]
		} else if to, ok := reviewPairs[ch]; ok {
			stack = append(stack, to)
		} else if strings.ContainsRune("”’)]」』", ch) {
			return false
		}
	}
	return len(stack) == 0
}

func safeContext(kind string) bool {
	switch kind {
	case "question", "hypothesis", "refutation", "guide":
		return true
	}
	return false
}

func unsafeAttribution(kind string) bool {
	return kind == "uncertain" || kind == "mixed" || kind == "quotation"
}

// Only an explicit denial in the same block can clarify a quotation. Never
// infer a denial from an unselected paragraph or across a break in the text.
func reviewedContext(f policy.Fact, refs map[string]BodyBasis) string {
	kind := FactContextKind(f.Quote, f.Role)
	if kind != "quotation" || f.TableCell != nil {
		return kind
	}
	prefix, _, _ := strings.Cut(f.FactRef, ".F")
	number, err := strconv.Atoi(strings.TrimPrefix(prefix, f.BlockID+".S"))
	if err != nil {
		return kind
	}
	next := compact(refs[f.BlockID+".S"+strconv.Itoa(number+1)].Quote)
	if loc := explicitRejection.FindStringIndex(next); loc != nil && loc[0] == 0 {
		return "refutation"
	}
	if endorsement.MatchString(next) {
		return "mixed"
	}
	return kind
}
