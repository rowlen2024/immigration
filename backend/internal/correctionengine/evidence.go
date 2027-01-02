package correctionengine

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policyfetch"
)

const (
	maxDocuments  = 3
	maxQuestions  = 10
	excerptBudget = 8000
)

type evidenceReader func(context.Context, string) (string, error)

type readRequest struct {
	Limit, Ref int
	Lines      []int
	Terms      []string
}

type document struct {
	ID      int    `json:"id"`
	URL     string `json:"url"`
	Extract string `json:"extract"`
	terms   []string
}

type question struct {
	Prior        []priorEdit `json:"prior,omitempty"`
	ID           int         `json:"id"`
	Doc          int         `json:"doc"`
	Lines        []passage   `json:"lines"`
	Issue        string      `json:"issue,omitempty"`
	Quote        string      `json:"quote,omitempty"`
	Fix          string      `json:"fix,omitempty"`
	Basis        string      `json:"basis,omitempty"`
	Missing      string      `json:"missing,omitempty"`
	limit        int
	item, source int
}

type priorEdit struct {
	ID       int      `json:"id"`
	Line     int      `json:"line"`
	Quote    string   `json:"quote"`
	Fix      string   `json:"fix"`
	Basis    string   `json:"basis"`
	Boundary string   `json:"boundary,omitempty"`
	Excerpts []string `json:"excerpts"`
}

// 只给出本题涉及的有效改句。编号固定对应首轮候选，下游不得指定其他位置。
func (r *review) attachPrior(in Input, s survey, refs references) {
	if len(r.Questions) == 0 {
		return
	}
	d := draft{in: in}
	d.collect(survey{Items: s.Items}, refs)
	d.removeConflicts()
	d.checkMergedSafety()
	for _, f := range d.result.Findings {
		pos := slices.IndexFunc(s.Items, func(p proposal) bool {
			return p.Line != nil && *p.Line == f.Line && p.Quote == f.Quote && p.Fix == f.Fix && p.Basis == f.Basis && p.boundary() == f.Boundary
		})
		if pos < 0 {
			continue
		}
		e := priorEdit{ID: pos + 1, Line: f.Line, Quote: f.Quote, Fix: f.Fix, Basis: f.Basis, Boundary: f.Boundary}
		for _, src := range f.Sources {
			e.Excerpts = append(e.Excerpts, src.Excerpt)
		}
		for i := range r.Questions {
			q := &r.Questions[i]
			if q.limit > 0 && slices.ContainsFunc(q.Lines, func(l passage) bool { return l.Line == f.Line }) {
				q.Prior = append(q.Prior, e)
			}
		}
	}
}

type review struct {
	Documents []document `json:"documents"`
	Questions []question `json:"questions"`
}

func policyLimit(s string) string {
	for _, k := range []string{"【原文未读】", "【官方资料冲突】", "【依据不足】"} {
		if strings.HasPrefix(s, k) {
			return s
		}
	}
	return "【依据不足】" + s
}

func (r *review) add(address string, terms []string, q question) {
	if len(r.Questions) >= maxQuestions || !policyfetch.CanReadEvidence(address) {
		return
	}
	i := slices.IndexFunc(r.Documents, func(d document) bool { return d.URL == address })
	if i < 0 {
		i = len(r.Documents)
		if i >= maxDocuments {
			return
		}
		r.Documents = append(r.Documents, document{ID: i + 1, URL: address})
	}
	d := &r.Documents[i]
	for _, v := range terms {
		if len(d.terms) < 12 && safe(v, 120) {
			d.terms = append(d.terms, strings.ToLower(v))
		}
	}
	q.Doc = d.ID
	q.ID = len(r.Questions) + 1
	r.Questions = append(r.Questions, q)
}

