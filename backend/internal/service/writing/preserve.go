//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  原始底稿保留检查
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

var (
	// 区分给读者的核对建议与写给编辑的核稿说明。
	writingEditorial = regexp.MustCompile(`待核稿|待核项|待补证|核稿(?:说明|意见|提示)|(?:编辑|审校|复审|审核)(?:注|备注|意见|提示|时请)` +
		`|(?:原稿|原文|本稿|正文|该段|本段|这句话|该断言).{0,12}(?:不宜|不应|暂不|不能写|改写|删去|未核实|待核|需核|缺少|保留原)` +
		`|(?:缺少|缺乏|未提供|暂无|没有|找不到)(?:可用|适用|有效|可靠|充分|对应|已审核|的)*(?:政策)?(?:证据|依据)` +
		`|(?:证据|依据)(?:不足|缺失|待补)|无法(?:据此)?核实|(?:需|请|待)(?:编辑|人工)核(?:实|对|查)|(?:^|[(【])待核(?:实|对)?(?:[)】。]|$)`)
	writingPromotion = regexp.MustCompile(`(?:100%|百分百|百分之百)(?:获批|成功|通过|下签)|联系(?:我们|本机构)|添加微信|扫码咨询|立即咨询|免费评估`)
	writingOpen      = regexp.MustCompile(`[?]|是否|能否|可否|能不能|需不需要|有没有|哪些|何时|如何|多少|什么|待(?:查|确认|核实|核对)|(?:先|请|建议|需要?|须|应|可|再|另行)(?:向.{1,12})?(?:核实|确认|咨询|核对|查阅|查证|查询|查看)|以.{1,18}为准|视.{0,10}而定|因.{1,10}而异|具体情况具体分析|取决于具体情况`)
	writingAnswer    = regexp.MustCompile(`可以|允许|仅能|只能|须先|须在|才可|方可|应当|并非|属于|不予|限于|除外|取决于|条件是|答案是|^(?:是|不是|能|不能|需要|不需要)(?:[。!,]|$)`)
	// coverageQuantity 的货币符号和百分号本身不区分数值。
	writingAmount    = regexp.MustCompile(`[¥$€£][0-9]+(?:\.[0-9]+)?|[0-9]+(?:\.[0-9]+)?(?:%|倍|次|份|项|分)`)
	writingThousands = regexp.MustCompile(`[0-9]+(?:,[0-9]{3})+`)
)

// writingPairs 保存审校分句所需的成对引号和括号。
var writingPairs = map[rune]rune{
	'“': '”',
	'‘': '’',
	'（': '）',
	'(': ')',
	'「': '」',
	'『': '』',
	'"': '"',
}

// 编辑回填和长段分批仍以完整句子为单位。
func writingSentences(text string) []string {
	return splitWritingText(text, false)
}

// 编辑批次保持原句。审核时可把已完整的年龄、金额或年限条件和下一项独立要求拆开。
var opinionStart = regexp.MustCompile(`^\s*(?:因此|所以|由此|基于此|因而)?(?:我们|我|笔者|个人)(?:认为|觉得|建议|倾向于|更看好|预计|看来)`)

var numericThreshold = regexp.MustCompile(`(?:年满|须满|至少|不低于|不少于|不得超过|不超过|最低|上限|下限|门槛为|≥|≤)[0-9.,]+(?:万|亿)?(?:周岁|岁|港元|港币|美元|欧元|年|个月|天|%)$`)
var separateRequirement = regexp.MustCompile(`^\s*(?:无犯罪|无不良|另须|另需|还须|还需|同时须|且须|并须|不得|无配额|配偶须|子女须|雇主须|须提交|申请人另|须具备)`)

