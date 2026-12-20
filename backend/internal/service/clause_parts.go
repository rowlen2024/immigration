package service

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policy"
)

// 片段始终保留原句的字节区间。候选分界只在引号、括号之外生效，
// 具有共同主体的一组材料、数字和条件不会因含逗号而变成新事实。
type clausePart struct{ start, end int }

func (p clausePart) text(s string) string { return s[p.start:p.end] }

var (
	clauseClosers   = map[rune]rune{'“': '”', '「': '」', '『': '』', '"': '"', '‘': '’', '（': '）', '(': ')', '《': '》', '【': '】', '[': ']'}
	familySubject   = regexp.MustCompile(`^(?:(?:而|但|其|且|及|同时|并且|以及|则|但其|该|作为|获批后|其受养人)){0,2}(?:配偶|受养人|受养子女|子女|孩子|父母|保证人|主申请人|伴侣|公婆|学生|小孩)`)
	familyAct       = regexp.MustCompile(`(?:工作|受雇|雇佣|就读|读书|入读|入学|上学|上中学|上小学|就业|学费|担保|随行|续签|逗留|援助|缴费|失效|断档|可以申请|申请来港)`)
	supportExpense  = regexp.MustCompile(`(?:自行|本人|自理|保证人|申请人|承担|负担|支付|负責|负责).{0,18}(?:生活|住宿|食宿|居所).{0,10}(?:开支|费用|支出|开销|费)`)
	employerMention = regexp.MustCompile(`^(?:但|而|且|由|原来|其)?(?:新|原|原有|旧|前)(?:雇主|公司|单位)`)
	statementVerb   = regexp.MustCompile(`必须|自动|无限制|一定|肯定|只需|无需|可以|不能|均可|会影响|不构成|须|可获|才可|可申请|即可|豁免|不依赖|不受|有权|无权|不得|均须|可在|应提交|可直接|获批记录|审批记录`)
	reportingLabel  = regexp.MustCompile(`谣言|误解|有人说|误以为|说法|观点|传言`)
	contextualReply = regexp.MustCompile(`^(?:[,，:：]?)(?:这是|这与|其实|实际上|事实上|但|而|正确|该说法|官方|根据|净资产审查|后者|前者)`)
	// 仅接受带机关、指南名和文件编号的题录，不能因有“来源”前缀略去实际结论。
	guideReference = regexp.MustCompile(`^(?:(?:FAQ|资料来源|参考资料|来源)[：:　 ]*)?[•·-]? *(?:香港)?(?:入境事务处|入境处)[：:] *[\p{Han}]{2,24}指南[（(]ID(?:\([A-Z]\))?[0-9]{1,5}[）)](?:[，,][\p{Han}]{2,8}条款)?[，,。]?$`)
)

func isConditionLead(s string) bool {
	return mentions(s, "如果", "假如", "只有", "除非", "当", "若", "即使", "获准来港时", "获准来港就读时", "身份来港时", "身份来港", "就读时", "的情况下") ||
		strings.HasSuffix(s, "时") || strings.HasSuffix(s, "后") && !statementVerb.MatchString(s)
}

