package seo

import (
	"regexp"
	"slices"
	"strings"
)

// 数字、范围和单位一起比对。只规范排版差异，不换算币种/期限，不拆开上下限。
var (
	figure       = regexp.MustCompile(`(?:\d{2,4}年)?\d{1,2}月\d{1,2}[日号]|\d{4}[-/.]\d{1,2}[-/.]\d{1,2}|\d{4}/\d{2}|(?:人民币|美元|港币|欧元|[$€£¥])?\d+(?:,\d{3})*(?:\.\d+)?(?:[-至]\d+(?:\.\d+)?)?(?:万|亿|千)?(?:人民币|美金|美元|欧元|港元|港币|英镑|加元|澳元|元|%|工作日|个?月|天|日|周|年|小时|岁|人|户|个项目|个名额)?|[零一二三四五六七八九十百千万亿两]+(?:万元|美元|欧元|元|工作日|个月|周|年|天|岁|人|户|个项目)`)
	schoolYear   = regexp.MustCompile(`\d{4}/\d{2}(?:学年|[^\d/]|$)`)
	calendarYear = regexp.MustCompile(`^(?:19|20)\d\d年?$`)
	fullDate     = regexp.MustCompile(`月\d{1,2}[日号]|^\d{4}[-/.]\d{1,2}[-/.]\d{1,2}$`)
	amount       = regexp.MustCompile(`人民币|美元|港币|美金|欧元|[$€£¥]|元|英镑|万|亿`)
	duration     = regexp.MustCompile(`(?:工作日|月|天|日|周|年|小时)$`)
	plan         = regexp.MustCompile(`高才通|优才|专才|进修|新CIES`)
	ageBoundary  = regexp.MustCompile(`(?:未满|不满|年满|不低于|低于|小于|高于|超过|不超过|至少|达到)\d+岁|\d+岁(?:及以上|或以上|以上|以下|及以下|或以下|以内|前)`)
	agePoint     = regexp.MustCompile(`首次(?:(?:受养人?)?签证)?(?:获发|签发|获签)|首次获批|递交时|申请时|入境时`)
	agePerson    = regexp.MustCompile(`主申请人|保证人|配偶|父母|子女|受养人`)
	approvedStay = regexp.MustCompile(`获准(?:在香港|在港)?逗留`)
	actualStay   = regexp.MustCompile(`实际(?:居住|逗留)|住满|居港|在港居住`)
	limitPrefix  = regexp.MustCompile(`(?:不超过|超过|低于|不低于|少于|不少于|多于|不多于|至少|最多)$`)
	group        = regexp.MustCompile(`(?:[甲乙丙丁戊己庚辛壬癸ABCDEF一二三四五六七八九十]类|受雇人员|自雇人员|主申请人|附属申请人|家属|配偶|子女)`)
	class        = regexp.MustCompile(`[甲乙丙丁戊己庚辛壬癸ABCDEF一二三四五六七八九十]类`)
	classList    = regexp.MustCompile(`[A-F](?:[、/][A-F]){1,5}[二两三四五六]?类`)
	// 富文本表格转纯文本后相邻列由空格分开。只在独立栏目名处切分，不截去“另计”等限定。
	nextColumn = regexp.MustCompile(`([0-9](?:个月|周|天|年))[\t 　]+((?:首次逗留|首次申请|续签|延期|入境)(?:核心|一般|基本)?(?:要求|条件|模式|材料|资格|期限))[\t 　]+`)
	promise    = regexp.MustCompile(`包过|包批|保过|保证(?:获批|通过|成功|下签|批准)|百分百|100%|必过|必批|一定(?:获批|能通过|成功)|官方指定|官方授权|零风险|零门槛|门槛最低|最容易获批|成功率最高|稳拿|稳赚|无条件获批`)
	warning    = regexp.MustCompile(`警惕|谨防|骗局|不要相信|不可信|风险提示|识别|切勿相信|不保证|无法保证`)
	mandatory  = regexp.MustCompile(`全部项目|所有项目|一律|统一(?:条件|要求)|均(?:须|需|要求|要)|都(?:需|要|须)|必须|强制|零要求|无需申请|不限条件|不限年龄|无门槛|所有申请人`)
	// 不从个别项目、流程或费用示例推导普遍适用的权利、豁免或价格。
	expandedClaim = regexp.MustCompile(`(?:购房|买房|捐款|原则批准)(?:即|就)(?:可|能)?(?:获(?:得)?国籍|获籍|入籍|永居)|(?:都|均|全都)(?:可|能|可以|可以直接|可直接|通往)(?:在当地)?(?:工作|就业|永居|入籍)|(?:无需|无须|不用)(?:工作|受聘|受雇|就业)|无条件续签|一概豁免|必交清单|家庭总价|全家总价|统一门槛|(?:所有|全部)延期.{0,8}(?:一样|一致|相同)`)
	delay         = regexp.MustCompile(`延期|延后|推迟|延长|顺延`)
	unchanged     = regexp.MustCompile(`仍|不变|未变|不调整|未延期|照常|保持原|维持原|按原`)
	effective     = regexp.MustCompile(`生效|起实施|[日号](?:起|或(?:以|之)?后|及以后)|开始执行|即日起`)
	announced     = regexp.MustCompile(`发布|公告|公布|通知`)
	deadline      = regexp.MustCompile(`截止|截至|最后期限`)
	caveat        = regexp.MustCompile(`(?:材料|资料)(?:齐全|齐备)后|补件时间另计|另计|另收|不含|不包括|除外|此前|已提交|无需|尚未|未公布|暂不|不适用|仅限|至少|最多|不低于|不超过|预计|最快|可能|每人|每户|每个家庭|上限|下限`)
	stage         = regexp.MustCompile(`正式申请|预约登记|初审|复审|终审|获批|批准|领取身份|首次续签|首次延期|进一步延期|续签|首次申请|首次逗留|投资额|投资金额|服务费|申请费|手续费|成功率|获批率`)
)

