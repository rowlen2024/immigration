package correctionengine

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/seo"
)

const maxFindings = 48

// Run 只转交模型提出、可精确定位、官方正文能复取、经独立全文校稿同意的修改。
// 正常 1 次联网和 1 次校稿。复杂文章最多 4 次分段调查、1 次定向补查、1 次校稿。
func Run(ctx context.Context, in Input, call Call) (Result, error) {
	return run(ctx, in, call, fetch)
}

type draft struct {
	in      Input
	pages   library
	edits   []Finding
	missing []gap
	result  Result
}

type gap struct {
	excerpt passage
	reason  string
}

func run(ctx context.Context, in Input, call Call, read readPage) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if call == nil || len(in.Lines) == 0 || len(in.Lines) > 1201 || len(in.Date) > 32 || len(in.Published) > 64 ||
		seo.Sensitive(in.Date) || seo.Sensitive(in.Published) {
		return Result{}, ErrInput
	}
	chars := 0
	for _, line := range in.Lines {
		chars += utf8.RuneCountInString(line)
		if chars > 24000 || !utf8.ValidString(line) || seo.HasCredential(line) {
			return Result{}, ErrInput
		}
	}
	if chars == 0 {
		return Result{}, ErrInput
	}
	d := draft{in: in, pages: make(library), result: Result{Findings: []Finding{}, Limits: []string{}}}
	spans := plan(in.Lines, chars)
	for _, span := range spans {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		answer, refs, err := d.investigate(ctx, call, span.instruction(), nil)
		if err != nil {
			return Result{}, err
		}
		d.collect(ctx, answer, refs, span, read)
	}

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if len(d.missing) > 0 {
		gaps := make([]passage, 0, len(d.missing))
		for _, g := range d.missing {
			if !d.covers(g.excerpt) && !slices.Contains(gaps, g.excerpt) {
				gaps = append(gaps, g.excerpt)
			}
		}
		if len(gaps) > 0 {
			focus := "针对 recheck 指出的原句换用可回读的主管机关直接证据。尤其复查各语言版本中的权威原文、日期与适用人群。已证实的其他项不重复。"
			second, refs, err := d.investigate(ctx, call, focus, gaps)
			if err != nil {
				return Result{}, err
			}
			d.collect(ctx, second, refs, interval{0, len(in.Lines) - 1}, read)
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	for _, g := range d.missing {
		if !d.covers(g.excerpt) {
			d.limit(where(g.excerpt.Line, g.excerpt.Text) + g.reason)
		}
	}
	sort.SliceStable(d.edits, func(i, j int) bool {
		a, b := d.edits[i], d.edits[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return strings.Index(in.Lines[a.Line], a.Quote) < strings.Index(in.Lines[b.Line], b.Quote)
	})
	if len(d.edits) > 0 {
		if err := d.proofread(ctx, call); err != nil {
			return Result{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return d.result, nil
}

// 按行权重划分重点区间。模型每轮仍获得完整上下文。单一长段不拆字串。
func plan(lines []string, chars int) []interval {
	n := min(4, len(lines), max(1, (chars+3399)/3400, (len(lines)+69)/70))
	total := chars + len(lines)*14
	var spans []interval
	accumulated, start := 0, 0
	for i, line := range lines {
		accumulated += utf8.RuneCountInString(line) + 14
		if len(spans) < n-1 && accumulated*n >= total*(len(spans)+1) && i < len(lines)-1 {
			spans = append(spans, interval{start, i})
			start = i + 1
		}
	}
	return append(spans, interval{start, len(lines) - 1})
}

func where(line int, text string) string {
	label := "标题"
	if line > 0 {
		label = fmt.Sprintf("第 %d 段", line)
	}
	r := []rune(text)
	if len(r) > 34 {
		text = string(r[:34]) + "…"
	}
	return label + "「" + text + "」"
}

func (d *draft) limit(text string) {
	d.result.Partial = true
	if len(d.result.Limits) < 40 && !slices.Contains(d.result.Limits, text) {
		d.result.Limits = append(d.result.Limits, text)
	}
}

func (d *draft) covers(g passage) bool {
	for _, e := range d.edits {
		if e.Line == g.Line && (strings.Contains(g.Text, e.Quote) || strings.Contains(e.Quote, g.Text)) {
			return true
		}
	}
	return false
}

func (d *draft) overlaps(f Finding) bool {
	line := d.in.Lines[f.Line]
	b := strings.Index(line, f.Quote)
	for _, a := range d.edits {
		if a.Line != f.Line {
			continue
		}
		x := strings.Index(line, a.Quote)
		if x < b+len(f.Quote) && b < x+len(a.Quote) {
			return true
		}
	}
	return false
}

func (d *draft) collect(ctx context.Context, s survey, refs references, span interval, read readPage) {
	for _, v := range s.Limits {
		if safe(v, 230) && strings.TrimSpace(v) != "无" {
			d.limit(v)
		}
	}
	type request struct {
		ref   trace
		quote string
	}
	type candidate struct {
		f    Finding
		refs []request
	}
	var pending []candidate
	var targets []string
	for _, p := range s.Items {
		if p.Line == nil || *p.Line < 0 || *p.Line >= len(d.in.Lines) {
			d.limit("有建议缺少有效段落编号，已保留对应原文。")
			continue
		}
		if *p.Line < span.start || *p.Line > span.end {
			continue
		}
		if outOfScope(p.Quote) || eventCommentary(d.in.Lines[0], p.Quote) {
			continue
		}
		line := d.in.Lines[*p.Line]
		if caseNarrative(line, p.Quote) || serviceOrOpinion(line, p.Quote, p.Fix) {
			continue
		}
		if urgency.MatchString(p.Fix) && !urgency.MatchString(p.Quote) {
			d.limit(where(*p.Line, p.Quote) + "依据未能确认当前是否仍在办理窗口，不新增时限紧迫性判断。")
			continue
		}
		f, ok := prepare(line, p)
		if !ok {
			d.limit(fmt.Sprintf("第 %d 行的改句无法安全嵌入原文，已撤回。", *p.Line))
			continue
		}
		if why := unsafeContext(d.in.Lines, f); why != "" {
			d.limit(where(f.Line, f.Quote) + why)
			continue
		}
		item := candidate{f: f}
		for _, src := range p.Sources {
			if len(item.refs) >= 3 {
				break
			}
			ref, ok := refs[strings.TrimSuffix(approved(src.URL), "/")]
			if !ok || !safe(src.Quote, 240) {
				continue
			}
			item.refs = append(item.refs, request{ref, src.Quote})
			targets = append(targets, ref.target)
		}
		pending = append(pending, item)
	}

	d.pages.load(ctx, targets, read)
	for _, item := range pending {
		f := item.f
		if d.overlaps(f) {
			continue
		}
		if len(d.edits) >= maxFindings {
			d.limit("本篇修改较多，超出本次复核范围的段落保持原文。")
			break
		}
		reason := "没有在本轮检索记录中找到可核实的官方依据，保留原文。"
		for _, r := range item.refs {
			doc := d.pages[r.ref.target]
			source, ok := evidence(doc, r.ref.target, r.quote)
			if !ok {
				switch {
				case doc.Text != "":
					reason = "官网正文未匹配到对应引文"
				case r.ref.opened:
					reason = "有工具读页记录，但未能独立复取官方正文"
				default:
					reason = "检索到官方链接，但未能独立复取正文"
				}
				u, _, _ := strings.Cut(r.ref.target, "?")
				if len(u) > 170 {
					u = strings.Split(u, "/")[2]
				}
				reason += "，保留原文。来源线索 " + u
				continue
			}
			if !slices.Contains(f.Sources, source) {
				f.Sources = append(f.Sources, source)
			}
		}
		if len(f.Sources) > 0 && !requiresOriginal(f) {
			d.edits = append(d.edits, f)
		} else {
			if len(f.Sources) > 0 {
				reason = "期限或权利义务需要具有约束力的原文支持，现有译文不足以确定，保留原文。"
			}
			d.missing = append(d.missing, gap{passage{f.Line, f.Quote}, reason})
		}
	}
}

var (
	hidden           = regexp.MustCompile(`【(?:网址已隐藏|联系方式已隐藏|字符损坏|该段已隐藏)】`)
	editorial        = regexp.MustCompile(`(?:我们(?:建议|认为|判断|预测|预计|推荐|提醒|协助|已协助|承诺|服务)|笔者|小编|业内人士|在我看来|个人观点|我们团队|本公司|我司|申请案例|客户案例|成功案例|往届客户|客户好评|获批率|成功率|服务承诺|服务优势|全程陪伴|欢迎咨询|扫码咨询|联系我们|一对一咨询|本次活动|活动现场|主讲嘉宾|本次讲座|沙龙回顾)`)
	introduced       = regexp.MustCompile(`(?:建议咨询|以官方.{0,12}为准|咨询专业人士|仅供参考|本文不构成|过往业绩|联系我们|审核提示|待核实|暂无法核实|【核查|【更新|【更正)`)
	awkward          = regexp.MustCompile(`(?:[，。？！；：、][，。？！；：、]|(?:可能|必须|应当|需|需要|如果|将|可|可以|属于|按照|依据|包括|改为|视为|或者|并且)[，。；]|(?:可能){2}|(?:需要){2}|(?:可以){2})`)
	authorityVersion = regexp.MustCompile(`(?i)^https://www\.newcies\.gov\.hk/media/[^/]+/scheme-rule-(?:sc|tc)\.pdf$`)
	deadline         = regexp.MustCompile(`起算|起计|接获|收到|送达|通知日|通知当日|截止日|另行顺延|自动延期|开始计算`)
)

func outOfScope(q string) bool { return hidden.MatchString(q) || editorial.MatchString(q) }

var (
	eventTitle  = regexp.MustCompile(`活动回顾|圆满(?:落幕|举办|举行|收官)|私享会|研讨会|交流会|讲座回顾|沙龙纪实`)
	caseSubject = regexp.MustCompile(`客户|个案|一家(?:人|三口|四口)|[\p{Han}A-Z](?:先生|女士|同学)|申请人本人`)
	outcome     = regexp.MustCompile(`无法顺利|未能|为其|为您|协助|帮助|顺利|成功|失败|获批|拒签|被拒|拿到|已获|落地|耽误|导致|最终|获发|不满足|未满足`)
	urgency     = regexp.MustCompile(`临近|倒计时|趁早|尽快|争取|抢占|把握机会|窗口期将|即将截止|最后机会`)
	trend       = regexp.MustCompile(`倒计时|大趋势|新趋势|新时代|变革期|风口|势在必行|大势所趋|全面提速|加速落地`)
	concrete    = regexp.MustCompile(`(?:\d+|[一二三四五六七八九十]+)\s*(?:个?月|年|日|天|周|万|亿|元|%|％)|必须|不得|一律|法定|无条件|自动获|免签|免税|申请资格|获批条件`)
)

// 一般政策的适用条件不能用于倒推客户个案的成败。按分句区分相邻的独立规则。
func caseNarrative(line, quote string) bool {
	start := strings.Index(line, quote)
	if start < 0 || quote == "" {
		return false
	}
	left, right := line[:start], line[start+len(quote):]
	separators := "，。；！？,;!?"
	if pos := strings.LastIndexAny(left, separators); pos >= 0 {
		_, width := utf8.DecodeRuneInString(left[pos:])
		left = left[pos+width:]
	}
	if pos := strings.IndexAny(right, separators); pos >= 0 {
		right = right[:pos]
	}
	clause := left + quote + right
	return caseSubject.MatchString(clause) && outcome.MatchString(clause)
}

// 活动稿中的趋势概述没有具体生效日或权利义务时无需改写。
func eventCommentary(title, quote string) bool {
	return eventTitle.MatchString(title) && trend.MatchString(quote) && !concrete.MatchString(quote)
}

// 复核起算点会改变读者的期限。须对照具有效力的版本，不能单凭中文译本修改。
// 香港新资本投资者入境计划规则 1.5 指定英文为准；下列校验不推导具体起算日。
func requiresOriginal(f Finding) bool {
	if !deadline.MatchString(f.Quote + f.Fix + f.Problem) {
		return false
	}
	translated := false
	for _, s := range f.Sources {
		if strings.HasPrefix(s.URL, "https://www.newcies.gov.hk/media/") && strings.HasSuffix(s.URL, "/scheme-rule-en.pdf") {
			return false
		}
		if authorityVersion.MatchString(s.URL) {
			translated = true
		}
	}
	return translated
}

func prepare(raw string, p proposal) (Finding, bool) {
	var empty Finding
	if !safe(p.Quote, 700) || !safe(p.Fix, 870) || !safe(p.Basis, 340) || !safe(p.Problem, 340) ||
		strings.ContainsAny(p.Fix, "\r\n") || hidden.MatchString(p.Fix) || introduced.MatchString(p.Fix) ||
		p.Priority != "优先改" && p.Priority != "时效更新" && p.Priority != "补限定" {
		return empty, false
	}
	at := strings.Index(raw, p.Quote)
	if at < 0 || at != strings.LastIndex(raw, p.Quote) || normalize(p.Quote) == normalize(p.Fix) {
		return empty, false
	}
	end := at + len(p.Quote)
	if strings.HasSuffix(p.Fix, "。") && end < len(raw) && strings.ContainsRune("。！？，；、：", []rune(raw[end:])[0]) {
		p.Fix = strings.TrimSuffix(p.Fix, "。")
	}
	if strings.TrimSpace(p.Fix) == "" || normalize(p.Fix) == normalize(p.Quote) {
		return empty, false
	}
	result := raw[:at] + p.Fix + raw[end:]
	if seo.HasCredential(result) || badJoin(raw, result) {
		return empty, false
	}
	return Finding{Line: *p.Line, Quote: p.Quote, Fix: p.Fix, Basis: p.Basis, Priority: p.Priority, Problem: p.Problem}, true
}

func badJoin(raw, after string) bool {
	for _, s := range awkward.FindAllString(after, -1) {
		if !strings.Contains(raw, s) {
			return true
		}
	}
	return false
}
