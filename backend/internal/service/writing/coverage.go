//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  覆盖检查
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"mygo-immigration/backend/internal/policy"
)

type coverageUnit struct {
	ref, text, kind string
}

type coverageReview struct {
	ref, text, verdict string
	evidenceIDs        []string
	links              []claimLink
}

type coverageResult struct {
	status              string
	total, assessed     int
	missing, unverified []string
	reasons             map[string]string
}

// 从当前候选全文枚举位置，不能用提取到的事实列表代替。只读限制修改，
// 不豁免审校。章节路径也可能包含费用、条件等尚未出现在段落内的主张。
func coverageUnits(in writingBody) []coverageUnit {
	out := []coverageUnit{{
		ref:  "H1",
		text: in.title,
		kind: "title",
	}}
	for _, b := range in.blocks {
		sentences := splitWritingText(b.Text, true)
		if len(sentences) == 0 {
			out = append(out, coverageUnit{b.ID, "", b.Kind})
		}
		for n, text := range sentences {
			out = append(out, coverageUnit{fmt.Sprintf("%s.S%d", b.ID, n+1), text, b.Kind})
		}
	}
	return out
}

// 这些信号只用于拒绝把明显断言归为日常经验，不判断具体政策的真假。
// 金额、期限等保留单位，标题中的“第 1 步”等普通序号不单独触发。
var (
	coverageQuantity = regexp.MustCompile(`[¥￥$€£%]|(?:[0-9]+(?:[.,，][0-9]+)*|[零〇一二三四五六七八九十百千万亿两半]+)(?:[万亿千]|个?(?:工作日|小时|分钟|星期|周|天|月|年|岁|日|人|名|户|平方米|平米)|[港美欧加澳新日]?元|英镑|人民币|港币)|[0-9]{4}[-/.][0-9]+`)
	coverageRule     = regexp.MustCompile(`必须|只需|一律|均可|均须|无条件|仅限|强制|即[可能]|就[可能]|申请资格为|有资格|符合.{0,6}(?:资格|要求|条件)|有权|享有|获准|截止|生效|有效期为|门槛为` +
		`|(?:须|需要?|可以?|能够|应当|允许|要求).{0,12}(?:递交|提供|提交|出示|取得|缴|担保|申请|办理|续签|免|居留|随行|就业|受雇|工作|就读|入学)` +
		`|(?:申请人|配偶|家属|父母|子女|雇主|持有人).{0,10}(?:可|能[^否]|须|限于|享受)` +
		`|不得|不(?:能|可|允许|需要?|必|符合|适用|受限|失效|接受|计入|包括|等于)|禁止|无法|无(?:需|须|权|资格)|免(?:除|交|税|签)|豁免` +
		`|(?:费|薪资|时限|时长|年龄|金额|门槛|投资额|最低|最高|至少|至多|不超过).{0,12}[0-9]`)
	coveragePromise    = regexp.MustCompile(`包[过批]|必[过批]|保过|百分之?百|零风险|(?:保证|承诺|确保|一定|必然|肯定|稳拿|稳获|包办|必定)[^须。!?,;:]{0,8}(?:获批|通过|下签|成功|批准|签发|拿到|取得|续签|入学|不用)|成功率|通过率|获批率|官方(?:授权|指定)|(?:本公司|本机构|我们|团队).{0,12}(?:服务过|帮助了|成功办理|累计|唯一|独家)`)
	coverageDenial     = regexp.MustCompile(`(?:不足以|不代表|无法|不能|并不|不)(?:保证|承诺|确保)`)
	coverageDisclaimer = regexp.MustCompile(`^(?:我们|本机构|本公司)?(?:不|无法|不能|不作|不作出)(?:保证|承诺|确保)(?:一定|必然)?(?:获批|通过|下签|成功|批准|签发|续签|入学)[。!]?$`)
	coverageNumber     = regexp.MustCompile(`[0-9]`)
	guarantorSubject   = regexp.MustCompile(`保证人(通过|持|须|在|为|及|与|的|如|是|以|已|需|应|可|本人|配偶|子女|身份|资格|提交|申请|获准)`)
)

func coverageText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) || unicode.Is(unicode.Cf, r):
			return -1
		case r >= '！' && r <= '～':
			return r - '！' + '!'
		}
		return r
	}, searchFact(s))
}