// 只把肯定陈述视为统一条件。“不尽相同”“是否一致”不能当作相同的证据。
const dimension = `(?:条件|门槛|流程|手续|标准|材料(?:要求)?|要求|资格|费用)`

var (
	differentDimension    = regexp.MustCompile(`(` + dimension + `)(?:各|均|都|并|存在|有所|完全)*(?:不同|不尽相同|不一样|不相同|不一致|不统一|有差异|差异|有区别|各异)`)
	sharedDimension       = regexp.MustCompile(`(` + dimension + `)(?:是|为|均|都|也|保持|完全|基本|全部|采用|实行|适用|执行)*(?:相同|一致|一样|统一|无差异|没有差异|无区别|没有区别)`)
	sharedBeforeDimension = regexp.MustCompile(`(?:^|[^不未没非否])(?:采用|使用|适用|实行|执行|遵循|按照|有着|拥有)(?:完全)?(?:相同|一致|一样|统一)的?(?:申请|准入|办理|审核)?(` + dimension + `)`)
)

func sharedDimensions(text string) []string {
	text = compact(text)
	var out []string
	for _, pattern := range []*regexp.Regexp{sharedDimension, sharedBeforeDimension} {
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			out = append(out, match[1])
		}
	}
	return out
}

// A/B/C类和 A、B、C三类均在列举类别，数量“三”不是独立的第三类。
// 单独出现的“第三类”、数量不符或重复列举均不改写。
func expandClasses(s string) string {
	return classList.ReplaceAllStringFunc(s, func(list string) string {
		var codes []string
		for _, ch := range list {
			if ch >= 'A' && ch <= 'F' {
				code := string(ch) + "类"
				if slices.Contains(codes, code) {
					return list
				}
				codes = append(codes, code)
			} else if strings.ContainsRune("二两三四五六", ch) && ch != []rune("零一二三四五六")[len(codes)] && !(ch == '两' && len(codes) == 2) {
				return list
			}
		}
		return strings.Join(codes, "、")
	})
}

