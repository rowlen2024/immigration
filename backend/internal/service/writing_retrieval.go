package service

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
)

// 展示目录为最多八个引用保留备选。完整范围仍用于章节消歧，
// 版本、撤回和同范围冲突仍由 ImpactVersions 和 writingPolicyMatch 核验。
const (
	writingCatalogueLimit = 12
	writingHintLimit      = 4
	writingBriefWeight    = 16
)

type writingPassage struct {
	text, ref, raw, terms string
	weight                int
	// 同一位置提到的计划、身份和地区。只用库中已有的名称消歧。
	names [3][]string
}

func writingScopeNames(s policy.Scope) [3]string {
	return [3]string{s.Program, s.SubjectType, s.Jurisdiction}
}

// 统一全半角和代码连接符。只规范英数字代码内部的连字符，年份与日期保持原样。
var writingCode = regexp.MustCompile(`[A-Z]+[ \t]*[-‐‑‒–—−][ \t]*[0-9]+[A-Z]*`)

func writingNormalize(text string) string {
	text = strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			return r - '！' + '!'
		}
		return r
	}, text)
	return writingCode.ReplaceAllStringFunc(strings.ToUpper(policy.SearchText(text)), func(s string) string {
		return strings.Map(func(c rune) rune {
			if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
				return c
			}
			return -1
		}, s)
	})
}

// 只追加规范词，不把全称中嵌入的地名或身份误当作原文限定。
// 例如某计划全称可含申请人的来源地，它并非办理地。
var writingAliases = func() *strings.Replacer {
	var pairs []string
	for _, group := range policyAliases {
		for _, name := range group[1:] {
			if strings.HasSuffix(name, "计划") || strings.HasSuffix(name, "特别行政区") {
				pairs = append(pairs, writingNormalize(name), writingNormalize(group[0]))
			}
		}
	}
	return strings.NewReplacer(pairs...)
}()

func writingTerms(text string) string {
	raw := writingAliases.Replace(writingNormalize(text))
	var terms []string
	for _, line := range strings.Split(raw, "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(policyTerms(line), "\n")
		terms = append(terms, line)
		for _, word := range parts[1:] {
			if !slices.ContainsFunc(policyAliases, func(group []string) bool { return slices.Contains(group[1:], word) }) {
				terms = append(terms, writingNormalize(word))
			}
		}
	}
	return strings.Join(terms, "\n")
}

func writingPassages(title, brief, materials string, blocks [][]dto.WritingBlock, scopes []policy.Scope) []writingPassage {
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
		raw := strings.TrimSpace(context + "\n" + text)
		if seen[raw] >= weight {
			return
		}
		seen[raw] = weight
		p := writingPassage{text: raw, ref: ref, raw: writingNormalize(raw), terms: writingTerms(raw), weight: weight}
		for i, group := range names {
			for _, name := range group {
				if writingTerm(p.terms, name) {
					p.names[i] = append(p.names[i], name)
				}
			}
		}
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

// 段落已统一大小写。先排除不含关键词的段落，命中后仍要核对独立代码边界。
func writingTerm(terms, name string) bool {
	if strings.ContainsAny(name, "-‐‑‒–—−abcdefghijklmnopqrstuvwxyz") {
		name = writingNormalize(name)
	}
	return strings.Contains(terms, name) && policy.ContainsTerm(terms, name)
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

func (p writingPassage) score(s policy.Scope, title writingPassage) (int, bool) {
	terms := p.terms
	// 名称内自带的事项词不能单独当作写作意图。
	if policy.ContainsTerm(s.Program, s.Topic) || policy.ContainsTerm(s.Jurisdiction, s.Topic) {
		terms = strings.ReplaceAll(p.raw, writingNormalize(s.Program), "")
		terms = strings.ReplaceAll(terms, strings.ToUpper(s.Jurisdiction), "")
	}
	exact := writingTerm(terms, s.Topic)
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
	complete := exact && (writingTerm(p.raw, s.Jurisdiction) || writingTerm(title.raw, s.Jurisdiction))
	for i, name := range writingScopeNames(s) {
		mentioned := p.names[i]
		if len(mentioned) == 0 {
			mentioned = title.names[i]
		}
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
		if p.weight < writingBriefWeight {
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
		for _, group := range policyAliases {
			if group[0] == name {
				for _, alias := range group[1:] {
					focus = strings.ReplaceAll(focus, writingNormalize(alias), " ")
				}
			}
		}
		focus = strings.ReplaceAll(focus, writingNormalize(name), " ")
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

func (w *writingWork) resolvePlanProofs(repo *repository.PolicyRepo) ([]writingProof, []string, error) {
	lookup := w.lookup
	if lookup == nil {
		search := w.searchWritingScopes(w.scopes, false)
		lookup = &search
	}
	w.questions = lookup.questions
	var refs []writingReference
	var eligible []repository.WritingScope
	var gaps []string
	for _, ref := range w.plan.References {
		if !slices.ContainsFunc(lookup.catalogue, func(r repository.WritingScope) bool { return r.PolicyID == ref.Key }) ||
			ref.EventDate != "" && !strings.Contains(w.article(), ref.EventDate) || ref.Historical && ref.EventDate == "" {
			return nil, nil, aiConflict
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
			gaps = appendDistinct(gaps, fmt.Sprintf("所选政策 %d 的适用范围或时点不符，请核对地区、计划、对象、事件和日期。", ref.Key))
			continue
		}
		refs = append(refs, ref)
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