// 已发布资料可单独维护条件和例外，正文采用时不能只摘其结论。
// 先验证资料自身完整性。改写由 linkedConclusion 逐项匹配原句和出处。
func coverageComplete(c policy.Check) bool {
	return c.Conditions != "" && c.Exceptions != "" &&
		(c.Conditions == "无" || strings.Contains(c.Conclusion, c.Conditions)) &&
		(c.Exceptions == "无" || strings.Contains(c.Conclusion, c.Exceptions))
}

func coverageConclusion(c policy.Check, sentence, block string) string {
	if !coverageComplete(c) {
		return ""
	}
	conclusion := strings.TrimSuffix(c.Conclusion, "。")
	if conclusion != "" && strings.TrimSuffix(sentence, "。") == conclusion {
		return sentence
	}
	// 分界逗号保留在原句与定位中。证据只对照完整事实，不能截取任意相似片段。
	if conclusion != "" && (sentence == conclusion+"，" || sentence == conclusion+",") {
		return conclusion
	}
	if conclusion != "" && strings.TrimSuffix(block, "。") == conclusion {
		return block
	}
	return ""
}

// “可行性”等名词中的“可”不是后面动作的授权。只处理规则检测用的副本。
var abstractNoun = regexp.MustCompile(`可(行|靠|读|比|持续|操作|追溯|变现|预测)性`)

// 单纯询问不自带答案。题目要求仍由 questionDiagnostics 独立检查。
var abilityQuestion = regexp.MustCompile(`^([^,;:。!?]{1,32}?)(?:就能|能|可以)([^,;:。!?]{1,32})吗\?$`)

func asksWithoutClaim(text string) bool {
	question, rest, ok := strings.Cut(text, "?")
	if !ok || rest != "" && (!adviceAction.MatchString(rest) && !writingPractice.MatchString(rest) ||
		coverageRule.MatchString(rest) || writingEligibility.MatchString(rest) || writingCondition.MatchString(rest) || writingStandard.MatchString(rest) || policySignal.MatchString(rest)) {
		return false
	}
	parts := abilityQuestion.FindStringSubmatch(question + "?")
	if parts == nil || strings.HasSuffix(parts[1], "不") || writingPremise.MatchString(text) || coverageQuantity.MatchString(text) ||
		writingCharge.MatchString(text) || writingIntake.MatchString(text) || coveragePromise.MatchString(text) {
		return false
	}
	for _, part := range parts[1:] {
		if coverageRule.MatchString(part) || writingEligibility.MatchString(part) || writingCondition.MatchString(part) {
			return false
		}
	}
	return true
}

// verified 仅含服务端已按位置、范围、时点和来源复验的证据。不能凭模型
// 自报的编号、相同数字或另一处相似的结论证明该句。整段核对可保留条件和例外。
func coverageSupported(unit coverageUnit, blockText string, ids []string, verified []policy.Check) bool {
	return coverageEvidenceIssue(unit, blockText, ids, verified) == ""
}

const unmatchedEvidenceIssue = "引用未能对应这处原文，请核对完整结论、适用对象、地区和时间。"

func coverageEvidenceIssue(unit coverageUnit, blockText string, ids []string, verified []policy.Check, links ...claimLink) string {
	if len(ids) == 0 {
		return "未提供依据编号，请为该句选择适用的已审核资料。"
	}
	seen := make(map[string]bool)
	for _, id := range ids {
		if id == "" || seen[id] {
			return "依据编号为空或重复，请核对引用。"
		}
		seen[id] = true
		found := false
		for _, c := range verified {
			if c.ID != id {
				continue
			}
			if found {
				return "同一编号对应多份资料，请先核对引用版本。"
			}
			if text := strings.TrimRight(coverageText(c.Conclusion), "。.!"); text != "" && coveragePromise.FindString(text) == text && !strings.HasPrefix(text, "保证人") {
				return "经营承诺不能作为政策凭据。"
			}
			if c.Version == 0 || len(c.Sources) == 0 || slices.ContainsFunc(c.Sources, func(src policy.Source) bool { return strings.TrimSpace(src.Quote) == "" }) {
				return "引用缺少有效版本或来源原文，请补全资料后核对。"
			}
			if !coverageComplete(c) {
				return "资料结论未覆盖适用条件和例外，请先补齐资料。"
			}
			if claim, issue := linkedConclusion(c, unit.text, blockText, links); issue != "" {
				return issue
			} else if claim == "" {
				return "原句或所在段落与已核结论不一致，请对照完整结论核对数值、条件和例外。"
			}
			found = true
		}
		if !found {
			return unmatchedEvidenceIssue
		}
	}
	return ""
}

