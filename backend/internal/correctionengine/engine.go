package correctionengine

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/seo"
)

type draft struct {
	in     Input
	result Result
}

// Run 全文核查后只对定位到具体原文的缺口尝试一次补读。
func Run(ctx context.Context, in Input, call Call) (Result, error) {
	return run(ctx, in, call, policyfetch.ReadEvidence)
}

// Probe 只探测渠道本身的检索能力，不补读或追加请求。
func Probe(ctx context.Context, in Input, call Call) (Result, error) {
	return run(ctx, in, call, nil)
}

func run(ctx context.Context, in Input, call Call, read evidenceReader) (Result, error) {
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
	d := draft{in: in, result: Result{Findings: []Finding{}, Limits: []string{}}}
	answer, refs, err := inquire(ctx, call, in)
	if err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := supplement(ctx, in, &answer, refs, call, read); err != nil {
		return Result{}, err
	}
	d.result.Proposed = len(answer.Items)
	d.collect(answer, refs)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	d.removeConflicts()
	d.checkMergedSafety()
	d.restoreBoundaries(answer.Items)
	return d.result, nil
}

// 只有最终保留的改句才能承载随附风险。被拒的候选不能使相应提示消失。
func (d *draft) restoreBoundaries(items []proposal) {
	for _, p := range items {
		risk := p.boundary()
		if risk == "" || p.Line == nil || *p.Line < 0 || *p.Line >= len(d.in.Lines) || !validBoundary(risk) {
			continue
		}
		if !slices.ContainsFunc(d.result.Findings, func(f Finding) bool {
			return f.Line == *p.Line && f.Quote == p.Quote && f.Fix == p.Fix && f.Boundary == risk
		}) {
			d.limit("【依据不足】" + location(*p.Line) + "保留原文时需核对：" + risk)
		}
	}
}

func validBoundary(s string) bool {
	return s == "" || safe(s, 210) && !hidden.MatchString(s)
}

func location(line int) string {
	if line == 0 {
		return "标题"
	}
	return fmt.Sprintf("第 %d 段", line)
}

func where(line int, text string) string {
	r := []rune(text)
	if len(r) > 34 {
		text = string(r[:34]) + "…"
	}
	return location(line) + "「" + text + "」"
}

func (d *draft) limit(text string) {
	d.result.Partial = true
	if len(d.result.Limits) < 40 && !slices.Contains(d.result.Limits, text) {
		d.result.Limits = append(d.result.Limits, text)
	}
}

// removeConflicts 按原文位置合并完全相同的改句。相交的不同替换整组撤回，不能由返回顺序决定。
func (d *draft) removeConflicts() {
	rows := d.result.Findings
	start := func(f Finding) int { return strings.Index(d.in.Lines[f.Line], f.Quote) }
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Line != rows[j].Line {
			return rows[i].Line < rows[j].Line
		}
		return start(rows[i]) < start(rows[j])
	})
	d.result.Findings = rows[:0]
	for len(rows) > 0 {
		first := rows[0]
		end := start(first) + len(first.Quote)
		conflict := false
		rows = rows[1:]
		for len(rows) > 0 && rows[0].Line == first.Line && start(rows[0]) < end {
			next := rows[0]
			if first.Quote != next.Quote || first.Fix != next.Fix {
				conflict = true
			}
			end = max(end, start(next)+len(next.Quote))
			rows = rows[1:]
		}
		if conflict {
			d.limit("【改句校验】" + where(first.Line, first.Quote) + "附近的修改范围重叠，无法同时替换，已保留原文。")
		} else {
			d.result.Findings = append(d.result.Findings, first)
		}
	}
}

func (d *draft) collect(s survey, refs references) {
	for i, v := range s.Limits {
		if note, ok := s.reviewed[i]; ok {
			if note != "" {
				d.limit(note)
			}
			continue
		}
		if safe(v, 230) && !hidden.MatchString(v) {
			d.limit(policyLimit(v))
		} else {
			d.limit("未核实事项的说明无法安全展示，请检查技能输出后重试。")
		}
	}
	for _, p := range s.Items {
		if p.Line == nil || *p.Line < 0 || *p.Line >= len(d.in.Lines) {
			d.limit("【改句校验】有建议缺少有效段落编号，已保留对应原文。")
			continue
		}
		f, reason := prepare(d.in.Lines[*p.Line], p)
		if reason != "" {
			d.limit("【改句校验】" + location(*p.Line) + reason + "，已保留原文。")
			continue
		}
		if len(p.Sources) == 0 {
			d.limit("【引用校验】" + where(f.Line, f.Quote) + "缺少必要引文，保留原文。")
			continue
		}
		for _, src := range p.Sources {
			source, problem := src.cite(refs)
			if problem != "" {
				d.limit("【引用校验】" + where(f.Line, f.Quote) + problem + "，保留原文。")
				f.Sources = nil
				break
			}
			if !slices.Contains(f.Sources, source) {
				f.Sources = append(f.Sources, source)
			}
		}
		if len(f.Sources) > 0 {
			d.result.Findings = append(d.result.Findings, f)
		}
	}
}

// hidden 标识送审前替换网址、联系方式、损坏字符和整段内容的占位符。
var hidden = regexp.MustCompile(`【(?:网址已隐藏|联系方式已隐藏|字符损坏|该段已隐藏)】`)

// prepare 校验候选格式、唯一替换位置和安全性，保留模型返回的原句和改句。
func prepare(raw string, p proposal) (Finding, string) {
	var empty Finding
	if !safeOriginal(p.Quote) || !safe(p.Fix, 870) || !safe(p.Basis, 340) || !safe(p.Problem, 340) || !validBoundary(p.boundary()) ||
		strings.ContainsAny(p.Fix, "\r\n") || hidden.MatchString(p.Quote) || hidden.MatchString(p.Fix) ||
		p.Priority != "" && p.Priority != "优先改" && p.Priority != "时效更新" && p.Priority != "补限定" {
		return empty, "的改句、说明或标记未通过格式与隐私校验"
	}
	at := strings.Index(raw, p.Quote)
	if at < 0 {
		return empty, "未找到逐字一致的原句"
	}
	if at != strings.LastIndex(raw, p.Quote) {
		return empty, "有多处相同原句，无法确定替换位置"
	}
	if p.Quote == p.Fix {
		return empty, "的改句与原文相同"
	}
	if seo.HasCredential(raw[:at] + p.Fix + raw[at+len(p.Quote):]) {
		return empty, "的替换会产生疑似凭据"
	}
	return Finding{
		Line:     *p.Line,
		Quote:    p.Quote,
		Fix:      p.Fix,
		Basis:    p.Basis,
		Boundary: p.boundary(),
		Priority: p.Priority,
		Problem:  p.Problem,
	}, ""
}