func planReview(in Input, s survey, refs references) review {
	var r review
	counts := map[int]int{}
	for _, req := range s.Reads {
		counts[req.Limit]++
	}
	for _, req := range s.Reads {
		if req.Limit <= 0 || req.Limit > len(s.Limits) || counts[req.Limit] != 1 || len(req.Lines) == 0 {
			continue
		}
		issue := s.Limits[req.Limit-1]
		if !safe(issue, 230) || hidden.MatchString(issue) || !strings.HasPrefix(issue, "【原文未读】") {
			continue
		}
		q := question{limit: req.Limit, Issue: issue}
		// 同一个统计表可能覆盖数十行。按已脱敏的整篇输入限制，去掉重复行，不能只复核前几行。
		sort.Ints(req.Lines)
		lines := slices.Compact(req.Lines)
		for _, n := range lines {
			if n < 0 || n >= len(in.Lines) {
				break
			}
			q.Lines = append(q.Lines, passage{n, in.Lines[n]})
		}
		if len(q.Lines) == len(lines) {
			target := approved(s.resolve(req.Ref, ""))
			r.add(readTarget(target, refs), req.Terms, q)
		}
	}
	// 只允许重新核实一条缺失的来源。其他出处及改句均须已通过首轮校验。
	for i, p := range s.Items {
		if len(r.Questions) >= maxQuestions {
			break
		}
		if p.Line == nil || *p.Line < 0 || *p.Line >= len(in.Lines) {
			continue
		}
		n := *p.Line
		if _, why := prepare(in.Lines[n], p); why != "" {
			continue
		}
		missing := -1
		for j, src := range p.Sources {
			raw := approved(src.URL)
			if raw != "" && refs[referenceKey(raw)] == "" && missing < 0 && validExcerpt(src.Quote) {
				missing = j
			} else if _, why := citation(refs, src.URL, src.Quote); why != "" {
				missing = -1
				break
			}
		}
		if missing < 0 {
			continue
		}
		src := p.Sources[missing]
		r.add(readTarget(approved(src.URL), refs), []string{src.Quote}, question{
			item: i, source: missing, Lines: []passage{{n, in.Lines[n]}}, Quote: p.Quote, Fix: p.Fix, Basis: p.Basis, Missing: src.Quote,
		})
	}
	r.attachPrior(in, s, refs)
	return r
}

// 联网工具有时只返回统计目录，不返回其中的文件链接。仅允许从该目录定位固定命名的季度表。
// 目录不证明表内数据。只有服务器另行读到原表且通过逐字校验的片段才可引用。
const statisticsIndex = "https://www.uscis.gov/tools/reports-and-studies/immigration-and-citizenship-data"

var quarterlyTable = regexp.MustCompile(`^https://www\.uscis\.gov/sites/default/files/document/data/i[0-9]{2,4}_fy20[0-9]{2}_q[1-4]_v[1-9][0-9]?\.xlsx$`)

func readTarget(raw string, refs references) string {
	if actual := refs[referenceKey(raw)]; policyfetch.CanReadEvidence(actual) {
		return actual
	}
	if quarterlyTable.MatchString(raw) {
		for _, u := range refs {
			base, _, _ := strings.Cut(u, "?")
			if base == statisticsIndex || strings.HasPrefix(base, statisticsIndex+"/") {
				return raw
			}
		}
	}
	return alternative(raw, refs)
}

// 同主机的其他语言版只作为待查材料，绝不能直接替代引用。业务查询参数不做近似匹配。
func alternative(raw string, refs references) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	for key := range u.Query() {
		if key != "fontSize" {
			return ""
		}
	}
	paths := []string{u.Path}
	parts := strings.SplitN(u.Path, "/", 3)
	if len(parts) == 3 {
		for _, group := range [][]string{{"en", "tc", "sc"}, {"eng", "hkt", "hks"}, {"en", "zh-hk", "zh-cn"}} {
			if slices.Contains(group, parts[1]) {
				for _, lang := range group {
					paths = append(paths, "/"+lang+"/"+parts[2])
				}
			}
		}
	}
	for _, p := range paths {
		candidate := (&url.URL{Scheme: "https", Host: u.Host, Path: p}).String()
		if actual := refs[referenceKey(candidate)]; actual != "" && policyfetch.CanReadEvidence(actual) {
			return actual
		}
	}
	return ""
}

// 分行筛选公开原件，优先保留表头、检索词附近及脚注。缺口标记防止跨段拼引。
func excerpt(body string, terms []string) string {
	lines := strings.Split(body, "\n")
	var order []int
	for i, line := range lines {
		if !evidenceText(line, 2000) {
			lines[i] = ""
			continue
		}
		low := strings.ToLower(line)
		if i < 6 || strings.HasPrefix(line, "工作表 ") {
			order = append(order, i)
		}
		for _, word := range terms {
			if strings.Contains(low, word) {
				order = append(order, i, i-1, i+1, i-2, i+2)
				break
			}
		}
	}
	for i := range lines {
		order = append(order, i)
	}
	selected := map[int]bool{}
	var indices []int
	remaining := excerptBudget
	for _, i := range order {
		if i < 0 || i >= len(lines) || selected[i] || lines[i] == "" {
			continue
		}
		n := utf8.RuneCountInString(lines[i]) + 4
		if n > remaining {
			continue
		}
		selected[i] = true
		remaining -= n
		indices = append(indices, i)
	}
	sort.Ints(indices)
	var b strings.Builder
	for j, i := range indices {
		if j > 0 {
			b.WriteByte('\n')
			if i != indices[j-1]+1 {
				b.WriteString("…\n")
			}
		}
		b.WriteString(lines[i])
	}
	return b.String()
}
