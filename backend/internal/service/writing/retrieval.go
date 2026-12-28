//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  写作政策召回
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 展示目录为最多八个引用保留备选。完整范围仍用于章节消歧，
// 版本、撤回和同范围冲突仍由 ImpactVersions 和 evidence.Match 核验。
const (
	writingCatalogueLimit = 12
	writingPoolLimit      = 2 * writingCatalogueLimit
	writingHintLimit      = 4
	writingBriefWeight    = 16
)

type writingPassage struct {
	text, ref, raw, terms string
	weight                int
	timed                 bool
	scopeOnly             bool // 原文的经营类标题只供正文识别计划，不能成为待核问题。
	// 同一位置提到的计划、身份和地区。只用库中已有的名称消歧。
	names [3][]string
}

func writingScopeNames(s policy.Scope) [3]string {
	return [3]string{s.Program, s.SubjectType, s.Jurisdiction}
}

func writingPassages(title, brief, materials string, blocks [][]dto.WritingBlock, scopes []policy.Scope, review bool) []writingPassage {
	var names [3][]string
	for _, s := range scopes {
		for i, name := range writingScopeNames(s) {
			if name != "" && !slices.Contains(names[i], name) {
				names[i] = append(names[i], name)
			}
		}
	}
	var out []writingPassage
	seen := map[string]int{}
	add := func(ref, context, text string, weight int) {
		// 先判断本句，再加入标题和表头。上文的官方表述不能让经营宣传
		// 变成政策问题。含独立规则的混合句仍交给逐项审核。
		scopeOnly := review && outsidePolicy(coverageText(text))
		if scopeOnly && ref != "选题" {
			return
		}
		raw := strings.TrimSpace(context + "\n" + text)
		if seen[raw] >= weight {
			return
		}
		seen[raw] = weight
		p := writingPassage{text: raw, ref: ref, raw: evidence.Normalize(raw), terms: evidence.SearchText(raw), weight: weight}
		p.scopeOnly = scopeOnly
		p.timed = writingTimeHint.MatchString(p.raw)
		if ref == "选题" {
			p.timed = writingTitleTimeHint(p.raw)
		}
		p.names = writingScopeMentions(p.terms, names, scopes)
		out = append(out, p)
	}
	// 标题单留一份供章节继承。表头与最近标题可跨批，正文中的身份和日期只在本句有效。
	add("选题", "", title, 32)
	split := func(ref, context, text string, weight int) {
		for i, sentence := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\n。!?！？；;", r) }) {
			if strings.TrimSpace(sentence) != "" {
				add(fmt.Sprintf("%s.%d", ref, i+1), context, sentence, weight)
			}
		}
	}
	if strings.ContainsAny(strings.TrimRight(title, "？?"), "；;。！？!?、") {
		split("选题", "", strings.ReplaceAll(title, "、", "；"), 31)
	}
	split("简报", "", brief, writingBriefWeight)
	split("资料", "", materials, 4)
	heading := ""
	headers := map[string]string{}
	for _, batch := range blocks {
		for _, b := range batch {
			if b.Kind == "heading" {
				heading = b.Text
				if review && outsidePolicy(coverageText(heading)) {
					heading = ""
					continue
				}
				add(b.ID, "", b.Text, 12)
				continue
			}
			split(b.ID, heading+"\n"+headers[b.TableHeader], b.Text, 8)
			if b.Kind == "table_row" && b.TableHeader == b.ID {
				headers[b.ID] = b.Text
			}
		}
	}
	return out
}

// 不拆分字母、数字代码或批次。
func writingHanTopic(r []rune) bool {
	return len(r) <= 12 && !slices.ContainsFunc(r, func(c rune) bool { return !unicode.Is(unicode.Han, c) })
}

// 复合事项的两段可以分开出现，但必须在同一处。
// 此类命中仅供模型选择，不能自动补证。
func writingTopicParts(terms, topic string) bool {
	r := []rune(topic)
	// 三字动宾短语可在动词和宾语间插入修饰语。仅用于推荐，
	// 不能把包含相同宾语的不同事项自动升级为证据。
	if len(r) == 3 && writingHanTopic(r) {
		for _, word := range []string{"新", "旧", "个", "一份", "一张", "新的", "原有的"} {
			if strings.Contains(terms, string(r[0])+word+string(r[1:])) {
				return true
			}
		}
	}
	if len(r) < 4 || !writingHanTopic(r) {
		return false
	}
	for i := 2; i <= len(r)-2; i++ {
		if strings.Contains(terms, string(r[:i])) && strings.Contains(terms, string(r[i:])) {
			return true
		}
	}
	return false
}

