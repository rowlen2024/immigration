package workbenchseo

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
	"mygo-immigration/backend/internal/repository"
)

// maxRelated 限制每条记录返回的对照总数。
const maxRelated = 20

// titleGroup 按去品牌后的标题归组，组内下标只在当前有序快照内有效。
type titleGroup struct {
	// label 是用于判重的标题。
	label string
	// positions 保存同标题的记录位置。
	positions []int
	// pairs 是相邻双字集合的大小。
	pairs int
	// similar 保存达到相似阈值的其他标题下的记录位置。
	similar []int
}

// candidate 记录一条可收录内容的分组信息。
type candidate struct {
	// position 是记录在全站快照中的位置。
	position int
	// title 指向该记录的标题分组。
	title *titleGroup
	// description 是参与查重的描述。
	description string
}

// markConflicts 对完整授权范围查重，不收录条目和全站回退描述不加入相应索引。
func (d display) markConflicts(rows []repository.WorkbenchRow) {
	candidates := make([]candidate, 0, len(rows))
	byTitle := make(map[string]*titleGroup)
	byDescription := make(map[string][]int)
	var groups []*titleGroup
	for i := range rows {
		item := &rows[i].Item
		if !item.Indexable {
			continue
		}
		a := candidate{position: i}
		if label := d.titleKey(item.Title); label != "" {
			group := byTitle[label]
			if group == nil {
				group = &titleGroup{label: label}
				byTitle[label] = group
				groups = append(groups, group)
			}
			group.positions = append(group.positions, i)
			a.title = group
		}
		if item.DescriptionSource != "全站默认描述" {
			if key := normalize(item.Description); key != "" {
				byDescription[key] = append(byDescription[key], i)
				a.description = key
			}
		}
		candidates = append(candidates, a)
	}
	findSimilar(groups)
	for _, a := range candidates {
		a.conflicts(&rows[a.position], byDescription[a.description])
	}
}

// 同标题只建一次索引。对至少八字的不同标题计算相邻双字集合的 Dice 系数。
func findSimilar(groups []*titleGroup) {
	index := make(map[[2]rune][]*titleGroup)
	for _, g := range groups {
		chars := []rune(g.label)
		if len(chars) < 8 {
			continue
		}
		seen := make(map[[2]rune]bool, len(chars)-1)
		overlap := make(map[*titleGroup]int)
		var candidates []*titleGroup
		for i := 1; i < len(chars); i++ {
			pair := [2]rune{chars[i-1], chars[i]}
			if seen[pair] {
				continue
			}
			seen[pair] = true
			for _, other := range index[pair] {
				if overlap[other] == 0 {
					candidates = append(candidates, other)
				}
				overlap[other]++
			}
			index[pair] = append(index[pair], g)
		}
		g.pairs = len(seen)
		for _, other := range candidates {
			// 2 * 交集 / (集合大小之和) >= 0.8
			if 5*overlap[other] >= 2*(g.pairs+other.pairs) {
				g.link(other)
				other.link(g)
			}
		}
	}
}

// link 在相似组之间保留有限的对照位置。
func (g *titleGroup) link(other *titleGroup) {
	n := min(len(other.positions), maxRelated-len(g.similar))
	g.similar = append(g.similar, other.positions[:n]...)
}

// 每种问题轮流取样，避免一个很大的重复组占满所有对照名额。数量统计只看标签。
func (a candidate) conflicts(row *repository.WorkbenchRow, descriptions []int) {
	var groups [][]int
	if a.title != nil && len(a.title.positions) > 1 {
		row.Item.Issues = append(row.Item.Issues, "标题重复")
		groups = append(groups, a.title.positions)
	}
	if len(descriptions) > 1 {
		row.Item.Issues = append(row.Item.Issues, "描述重复")
		groups = append(groups, descriptions)
	}
	if a.title != nil && len(a.title.similar) > 0 {
		row.Item.Issues = append(row.Item.Issues, "标题相似")
		groups = append(groups, a.title.similar)
	}
	// 同组包含记录自身，最多需多检查一个位置。
	limit := 0
	for _, positions := range groups {
		limit = max(limit, len(positions))
	}
	for i := range min(limit, maxRelated+1) {
		for _, positions := range groups {
			if i < len(positions) && positions[i] != a.position && !slices.Contains(row.Others, positions[i]) {
				row.Others = append(row.Others, positions[i])
				if len(row.Others) == maxRelated {
					return
				}
			}
		}
	}
}

// titleKey 优先去掉较长的首尾品牌，再对剩余标题判重。
func (d display) titleKey(s string) string {
	key := normalize(s)
	for _, brand := range d.normalized {
		if suffix, ok := strings.CutPrefix(key, brand); ok {
			return suffix
		}
		if prefix, ok := strings.CutSuffix(key, brand); ok {
			return prefix
		}
	}
	return key
}

// 与 seo-audit.ts 相同，保留阿拉伯数字之间的小数点，忽略其他排版符号。
func normalize(s string) string {
	s = cases.Lower(language.Und).String(norm.NFKC.String(s))
	var out strings.Builder
	digit := func(i int) bool { return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9' }
	for i, r := range s {
		if r == '.' && digit(i-1) && digit(i+1) {
			out.WriteByte(1)
		} else if !space(r) && !unicode.Is(unicode.Cf, r) && !unicode.IsPunct(r) && !unicode.IsSymbol(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}