func splitWritingText(text string, review bool) []string {
	var out []string
	start := 0
	// 保留句末标点，跳过无内容的换行。
	add := func(end int) {
		if sentence := strings.TrimSpace(text[start:end]); sentence != "" {
			out = append(out, sentence)
		}
		start = end
	}
	// 引用的误解、括号内的例外和小数不能被标点截断。
	var closing []rune
	for i, r := range text {
		if n := len(closing); n > 0 && r == closing[n-1] {
			closing = closing[:n-1]
		} else if end, ok := writingPairs[r]; ok {
			closing = append(closing, end)
		} else if len(closing) == 0 && strings.ContainsRune("。！？!?；;\n", r) {
			add(i + utf8.RuneLen(r))
		} else if review && len(closing) == 0 && (r == '，' || r == ',') {
			end := i + utf8.RuneLen(r)
			if opinionStart.MatchString(text[end:]) && strings.TrimSpace(text[start:i]) != "" ||
				separateRequirement.MatchString(text[end:]) && numericThreshold.MatchString(coverageText(text[start:i])) {
				add(end)
			}
		}
	}
	add(len(text))
	return out
}

// 回填按原块进行，但不能把已经移除的宣传承诺、编辑备注或错误算式带回来。
func writingRestorable(text string) string {
	if strings.ContainsAny(text, "\r\n") {
		return ""
	}
	text, _ = seo.WritingCalculation(text)
	kept := writingSentences(text)
	n := len(kept)
	kept = slices.DeleteFunc(kept, func(sentence string) bool {
		s := coverageText(sentence)
		return writingEditorial.MatchString(s) || writingPromotion.MatchString(s) ||
			coveragePromise.MatchString(guarantorSubject.ReplaceAllString(s, "担保方$1"))
	})
	if len(kept) == n {
		return text
	}
	return strings.Join(kept, "")
}

type writingAnswerText struct {
	text   string
	values []string
}

// “是否要满 3 年？”不算保留了 3 年的答案。问答合并到同一段则只比较回答部分。
func writingAnswers(text string) writingAnswerText {
	var answer writingAnswerText
	for _, sentence := range writingSentences(text) {
		s := coverageText(sentence)
		if strings.HasSuffix(s, "?") || writingEditorial.MatchString(s) {
			continue
		}
		s = writingThousands.ReplaceAllStringFunc(s, func(n string) string { return strings.ReplaceAll(n, ",", "") })
		for _, clause := range strings.Split(s, ",") {
			if writingOpen.MatchString(clause) {
				continue
			}
			answer.text += clause
			answer.values = append(answer.values, coverageQuantity.FindAllString(clause, -1)...)
			answer.values = append(answer.values, writingAmount.FindAllString(clause, -1)...)
		}
	}
	return answer
}

func (a writingAnswerText) definite() bool {
	return coverageRule.MatchString(a.text) || writingAnswer.MatchString(a.text)
}

// 允许同一节内重组答案。其他节、问题句和只读表格中的相同数字不能替代本处回答。
func writingLostAnswer(old, current writingAnswerText, after dto.WritingBlock, nearby []writingAnswerText) bool {
	for _, value := range old.values {
		if !slices.Contains(current.values, value) && !slices.ContainsFunc(nearby, func(other writingAnswerText) bool {
			return slices.Contains(other.values, value)
		}) {
			return true
		}
	}
	// 纯提问不能替代一个完整陈述。标题改成问句、同段先提问再回答则允许。
	statement := after.Kind != "heading" && strings.ContainsAny(old.text, "。!") && current.text == ""
	if len(old.values) > 0 || (!statement && !old.definite()) || current.definite() || !writingOpen.MatchString(coverageText(after.Text)) {
		return false
	}
	return !slices.ContainsFunc(nearby, func(other writingAnswerText) bool {
		return strings.Contains(other.text, strings.TrimRight(old.text, "。!"))
	})
}

