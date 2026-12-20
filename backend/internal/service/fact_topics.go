package service

import (
	"regexp"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/policy"
)

// These are search terms for reviewed scopes, never eligibility, fees or
// time limits. One predicate can add several independent, bounded lookups.
func programNames(text string) []string {
	var names []string
	for _, p := range []struct {
		name    string
		aliases []string
	}{
		{"专才", []string{"专才", "ASMTP"}},
		{"优才", []string{"优才", "QMAS"}},
		{"高才通", []string{"高才通", "TTPS", "高才续签"}},
		{"新CIES", []string{"新CIES"}},
		{"进修", []string{"进修", "学生签证", "以就读身份", "来港就读", "在港就读人士", "就读人士", "留学签证"}},
	} {
		for _, alias := range p.aliases {
			if policy.ContainsTerm(text, alias) {
				names = append(names, p.name)
				break
			}
		}
	}
	return names
}

func hkScope(program, topic, subject string) policy.Scope {
	return policy.Scope{Jurisdiction: "香港", Program: program, Topic: topic, SubjectType: subject, EventType: "当前"}
}

var (
	elapsedLeave = regexp.MustCompile(`(?:离港|空档)[^。；，]{0,10}[0-9一二三四五六七八九十两]+(?:个?月|天|日)`)
	classB       = regexp.MustCompile(`(?:^|[^A-Z])B类`)
	classC       = regexp.MustCompile(`(?:^|[^A-Z])C类`)
	academicYear = regexp.MustCompile(`20\d\d[/\-–](?:20)?\d\d`)
)

var sponsorStudyTerms = strings.NewReplacer("以就读身份", "", "获准来港就读", "", "来港就读人士", "", "就读人士", "")

