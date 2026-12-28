//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  按段落与原文检索政策
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

type writingQuestionMatch struct {
	ref, question, eventDate string
	retrieved                bool
	applicable               []repository.WritingScope
	exclusion                string
}

type writingSearch struct {
	reviewCandidates     map[repository.WritingScope]bool
	catalogue, automatic []repository.WritingScope
	reserve              []repository.WritingScope // 仅本机重排可访问，未进入目录不可引用。
	// 只记录原文允许使用的范围。主题或读者画像不能补全事件和日期。
	allowed   map[writingReference][]repository.WritingScope
	questions []writingQuestionMatch
	overLimit bool
}

type writingHit struct {
	row        repository.WritingScope
	score      float64
	applicable bool
	exclusion  string
}

func (p writingPassage) focus() string {
	text := p.raw
	for _, group := range p.names {
		for _, name := range group {
			text = strings.ReplaceAll(text, evidence.Normalize(name), " ")
			text = evidence.WithoutAliases(text, name)
		}
	}
	return text
}

// 候选不足以推定某个读者符合条件。计划明确、库中只有一种适用地区时，
// 可选择带完整对象和条件的概览资料；未明示的日期、同名地区不可补齐。
func (p writingPassage) reference(row repository.WritingScope, title writingPassage, uniqueRegion bool, alternatives []policy.Scope, classes []string) (writingReference, string) {
	ref := writingReference{Key: row.PolicyID}
	if classIssue(classes, title.terms, p.terms) != "" {
		return ref, "计划类别不符，请对照本句和标题中的类别"
	}
	for i, name := range writingScopeNames(row.Scope) {
		mentioned := p.scopeNames(i, name, title, classes)
		if len(mentioned) == 0 {
			if i == 1 && slices.ContainsFunc(alternatives, func(other policy.Scope) bool {
				return other.Program == row.Program && other.Jurisdiction == row.Jurisdiction && other.Topic == row.Topic &&
					other.EventType == row.EventType && other.SubjectType != row.SubjectType
			}) {
				return ref, "同一事项有多个适用对象，请在本处明确身份"
			}
			if i == 0 {
				return ref, "未匹配到候选所需的计划名称，请核对检索范围或名称别称"
			}
			if i == 2 && writingGeneralProgram(row.Program) {
				return ref, "计划名称为泛称，请在本处明确主管地区"
			}
			if i == 2 && !uniqueRegion {
				return ref, "同名计划涉及多个地区，请在本处明确主管地区"
			}
			continue
		}
		if !slices.Contains(mentioned, name) || slices.ContainsFunc(mentioned, func(other string) bool {
			return !writingScopeOverlap(row.Scope, i, other, classes)
		}) {
			return ref, writingScopeFields[i] + "不符或存在多项，请分开核对"
		}
	}
	event := p.raw
	if !p.timed {
		event = title.raw
	}
	if !writingEventMatches(row.Scope, alternatives, title.terms, p.terms, "") {
		return ref, "办理事件缺失或有冲突，请核对事件类型"
	}
	days := writingEventDay.FindAllString(event, -1)
	if len(days) == 0 {
		if row.EventType != "当前" || p.timed || title.timed {
			return ref, "缺少具体办理日期，请在事件处注明年月日"
		}
		return ref, ""
	}
	if !evidence.Date(days[0]) || slices.ContainsFunc(days, func(day string) bool { return day != days[0] }) {
		return ref, "办理日期无效或有多个日期，请按事件分别标明"
	}
	ref.EventDate = days[0]
	ref.Historical = ref.EventDate < evidence.Day(time.Now())
	return ref, ""
}

var writingFactQuestion = regexp.MustCompile(`多少钱|多少|多久|几年|何时|是否|能否|可否|需不需要|怎么|如何|哪些|什么|吗[？?]?$|分别|对比`)

func (p writingPassage) required() bool {
	if p.weight < 8 || writingIllustration(p.text) || writingLivingCost.MatchString(p.raw) && !writingOfficialFee.MatchString(p.raw) {
		return false
	}
	return len(writingAnswerRequirements(p.raw)) > 0 ||
		writingRegulated.MatchString(p.raw) && (coverageRule.MatchString(p.raw) || writingStandard.MatchString(p.raw) ||
			strings.ContainsAny(p.text, "？?") || writingFactQuestion.MatchString(p.raw) || writingEligibility.MatchString(p.raw))
}

