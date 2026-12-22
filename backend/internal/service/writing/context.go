//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  上下文审核
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"regexp"
	"strings"

	"mygo-immigration/backend/internal/seo"
)

// 仅排版模型生成的中文小标题，不改变对用户输入或真实字段值的敏感检查。
// 只接受带主题的长问句或完整操作说明。数字、账号标识、短值仍由原有规则阻断。
var (
	proseLabel       = regexp.MustCompile(`^([\p{Han}、]{2,36}(?:账户|账号|地址|联系方式))[：:]([\p{Han}]{8,80})([？?。！!，,、]|$)`)
	proseQuestion    = regexp.MustCompile(`^(?:如何|为什么|怎么|哪些|什么|能否|是否|何时|怎样)|(?:如何|为什么|怎么|哪些|什么|能否|是否|何时|怎样).*(?:开户|开立|使用|办理|申请|核对|区分|准备|选择|管理|整理)`)
	proseInstruction = regexp.MustCompile(`^(?:建议|请先|可以先|先将|分别|逐一|按照?|根据|对照|把).{1,30}(?:核对|整理|列出|归类|区分|记录|收集|检查|比较|标记|计算|排序)`)
	proseValue       = regexp.MustCompile(`(?:先生|女士|实名|[市县镇村路街巷弄楼座室号]|名称|户名|本人|账号|号码|密码|住址|收款人|联系人|[零〇一二三四五六七八九十]{3})`)
)

func writingProseTitle(s string) string {
	m := proseLabel.FindStringSubmatch(s)
	if m == nil || proseValue.MatchString(m[2]) {
		return s
	}
	question := (m[3] == "？" || m[3] == "?") && proseQuestion.MatchString(m[2])
	if !question && !proseInstruction.MatchString(m[2]) {
		return s
	}
	return m[1] + "，" + m[2] + m[3] + s[len(m[0]):]
}

var (
	// 经验与算例的例外只覆盖明确的表达方式。监管条件、法定数字、保证和真实事件
	// 即使前置了“建议”或“假设”，仍须有证据。表格数值另行强制检查。
	policySignal = regexp.MustCompile(`政策|法规|政府|官方|主管|法定|法律|签证|申请|审批|批准|获批|资格|续签|入境|出境|居留|就业|受雇|就读|入学|税|缴|许可|递交|举证|证明材料|担保|费用标准|门槛|截止|实施|生效|公告|上限|下限|义务|法例|享受|豁免|免除|一律|必须|应当|禁止|强制|不得|有权|仅限|合规|允许|最低|最高|至少|规定|要求|受理|需提交|须提交|承诺|限制|回报|利率|法律效力`)
	hypothetical = regexp.MustCompile(`^(?:举例[：:]?|例如[，,：:]?|仅作演示[，,：:]?)?(?:假设|假如|设想|仅为示例|演算示例|虚构示例)`)
	advice       = regexp.MustCompile(`^(?:建议|不妨|可以先|你可以|可先|可将|可以把|请先|尽量|试着)`)
	adviceAction = regexp.MustCompile(`整理|记录|列出|对比|核对|自查|比较|归档|标记|区分|练习|模拟|汇总|梳理|分类|讨论|复盘|规划|拆解|罗列`)
)

func writingIllustration(raw string) bool {
	s := strings.TrimSuffix(strings.TrimSpace(raw), "。")
	normalized := coverageText(s)
	if policySignal.MatchString(normalized) || coveragePromise.MatchString(normalized) {
		return false
	}
	if hypothetical.MatchString(s) && !coverageRule.MatchString(normalized) {
		return true
	}
	return advice.MatchString(s) && adviceAction.MatchString(s) && !coverageQuantity.MatchString(normalized) && !strings.ContainsAny(s, "；;。！？!?，,")
}

const promiseIssue = "含结果保证、成功率或机构背书，请去掉承诺并核实可披露的事实。"