func familyIntents(s, context string, programs []string, add func(policy.Scope)) {
	broad := s + " " + context
	child := mentions(s, "孩子", "子女", "小孩", "儿童")
	dependant := mentions(s, "受养人", "家属", "配偶", "伴侣", "受养子女")
	family := dependant || child
	parent := mentions(s, "父母", "双亲", "父亲", "母亲", "公婆", "岳父母")
	hk := len(programs) > 0 || mentions(broad, "香港", "来港", "在港", "赴港", "港居", "离港", "入境处", "受养人", "JUPAS", "教资会")
	if !hk {
		return
	}
	study := slices.Contains(programs, "进修")
	talent := slices.ContainsFunc(programs, func(p string) bool { return p == "专才" || p == "优才" || p == "高才通" || p == "新CIES" }) || mentions(s, "人才计划", "人才家长")
	if !study && !talent && mentions(context, "人才计划", "人才家长") {
		talent = true
	}
	if parent && mentions(s, "单程证", "投靠", "向内地", "内地定居", "在内地无子女", "无其他子女") {
		add(policy.Scope{Jurisdiction: "内地", Program: "单程证", Topic: "父母投靠", SubjectType: "父母", EventType: "当前"})
	}
	if parent && mentions(s, "受养", "保证人", "作为家属", "永居", "永久", "逗留期限", "满60", "满六十") {
		add(hkScope("受养人", "父母", "父母"))
	}
	if talent && !study && (parent && mentions(s, "随行", "携同", "带父母", "不能", "无法", "担保") || family && mentions(s, "随行", "携同", "可带同", "可担保", "可携带", "受养人范围", "18岁以下")) {
		add(hkScope("人才计划", "随行", "父母"))
	}
	if study && !talent && family && mentions(s, "随行", "申请携同", "18岁以下", "18岁就", "受养人身份一起", "自动获得") {
		add(hkScope("进修", "随行", "配偶"))
	}
	if study != talent && dependant && mentions(s, "工作", "受雇", "就业", "雇佣") && !mentions(s, "工作经验", "工作机会", "换工作", "工作或业务", "雇主", "获准来港就业", "保证人就业") {
		program := "人才计划"
		if study {
			program = "进修"
		}
		add(hkScope(program, "就业", "受养人"))
	}
	// A sponsor's student status only identifies the programme. A separate
	// statement about the dependant's schooling still needs its own evidence.
	schooling := sponsorStudyTerms.Replace(s)
	if study && !talent && family && mentions(schooling, "读书", "就读", "上学", "入读") && !mentions(s, "就业或就读", "随行", "携同", "一个人读书") {
		add(hkScope("进修", "就读", "受养人"))
	}
	if child && mentions(s, "官立", "资助学校", "中小学", "中学", "小学", "学校学位", "在港读书", "在港就读") &&
		mentions(broad, "受养", "保证人", "人才家长") && !mentions(s, "大学", "本科", "研究生") {
		add(hkScope("受养人", "中小学入学", "子女"))
	}
	linked := slices.Contains(programs, "优才") || slices.Contains(programs, "高才通")
	if (study && !talent || linked && !study) && family && !parent && mentions(s, "挂钩", "同步续签", "逗留期限", "延长逗留", "逐年申请", "有效期跟", "保证人的签证状态") {
		program := "人才计划"
		if study {
			program = "进修"
		}
		add(hkScope(program, "逗留期限", "受养人"))
	}
	if talent && !study && family && mentions(s, "失效", "续签失败", "未获批准", "不获批", "不再申请延期", "保证人的签证状态") {
		add(hkScope("人才计划", "保证人签证失效", "子女"))
	}
	if mentions(s, "暂时离港", "暂离香港", "中断七年", "居港记录清零") ||
		mentions(s, "通常居住", "通常居于") && mentions(s, "离港", "暂离", "不在港", "中断", "打断", "断档", "清零", "理由", "次数", "连续", "住所", "工作地点", "计算") ||
		elapsedLeave.MatchString(s) && !mentions(broad, "资助学额", "JUPAS", "大学学额") {
		add(hkScope("通常居住", "暂时离港", "申请人"))
	}
	subsidy := mentions(broad, "JUPAS", "资助学额", "资助大学", "居港规定", "居港门槛", "居港要求", "首签年龄", "教资会", "本地生", "受养人子女学费")
	if subsidy {
		if mentions(s, "首次获", "首次签", "首签", "未满18", "未满十八", "过渡期", "过渡学年") {
			add(hkScope("受养人", "资助学额", "子女"))
		}
		if mentions(s, "居港", "在港居住", "居住于香港", "在港就读证明", "就学证明") && mentions(s, "开课", "年内", "满一年", "一年内", "年起", "就学证明", "证明期", "考察期") {
			add(hkScope("受养人", "居港", "子女"))
		}
		if mentions(s, "离港天数", "同日往返", "当日往返", "离境日", "返港日", "出入境记录", "跨日离港", "往返深港") || elapsedLeave.MatchString(s) {
			add(hkScope("受养人", "离港", "子女"))
		}
		if mentions(s, "收费", "缴费", "报读", "学费") && mentions(s, "不符合", "不满足", "未满足", "不获资助", "未达", "不达标") {
			add(hkScope("受养人", "学费", "子女"))
		}
	}
	if mentions(s, "浸大", "浸会大学", "HKBU") && mentions(s, "本科", "学士") && mentions(s, "学费", "年费", "收费", "港元") {
		// The cycle is part of the reviewed topic. A generic fee statement
		// must not inherit a different university's or cohort's year.
		years := academicYear.FindAllString(s, -1)
		if len(years) == 1 {
			year := strings.NewReplacer("–", "/", "-", "/").Replace(years[0])
			if len(year) == 9 {
				year = year[:5] + year[7:]
			}
			add(hkScope("浸大", year+"本科收费", "学生"))
		}
	}
}

