package correctionengine

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	serviceActor        = regexp.MustCompile(`本机构|我们|本公司|我司|顾问团队|团队(?:会|将|为|协助|提供)|(?:机构|公司|移民|中介|团队)(?:的做法|针对|为客户|会为|代办|协助)`)
	serviceAct          = regexp.MustCompile(`模拟|客户|一站式|定制|方案|团队会|团队将|代办|全程梳理|代理递交|做法是|提供服务`)
	advice              = regexp.MustCompile(`冲刺递案|抢先递件|实操方案|操作建议|策略建议|严控风险`)
	example             = regexp.MustCompile(`验证逻辑|错误答法|正确答法`)
	ruleText            = regexp.MustCompile(`法定|条例|规定|申请资格|规则|申请条件|递件条件`)
	speculation         = regexp.MustCompile(`大概率|我们预测|笔者预估|个人推测|按(?:上述|这个|该)?预测(?:区间|值|金额)|假设未来`)
	calendarDate        = regexp.MustCompile(`(?:[12][0-9]{3}\s*年\s*)?[01]?[0-9]\s*月\s*[0-3]?[0-9]\s*[日号]?|[12][0-9]{3}\s*年|[12][0-9]{3}[-./][01]?[0-9][-./][0-3]?[0-9]`)
	refersToDate        = regexp.MustCompile(`(?:此|该|前述|上述|以上|这(?:一|个)?)(?:日期|日[前后起]|时间|时点|截止|期限|限期|期间|节点|大限|年[底末])|届时|在此之[前后]|自此(?:起|之后)`)
	loss                = regexp.MustCompile(`(?:撤销|撤消|撤回|取消|剥夺|吊销|注销|丧失|失去|收回).{0,12}(?:身份|护照|国籍|签证|居留|许可)|(?:身份|护照|国籍|签证|居留|许可).{0,8}(?:撤销|取消|吊销|剥夺|失效)`)
	combinedRestriction = regexp.MustCompile(`(?:共享经济|分享经济|共享平台|短租平台).{0,12}短租(?:或|和|、|及|以及)转租`)
)

// 读取原句的主语。模型有时只选“模拟审核逻辑”等谓语，部门分工无法证明企业做法。
func serviceOrOpinion(line, quote, fix string) bool {
	at := strings.Index(line, quote)
	if at < 0 || quote == "" {
		return false
	}
	start := 0
	if pos := strings.LastIndexAny(line[:at], "。？！；!?;"); pos >= 0 {
		_, width := utf8.DecodeRuneInString(line[pos:])
		start = pos + width
	}
	end := at + len(quote)
	if pos := strings.IndexAny(line[end:], "。？！；!?;"); pos >= 0 {
		end += pos
	} else {
		end = len(line)
	}
	sentence := line[start:end]
	if advice.MatchString(quote) || example.MatchString(sentence) {
		return true
	}
	// 后一分句的预测不支配前面已独立陈述的规则。
	if speculation.MatchString(line[start:at+len(quote)]) || speculation.MatchString(fix) {
		return true
	}
	if ruleText.MatchString(quote) && !serviceAct.MatchString(quote) {
		return false
	}
	return serviceActor.MatchString(sentence) && serviceAct.MatchString(sentence)
}

// 依据只证明替换片段本身时，避免把另一项政策的日期套到后文的“此日期前”。
// 日期相同、后文重新明确了日期或已把指代换成明确条件的独立修订可以保留。
func shiftsDeadline(lines []string, f Finding) bool {
	line := lines[f.Line]
	pos := strings.Index(line, f.Quote)
	if pos < 0 {
		return false
	}
	rest := line[pos+len(f.Quote):]
	changed := line[:pos] + f.Fix + rest
	if slices.Equal(calendarDate.FindAllString(line, -1), calendarDate.FindAllString(changed, -1)) {
		return false
	}
	// 仅替换年份时，留在 rest 里的月日属于同一日期，不能当作后文另给了一个新日期。
	stop := pos + len(f.Fix)
	for _, period := range calendarDate.FindAllStringIndex(changed, -1) {
		if period[0] >= stop {
			break
		}
		if period[1] > pos {
			stop = period[1]
		}
	}
	suffix := changed[stop:]
	if f.Line+1 < len(lines) {
		suffix += " " + lines[f.Line+1]
	}
	if ref := refersToDate.FindStringIndex(suffix); ref != nil {
		return utf8.RuneCountInString(suffix[:ref[0]]) <= 55 && !calendarDate.MatchString(suffix[:ref[0]])
	}
	return false
}

// 只能说明这里不适合自动替换，不能据此断言某司法辖区的法律结论。
func unsafeContext(lines []string, f Finding) string {
	switch {
	case shiftsDeadline(lines, f):
		return "替换日期会改变后文的期限指代，已保留原文。"
	case loss.MatchString(f.Quote) && !loss.MatchString(f.Fix):
		return "改句未保留原有的资格或身份丧失风险，需连同撤销条件一并查证。"
	case combinedRestriction.MatchString(f.Fix) && !combinedRestriction.MatchString(f.Quote):
		return "改句对短租和转租的限制范围不明确，已保留原文。"
	}
	return ""
}