func (p writingPassage) score(s policy.Scope, title writingPassage, classes []string) (int, bool) {
	terms := p.terms
	// 名称内自带的事项词不能单独当作写作意图。
	if policy.ContainsTerm(s.Program, s.Topic) || policy.ContainsTerm(s.Jurisdiction, s.Topic) {
		terms = strings.ReplaceAll(p.raw, evidence.Normalize(s.Program), "")
		terms = strings.ReplaceAll(terms, strings.ToUpper(s.Jurisdiction), "")
	}
	exact := writingTopicMention(terms, s.Topic)
	if exact && (s.Topic == "费用" || s.Topic == "收费") && writingLivingCost.MatchString(p.raw) && !writingOfficialFee.MatchString(p.raw) {
		return 0, false
	}
	if !exact && !writingTopicParts(terms, s.Topic) {
		return 0, false
	}
	score := p.weight
	if !exact {
		score /= 4
	}
	// 搜索别名可能包含地名，不能据此推断原文已明确适用地区。
	complete := exact && (evidence.ContainsTerm(p.raw, s.Jurisdiction) || evidence.ContainsTerm(title.raw, s.Jurisdiction))
	for i, name := range writingScopeNames(s) {
		mentioned := p.scopeNames(i, name, title, classes)
		if len(mentioned) == 0 {
			complete = false
			continue
		}
		if !slices.Contains(mentioned, name) {
			return 0, false
		}
		score += [3]int{4, 4, 2}[i]
	}
	return score, complete
}

func writingTopicMention(terms, topic string) bool {
	return evidence.ContainsTerm(terms, topic) || strings.HasSuffix(topic, "类") && slices.Contains(writingClasses(terms), topic)
}

// 短题目可能只给出计划或用口语提问。概览只推荐基础事项，不拿同计划
// 的任意细则凑数。以下词组只用来排列目录，不能扩展正式的政策别名。
var writingGuideTopics = [][]string{
	{"资格", "条件", "门槛", "适用对象", "谁能申请", "谁可以申请"},
	{"材料", "文件", "材料清单", "所需材料", "需要准备什么"},
	{"流程", "步骤", "如何申请", "怎么办理"},
	{"费用", "收费", "申请费", "多少钱", "花费"},
	{"办理时间", "处理时间", "审批时间", "要多久", "需要多久", "多长时间"},
}

var writingTimeHint = regexp.MustCompile(`(?:19|20)[0-9]{2}(?:年|版|[\s./，：-]|$)|历史|当时|旧规|去年|明年|生效前|过渡期`)
var writingLivingCost = regexp.MustCompile(`(?:生活|住宿|交通|餐饮|通勤|租房|搬迁|日常|私人|中介|咨询)(?:的)?(?:费用|收费)`)
var writingOfficialFee = regexp.MustCompile(`(?:申请|受理|办理|签证|审批|官方|法定)(?:的)?(?:费用|收费)`)
var writingGuideLead = regexp.MustCompile(`(?:^|[\s，。、；：？])(?:请问|申请|办理|需要|要|准备|有哪些|什么|的|相关)*$`)

func writingRelatedTopic(topic, focus string, overview bool) int {
	r := []rune(topic)
	if len(r) < 2 || !writingHanTopic(r) {
		return 0
	}
	basic := strings.TrimPrefix(strings.TrimPrefix(topic, "申请"), "办理")
	for i, group := range writingGuideTopics {
		if slices.Contains(group, topic) || slices.Contains(group, basic) {
			// “住宿要多少钱”不能仅靠“多少钱”推断成申请费。
			for _, word := range group {
				if before, _, found := strings.Cut(focus, word); found && writingGuideLead.MatchString(before) {
					return 10
				}
			}
			if overview {
				return len(writingGuideTopics) - i
			}
			return 0
		}
	}
	// 至少命中一半的连续文字。两字片段只取事项开头，避免用
	// “预约”“证明”等共用后缀把不同问题联系起来。
	for n := len(r) - 1; n >= max(2, (len(r)+1)/2); n-- {
		for i := 0; i+n <= len(r) && (i == 0 || n > 2); i++ {
			part := string(r[i : i+n])
			switch part {
			case "申请", "办理", "政策", "要求", "材料", "证明", "条件", "资格", "规定", "期限", "费用", "流程", "文件", "资料":
				continue
			}
			if strings.Contains(focus, part) {
				return 10 + n
			}
		}
	}
	return 0
}

