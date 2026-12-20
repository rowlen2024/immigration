package service

import (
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
	title, conclusion string
}

func (w *writingWork) loadWritingHints(repo *repository.PolicyRepo) error {
	if len(w.scopes) == 0 || writingTimeHint.MatchString(w.in.Subject+"\n"+w.in.Brief) {
		return nil
	}
	var ids []uint64
	for _, row := range w.scopes {
		if row.EventType == "当前" && !slices.Contains(ids, row.PolicyID) {
			ids = append(ids, row.PolicyID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	versions, err := repo.ImpactVersions(ids)
	if err != nil {
		return err
	}
	w.searchHints = writingCurrentHints(w.scopes, versions, policyDay(time.Now()))
	return nil
}

func writingCurrentHints(rows []repository.WritingScope, versions []repository.VersionState, today string) map[repository.WritingScope]writingHint {
	hints := make(map[repository.WritingScope]writingHint)
	set := writingPolicySet{versions: versions, complete: true}
	for _, row := range rows {
		if row.EventType != "当前" {
			continue
		}
		// 这里只验证目录项本身，计划名来自索引。正式核对仍需使用完整原文重新查库。
		v, _ := writingPolicyMatch(set, policy.MatchRequest{Scope: row.Scope, Text: row.Program}, today)
		if v != nil && v.PolicyID == row.PolicyID {
			hints[row] = writingHint{v.Snapshot.Title, v.Snapshot.Conclusion}
		}
	}
	return hints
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

func (h writingHint) score(terms []string) int {
	if h.title == "" {
		return 0
	}
	// 标题比长结论更聚焦。来自长结论的单个片段只能作为较弱的线索。
	title, conclusion := strings.ToUpper(h.title), strings.ToUpper(h.conclusion)
	points := 0
	for _, term := range terms {
		switch {
		case writingTerm(title, term):
			points += 3
		case writingTerm(conclusion, term):
			points++
		}
	}
	return points
}
