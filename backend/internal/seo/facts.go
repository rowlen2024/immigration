package seo

import (
	"regexp"
	"slices"
	"strings"
)

// 数字、范围和单位一起比对。只规范排版差异，不换算币种/期限，不拆开上下限。
var (
	figure    = regexp.MustCompile(`(?:\d{2,4}年)?\d{1,2}月\d{1,2}[日号]|\d{4}[-/.]\d{1,2}[-/.]\d{1,2}|(?:人民币|美元|港币|欧元|[$€£¥])?\d+(?:,\d{3})*(?:\.\d+)?(?:[-至]\d+(?:\.\d+)?)?(?:万|亿|千)?(?:人民币|美金|美元|欧元|港元|港币|英镑|加元|澳元|元|%|工作日|个?月|天|日|周|年|小时|人|户|个项目|个名额)?|[零一二三四五六七八九十百千万亿两]+(?:万元|美元|欧元|元|工作日|个月|周|年|天|人|户|个项目)`)
	group     = regexp.MustCompile(`(?:[甲乙丙丁戊己庚辛壬癸ABCDEF一二三四五六七八九十]类|受雇人员|自雇人员|主申请人|附属申请人|家属|配偶|子女)`)
	class     = regexp.MustCompile(`[甲乙丙丁戊己庚辛壬癸ABCDEF一二三四五六七八九十]类`)
	promise   = regexp.MustCompile(`包过|包批|保过|保证(?:获批|通过|成功|下签|批准)|百分百|100%|必过|必批|一定(?:获批|能通过|成功)|官方指定|官方授权|零风险|零门槛|门槛最低|最容易获批|成功率最高|稳拿|稳赚|无条件获批`)
	warning   = regexp.MustCompile(`警惕|谨防|骗局|不要相信|不可信|风险提示|识别|切勿相信|不保证|无法保证`)
	mandatory = regexp.MustCompile(`全部项目|所有项目|一律|统一(?:条件|要求)|均(?:须|需|要求|要)|都(?:需|要|须)|必须|强制|零要求|无需申请|不限条件|不限年龄|无门槛|所有申请人`)
	delay     = regexp.MustCompile(`延期|延后|推迟|延长|顺延`)
	unchanged = regexp.MustCompile(`仍|不变|未变|不调整|未延期|照常|保持原|维持原|按原`)
	effective = regexp.MustCompile(`生效|起实施|[日号]起|开始执行|即日起`)
	announced = regexp.MustCompile(`发布|公告|公布|通知`)
	deadline  = regexp.MustCompile(`截止|截至|最后期限`)
	caveat    = regexp.MustCompile(`(?:材料|资料)(?:齐全|齐备)后|补件时间另计|另计|另收|不含|不包括|除外|此前|已提交|无需|尚未|未公布|暂不|不适用|仅限|至少|最多|不低于|不超过|预计|最快|可能|每人|每户|每个家庭|上限|下限`)
	stage     = regexp.MustCompile(`正式申请|预约登记|初审|复审|终审|获批|批准|领取身份|续签|首次申请|投资额|投资金额|服务费|申请费|手续费|成功率|获批率`)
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

func splitFacts(text string) []string {
	var facts []string
	// 日期和它后面的条件可能用逗号隔开。仅在下个独立事项或新数值出现时切分。
	for _, sentence := range sentences(text) {
		current := ""
		for _, part := range strings.Split(compact(sentence), ",") {
			if part == "" {
				continue
			}
			if current != "" && ((figure.MatchString(current) && figure.MatchString(part)) ||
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

func event(s string) string {
	switch {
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
			conflict := false
			for _, fact := range facts {
				if !figure.MatchString(fact) || dateRole(original) != dateRole(fact) {
					continue
				}
				sameEvent := event(original) != "" && event(original) == event(fact)
				sameStage := stage.FindString(original) != "" && stage.FindString(original) == stage.FindString(fact) && group.FindString(original) == group.FindString(fact)
				if !sameEvent && !sameStage {
					continue
				}
				if slices.Contains(figure.FindAllString(fact, -1), number) {
					conflict = false
					break
				}
				conflict = true
			}
			if conflict {
				return "原稿与摘录中的同一事项出现不同数值或日期，请先核实。"
			}
		}
	}
	return ""
}

func numberIssue(candidate, source, title string) string {
	if event(source) != event(candidate) || dateRole(source) != dateRole(candidate) {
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
func citedFacts(facts []string, basis []Basis, hasExcerpt bool) map[string][]string {
	out := map[string][]string{}
	for _, b := range basis {
		if hasExcerpt && b.Source != "excerpt" {
			continue
		}
		for _, phrase := range splitFacts(b.Quote) {
			numbers := figure.FindAllString(phrase, -1)
			if len(numbers) == 0 {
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

func verifyFigure(candidate, title string, sources []string) string {
	issue := "原文依据未能证实文案中的数值、区间或单位，请核对。"
	for _, f := range sources {
		issue = numberIssue(candidate, f, title)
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
	cited := citedFacts(facts, basis, in.Excerpt != "")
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
	if t, d := class.FindString(title), class.FindString(description); t != "" && d != "" && !strings.Contains(description, t) && !strings.Contains(title, d) {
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
				fallback = compact(title)
			}
			for _, number := range figure.FindAllString(candidate, -1) {
				if issue := verifyFigure(candidate, fallback, cited[number]); issue != "" {
					return issue
				}
			}
		}
	}
	return ""
}