// 必须结合谓语判断。单独出现“不能”“可以”“无法”不能推出法定义务，
// 但明确的权利、限制、政策变化和收费，即便被标为 context 也要核验。
var (
	writingIntake      = regexp.MustCompile(`(?:已|将|宣布|决定|正式|全面|即日|起)(?:经|于.{1,10})?(?:全面|暂时|正式)?(?:取消|暂停|停止|开放|恢复|调整|实施|生效|废止|延长|收紧|放宽|开始受理|接受申请)|(?:申请|受理|审批|通道|政策|签证|名额).{0,8}(?:暂停|停办|关闭|已满|已开放|已取消|将取消|已恢复|失效)`)
	writingEligibility = regexp.MustCompile(`(?:自动|直接|即|就|可|能|不能|不得|无法|无需|不必|无须|免于|只|仅|需要|需)(?:以|够|以直接|自动|一并|直接|另行|随时|单独|一同|共同|随同|立即)?(?:获批|享有|豁免|递交|提交|申请|移民|入境|入籍|居留|工作许可|受雇|随行|续签|就业|就读|入学|纳税|登记|办理|接收|受理|获准|缴纳)` +
		`|(?:计入|折算为|抵扣|纳入).{0,10}(?:年限|居住|期限|积分|学分|资格|收入|资产|投资额|配额)` +
		`|(?:只|仅)(?:限|接受|允许|认定|适用于|面向)|自动(?:取得|转为|获得).{0,10}(?:身份|国籍|居民|许可|权利)|(?:是|为|属于|构成)[^,;。!?]{0,12}(?:前提|必要条件|必备材料|硬性要求|法定条件)` +
		`|(?:申请人|配偶|家属|子女|持证人|持有人).{0,8}(?:享受|允许|有权|可直接|可自由|可合法)` +
		`|强制|不得|一律|必须|均须|无条件|有资格|有权|享有|获准|生效|截止|禁止|豁免|免签|免税|免交|免收|无需|无须|不必|不计入`)
	writingCondition = regexp.MustCompile(`(?:申请|受理|办理|递交|所需|必备)(?:的)?(?:材料|文件|资料)(?:包括|有|含|为)|(?:费|税|押金).{0,6}(?:全免|减免|免缴|按.{0,6}收取)` +
		`|(?:许可|资格|权利|期限|有效期|年限|居住期).{0,18}(?:起算|开始计算|届满|自动|延续|延长|终止|取消|丧失)` +
		`|(?:须|应当|允许|准予|自动|禁止|严禁|不得|无权|有权|有资格)[^,;。!?]{0,9}(?:递交|提交|出示|入学|受雇|居留|随行|就业|申请|续签|就读|出境|入境|获批|签发|缴纳|取得许可|获得许可|工作许可|居留权)` +
		`|(?:可以|可|能够|能|准予|允许|不得|不能|无法)(?:合法|在[^,;。!?]{1,8}|直接|自由|随时|开始|继续|全职|兼职|正式|重新|随即|立即){0,2}工作(?:[。!,;?]|$)`)
	writingCharge = regexp.MustCompile(`(?:USD|EUR|GBP|JPY|CNY|HKD|AUD|CAD|RMB|SGD|NZD|AED|CHF)[0-9]|[0-9](?:USD|EUR|GBP|JPY|CNY|HKD|AUD|CAD|RMB|SGD|NZD|AED|CHF)` +
		`|(?:费|另收|收费|缴纳|缴付|补贴|最低|至少|至多|上限|门槛).{0,8}[零〇一二三四五六七八九十百千万亿两半0-9]+(?:[.,][0-9]+)?(?:镑|圆|币|元|円|成|折|分|倍|次|项|份|万|亿|千|百)`)
	writingDirective = regexp.MustCompile(`须|缴|交|免|强制|应当|只需|即可|就能|允许|受限|失效|适用|时限|时长|领取|提供|取得|工作|出示|担保|权|合格|资格|符合|录取|就读|就学|享受|包括|计入`)
	writingRegulated = regexp.MustCompile(`法规|政策|法定|批准|获批|审批|申请|签证|续签|资格|移民|许可|递交|受理|雇主|受养|居留|入境|出境|入学|担保|纳税|征收|准入|缴纳|生效|费率|门槛|配额|补贴|官方|主管机关|材料清单|证明文件|提交|受雇|就业|随行|监护|转学|有效期|居住期|工作权|工作许可|转签|拿证|开户|注册|权利|义务|合规`)
	writingQuestion  = regexp.MustCompile(`^([^,;:。!?]{0,28}?)(?:是否|能否|可否|有没有|需不需要|要不要|能不能|可不可以)([^,;:。!?]+)\?$`)
	writingPremise   = regexp.MustCompile(`知道|听说|了解|注意到|记得|意识到|忘记|既然|因为|所以|意味着|代表|前提|原因|为什么`)
	writingDuration  = regexp.MustCompile(`(?:[0-9]+|[零〇一二三四五六七八九十两半]+)(?:个?(?:工作日|小时|分钟|星期|周|天|月|日)|名|人)`)
	writingStandard  = regexp.MustCompile(`名额|限额|招生|招收|审理|审核|批复|发放|发证|承诺|门槛|期限|上限|下限|最[低高多少长短]|至少|至多|不超过|规定|收取|收费|缴费|受理|时限|内(?:完成|办妥|生效)|届满|期满|实际|统计|平均|通常|一般|须在|只需`)
	writingPractice  = regexp.MustCompile(`核对|梳理|记录|整理|练习|列出|分开|准备|比较|观察|还原|计划用|计划花|预估|估算|安排|预算|预留|核算|对照|盘点|复盘|讨论|模拟|分清|展示|解释|推断|说明|判断|得出|看出|等同|代表|意味着|确认|看作|当成|代替|替代|区分|建议|例如|假设|如果|比如|示例|不妨|可以先|尽量|先把|先将`)
)

