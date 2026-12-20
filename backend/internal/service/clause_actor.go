package service

import (
	"regexp"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

// Versioned independently of the wire mode so a receipt cannot be replayed
// under different segmentation or attribution rules.
const clauseRuleVersion = 1

type clauseFact struct {
	clausePart
	intent factIntent
	actor  policy.Actor
	role   string
}

func clauseAction(topic string) string {
	switch topic {
	case "就业", "聘用", "雇主", "工作经验":
		return "employment"
	case "就读":
		return "study"
	case "父母", "父母投靠", "随行", "生活住宿", "公共援助":
		return "sponsorship"
	case "换工作":
		return "job_change"
	case "辞职时点":
		return "resignation"
	case "逗留期限", "首次逗留", "续签", "进一步延期", "续签期限", "顶尖人才":
		return "renewal"
	case "暂时离港", "离港", "居港":
		return "absence"
	case "保证人签证失效", "签证断档", "离职空档":
		return "status_gap"
	case "资助学额", "中小学入学", "建筑学硕士资助":
		return "admission"
	case "学费":
		return "tuition"
	case "调整身份", "调整身份排期倒退", "领事程序", "领事排期倒退", "一年内", "评核准则", "审查环节":
		return "submission"
	case "净资产", "投资组合", "住宅", "指定账户":
		return "transaction"
	case "电子签证", "身份证", "文件豁免", "证明信", "雇主记录":
		return "document"
	case "银行开户":
		return "account"
	case "CSPA":
		return "age_calculation"
	}
	if strings.HasSuffix(topic, "本科收费") {
		return "tuition"
	}
	return "other"
}

func clauseFamilyMember(s string) string {
	spouse := mentions(s, "配偶", "伴侣", "妻子", "丈夫")
	child := mentions(s, "子女", "孩子", "儿童", "小孩")
	parent := mentions(s, "父母", "双亲", "父亲", "母亲", "公婆", "岳父母")
	switch {
	case parent && !spouse && !child:
		return "parent"
	case child && !spouse && !parent:
		return "child"
	case spouse && !child && !parent:
		return "spouse"
	case child || spouse || parent || mentions(s, "受养人", "家属"):
		return "dependant"
	}
	return ""
}

func actorForClause(s, whole string, in factIntent) policy.Actor {
	q := in.scope
	a := policy.Actor{Target: "applicant", Related: "none", Action: clauseAction(q.Topic), Basis: "explicit"}
	if !mentions(s, "申请人", "申请者", "本人", "投资者", "你", "人士", "市民", "客户", "专才", "优才", "高才通", "入境", "递交", "提交", "赴港", "来港") {
		a.Basis = "section"
	}
	switch q.Topic {
	case "就业", "随行", "中小学入学", "就读", "父母", "逗留期限", "保证人签证失效", "资助学额", "离港", "居港", "学费":
		a.Target, a.Related, a.Basis = clauseFamilyMember(s), "sponsor", "explicit"
		if a.Target == "" {
			a.Target, a.Basis = clauseFamilyMember(whole), "shared"
			if a.Target == "" {
				a.Target, a.Basis = "dependant", "section"
			}
		}
		if q.SubjectType == "子女" {
			a.Target = "child"
		}
		if q.Topic == "父母" {
			a.Target = "parent"
		}
		if a.Action == "tuition" || a.Action == "admission" {
			a.Related = "school"
		}
		if q.Topic == "随行" && mentions(s, "可担保", "可携同", "申请携同", "的保证人") {
			a.Target, a.Related = "sponsor", a.Target
		}
	case "父母投靠":
		a.Target, a.Related, a.Basis = "parent", "sponsor", "explicit"
	case "保证人就读":
		a = policy.Actor{Target: "sponsor", Related: "dependant", Action: "study", Basis: "explicit"}
	case "雇主材料":
		a = policy.Actor{Target: "new_employer", Related: "applicant", Action: "document", Basis: "explicit"}
	case "公共援助", "生活住宿":
		a.Target, a.Related, a.Basis = "sponsor", "dependant", "shared"
	case "银行开户":
		a.Related = "bank"
	case "雇主记录", "文件豁免":
		a.Target, a.Related, a.Basis = "new_employer", "applicant", "explicit"
		if formerEmployer(s) {
			a.Target = "former_employer"
		}
	case "换工作":
		a.Related = "new_employer"
		if mentions(s, "我们", "团队", "评估新雇主", "评估担保资质") {
			a.Target = "agency"
		}
		if policy.ChangeJob(s) || mentions(s, "新雇主", "转任", "转换工作", "入职新公司") {
			a.Basis = "explicit"
		}
	case "辞职时点":
		a.Related, a.Basis = "former_employer", "explicit"
	case "签证断档", "离职空档":
		if q.Topic == "离职空档" {
			a.Related = "former_employer"
		}
		if mentions(whole, "受养人", "配偶", "子女") {
			a.Target, a.Related, a.Basis = "dependant", "sponsor", "shared"
		}
	case "指定账户":
		if explicitSubmission(s) {
			a.Action = "submission"
		}
	case "CSPA", "调整身份", "调整身份排期倒退", "领事程序", "领事排期倒退", "一年内":
		a.Target, a.Related = "child", "applicant"
		if mentions(s, "孩子", "儿童", "子女", "CSPA") {
			a.Basis = "explicit"
		}
	default:
		if q.SubjectType == "学生" {
			a.Target, a.Related = "child", "school"
		}
	}
	if in.missing == "subject_type" || in.missing == "program subject_type" || len(in.alternatives) > 1 || q.Topic == "" {
		a.Target, a.Basis = "unknown", "ambiguous"
		if q.Topic == "" {
			a.Action = "unknown"
		}
	}
	return a
}

func formerEmployer(s string) bool {
	return mentions(s, "旧雇主", "原雇主", "原有雇主", "前雇主", "原公司", "旧公司")
}

// 主句中出现多个候选人时，“他可以工作”不能自动套用受养人就业条款。
var uncertainWorker = regexp.MustCompile(`(?:^|[，,：:])(?:他|她|其本人|他们|她们|后者|前者)(?:是否|也|则)?(?:可以|可|能够|能|不能|不得|须)(?:在港|在香港)?(?:就业|受雇|工作)`)

func explicitSubmission(s string) bool {
	return mentions(s, "净资产审查", "净资产审核") && mentions(s, "递交", "提交")
}

func clauseProgram(c factSection, s string) []string {
	for _, source := range []string{s, c.prior, c.heading, c.subject} {
		names := programNames(source)
		if len(names) > 0 {
			return names
		}
		if foreignJurisdiction.MatchString(source) || isEB5(source) {
			return nil
		}
	}
	return nil
}

// Remove scopes inferred from a similarly worded but unrelated event before
// looking up any policy versions. A hint cannot bypass these exclusions.
func refineClauseIntents(s, whole string, names []string, choices []factIntent) []factIntent {
	if foreignJurisdiction.MatchString(s) || isEB5(s) || mentions(whole, "CSPA", "I-485", "I-526E") {
		return choices
	}
	drop := func(topics ...string) {
		choices = slices.DeleteFunc(choices, func(c factIntent) bool { return slices.Contains(topics, c.scope.Topic) })
	}
	add := func(program, topic, target, missing string) {
		scope := hkScope(program, topic, target)
		for _, c := range choices {
			if c.scope == scope {
				return
			}
		}
		choices = append(choices, factIntent{scope: scope, missing: missing})
	}
	if mentions(s, "公共援助", "公共救济") && mentions(s, "依赖", "依靠", "申领", "领取", "依賴") {
		add("受养人", "公共援助", "保证人", "")
	}
	if supportExpense.MatchString(s) && mentions(whole, "受养", "家属", "亲属", "配偶", "子女", "保证人") {
		add("受养人", "生活住宿", "保证人", "")
	}
	if mentions(s, "离职空档", "离职空窗", "离职空白", "工作空档", "待业期间") {
		drop("换工作", "暂时离港")
		add("专才", "离职空档", "申请人", "")
	} else if mentions(s, "断档", "签证中断", "签证断签", "逗留中断") && mentions(whole, "受养", "签证", "逗留", "居留", "身份") {
		drop("暂时离港")
		add("受养人", "签证断档", "受养人", "")
	}
	if formerEmployer(s) && mentions(s, "获批记录", "批准记录", "审批记录", "通过审核", "已通过", "已经通过", "豁免", "免交", "免提交", "已获批", "曾获批", "简化") {
		drop("换工作", "文件豁免")
		add("专才", "雇主记录", "原雇主", "")
	}
	if mentions(s, "辞职", "离职") && !mentions(s, "空档", "空窗", "空白", "转换工作", "换雇主", "换工作", "该要求针对") {
		if !mentions(s, "入职", "转任") {
			drop("换工作")
		}
		add("专才", "辞职时点", "申请人", "")
	}
	study := slices.Contains(names, "进修") || mentions(s, "保证人就读", "保证人留学", "保证人在港就读")
	talent := slices.ContainsFunc(names, func(n string) bool { return n == "专才" || n == "高才通" || n == "优才" })
	cies := slices.Contains(names, "新CIES") || mentions(s, "投资移民", "投资者入境计划")
	if mentions(s, "父母", "双亲") && mentions(s, "保证人", "永居", "永久居民", "永久性居民") && !mentions(s, "投靠", "单程证") {
		add("受养人", "父母", "父母", "")
	}
	if mentions(s, "父母") && mentions(s, "随行范围", "随行对象") && len(choices) == 0 {
		add("", "随行", "父母", "program subject_type")
	}
	if cies && mentions(s, "随行范围", "携带家属", "申请携同") && len(choices) == 0 {
		add("新CIES", "随行", "父母", "")
	}
	if study && !talent && !cies && clauseFamilyMember(s) == "parent" && !mentions(s, "永久", "永居", "不受逗留期限", "60岁", "六十岁", "单程证", "投靠") && mentions(s, "来港", "受养", "随行", "携同") {
		drop("父母")
		add("进修", "随行", "配偶", "")
	}
	if cies || study && talent {
		for i := range choices {
			if choices[i].scope.Topic != "随行" && choices[i].scope.Topic != "就业" {
				continue
			}
			if cies && !study && !talent {
				choices[i].scope.Program = "新CIES"
			} else {
				choices[i].missing = "program subject_type"
				choices[i].alternatives = nil
			}
		}
	}
	// A beneficiary's right to work is not evidence of a sponsor's work.
	// Where two parties share a clause, carry the plan, not the first verb.
	if mentions(s, "保证人就业", "保证人工作", "保证人受雇", "获准来港就业") && !mentions(s, "配偶工作", "配偶可以", "受养人可以", "受养人受雇", "配偶受雇") {
		drop("就业")
	}
	if mentions(s, "保证人就读", "保证人在港就读", "保证人来港就读", "以就读身份", "获准来港就读", "保证人留学") && !mentions(s, "配偶就读", "子女就读", "读书", "受养人就读", "入学", "上学", "受养人在港就读") {
		drop("就读")
	}
	if !study && !talent && !cies && clauseFamilyMember(s) != "" && mentions(s, "受雇", "就业", "雇佣", "可以工作", "可以在港工作", "可在香港工作") && !mentions(s, "保证人就业", "保证人受雇", "专才", "获准来港就业", "工作经验") {
		add("", "就业", "受养人", "program subject_type")
	}
	for i := range choices {
		q := &choices[i]
		if q.scope.Topic == "指定账户" && !explicitSubmission(s) && mentions(s, "交易日", "交易当天", "交易日期", "获批日", "审批日", "买入日") {
			q.missing = "event_type"
		}
	}
	if uncertainWorker.MatchString(s) {
		drop("就业")
		add("", "就业", "受养人", "program subject_type")
	}
	if len(choices) == 0 && strings.HasPrefix(s, "保证人") && mentions(s, "就读", "留学") && clauseFamilyMember(s) == "" {
		add("", "保证人就读", "保证人", "program")
	}
	if strings.HasPrefix(s, "新雇主") && mentions(s, "递交材料", "准备材料", "提交材料", "递交文件", "提交文件") && !mentions(s, "转换", "入职", "转任", "豁免", "免交") {
		drop("换工作", "文件豁免")
		if len(names) == 1 {
			add(names[0], "雇主材料", "雇主", "")
		} else {
			add("", "雇主材料", "雇主", "program")
		}
	}
	return choices
}