func (w *writingWork) searchWritingScopes(rows []repository.WritingScope, draft bool) writingSearch {
	search := writingSearch{allowed: make(map[writingReference][]repository.WritingScope)}
	review := !draft && w.in.Mode == "review"
	if review {
		search.reviewCandidates = make(map[repository.WritingScope]bool)
	}
	var alternatives []policy.Scope
	titles := map[string]int{}
	for _, h := range w.searchHints {
		titles[h.normalized]++
	}
	regions := map[string]string{}
	classes := make([][]string, len(rows))
	for i, row := range rows {
		s := evidence.ScopeIndex(row.Scope)
		hint := w.searchHints[row]
		classes[i] = proofClasses(s, hint.conclusion, hint.conditions)
		alternatives = append(alternatives, s)
		if first, ok := regions[s.Program]; ok && first != s.Jurisdiction {
			regions[s.Program] = ""
		} else {
			regions[s.Program] = s.Jurisdiction
		}
	}
	var original string
	title, brief, materials, blocks := w.in.Subject, w.in.Brief, w.in.References, w.original
	if draft {
		original = evidence.SearchText(w.article())
		title, brief, materials, blocks = w.title, "", "", w.candidate
	}
	passages := writingPassages(title, brief, materials, blocks, alternatives, review)
	var index writingIndex
	if !draft {
		index = newWritingIndex(rows, w.searchHints)
	}
	reader := evidence.SearchText(w.in.Reader)
	var feedback string
	if !draft && w.feedback != nil {
		// 仅为原稿命中的候选事项辅助排序，不用旧审核意见新增范围或办理日期。
		feedback = evidence.SearchText(strings.Join(w.feedback.overview, "\n"))
	}
	var groups, weak, discovery [][]writingHit
	var unavailableTitles []repository.WritingScope
	explicit := map[writingReference]bool{}
	automatic := map[repository.WritingScope]bool{}
	// 问题位置按选题、简报、章节、原句、参考资料排序。同一主题重复出现
	// 不增加名额。先取每问最强命中，再在余下名额中轮取各问的备选。
	slices.SortStableFunc(passages, func(a, b writingPassage) int { return cmp.Compare(b.weight, a.weight) })
	root := passages[0]
	for _, p := range passages {
		if p.scopeOnly {
			continue
		}
		focus := p.focus()
		var lexical map[int]writingLexicalHit
		terms := writingLexicalTerms(focus)
		if !draft {
			lexical = index.search(terms)
		}
		dated := writingEventDay.MatchString(p.raw) || writingEventDay.MatchString(root.raw)
		private := writingLivingCost.MatchString(focus) && !writingOfficialFee.MatchString(focus)
		var reliable bool
		required := !draft && p.required()
		localClasses := writingClasses(p.terms)
		var hits []writingHit
		var exact []repository.WritingScope
		q := writingQuestionMatch{ref: p.ref, question: ai.Clip(p.text, 200)}
		for i, row := range rows {
			s := alternatives[i]
			hint, known := w.searchHints[row]
			if w.searchHints != nil && !known {
				continue
			}
			hasProgram := slices.Contains(p.names[0], s.Program) || len(p.names[0]) == 0 && slices.Contains(root.names[0], s.Program)
			if draft && !hasProgram {
				continue
			}
			exactTitle := !draft && known && hint.title != "" && p.raw == hint.normalized
			match := lexical[i]
			if !exactTitle && !hasProgram && (!match.relevant() || len(p.names[0])+len(root.names[0]) != 0) {
				continue
			}
			if !exactTitle && s.EventType != "当前" && !dated {
				if hasProgram && evidence.ContainsTerm(p.terms, s.Topic) {
					q.retrieved = true
					q.exclusion = "缺少具体办理日期，请在事件处注明年月日"
				}
				continue
			}
			if private && (s.Topic == "费用" || s.Topic == "收费" || s.Topic == "申请费") {
				continue
			}
			var structured int
			var complete bool
			if hasProgram {
				structured, complete = p.score(s, root, classes[i])
			}
			if !exactTitle && structured == 0 && match.score == 0 {
				continue
			}
			if !exactTitle && !hasProgram && len(p.names[2])+len(p.names[1]) == 0 && len(terms) < 2 {
				continue
			}
			score := match.score + float64(structured)
			if exactTitle {
				score += 1000
			}
			if hasProgram {
				score += 4
			}
			if evidence.ContainsTerm(reader, s.SubjectType) {
				score++
			}
			if feedback != "" && evidence.ContainsTerm(feedback, s.Topic) {
				score++
			}
			auto := complete && s.EventType == "当前" && !p.timed && !root.timed &&
				locationIssue(s, alternatives, "", root.terms, p.terms, "", classes[i]) == ""
			applicable := false
			var exclusion string
			if draft {
				if !auto || !evidence.ContainsTerm(original, s.Program) {
					continue
				}
			} else {
				ref, issue := p.reference(row, root, regions[s.Program] != "", alternatives, classes[i])
				// 用户直接给出唯一政策全标题时，允许按该政策本身的完整限定写概览。
				// 未指定日期的具体事件、标题同名、已限定其他主管地区时仍不适用。
				if exactTitle && titles[p.raw] == 1 && row.EventType == "当前" && !p.timed && !root.timed &&
					classIssue(classes[i], root.terms, p.terms) == "" &&
					(len(root.names[2]) == 0 || len(root.names[2]) == 1 && root.names[2][0] == s.Jurisdiction) &&
					(p.ref == "选题" || len(root.names[0])+len(root.names[1]) == 0) {
					issue = ""
				}
				// 查到同计划不代表回答了当前事项。全文弱相关只供发现，须有直接事项、
				// 标题或多处独立命中才允许模型选用。
				switch {
				case issue != "":
					exclusion = issue
				case !hint.available(ref.EventDate):
					exclusion = "版本不在适用期，请核对办理日期和资料版本"
				case structured == 0 && !exactTitle && !match.relevant():
					exclusion = "仅部分词语相关，请补充能直接回答该事项的资料"
				default:
					q.eventDate = ref.EventDate
					applicable = true
					if p.weight >= 8 && (auto || exactTitle || structured > 0 && required) {
						explicit[ref] = true
						if len(explicit) > 8 {
							search.overLimit = true
						}
					}
					if auto && !slices.Contains(exact, row) {
						exact = append(exact, row)
					}
					q.applicable = append(q.applicable, row)
					if review && p.weight >= 8 && p.weight != writingBriefWeight && ref.EventDate == "" && row.EventType == "当前" && !p.timed && !root.timed {
						direct := structured > 0 && writingTopicMention(p.terms, s.Topic)
						category := match.relevant() && slices.ContainsFunc(localClasses, func(name string) bool { return slices.Contains(classes[i], name) })
						if direct || category || match.anchors >= 3 && match.terms >= 5 {
							search.reviewCandidates[row] = true
						}
					}
					if !slices.Contains(search.allowed[ref], row) {
						search.allowed[ref] = append(search.allowed[ref], row)
					}
				}
				auto = auto && applicable
				if exactTitle && !applicable && !slices.Contains(unavailableTitles, row) {
					unavailableTitles = append(unavailableTitles, row)
				}
			}
			reliable = reliable || auto || applicable && (exactTitle || structured > 0)
			if auto {
				automatic[row] = true
			}
			hits = append(hits, writingHit{row, score, applicable, exclusion})
		}
		slices.SortStableFunc(hits, func(a, b writingHit) int {
			if a.applicable != b.applicable {
				if a.applicable {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.score, a.score)
		})
		if len(hits) > 0 {
			n := min(len(hits), writingPoolLimit)
			if !draft {
				if first := slices.IndexFunc(hits[:n], func(h writingHit) bool { return !h.applicable }); first >= 0 {
					n = first
				}
			}
			if n == 0 && !review {
				// 仅在没有任何可用候选时保留发现线索，不能抢占其他问题的名额。
				discovery = append(discovery, slices.Clone(hits[:min(len(hits), writingCatalogueLimit)]))
			} else if n > 0 && reliable {
				groups = append(groups, slices.Clone(hits[:n]))
			} else if n > 0 {
				weak = append(weak, slices.Clone(hits[:n]))
			}
		}
		if required || !draft && titles[p.raw] > 0 && p.weight >= 8 {
			q.retrieved = q.retrieved || len(hits) != 0
			if len(q.applicable) == 0 && len(hits) > 0 {
				q.exclusion = hits[0].exclusion
			}
			if len(exact) > 1 {
				// 同句并列多个明确事项，每个事项分别核对。金额等全句要求另由题目校验。
				for _, row := range exact {
					search.questions = append(search.questions, writingQuestionMatch{ref: p.ref, question: row.Program + " " + row.Topic, retrieved: true, applicable: []repository.WritingScope{row}})
				}
			} else {
				if len(exact) == 1 {
					q.applicable = exact
				}
				search.questions = append(search.questions, q)
			}
		}
	}
	groups = append(groups, weak...)
	limit := writingPoolLimit
	if draft {
		limit = len(rows)
	}
	for rank := 0; rank < writingPoolLimit && len(search.catalogue) < limit; rank++ {
		for _, group := range groups {
			if len(group) <= rank {
				continue
			}
			h := group[rank]
			if !slices.Contains(search.catalogue, h.row) {
				search.catalogue = append(search.catalogue, h.row)
			}
			if len(search.catalogue) == limit {
				break
			}
		}
	}
	if !draft && len(search.catalogue) > writingCatalogueLimit {
		search.reserve = search.catalogue[writingCatalogueLimit:]
		search.catalogue = search.catalogue[:writingCatalogueLimit:writingCatalogueLimit]
	}
	// 标题可能只提及事项，正文才完整说明身份。不能因标题先入目录，
	// 漏掉后文在同一范围、同一版本的完整命中。
	for _, row := range search.catalogue {
		if automatic[row] {
			search.automatic = append(search.automatic, row)
		}
	}
	limit = writingCatalogueLimit
	if !draft && !root.timed && !writingTimeHint.MatchString(brief) && len(search.catalogue) < limit {
		limit = min(limit, len(search.catalogue)+writingHintLimit)
		for _, i := range w.writingCatalogueHints(passages, rows, alternatives, reader) {
			row := rows[i]
			if slices.ContainsFunc(search.catalogue, func(r repository.WritingScope) bool { return r.PolicyID == row.PolicyID }) {
				continue
			}
			search.catalogue = append(search.catalogue, row)
			if ref, issue := root.reference(row, root, regions[row.Program] != "", alternatives, classes[i]); issue == "" && w.searchHints[row].available(ref.EventDate) {
				if !slices.Contains(search.allowed[ref], row) {
					search.allowed[ref] = append(search.allowed[ref], row)
				}
				for i, q := range search.questions {
					if len(q.applicable) == 0 && (q.ref == "选题" || strings.HasPrefix(q.ref, "简报.") && writingRelatedTopic(row.Topic, evidence.Normalize(q.question), false) > 0) {
						search.questions[i].retrieved = true
						search.questions[i].applicable = append(q.applicable, row)
					}
				}
			}
			if len(search.catalogue) == limit {
				break
			}
		}
	}
	if review {
		// 复核只展示原稿可使用的记录。发现线索的缺失原因已按问题另存。
		search.catalogue, _ = search.referenceOptions(w.article())
		return search
	}
	// 写作时明确给出完整政策标题但缺少办理日，仅用剩余名额记录发现线索。
	// referenceOptions 仍然只显示通过范围和版本校验的项目。
	for _, row := range unavailableTitles {
		if len(search.catalogue) < writingCatalogueLimit && !slices.Contains(search.catalogue, row) {
			search.catalogue = append(search.catalogue, row)
		}
	}
	if len(search.catalogue) == 0 {
		for _, group := range discovery {
			for _, hit := range group {
				if !slices.Contains(search.catalogue, hit.row) {
					search.catalogue = append(search.catalogue, hit.row)
				}
				if len(search.catalogue) == writingCatalogueLimit {
					return search
				}
			}
		}
	}
	return search
}