func checkWritingCoverage(in writingBody, reviews []coverageReview, verified map[string][]policy.Check) coverageResult {
	units := coverageUnits(in)
	out := coverageResult{total: len(units), status: "no_policy", reasons: make(map[string]string)}
	if len(in.blocks) == 0 {
		out.missing = append(out.missing, "body")
	}
	blocks := make(map[string]string, len(in.blocks))
	for _, b := range in.blocks {
		if _, exists := blocks[b.ID]; exists || strings.TrimSpace(b.ID) == "" {
			out.missing = appendDistinct(out.missing, "body")
		}
		blocks[b.ID] = strings.TrimSpace(b.Text)
	}
	byRef := make(map[string]coverageReview, len(reviews))
	for _, r := range reviews {
		if _, exists := byRef[r.ref]; exists {
			byRef[r.ref] = coverageReview{}
			out.missing = appendDistinct(out.missing, r.ref)
			continue
		}
		byRef[r.ref] = r
	}
	for _, u := range units {
		r, ok := byRef[u.ref]
		delete(byRef, u.ref)
		if !ok || r.text != u.text || strings.TrimSpace(u.text) == "" || u.kind == "" {
			out.missing = appendDistinct(out.missing, u.ref)
			continue
		}
		var reason string
		switch r.verdict {
		case "context":
			if len(r.evidenceIDs) > 0 {
				reason = "普通说明附带了未核实的引用，请按事实断言重新核验。"
			} else {
				reason = requiresPolicyCheck(u)
			}
		case "supported":
			var blockText string
			if block, _, ok := strings.Cut(u.ref, ".S"); ok {
				blockText = blocks[block]
			}
			reason = coverageEvidenceIssue(u, blockText, r.evidenceIDs, verified[u.ref], r.links...)
			if reason == "" {
				out.status = "supported"
			}
		case "unverified", "conflict", "missing_condition":
			// 保留审核员给出的具体理由，不能用规则推断覆盖主动报出的问题。
			out.unverified = append(out.unverified, u.ref)
		default:
			out.missing = appendDistinct(out.missing, u.ref)
			continue
		}
		if reason != "" {
			out.unverified = append(out.unverified, u.ref)
			out.reasons[u.ref] = reason
		}
		out.assessed++
	}
	for _, r := range reviews {
		if _, unknown := byRef[r.ref]; unknown {
			out.missing = appendDistinct(out.missing, r.ref)
		}
	}
	if len(out.missing) > 0 {
		out.status = "incomplete"
	} else if len(out.unverified) > 0 {
		out.status = "missing_evidence"
	}
	return out
}

// appendDistinct 按首次出现的顺序收集不重复的值。
func appendDistinct(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

// factSpellings 列出政策覆盖核查需要识别的计划别名与繁体写法。
var factSpellings = strings.NewReplacer(
	"高端人才通行證計劃", "高才通", "高端人才通行证计划", "高才通", "输入内地人才计划", "专才", "輸入內地人才計劃", "专才",
	"优秀人才入境计划", "优才", "優秀人才入境計劃", "优才", "新资本投资者入境计划", "新CIES", "新資本投資者入境計劃", "新CIES",
	"居於", "居于", "離港", "离港", "通常居於", "通常居住", "入學", "入学", "就讀", "就读", "讀書", "读书",
	"學年", "学年", "學位", "学位", "僱傭", "雇佣", "轉職", "转职", "申請", "申请", "認可", "认可",
	"內地", "内地", "保證人", "保证人", "簽證", "签证", "帳戶", "账户",
	"淨資產", "净资产", "審查", "审查", "僱員", "雇员", "間斷", "间断", "約滿", "约满", "合約", "合约",
)

// searchFact 为正文覆盖核查生成检索文本，原文保持不变。
func searchFact(text string) string {
	return strings.ToUpper(factSpellings.Replace(policy.SearchText(text)))
}