// 只有题目或简报能提出新的检索方向，不能把不同章节的线索拼起来。
// 题目限定了单个计划时，附录提及其他计划不影响检索，正式引用仍按段落消歧。
func (w *writingWork) writingCatalogueHints(passages []writingPassage, rows []repository.WritingScope, scopes []policy.Scope, reader string) []int {
	var names [3]string
	var text strings.Builder
	hasProgram := false
	for _, p := range passages {
		if p.weight < writingBriefWeight || p.scopeOnly {
			continue
		}
		for i, group := range p.names {
			for _, name := range group {
				if names[i] != "" && names[i] != name {
					return nil
				}
				names[i] = name
			}
		}
		hasProgram = hasProgram || len(p.names[0]) > 0
		text.WriteString(p.raw)
		text.WriteByte('\n')
	}
	if !hasProgram {
		return nil
	}
	focus := text.String()
	for _, name := range names {
		if name == "" {
			continue
		}
		// 标题可能只用了别名，名称中的词不能再次算作事项片段。
		focus = evidence.WithoutAliases(focus, name)
		focus = strings.ReplaceAll(focus, evidence.Normalize(name), " ")
	}
	focus = strings.Trim(focus, " \n的：:，。？?")
	overview := len(passages) == 1 && slices.Contains([]string{"", "概览", "介绍", "简介", "指南", "申请指南", "政策解读"}, focus)
	scores := make([]int, len(scopes))
	var ranked []int

	// 短标题仅表明要问哪类规定时，同一计划的有效目录可辅助模型消歧。
	// 未知版本、普通经验题及歧义范围不走此路径。绝不按这些线索自动选证。
	needs := writingAnswerRequirements(text.String())
	privateCosts := writingLivingCost.MatchString(focus) && !writingOfficialFee.MatchString(focus)

	for i, s := range scopes {
		if s.EventType != "当前" || s.Program != names[0] || names[1] != "" && names[1] != s.SubjectType || names[2] != "" && names[2] != s.Jurisdiction {
			continue
		}
		hint, ok := w.searchHints[rows[i]]
		if w.searchHints != nil && !ok {
			continue
		}
		if privateCosts && (s.Topic == "费用" || s.Topic == "收费" || writingOfficialFee.MatchString(s.Topic) || s.Topic == "申请费") {
			continue
		}
		score := writingRelatedTopic(s.Topic, focus, overview)
		if ok && len(needs) > 0 {
			if answerTime.MatchString(focus) && answerTime.MatchString(hint.title+s.Topic) ||
				answerAmount.MatchString(focus) && answerAmount.MatchString(hint.title+s.Topic) ||
				answerEligibility.MatchString(focus) && answerEligibility.MatchString(hint.title+s.Topic) {
				score += 2
			}
		}
		if score >= 2 || score == 1 && (overview || len(needs) > 0) {
			scores[i] = score * 2
			if policy.ContainsTerm(reader, s.SubjectType) {
				scores[i]++
			}
			ranked = append(ranked, i)
		}
	}

	slices.SortStableFunc(ranked, func(a, b int) int { return cmp.Compare(scores[b], scores[a]) })
	return ranked
}

func (w *writingWork) selectWritingScopes(scopes []repository.WritingScope, draft bool) (catalogue, automatic []repository.WritingScope) {
	search := w.searchWritingScopes(scopes, draft)
	return search.catalogue, search.automatic
}

func (w *writingWork) rankScopes(scopes []repository.WritingScope) []repository.WritingScope {
	catalogue, _ := w.selectWritingScopes(scopes, false)
	return catalogue
}

// 只展示最终目录和原文允许范围的交集。每个条目先取一个时点，
// 再按轮次补充其余日期，避免长文中的单个条目占满候选。
func (s writingSearch) referenceOptions(article string) ([]repository.WritingScope, []writingReference) {
	const limit = 2 * writingCatalogueLimit
	rows := make([]repository.WritingScope, 0, len(s.catalogue))
	var groups [][]writingReference
	for _, row := range s.catalogue {
		var group []writingReference
		for ref, allowed := range s.allowed {
			if ref.Key != row.PolicyID || !slices.Contains(allowed, row) {
				continue
			}
			if ref.Historical && ref.EventDate == "" || ref.EventDate != "" && (!evidence.Date(ref.EventDate) || !strings.Contains(article, ref.EventDate)) {
				continue
			}
			group = append(group, ref)
		}
		if len(group) == 0 {
			continue
		}
		slices.SortFunc(group, func(a, b writingReference) int {
			return cmp.Compare(a.EventDate, b.EventDate)
		})
		rows = append(rows, row)
		groups = append(groups, group)
	}
	options := make([]writingReference, 0, limit)
	for i := 0; ; i++ {
		more := false
		for _, group := range groups {
			if i >= len(group) {
				continue
			}
			more = true
			if !slices.Contains(options, group[i]) {
				options = append(options, group[i])
				if len(options) == limit {
					return rows, options
				}
			}
		}
		if !more {
			return rows, options
		}
	}
}