func visaIntents(program, s string) []policy.Scope {
	var scopes []policy.Scope
	add := func(topic string) { scopes = append(scopes, hkScope(program, topic, "申请人")) }
	renewal := mentions(s, "续签", "延期逗留", "首次延期", "进一步延期", "续期", "延长逗留")
	transfer := policy.ChangeJob(s) || mentions(s, "新雇主", "转换雇主", "转换工作", "更换雇主", "换公司", "离职", "辞职", "转任", "入职新公司", "获准转职")
	dependant := mentions(s, "受养人", "受养子女", "配偶", "子女", "家属")
	switch program {
	case "专才":
		if strings.HasSuffix(s, "？") && mentions(s, "分别", "清单") && !mentions(s, "须", "必须", "保证", "获准", "日内", "天内", "个月") {
			break
		}
		if transfer && !dependant {
			scopes = append(scopes, hkScope(program, "换工作", "雇主"))
			if mentions(s, "文件", "豁免", "简化", "免交", "便利措施", "免提交", "免除", "免递交") {
				scopes = append(scopes, hkScope(program, "文件豁免", "雇主"))
			}
		}
		if mentions(s, "电子签证", "赴港签注", "港澳通行证") && !transfer && !mentions(s, "开户", "备份", "顶尖", "收入达标") {
			scopes = append(scopes, hkScope(program, "电子签证", "内地居民"))
		}
		if mentions(s, "登记香港身份证", "首次登记", "办理身份证", "身份证登记", "申请身份证", "申领身份证") {
			add("身份证")
		}
		if mentions(s, "银行开户", "银行的开户", "开户要求", "开户资料") {
			add("银行开户")
		}
		if mentions(s, "强积金") && mentions(s, "豁免", "缴纳", "供款") {
			add("强积金")
		}
		if mentions(s, "顶尖人才", "顶尖专业人士") && mentions(s, "年薪", "薪俸税", "评税", "收入", "入息") {
			add("顶尖人才")
		}
		if !transfer && !dependant && mentions(s, "确实有", "真实职位", "真实香港工作", "工作机会", "职位空缺", "确定聘用", "薪酬福利", "技术资历", "香港所需技能", "申请资格", "学士学位", "本地招聘", "学历和专业") {
			add("聘用")
		}
		if renewal && !dependant && mentions(s, "合约", "雇佣条件", "年期", "逗留期限", "获批期限") {
			add("续签")
		}
		if renewal && mentions(s, "证明信", "现时雇主", "申请文件") {
			add("证明信")
		}
	case "高才通":
		if dependant {
			break
		}
		if mentions(s, "全年收入", "全年合资格收入", "年收入", "收入来源", "上一年收入", "入息") {
			add("全年收入")
		}
		if classB.MatchString(s) && mentions(s, "大学", "学位", "工作经验", "年内") {
			add("B类")
		}
		if classC.MatchString(s) && mentions(s, "大学", "学位", "工作经验", "配额", "毕业") {
			add("C类")
		}
		if transfer {
			add("换工作")
		}
		if !renewal && mentions(s, "雇主", "先找工作", "先有工作", "再寻找工作", "先赴港", "先来港", "先获准来港", "已获聘", "聘用关系") {
			add("雇主")
		}
		if renewal && mentions(s, "受聘", "受雇", "业务", "创业", "在港工作", "聘用", "关联要求") {
			add("续签")
		}
		if renewal && mentions(s, "期限", "年期", "合约", "三年", "3年", "两年", "2年") && !mentions(s, "顶尖", "未来", "提前准备") {
			add("续签期限")
		}
		if renewal && mentions(s, "强积金", "雇佣合同", "薪金证明", "税单") {
			add("强积金")
		}
		if mentions(s, "首次逗留", "初次逗留", "首次入境", "首签") && mentions(s, "年", "个月", "期限") {
			add("首次逗留")
		}
		if mentions(s, "顶尖人才", "顶尖专业人士") && mentions(s, "延期", "续签", "六年", "6年", "年薪", "评税") {
			add("顶尖人才")
		}
	case "优才":
		if dependant {
			break
		}
		if mentions(s, "成就计分制") {
			add("成就计分制")
			break
		}
		if mentions(s, "雇主", "事先获聘", "预先聘用") {
			add("雇主")
		}
		if mentions(s, "评核准则", "评审准则", "项准则") {
			p := hkScope(program, "评核准则", "申请人")
			p.EventType = "申请提交"
			scopes = append(scopes, p)
		}
		if mentions(s, "首次逗留", "首次入境", "首个逗留", "首次续签", "首次延期", "定居步骤") || renewal && mentions(s, "定居", "贡献", "通常居住") && !mentions(s, "再续", "进一步") {
			add("续签")
		}
		if renewal && mentions(s, "贡献", "已定居", "再续", "进一步") {
			add("进一步延期")
		}
		if mentions(s, "3+2", "3 + 2", "首续三年", "再续两年", "首续3年") || renewal && mentions(s, "延期年限", "续签期限", "每次期限") {
			add("续签期限")
		}
		if mentions(s, "顶尖人才", "顶尖专业人士") {
			add("顶尖人才")
		}
	case "新CIES":
		if mentions(s, "指定账户", "账户交易", "跨账户", "先买后转", "转仓") || mentions(s, "提交净资产", "递交净资产") && mentions(s, "日或", "日起", "日以后") {
			p := hkScope(program, "指定账户", "申请人")
			p.EventType = "净资产审查申请提交"
			scopes = append(scopes, p)
		}
		if mentions(s, "净资产") && mentions(s, "实益拥有", "连续持有", "净资产持有", "持有期") {
			add("净资产")
		}
		if mentions(s, "投资组合", "获许资产", "合资格投资", "获许投资资产") {
			add("投资组合")
		}
		if mentions(s, "住宅", "房地产") && mentions(s, "上限", "成交价", "房产门槛") {
			p := hkScope(program, "住宅", "投资者")
			p.EventType = "房地产购入完成"
			scopes = append(scopes, p)
		}
		if mentions(s, "原则上批准", "正式批准") {
			add("原则上批准")
		}
		if renewal && mentions(s, "投资管理", "投资规定") {
			scopes = append(scopes, hkScope(program, "续签", "投资者"))
		}
	}
	return scopes
}

