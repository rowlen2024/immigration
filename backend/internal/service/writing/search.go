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
}

type writingSearch struct {
	catalogue, automatic []repository.WritingScope
	// 只记录原文允许使用的范围。主题或读者画像不能补全事件和日期。
	allowed   map[writingReference][]repository.WritingScope
	questions []writingQuestionMatch
	overLimit bool
}

type writingHit struct {
	row              repository.WritingScope
	score            float64
	auto, applicable bool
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
func (p writingPassage) reference(row repository.WritingScope, title writingPassage, uniqueRegion bool, alternatives []policy.Scope) (writingReference, bool) {
	ref := writingReference{Key: row.PolicyID}
	for i, name := range writingScopeNames(row.Scope) {
		mentioned := p.names[i]
		if len(mentioned) == 0 {
			mentioned = title.names[i]
		}
		if len(mentioned) == 0 {
			if i == 1 && slices.ContainsFunc(alternatives, func(other policy.Scope) bool {
				return other.Program == row.Program && other.Jurisdiction == row.Jurisdiction && other.Topic == row.Topic &&
					other.EventType == row.EventType && other.SubjectType != row.SubjectType
			}) {
				return ref, false
			}
			if i == 0 || i == 2 && !uniqueRegion {
				return ref, false
			}
			continue
		}
		if !slices.Contains(mentioned, name) || slices.ContainsFunc(mentioned, func(other string) bool {
			return !strings.Contains(name, other) &&
				!(i == 1 && (other == row.Topic || strings.Contains(row.Program, other))) &&
				!(i == 0 && other == row.SubjectType)
		}) {
			return ref, false
		}
	}
	event := p.raw
	if !writingTimeHint.MatchString(event) {
		event = title.raw
	}
	if !writingEventMatches(row.Scope, alternatives, title.terms, p.terms, "") {
		return ref, false
	}
	days := writingEventDay.FindAllString(event, -1)
	if len(days) == 0 {
		return ref, row.EventType == "当前" && !writingTimeHint.MatchString(event)
	}
	if !evidence.Date(days[0]) || slices.ContainsFunc(days, func(day string) bool { return day != days[0] }) {
		return ref, false
	}
	ref.EventDate = days[0]
	ref.Historical = ref.EventDate < evidence.Day(time.Now())
	return ref, true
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
	var alternatives []policy.Scope
	titles := map[string]int{}
	for _, h := range w.searchHints {
		titles[h.normalized]++
	}
	regions := map[string]string{}
	for _, row := range rows {
		s := evidence.ScopeIndex(row.Scope)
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
	passages := writingPassages(title, brief, materials, blocks, alternatives)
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
	var groups, weak [][]writingHit
	explicit := map[writingReference]bool{}
	// 问题位置按选题、简报、章节、原句、参考资料排序。同一主题重复出现
	// 不增加名额。先取每问最强命中，再在余下名额中轮取各问的备选。
	slices.SortStableFunc(passages, func(a, b writingPassage) int { return cmp.Compare(b.weight, a.weight) })
	root := passages[0]
	for _, p := range passages {
		focus := p.focus()
		var lexical map[int]float64
		terms := evidence.SearchTerms(focus)
		if !draft {
			lexical = index.search(terms)
		}
		dated := writingEventDay.MatchString(p.raw) || writingEventDay.MatchString(root.raw)
		private := writingLivingCost.MatchString(focus) && !writingOfficialFee.MatchString(focus)
		var reliable bool
		required := !draft && p.required()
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
			if !exactTitle && !hasProgram && lexical[i] == 0 {
				continue
			}
			if !exactTitle && s.EventType != "当前" && !dated {
				if hasProgram && evidence.ContainsTerm(p.terms, s.Topic) {
					q.retrieved = true
				}
				continue
			}
			if private && (s.Topic == "费用" || s.Topic == "收费" || s.Topic == "申请费") {
				continue
			}
			var structured int
			var complete bool
			if hasProgram {
				structured, complete = p.score(s, root)
			}
			if !exactTitle && structured == 0 && lexical[i] == 0 {
				continue
			}
			if !exactTitle && !hasProgram && len(p.names[2])+len(p.names[1]) == 0 && len(terms) < 2 {
				continue
			}
			score := lexical[i] + float64(structured)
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
			auto := complete && s.EventType == "当前" && !writingTimeHint.MatchString(p.raw+"\n"+root.raw) &&
				locationMatches(s, alternatives, "", root.terms, p.terms, "")
			applicable := false
			if draft {
				if !auto || !evidence.ContainsTerm(original, s.Program) {
					continue
				}
			} else {
				ref, ok := p.reference(row, root, regions[s.Program] != "", alternatives)
				// 用户直接给出唯一政策全标题时，允许按该政策本身的完整限定写概览。
				// 未指定日期的具体事件、标题同名、已限定其他主管地区时仍不适用。
				if exactTitle && titles[p.raw] == 1 && row.EventType == "当前" && !writingTimeHint.MatchString(p.raw+"\n"+root.raw) &&
					(len(root.names[2]) == 0 || len(root.names[2]) == 1 && root.names[2][0] == s.Jurisdiction) &&
					(p.ref == "选题" || len(root.names[0])+len(root.names[1]) == 0) {
					ok = true
				}
				// 查到同计划不代表回答了当前事项。全文弱相关只供发现，须有直接事项、
				// 标题或多处独立命中才允许模型选用。
				if ok && hint.available(ref.EventDate) && (structured > 0 || exactTitle || hint.relevant(terms)) {
					q.eventDate = ref.EventDate
					reliable, applicable = true, true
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
					if !slices.Contains(search.allowed[ref], row) {
						search.allowed[ref] = append(search.allowed[ref], row)
					}
				} else {
					auto = false
				}
			}
			reliable = reliable || exactTitle || auto || structured > 0
			hits = append(hits, writingHit{row, score, auto, applicable})
		}
		slices.SortStableFunc(hits, func(a, b writingHit) int {
			if a.applicable != b.applicable && a.score < 1000 && b.score < 1000 {
				if a.applicable {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.score, a.score)
		})
		if len(hits) > 0 {
			hits = slices.Clone(hits[:min(len(hits), writingCatalogueLimit)])
			if reliable {
				groups = append(groups, hits)
			} else {
				weak = append(weak, hits)
			}
		}
		if required || !draft && titles[p.raw] > 0 && p.weight >= 8 {
			q.retrieved = q.retrieved || len(hits) != 0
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
	limit := writingCatalogueLimit
	if draft {
		limit = len(rows)
	}
	for rank := 0; rank < writingCatalogueLimit && len(search.catalogue) < limit; rank++ {
		for _, group := range groups {
			if len(group) <= rank {
				continue
			}
			h := group[rank]
			if !slices.Contains(search.catalogue, h.row) {
				search.catalogue = append(search.catalogue, h.row)
				if h.auto {
					search.automatic = append(search.automatic, h.row)
				}
			}
			if len(search.catalogue) == limit {
				break
			}
		}
	}
	if !draft && !writingTimeHint.MatchString(title+"\n"+brief) && len(search.catalogue) < limit {
		limit = min(limit, len(search.catalogue)+writingHintLimit)
		for _, i := range w.writingCatalogueHints(passages, rows, alternatives, reader) {
			row := rows[i]
			if slices.ContainsFunc(search.catalogue, func(r repository.WritingScope) bool { return r.PolicyID == row.PolicyID }) {
				continue
			}
			search.catalogue = append(search.catalogue, row)
			if ref, ok := root.reference(row, root, regions[row.Program] != "", alternatives); ok && w.searchHints[row].available(ref.EventDate) {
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
	return search
}

func (h writingHint) relevant(terms []string) bool {
	title := evidence.Normalize(h.title)
	body := evidence.Normalize(strings.Join([]string{h.conditions, h.exceptions, h.conclusion}, "\n"))
	n := 0
	for _, term := range terms {
		if evidence.ContainsTerm(title, term) || evidence.ContainsTerm(body, term) {
			n++
		}
	}
	return n >= 2
}