// 仅在两侧分别成义时切开。含条件和例外时优先保留上下文，
// 后续仍可基于同一原文范围登记多个事项，禁止重叠改写。
func clauseBoundary(left, next string, separator rune) bool {
	if left == "" || next == "" {
		return false
	}
	if separator == '　' {
		return mentions(left, "唯一", "必须", "不能", "只要", "才可", "无法") && !mentions(left, "手续", "核对", "不要把", "不能错")
	}
	if strings.HasSuffix(left, "续签失败") || strings.HasSuffix(left, "申请失败") || (strings.HasSuffix(left, "是") || strings.HasSuffix(left, "细节")) && (separator == ':' || separator == '：') {
		return false
	}
	if strings.HasPrefix(next, "具体权利以") && familyAct.MatchString(left) {
		return true
	}
	if mentions(next, "留下痕迹", "留下记录", "导致续签", "影响后续续签") && mentions(left, "就业", "入职", "辞职") {
		return true
	}
	if (mentions(left, "受养人签证在身", "持有受养人签证", "持受养人签证") || strings.HasSuffix(left, "分别")) && familySubject.MatchString(next) && !familyAct.MatchString(left) {
		return true
	}
	if mentions(next, "公共援助", "公共救济") && mentions(next, "依赖", "依靠", "申领", "领取", "依賴") {
		return true
	}
	if supportExpense.MatchString(next) && !isConditionLead(next) {
		return true
	}
	if mentions(next, "断档", "签证中断", "签证断签", "逗留中断") && !mentions(left, "中间", "任何") {
		return true
	}
	if strings.HasPrefix(next, "前者") && mentions(left, "审查", "审核") || strings.HasPrefix(next, "后者") && mentions(left, "净资产", "实益拥有") {
		return true
	}
	if strings.HasPrefix(next, "其中住宅") && mentions(left, "房地产") {
		return true
	}
	if mentions(next, "任职", "离职", "辞职", "入职") && strings.Contains(left, "递交") && mentions(next, "获批", "批准") && !mentions(left, "离职", "辞职") {
		return true
	}
	if isConditionLead(left) {
		// 同一前提下，第一项完整主谓已经出现时，下一位家属另行核对。
		// 只有前提、没有第一项结论时仍保留整句。
		if i := strings.LastIndexAny(left, "，,"); i >= 0 && familySubject.MatchString(next) && familyAct.MatchString(next) {
			_, n := utf8.DecodeRuneInString(left[i:])
			first := strings.TrimSpace(left[i+n:])
			return familySubject.MatchString(first) && familyAct.MatchString(first) && statementVerb.MatchString(first) && !isConditionLead(first)
		}
		return false
	}
	if employerMention.MatchString(next) && (statementVerb.MatchString(next) || mentions(next, "申请", "记录", "提交", "证明", "递交")) && mentions(left, "雇主", "聘用", "岗位", "公司", "材料", "薪酬") {
		return true
	}
	if familySubject.MatchString(next) && familyAct.MatchString(next) &&
		(familyAct.MatchString(left) && !mentions(left, "以就读身份", "以读书身份", "获准来港就读") || statementVerb.MatchString(left)) {
		return true
	}
	if mentions(next, "暂时离港", "离职空档", "离职空窗", "离职空白", "签证断档") && mentions(left, "离港", "签证", "离职") {
		return true
	}
	if !statementVerb.MatchString(next) || !statementVerb.MatchString(left) {
		return false
	}
	from, to := programNames(left), programNames(next)
	return len(from) == 1 && len(to) == 1 && from[0] != to[0]
}

func splitClauseParts(s string) []clausePart {
	whole := []clausePart{{0, len(s)}}
	normalized := searchFact(s)
	// Do not pull a number or prerequisite out of an example/question.
	if strings.HasSuffix(normalized, "?") || strings.HasSuffix(normalized, "？") ||
		mentions(normalized, "＝", "=") || isEB5(normalized) || mentions(normalized, "CSPA", "签证公告") {
		return whole
	}
	var parts []clausePart
	var stack []rune
	start := 0
	push := func(end int) {
		raw := s[start:end]
		part := strings.TrimSpace(raw)
		if part != "" {
			from := start + strings.Index(raw, part)
			parts = append(parts, clausePart{from, from + len(part)})
		}
	}
	for i, ch := range s {
		end := i + utf8.RuneLen(ch)
		if n := len(stack); n > 0 && stack[n-1] == ch {
			stack = stack[:n-1]
			if len(stack) == 0 && reportingLabel.MatchString(s[start:i]) && contextualReply.MatchString(s[end:]) &&
				!mentions(s[end:], "是错的", "是错误的", "是误读", "的误读", "并不属实") {
				// A quoted claim and an independent reply cannot share its author.
				push(end)
				start = end
				if strings.HasPrefix(s[end:], "，") {
					start += len("，")
				}
			}
			continue
		}
		if closer, ok := clauseClosers[ch]; ok {
			stack = append(stack, closer)
			continue
		}
		if len(stack) > 0 {
			continue
		}
		if strings.ContainsRune("”」』’）)》】]", ch) {
			return whole
		}
		if i < start || !strings.ContainsRune("，,：:　", ch) {
			continue
		}
		if ch == ',' && i > 0 && end < len(s) && s[i-1] >= '0' && s[i-1] <= '9' && s[end] >= '0' && s[end] <= '9' {
			continue
		}
		tail := s[end:]
		if cut := strings.IndexAny(tail, "，,：:　"); cut >= 0 {
			tail = tail[:cut]
		}
		if clauseBoundary(searchFact(s[start:i]), searchFact(tail), ch) {
			push(i)
			start = end
		}
	}
	if len(stack) > 0 {
		return whole
	}
	push(len(s))
	return parts
}