func isEB5(s string) bool { return policy.ContainsTerm(s, "EB-5") || policy.ContainsTerm(s, "EB5") }

func eb5Intents(s string, add func(policy.Scope)) {
	scope := func(topic, event string) {
		add(policy.Scope{Jurisdiction: "美国", Program: "EB-5", Topic: topic, SubjectType: "子女", EventType: event})
	}
	if mentions(s, "CSPA", "锁龄", "超龄", "待审时间") && mentions(s, "岁", "年龄", "可用", "未婚", "排期", "公式") {
		scope("CSPA", "当前")
	}
	adjustment := mentions(s, "I-485", "I485", "调整身份", "转换身份", "递转换", "转换申请")
	consular := mentions(s, "领事", "NVC", "DS-260", "DS260", "境外移民签证")
	if adjustment {
		if mentions(s, "倒退", "倒档", "倒排") {
			scope("调整身份排期倒退", "调整身份递交")
		} else {
			scope("调整身份", "调整身份递交")
		}
		if mentions(s, "一年", "1年", "12个月", "十二个月", "及时行动") {
			scope("一年内", "当前")
		}
	}
	if consular {
		if mentions(s, "倒退", "倒档", "倒排") {
			scope("领事排期倒退", "当前")
		} else {
			scope("领事程序", "当前")
		}
	}
	if mentions(s, "中国大陆出生", "中国内地出生", "中国出生") && mentions(s, "签证公告", "表A", "表 A", "预留") {
		add(policy.Scope{Jurisdiction: "美国", Program: "EB-5", Topic: "表A", SubjectType: "中国大陆出生", EventType: "签证公告月份"})
	}
}