// 操作建议中的相对时间只在有明确的个人安排或换算动作时豁免。
// 专业时限、承诺、价格、真实事件和法定表述不能靠“建议”“假设”消除。
var (
	scheduleAction    = regexp.MustCompile(`预留|估算|预估|换算|试算|计算|记账|列出|记录|练习|复盘|花费|模拟|整理|规划|安排|预算|开支|支出|乘以|除以|折合|相加|相减`)
	scheduleCue       = regexp.MustCompile(`建议|可以先|不妨|先把|如果|假设|举例|例如|比如|示例|若|计划[用花]|自己|个人|日常|家庭|每[天周月]|按|分别|预留|估算|换算|试算|预算`)
	scheduleException = regexp.MustCompile(`[0-9]{4}[-/.年]|发布|公告|根据|收费|上调|下调|上涨|下降|截至|承诺|保证|权威|报价|受聘|税|缴|工资标准|预审|字据|居住|停留|有效|雇佣|到期|届满|限于|不得|不低于|不高于`)
)

// 有其他未核断言时，仅凭这一句的代词或否定词很难区分前文规则与建议。
// 明确的编辑、整理和推理动作可以独立理解。监管语境和带数值的限制仍须核对。
func writingStandalonePractice(text string) bool {
	return writingPractice.MatchString(text) && !policySignal.MatchString(text) &&
		!writingRegulated.MatchString(text) && !writingStandard.MatchString(text) &&
		!coverageQuantity.MatchString(text) && !writingDirective.MatchString(text)
}

func writingContextIssue(u coverageUnit, text string) string {
	if u.kind == "table_row" && coverageNumber.MatchString(text) {
		return "表格含数值，请按表头核对数值、单位及适用条件。"
	}
	if coverageDisclaimer.MatchString(text) {
		return ""
	}
	quantity := coverageQuantity.MatchString(text) || writingCharge.MatchString(text)
	// 只排除纯提问。数值前提、引用中的保证及复句中的断言仍单独审。
	if writingIntake.MatchString(text) {
		return "涉及受理状态或规则变化，请核对正式通知、执行日期及适用范围。"
	}
	if !quantity {
		if parts := writingQuestion.FindStringSubmatch(text); parts != nil && !writingPremise.MatchString(text) &&
			!writingEligibility.MatchString(parts[1]) && !coverageRule.MatchString(parts[1]) && !writingCondition.MatchString(parts[1]) {
			return ""
		}
	}
	if writingEligibility.MatchString(text) || writingCondition.MatchString(text) {
		return "涉及资格、权利或强制条件，请核对适用对象、前提及例外。"
	}
	if quantity {
		if corrected, ok := seo.WritingCalculation(u.text); ok && corrected == u.text {
			return ""
		}
		// 明确的日常计划或演算中，人数和日程不是法定期限。费用、日期、
		// 统计口径、审批标准和同句混入的其他数值仍按原强度核验。
		planning := scheduleAction.MatchString(text) && scheduleCue.MatchString(text) &&
			!scheduleException.MatchString(text) && !writingStandard.MatchString(text) &&
			!writingRegulated.MatchString(text) && !writingCharge.MatchString(text) &&
			writingDuration.MatchString(text) && !coverageQuantity.MatchString(writingDuration.ReplaceAllString(text, " "))
		if !planning && (writingStandard.MatchString(text) || !writingIllustration(u.text)) {
			return "涉及数值或时限，请核对来源、单位和起算条件，演算需明确标为假设。"
		}
	}
	if coverageRule.MatchString(text) && !writingIllustration(u.text) {
		// 泛用否定和能力词只在同一分句指向规则或办理行为时才升级。
		for _, clause := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(",;:。!?", r) }) {
			if coverageRule.MatchString(clause) && (writingRegulated.MatchString(clause) || !writingPractice.MatchString(clause) && writingDirective.MatchString(clause)) {
				return "原句可能在陈述适用规则，请核对其条件和依据，区分实务建议与硬性要求。"
			}
		}
	}
	return ""
}