// 审核已有文字时，模型越界的建议不能成为依据，也不能阻止其余位置被核对。
// 在读库前移除越界项，由每一条事实的核验结果决定是否缺证，版本冲突等实际查询错误原样返回。
func (w *writingWork) resolveReviewPlan(repo Versions) ([]writingProof, []string, error) {
	if w.in.Mode != "review" || w.lookup == nil {
		return w.resolvePlanProofs(repo)
	}
	_, options := w.lookup.referenceOptions(w.article())
	refs := w.plan.References
	w.plan.References = slices.DeleteFunc(slices.Clone(refs), func(ref writingReference) bool {
		return !slices.Contains(options, ref)
	})
	proofs, gaps, err := w.resolvePlanProofs(repo)
	if err != nil || w.lookup.overLimit || len(gaps) > 0 || len(proofs) >= 8 {
		return proofs, gaps, err
	}
	// 逐批审核前集中补查一次。只交给审核员核对，选中本身不改变任何位置的结论。
	missing, eligible := w.reviewSupplement(proofs)
	added, gaps, err := resolveWritingProofs(repo, missing, eligible, w.article())
	return append(proofs, added...), gaps, err
}

// 原文中明确出现的完整结论可能被策划目录的名额截掉。复用初检范围，
// 跳过只靠近义词、历史日期猜测或另一份参考资料才能命中的内容。
func (w *writingWork) reviewSupplement(proofs []writingProof) ([]writingReference, []repository.WritingScope) {
	facts := make(map[string]bool)
	for _, batch := range w.original {
		for _, block := range batch {
			facts[strings.TrimSuffix(strings.TrimSpace(block.Text), "。")] = true
			for _, sentence := range splitWritingText(block.Text, true) {
				facts[strings.TrimRight(sentence, "。，,")] = true
			}
		}
	}
	var rows []repository.WritingScope
	for _, row := range w.scopes {
		h := w.searchHints[row]
		if row.EventType == "当前" && h.available("") && h.conclusion != "" && facts[strings.TrimSuffix(h.conclusion, "。")] {
			rows = append(rows, row)
		}
	}
	for _, q := range w.questions {
		if q.eventDate == "" && len(q.applicable) == 1 && q.applicable[0].EventType == "当前" {
			rows = append(rows, q.applicable[0])
		}
	}
	// 同一句可能有多个不同事项。只从已展示的当前适用范围补入有直接
	// 事项或明确限定的候选，保留策划顺序。补查结果仍须由审核逐句选证。
	for _, row := range w.lookup.catalogue {
		if w.lookup.reviewCandidates[row] && row.EventType == "当前" && w.searchHints[row].available("") {
			rows = append(rows, row)
		}
	}
	return w.lookup.addAutomatic(rows, nil, nil, proofs)
}

func (w *writingWork) resolvePlanProofs(repo Versions) ([]writingProof, []string, error) {
	lookup := w.lookup
	if lookup == nil {
		search := w.searchWritingScopes(w.scopes, false)
		lookup = &search
	}
	w.questions = lookup.questions
	var refs []writingReference
	var eligible []repository.WritingScope
	var unmatched []string
	for _, ref := range w.plan.References {
		if !slices.ContainsFunc(lookup.catalogue, func(r repository.WritingScope) bool { return r.PolicyID == ref.Key }) ||
			ref.EventDate != "" && !strings.Contains(w.article(), ref.EventDate) || ref.Historical && ref.EventDate == "" {
			return nil, nil, ai.ErrConflict
		}
		var accepted bool
		for _, row := range lookup.allowed[ref] {
			if slices.Contains(lookup.catalogue, row) {
				if !slices.Contains(eligible, row) {
					eligible = append(eligible, row)
				}
				accepted = true
			}
		}
		if !accepted {
			unmatched = appendDistinct(unmatched, fmt.Sprint(ref.Key))
			continue
		}
		refs = append(refs, ref)
	}
	var gaps []string
	if len(unmatched) > 0 {
		gaps = append(gaps, "无法确认所选政策 "+strings.Join(unmatched, "、")+" 的适用范围或时点。请逐项核对，在同一句写明地区、计划全称、适用对象和事项。涉及具体办理事件时，注明实际日期（YYYY-MM-DD）。")
	}
	// 提纲可帮助定位原题漏选的事项，不得以生成的地区、对象或日期扩大适用范围。
	automatic := slices.Clone(lookup.automatic)
	if len(w.plan.Outline) > 0 {
		plan := *w
		plan.title = w.in.Subject
		plan.candidate = [][]dto.WritingBlock{{{Text: strings.Join(append([]string{w.plan.Question}, w.plan.Outline...), "\n")}}}
		hits := plan.searchWritingScopes(w.scopes, true)
		automatic = append(automatic, hits.automatic...)
	}
	refs, eligible = lookup.addAutomatic(automatic, refs, eligible, nil)
	proofs, missing, err := resolveWritingProofs(repo, refs, eligible, w.article())
	return proofs, append(gaps, missing...), err
}
