package workbenchseo

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
	"mygo-immigration/backend/internal/model"
)

// Result 为文章的展示文案、完整检查标签以及最多 20 个对照文章编号。
type Result struct {
	Title, Description string
	Issues             []string
	Related            []uint64
}

const maxRelated = 20

type titleGroup struct {
	label   string
	ids     []uint64
	pairs   int
	similar []uint64
}

type article struct {
	id          uint64
	result      Result
	title       *titleGroup
	description string
}

// Analyze 在筛选与分页前检查完整来源。仅未填写 SEO 描述时需要传入正文。
func Analyze(site Site, pages []model.Page) map[uint64]Result {
	d := newDisplay(site)
	results := make(map[uint64]Result, len(pages))
	articles := make([]article, 0, len(pages))
	byTitle := make(map[string]*titleGroup)
	byDescription := make(map[string][]uint64)
	var groups []*titleGroup
	for i := range pages {
		p := &pages[i]
		if p.Slug == "about" {
			results[p.ID] = Result{Issues: []string{"不收录"}}
			continue
		}
		result, siteDescription := d.render(p)
		a := article{id: p.ID, result: result}
		if label := d.titleKey(result.Title); label != "" {
			group := byTitle[label]
			if group == nil {
				group = &titleGroup{label: label}
				byTitle[label] = group
				groups = append(groups, group)
			}
			group.ids = append(group.ids, p.ID)
			a.title = group
		}
		if !siteDescription {
			if key := normalize(result.Description); key != "" {
				byDescription[key] = append(byDescription[key], p.ID)
				a.description = key
			}
		}
		articles = append(articles, a)
	}
	findSimilar(groups)
	for _, a := range articles {
		results[a.id] = a.conflicts(byDescription[a.description])
	}
	return results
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

func (g *titleGroup) link(other *titleGroup) {
	n := min(len(other.ids), maxRelated-len(g.similar))
	g.similar = append(g.similar, other.ids[:n]...)
}

// 每种问题轮流取样，避免一个很大的重复组占满所有对照名额。数量统计只看标签。
func (a article) conflicts(descriptions []uint64) Result {
	row := a.result
	var groups [][]uint64
	if a.title != nil && len(a.title.ids) > 1 {
		row.Issues = append(row.Issues, "标题重复")
		groups = append(groups, a.title.ids)
	}
	if len(descriptions) > 1 {
		row.Issues = append(row.Issues, "描述重复")
		groups = append(groups, descriptions)
	}
	if a.title != nil && len(a.title.similar) > 0 {
		row.Issues = append(row.Issues, "标题相似")
		groups = append(groups, a.title.similar)
	}
	// 同组包含文章自身，最多需多检查一个位置。
	limit := 0
	for _, ids := range groups {
		limit = max(limit, len(ids))
	}
	for i := range min(limit, maxRelated+1) {
		for _, ids := range groups {
			if i < len(ids) && ids[i] != a.id && !slices.Contains(row.Related, ids[i]) {
				row.Related = append(row.Related, ids[i])
				if len(row.Related) == maxRelated {
					return row
				}
			}
		}
	}
	return row
}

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