// 只接受在新稿对应位置通过范围、时点、来源、条件及例外校验的完整更正。
// 另一事项即使恰好有已审核资料，也不能顶替原来的回答。
func (w *writingWork) writingCorrections(part int) map[string][]policy.Check {
	out := map[string][]policy.Check{}
	if len(w.proofs) == 0 {
		return out
	}
	verified := w.verifiedByPosition(part)
	body := w.body(part)
	blocks := map[string]string{}
	for _, b := range body.blocks {
		blocks[b.ID] = strings.TrimSpace(b.Text)
	}
	for _, unit := range coverageUnits(body) {
		id, _, _ := strings.Cut(unit.ref, ".S")
		for _, proof := range verified[unit.ref] {
			if coverageSupported(unit, blocks[id], []string{proof.ID}, verified[unit.ref]) {
				out[id] = append(out[id], proof)
			}
		}
	}
	return out
}

// parseDraft 已检查块数、顺序、ID、类型和只读内容。修订也从最初上传的
// 原稿比较，不能把第一轮已经抽空的文字当作基准。回填不代表政策审核通过。
func (w *writingWork) preserveOriginal(step Step, draft *writingDraft) []string {
	if w.in.Mode != "optimize" || step.Stage != "optimize" && step.Stage != "revise" ||
		step.Part < 1 || step.Part > len(w.original) || len(w.original[step.Part-1]) != len(draft.Blocks) {
		return nil
	}
	original := w.original[step.Part-1]
	var restored, editorial []string
	if step.Part == 1 && writingEditorial.MatchString(coverageText(draft.ArticleTitle)) {
		editorial = append(editorial, "标题")
		if subject := writingRestorable(w.in.Subject); subject != "" {
			draft.ArticleTitle = subject
		}
	}
	type change struct {
		section int
		before  string
		claims  []writingAnswerText
		current writingAnswerText
	}
	changes := make([]change, len(original))
	heading := 0
	for i, b := range original {
		if b.Kind == "heading" {
			heading = i + 1
		}
		next := &draft.Blocks[i]
		if b.ReadOnly || b.ID != next.ID || b.Text == next.Text {
			continue
		}
		before := writingRestorable(b.Text)
		if writingEditorial.MatchString(coverageText(next.Text)) {
			editorial = append(editorial, b.ID)
			if before != "" {
				next.Text = before
			}
			continue
		}
		changes[i] = change{section: heading, before: before, current: writingAnswers(next.Text)}
		for _, sentence := range writingSentences(before) {
			changes[i].claims = append(changes[i].claims, writingAnswers(sentence))
		}
	}
	candidate := *w
	candidate.title = draft.ArticleTitle
	candidate.candidate = make([][]dto.WritingBlock, step.Part)
	copy(candidate.candidate, w.candidate)
	candidate.candidate[step.Part-1] = draft.Blocks
	corrections := candidate.writingCorrections(step.Part)
	// 一次回填可能覆盖从别处移来的回答。每回填一块便退出比较集合，至多处理一批的块数。
	for changed := true; changed; {
		changed = false
		for i, c := range changes {
			if len(c.claims) == 0 {
				continue
			}
			var nearby []writingAnswerText
			for j, other := range changes {
				if i != j && c.section == other.section && original[j].Kind != "heading" && other.current.text != "" {
					nearby = append(nearby, other.current)
				}
			}
			next := &draft.Blocks[i]
			for _, claim := range c.claims {
				if !writingLostAnswer(claim, c.current, *next, nearby) || slices.ContainsFunc(corrections[next.ID], func(check policy.Check) bool {
					return policy.ContainsTerm(evidence.Terms(claim.text), check.Topic)
				}) {
					continue
				}
				next.Text = c.before
				restored = append(restored, next.ID)
				changes[i] = change{}
				changed = true
				break
			}
		}
	}
	var issues []string
	if len(restored) > 0 {
		issues = append(issues, strings.Join(restored, "、")+" 已保留原稿中的具体回答，请逐项核实适用条件与数值，补充相应依据。")
	}
	if len(editorial) > 0 {
		issues = append(issues, strings.Join(editorial, "、")+" 的改写含核稿说明，请把核稿意见放入待核项，并核对原文后再采用。")
	}
	return issues
}