// clauseFacts uses the original sentence number and creates one address for
// each (position, subject, matter). Never derive source offsets from aliases.
func (b *factSection) clauseFacts(text string) []clauseFact {
	whole := searchFact(text)
	if guideReference.MatchString(whole) && !statementVerb.MatchString(whole) {
		b.prior = ""
		return nil
	}
	parts := splitClauseParts(text)
	var facts []clauseFact
	for _, part := range parts {
		part = trimClausePrefix(text, part)
		s := strings.TrimSpace(searchFact(part.text(text)))
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "FAQ") || strings.Contains(s, "　") || reportingLabel.MatchString(s) || len(programNames(s)) > 1 {
			b.prior = ""
		}
		role := factRole(s)
		names := clauseProgram(*b, s)
		if len(programNames(s)) == 0 && mentions(b.prior, "投资移民") && len(names) > 0 {
			names = append(names, "新CIES")
		}
		choices := b.intents(s)
		if !b.comparison {
			if len(names) > 0 || mentions(whole+" "+b.subject+" "+b.heading, "香港", "在港", "来港", "赴港", "受养人", "入境处", "保证人", "人才计划", "投资移民") {
				choices = refineClauseIntents(s, whole, names, choices)
			}
			if mentions(s, "净资产审查") && mentions(s, "投资规定审查") && mentions(s, "两个", "独立") && slices.Contains(programNames(whole+" "+b.subject), "新CIES") {
				choices = append(choices, factIntent{scope: hkScope("新CIES", "审查环节", "申请人")})
			}
			if mentions(s, "前者", "后者") && mentions(whole, "净资产审查", "投资规定审查") && len(choices) == 0 && slices.Contains(programNames(whole+" "+b.subject), "新CIES") {
				if mentions(s, "净资产", "实益拥有") {
					choices = append(choices, factIntent{scope: hkScope("新CIES", "净资产", "申请人")})
				}
				if mentions(s, "合资格投资", "投资组合") {
					choices = append(choices, factIntent{scope: hkScope("新CIES", "投资组合", "申请人")})
				}
			}
			// A confidently split clause still needs its own disposition if
			// we cannot identify an applicable programme or rule.
			if len(choices) == 0 && len(parts) > 1 && (statementVerb.MatchString(s) || familyAct.MatchString(s) || reportingLabel.MatchString(s) || mentions(s, "留下痕迹", "留下记录", "其中住宅", "这与", "这是把")) &&
				!mentions(s, "受养人签证在身", "持有受养人签证", "持受养人签证") {
				choices = append(choices, factIntent{scope: policy.Scope{}, missing: "program topic"})
			}
		}
		for _, choice := range choices {
			actor := actorForClause(s, whole, choice)
			if slices.ContainsFunc(facts, func(f clauseFact) bool {
				return f.clausePart == part && f.intent.scope == choice.scope && f.actor == actor
			}) {
				continue
			}
			facts = append(facts, clauseFact{clausePart: part, intent: choice, actor: actor, role: role})
		}
		if role == "question" || role == "quote" || role == "refutation" {
			b.prior = ""
		}
	}
	return facts
}

func trimClausePrefix(text string, p clausePart) clausePart {
	if p.start == 0 {
		return p
	}
	// An isolated separator is never part of a write address.
	trimmed := strings.TrimLeftFunc(p.text(text), func(r rune) bool { return unicode.IsSpace(r) || r == '，' || r == ',' })
	if trimmed != "" {
		p.start = p.end - len(trimmed)
	}
	return p
}
