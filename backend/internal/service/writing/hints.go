//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策候选范围与倒排索引
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"math"
	"slices"
	"strings"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 仅供策划排序。目录标题可以提示模型区分同一计划的不同事项，
// 结论文本仅在本地参与检索，不写入模型依据或页面引用。
type writingHint struct {
	title, normalized, conclusion, conditions, exceptions string
	quotes                                                string
	from, until, today                                    string
}

func (h writingHint) available(day string) bool {
	if day == "" {
		day = h.today
	}
	return day >= h.from && (h.until == "" || day < h.until)
}

// 每次策划、成稿补查重新读取。按编号和范围聚合后，只对同范围及改过范围的
// 前后继版本做完整校验，避免无关历史快照影响本问题。
func (w *writingWork) loadWritingHints(repo Policies) error {
	versions, err := repo.WritingCatalogue()
	if err != nil {
		return err
	}
	w.indexWritingVersions(versions, evidence.Day(time.Now()))
	return nil
}

func (w *writingWork) indexWritingVersions(versions []repository.VersionState, today string) {
	w.scopes = nil
	w.searchHints = make(map[repository.WritingScope]writingHint)
	byID := map[uint64][]repository.VersionState{}
	ids := map[policy.Scope][]uint64{}
	for _, v := range versions {
		byID[v.PolicyID] = append(byID[v.PolicyID], v)
		s := evidence.ScopeIndex(v.Snapshot.Scope)
		if !slices.Contains(ids[s], v.PolicyID) {
			ids[s] = append(ids[s], v.PolicyID)
		}
	}
	dates := writingEventDay.FindAllString(w.article(), -1)
	for _, v := range versions {
		if v.Withdrawn || !evidence.Indexed(v.PolicyVersion, today) {
			continue
		}
		s := evidence.ScopeIndex(v.Snapshot.Scope)
		set := evidence.Set{Complete: true}
		for _, key := range ids[s] {
			set.Versions = append(set.Versions, byID[key]...)
		}
		// 替代终点也受后来撤回的版本约束。只在原文确实涉及相应历史
		// 日期时向模型展示被替代版本，不能借其他章节的日期选证。
		until := v.ValidUntil
		for _, next := range byID[v.PolicyID] {
			if next.Version > v.Version && (until == "" || next.ValidFrom < until) {
				until = next.ValidFrom
			}
		}
		r := v.Snapshot
		h := writingHint{title: r.Title, normalized: evidence.Normalize(r.Title), conclusion: r.Conclusion, conditions: r.Conditions, exceptions: r.Exceptions, from: v.ValidFrom, until: until, today: today}
		if v.Replaced && !slices.ContainsFunc(dates, h.available) {
			continue
		}
		// 探测日期仅验证目录记录，不能替代原文办理日。
		day := today
		if !h.available(day) {
			day = v.ValidFrom
		}
		got, _ := evidence.Match(set, evidence.Query{
			Scope:      s,
			Text:       s.Program,
			EventDate:  day,
			Historical: day < today,
		}, today)
		if got == nil || got.PolicyID != v.PolicyID || got.Version != v.Version {
			continue
		}
		row := repository.WritingScope{PolicyID: v.PolicyID, Version: v.Version, Scope: s}
		var quotes []string
		for _, source := range r.Sources {
			quotes = append(quotes, source.Quote)
		}
		h.quotes = strings.Join(quotes, "\n")
		w.scopes = append(w.scopes, row)
		w.searchHints[row] = h
	}
}

// 中文双字与独立代码构成倒排表。按 BM25 计算词频、文档长度及词的
// 区分度，标题和事项加权。词法、语义相关度都不进入适用性判断。
type writingPosting struct {
	index, count int
	anchor       bool
}

type writingLexicalHit struct {
	score          float64
	terms, anchors int
	phrase         bool
}

func (h writingLexicalHit) relevant() bool {
	// 一个确切的双语事项词组，或多处关键词重合。只有正文中的零散
	// 共用词时要求更多命中。此处只生成可选项，还须独立核对适用范围。
	return h.phrase || h.anchors >= 2 || h.terms >= 4
}

type writingIndex struct {
	postings map[string][]writingPosting
	lengths  []int
	average  float64
}

func newWritingIndex(rows []repository.WritingScope, hints map[repository.WritingScope]writingHint) writingIndex {
	index := writingIndex{postings: map[string][]writingPosting{}, lengths: make([]int, len(rows))}
	for i, row := range rows {
		h, ok := hints[row]
		if !ok {
			continue
		}
		tf := map[string]writingPosting{}
		for _, field := range []struct {
			text   string
			weight int
			anchor bool
		}{
			{h.title, 4, true}, {row.Topic, 4, true}, {h.conditions, 2, true},
			{h.exceptions, 2, false}, {h.conclusion, 1, false}, {h.quotes, 1, false},
		} {
			for _, term := range writingLexicalTerms(evidence.Normalize(field.text)) {
				posting := tf[term]
				posting.index = i
				posting.count += field.weight
				posting.anchor = posting.anchor || field.anchor
				tf[term] = posting
			}
		}
		for term, p := range tf {
			index.postings[term] = append(index.postings[term], p)
			index.lengths[i] += p.count
			index.average += float64(p.count)
		}
	}
	index.average /= float64(max(1, len(rows)))
	return index
}

func (x writingIndex) search(terms []string) map[int]writingLexicalHit {
	scores := map[int]writingLexicalHit{}
	for _, term := range terms {
		list := x.postings[term]
		idf := math.Log(1 + (float64(len(x.lengths)-len(list))+.5)/(float64(len(list))+.5))
		for _, p := range list {
			tf := float64(p.count)
			hit := scores[p.index]
			hit.score += idf * tf * 2.2 / (tf + 1.2*(.25+.75*float64(x.lengths[p.index])/x.average))
			hit.terms++
			if p.anchor {
				hit.anchors++
				hit.phrase = hit.phrase || strings.HasPrefix(term, "#")
			}
			scores[p.index] = hit
		}
	}
	return scores
}
