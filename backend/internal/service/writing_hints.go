package service

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/repository"
)

// 仅供策划排序。目录标题可以提示模型区分同一计划的不同事项，
// 结论文本仅在本地参与检索，不写入模型依据或页面引用。
type writingHint struct {
	title, normalized, conclusion, conditions, exceptions string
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
func (w *writingWork) loadWritingHints(repo *repository.PolicyRepo) error {
	versions, err := repo.WritingCatalogue()
	if err != nil {
		return err
	}
	w.indexWritingVersions(versions, policyDay(time.Now()))
	return nil
}

func (w *writingWork) indexWritingVersions(versions []repository.VersionState, today string) {
	w.scopes = nil
	w.searchHints = make(map[repository.WritingScope]writingHint)
	byID := map[uint64][]repository.VersionState{}
	ids := map[policy.Scope][]uint64{}
	for _, v := range versions {
		byID[v.PolicyID] = append(byID[v.PolicyID], v)
		s := policyScopeIndex(v.Snapshot.Scope)
		if !slices.Contains(ids[s], v.PolicyID) {
			ids[s] = append(ids[s], v.PolicyID)
		}
	}
	dates := writingEventDay.FindAllString(w.article(), -1)
	for _, v := range versions {
		if v.Withdrawn || !writingPolicyIndexed(v.PolicyVersion, today) {
			continue
		}
		s := policyScopeIndex(v.Snapshot.Scope)
		set := writingPolicySet{complete: true}
		for _, key := range ids[s] {
			set.versions = append(set.versions, byID[key]...)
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
		h := writingHint{title: r.Title, normalized: writingNormalize(r.Title), conclusion: r.Conclusion, conditions: r.Conditions, exceptions: r.Exceptions, from: v.ValidFrom, until: until, today: today}
		if v.Replaced && !slices.ContainsFunc(dates, h.available) {
			continue
		}
		// 探测日期仅验证目录记录，不能替代原文办理日。
		day := today
		if !h.available(day) {
			day = v.ValidFrom
		}
		got, _ := writingPolicyMatch(set, policy.MatchRequest{Scope: s, Text: s.Program, EventDate: day, Historical: day < today}, today)
		if got == nil || got.PolicyID != v.PolicyID || got.Version != v.Version {
			continue
		}
		row := repository.WritingScope{PolicyID: v.PolicyID, Version: v.Version, Scope: s}
		w.scopes = append(w.scopes, row)
		w.searchHints[row] = h
	}
}

var (
	writingSearchNoise = regexp.MustCompile(`申请人|申请|如何|哪些|需要|能否|是否|什么|怎么|多少|办理|可以|情况|要求|建议|政策|影响|准备|条件|规定|计划|项目|相关|材料|资料|问题|说明|应该|为什么|不能|只有|为何|以及|或者`)
	writingSearchSpan  = regexp.MustCompile(`[\p{Han}]{2,}|[A-Z0-9]+(?:-[A-Z0-9]+)*`)
)

// 中文检索只在同一个连续片段内取相邻字，型号或代码始终整词匹配。
// 不拼接标题与简报的边界，不用数字或疑问词作为独立的相关性依据。
func writingSearchTerms(focus string) []string {
	var terms []string
	seen := make(map[string]bool)
	for _, span := range writingSearchSpan.FindAllString(writingSearchNoise.ReplaceAllString(focus, " "), -1) {
		if span[0] < 128 {
			if len(span) >= 2 && strings.ContainsAny(span, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") && !seen[span] {
				terms = append(terms, span)
				seen[span] = true
			}
			continue
		}
		runes := []rune(span)
		for i := 1; i < len(runes); i++ {
			word := string(runes[i-1 : i+1])
			if strings.ContainsAny(word, "的了是与和及在有能会吗为不该要对到后前时上下") || seen[word] {
				continue
			}
			terms = append(terms, word)
			seen[word] = true
		}
	}
	return terms
}

// 中文双字与独立代码构成倒排表。按 BM25 计算词频、文档长度及词的
// 区分度，标题和事项加权。词法、语义相关度都不进入适用性判断。
type writingPosting struct {
	index, count int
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
		tf := map[string]int{}
		for _, field := range []struct {
			text   string
			weight int
		}{
			{h.title, 4}, {row.Topic, 4}, {row.EventType, 2}, {row.Program, 2}, {row.SubjectType, 1}, {row.Jurisdiction, 1},
			{h.conditions, 2}, {h.exceptions, 2}, {h.conclusion, 1},
		} {
			for _, term := range writingSearchTerms(writingNormalize(field.text)) {
				tf[term] += field.weight
			}
		}
		for term, n := range tf {
			index.postings[term] = append(index.postings[term], writingPosting{i, n})
			index.lengths[i] += n
			index.average += float64(n)
		}
	}
	index.average /= float64(max(1, len(rows)))
	return index
}

func (x writingIndex) search(terms []string) map[int]float64 {
	scores := map[int]float64{}
	for _, term := range terms {
		list := x.postings[term]
		idf := math.Log(1 + (float64(len(x.lengths)-len(list))+.5)/(float64(len(list))+.5))
		for _, p := range list {
			tf := float64(p.count)
			scores[p.index] += idf * tf * 2.2 / (tf + 1.2*(.25+.75*float64(x.lengths[p.index])/x.average))
		}
	}
	return scores
}