func splitFacts(text string) []string {
	var facts []string
	text = nextColumn.ReplaceAllString(text, "$1。$2 ")
	// 日期和它后面的条件可能用逗号隔开。仅在下个独立事项或新数值出现时切分。
	for _, sentence := range sentences(text) {
		current := ""
		for _, part := range splitClauses(expandClasses(compact(sentence))) {
			if part == "" {
				continue
			}
			// “2027/28 学年，居港 1 年”须一起核对，不能把学年和时长拆成两个独立证据。
			continuation := schoolYear.MatchString(current) && len(figure.FindAllString(current, 2)) == 1 &&
				!schoolYear.MatchString(part) && duration.MatchString(figure.FindString(part))
			if current != "" && ((figure.MatchString(current) && figure.MatchString(part) && !continuation) ||
				(event(current) != "" && event(part) != "" && event(current) != event(part))) {
				facts = append(facts, current)
				current = ""
			}
			current += part
		}
		if current != "" {
			facts = append(facts, current)
		}
	}
	return facts
}

// 数字中的千分位逗号不能将一个金额拆成两个数值。
func splitClauses(s string) []string {
	var parts []string
	start := 0
	digit := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }
	for i, ch := range s {
		if ch == ',' && !(digit(i-1) && digit(i+1) && digit(i+2) && digit(i+3) && !digit(i+4)) {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func figureKind(value string) string {
	switch {
	case fullDate.MatchString(value):
		return "日期"
	case schoolYear.MatchString(value):
		return "学年"
	case calendarYear.MatchString(value):
		return "年份"
	case strings.HasSuffix(value, "岁"):
		return "年龄"
	case duration.MatchString(value):
		return "时长"
	case amount.MatchString(value):
		return "金额"
	case strings.HasSuffix(value, "%"):
		return "百分比"
	}
	return "数字"
}

func singlePlan(s string) string {
	var found string
	for _, term := range plan.FindAllString(s, -1) {
		if found != "" && found != term {
			return ""
		}
		found = term
	}
	return found
}

func hasDifferentPlan(a, b string) bool {
	x, y := singlePlan(a), singlePlan(b)
	return x != "" && y != "" && x != y
}

func schoolTerm(s string) string {
	if year := schoolYear.FindString(s); len(year) >= 7 {
		return year[:7]
	}
	return ""
}

func ageScope(s string) string {
	switch b := ageBoundary.FindString(s); {
	case strings.HasPrefix(b, "未满"), strings.HasPrefix(b, "不满"), strings.HasPrefix(b, "低于"), strings.HasPrefix(b, "小于"), strings.HasSuffix(b, "岁前"):
		return "小于"
	case strings.HasPrefix(b, "超过"), strings.HasPrefix(b, "高于"):
		return "大于"
	case strings.HasPrefix(b, "不超过"), strings.HasSuffix(b, "以下"), strings.HasSuffix(b, "以内"):
		return "不超过"
	case b != "":
		return "不低于"
	}
	return ""
}

func ageEvent(s string) string {
	event := agePoint.FindString(s)
	if strings.HasPrefix(event, "首次") && event != "首次获批" {
		return "首次签发"
	}
	return event
}

func event(s string) string {
	switch {
	case strings.Contains(s, "交易日") || strings.Contains(s, "买入日"):
		return "交易日"
	case strings.Contains(s, "批准日") || strings.Contains(s, "批复日"):
		return "批复日"
	case strings.Contains(s, "公告日") || strings.Contains(s, "公布日"):
		return "公告日"
	case strings.Contains(s, "净资产审查") && (strings.Contains(s, "提交") || strings.Contains(s, "递交") || strings.Contains(s, "申请日")):
		return "提交净资产审查申请"
	case strings.Contains(s, "预约登记") || strings.Contains(s, "预约"):
		return "预约"
	case strings.Contains(s, "正式申请") || strings.Contains(s, "正式递交"):
		return "正式申请"
	}
	return ""
}

func dateRole(s string) string {
	switch {
	case effective.MatchString(s):
		return "生效"
	case deadline.MatchString(s):
		return "截止"
	case announced.MatchString(s):
		return "公告"
	}
	return ""
}

// 事项与变动方向必须在同一个分句内相符，避免把“预约延期”移到“正式申请”上。
func eventConflict(s string, facts []string) string {
	what := event(s)
	if what == "" || (!delay.MatchString(s) && !unchanged.MatchString(s)) {
		return ""
	}
	for _, f := range facts {
		if event(f) != what {
			continue
		}
		if delay.MatchString(s) && !unchanged.MatchString(s) && unchanged.MatchString(f) ||
			unchanged.MatchString(s) && delay.MatchString(f) && !unchanged.MatchString(f) {
			return "请核实" + what + "的变动，原文与文案对是否延期的表述不一致。"
		}
	}
	return ""
}

func originalConflict(in Input) string {
	if in.Excerpt == "" {
		return ""
	}
	if in.PageType == "" {
		shared := sharedDimensions(in.Title + "。" + in.Description)
		for _, different := range differentDimension.FindAllStringSubmatch(compact(in.Excerpt), -1) {
			if slices.Contains(shared, different[1]) {
				return "原稿与类目简介对各项目的" + different[1] + "是否相同存在冲突，请核实。"
			}
		}
	}
	facts := splitFacts(in.Excerpt)
	for _, original := range splitFacts(in.Title + "。" + in.Description) {
		if issue := eventConflict(original, facts); issue != "" {
			return issue
		}
		for _, number := range figure.FindAllString(original, -1) {
			// 原稿可能还有正文摘录未覆盖的次要事项。只有相同事项下出现矛盾时判定冲突。
			kind, conflict := figureKind(number), ""
			for _, fact := range facts {
				if !figure.MatchString(fact) || dateRole(original) != dateRole(fact) || hasDifferentPlan(original, fact) {
					continue
				}
				if a, b := group.FindString(original), group.FindString(fact); a != "" && b != "" && a != b {
					continue
				}
				sameEvent := event(original) != "" && event(original) == event(fact)
				sameStage := stage.FindString(original) != "" && stage.FindString(original) == stage.FindString(fact) && group.FindString(original) == group.FindString(fact)
				sameTerm := kind == "时长" && schoolTerm(original) != "" && schoolTerm(original) == schoolTerm(fact)
				sameAge := kind == "年龄" && agePerson.FindString(original) != "" && agePerson.FindString(original) == agePerson.FindString(fact)
				if !sameTerm && (schoolTerm(original) != schoolTerm(fact) || !sameEvent && !sameStage && !sameAge) {
					continue
				}
				values := figure.FindAllString(fact, -1)
				if slices.Contains(values, number) {
					conflict = ""
					if kind == "年龄" && (ageScope(fact) != ageScope(original) || ageEvent(fact) != ageEvent(original)) {
						conflict = "年龄限制或判定时点不同"
						continue
					}
					break
				}
				if kind == "年份" {
					year := strings.TrimSuffix(number, "年")
					if slices.Contains(values, year) || slices.Contains(values, year+"年") {
						conflict = ""
						break
					}
				}
				for _, other := range values {
					if figureKind(other) == kind {
						conflict = "原稿为" + number + "，摘录为" + other
						break
					}
				}
			}
			if conflict != "" {
				scope := schoolTerm(original) + group.FindString(original) + event(original)
				if kind == "年龄" && scope == "" {
					scope = agePerson.FindString(original)
				}
				if step := stage.FindString(original); !strings.HasSuffix(scope, step) {
					scope += step
				}
				return "请核对" + scope + "的" + kind + "。" + conflict + "。"
			}
		}
	}
	return ""
}

func numberIssue(candidate, source, title, value string) string {
	// 同一行仍可能并列多列金额或时长。缺少列归属时不能任选一项拼接到别的阶段或类别。
	if candidate != source {
		kinds := 0
		for _, other := range figure.FindAllString(source, -1) {
			if figureKind(value) == figureKind(other) {
				kinds++
			}
		}
		if kinds > 1 {
			return "同一原句含多项同类数值，请保留完整原句或仅概括比较事项。"
		}
	}
	if hasDifferentPlan(candidate, source) {
		return "请核对该数值对应的移民计划，不能混用不同计划的要求。"
	}
	if schoolTerm(source) != schoolTerm(candidate) {
		return "请核对适用学年与居港时长的对应关系。"
	}
	if strings.Contains(source, "岁") && (ageScope(source) != ageScope(candidate) || ageEvent(source) != ageEvent(candidate)) {
		return "请核对年龄边界和判定时点，保留首次签发等原文条件。"
	}
	kind := figureKind(value)
	if kind == "时长" && (approvedStay.MatchString(source) != approvedStay.MatchString(candidate) || actualStay.MatchString(source) != actualStay.MatchString(candidate)) {
		return "请区分获准逗留期限和实际居住时间。"
	}
	if kind == "金额" || kind == "时长" {
		before, _, _ := strings.Cut(source, value)
		claim, _, _ := strings.Cut(candidate, value)
		if limitPrefix.FindString(before) != limitPrefix.FindString(claim) {
			return "请核对金额或期限的上下限，保留是否包含边界的条件。"
		}
	}
	if event(source) != event(candidate) || dateRole(source) != dateRole(candidate) {
		if event(source) == "提交净资产审查申请" {
			return "请将日期对应到净资产审查申请的提交时间，并保留适用起始日。"
		}
		return "日期对应的事项或时间性质与原文不符，请区分公告、生效及截止时间。"
	}
	if unchanged.MatchString(source) && !unchanged.MatchString(candidate) ||
		delay.MatchString(source) && !delay.MatchString(candidate) {
		return "请保留该日期对应事项的变动情况。"
	}
	// 旧描述可依赖原标题界定人群。含具体数字的新字段不能依靠另一字段补足限定。
	for _, mark := range group.FindAllString(source, -1) {
		if !strings.Contains(candidate, mark) && !strings.Contains(title, mark) {
			return "该组合会丢失“" + mark + "”限定，请保留适用人群。"
		}
	}
	for _, mark := range group.FindAllString(candidate, -1) {
		if !strings.Contains(source, mark) {
			return "该数值对应的适用人群与原文不符。"
		}
	}
	for _, pattern := range []*regexp.Regexp{stage, caveat} {
		for _, mark := range pattern.FindAllString(source, -1) {
			if mark == "正式申请" && event(candidate) == "正式申请" {
				continue
			}
			if !strings.Contains(candidate, mark) {
				return "该组合缺少原文中的“" + mark + "”，请核实条件、阶段和单位。"
			}
		}
		for _, mark := range pattern.FindAllString(candidate, -1) {
			if !strings.Contains(source, mark) {
				return "该数值的办理事项、条件或阶段与原文不符。"
			}
		}
	}
	return ""
}

// 只能引用本次材料里相互关联的完整事实，数值片段不能跨行或拼凑。
func citedFacts(in Input, basis []Basis) map[string][]string {
	out := map[string][]string{}
	bySegment := map[string]string{}
	for _, p := range fragments(in.Excerpt) {
		bySegment[p.ID] = p.Text
	}
	for _, b := range basis {
		if in.Excerpt != "" && b.Source != "excerpt" {
			continue
		}
		source := bySegment[b.segment]
		if in.Excerpt == "" {
			source = map[string]string{"title": in.Title, "subject": in.Subject, "description": in.Description}[b.Source]
		}
		facts := splitFacts(source)
		for _, phrase := range splitFacts(b.Quote) {
			numbers := figure.FindAllString(phrase, -1)
			if len(numbers) == 0 {
				continue
			}
			// 只有能唯一定位的原句才能给这个数值补足人群、日期及适用条件。
			matches := 0
			for _, fact := range facts {
				if strings.Contains(fact, phrase) {
					matches++
				}
			}
			if matches != 1 {
				continue
			}
			for _, fact := range facts {
				if referral.MatchString(fact) || !strings.Contains(fact, phrase) {
					continue
				}
				for _, value := range figure.FindAllString(fact, -1) {
					if slices.Contains(numbers, value) && !slices.Contains(out[value], fact) {
						out[value] = append(out[value], fact)
					}
				}
			}
		}
	}
	return out
}

func verifyFigure(candidate, title, value string, sources []string) string {
	issue := "原文依据未能证实文案中的数值、区间或单位，请核对。"
	for _, f := range sources {
		issue = numberIssue(candidate, f, title, value)
		if issue == "" {
			return ""
		}
	}
	return issue
}

func checkPair(in Input, basis []Basis, title, description string) string {
	if strings.Count(in.Title, "{site_name}") != strings.Count(title, "{site_name}") || strings.Count(title, "{site_name}") > 1 {
		return "请保留原有的站点名模板并避免重复品牌。"
	}
	material := in.Excerpt
	if material == "" {
		material = in.Subject + "。" + in.Title + "。" + in.Description
	}
	facts := splitFacts(material)
	cited := citedFacts(in, basis)
	substantive := compact(in.Subject)
	for _, f := range facts {
		if !referral.MatchString(f) {
			substantive += "。" + f
		}
	}
	all := compact(material)
	if in.PageType == "" {
		// 仅列出可比较的维度不能推出它们相同。逐项核对，避免把“流程相同”套用到申请条件。
		shared := sharedDimensions(all)
		for _, term := range sharedDimensions(title + "。" + description) {
			if !slices.Contains(shared, term) {
				return "原文未证实各项目的" + term + "相同，请保留项目间的差异。"
			}
		}
	}
	heading, summary := expandClasses(compact(title)), expandClasses(compact(description))
	if t, d := class.FindString(heading), class.FindString(summary); t != "" && d != "" && !strings.Contains(summary, t) && !strings.Contains(heading, d) {
		return "标题与描述的适用类别不一致，请核实。"
	}
	for i, field := range []string{title, description} {
		for _, candidate := range splitFacts(field) {
			if promise.MatchString(candidate) && !(warning.MatchString(candidate) && warning.MatchString(all) && strings.Contains(all, promise.FindString(candidate))) {
				return "请核实承诺、排名或获批表述，避免把警示用语写成卖点。"
			}
			for _, term := range mandatory.FindAllString(candidate, -1) {
				if !strings.Contains(all, term) {
					return "原文未证实此项统一要求，请核实适用范围。"
				}
			}
			for _, term := range expandedClaim.FindAllString(candidate, -1) {
				if !strings.Contains(all, term) {
					return "请核对权利、义务或费用的适用对象，原文未证实这项结论。"
				}
			}
			for _, term := range group.FindAllString(candidate, -1) {
				if !strings.Contains(substantive, term) {
					return "原文没有说明适用人群，请核实。"
				}
			}
			for _, word := range []string{"费用", "清单", "条件", "流程", "首次申请", "政策", "最新", "排名", "获批", "免费", "已生效", "最低", "投资金额", "服务费", "成功率", "领取身份"} {
				if strings.Contains(candidate, word) && !strings.Contains(substantive, word) {
					return "原文没有提供“" + word + "”的直接依据，请核实本页实际内容。"
				}
			}
			if issue := eventConflict(candidate, facts); issue != "" {
				return issue
			}
			fallback := ""
			if i == 1 && field == in.Description {
				fallback = heading
			}
			// 标题只指向单个计划时，不能在描述中套用其他计划的数字。
			if i == 1 && !plan.MatchString(candidate) {
				candidate = singlePlan(compact(title)) + candidate
			}
			for _, number := range figure.FindAllString(candidate, -1) {
				if issue := verifyFigure(candidate, fallback, number, cited[number]); issue != "" {
					return "请核对" + []string{"标题", "描述"}[i] + "中的" + figureKind(number) + "。" + issue
				}
			}
		}
	}
	return ""
}
