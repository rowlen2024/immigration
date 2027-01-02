// Package correction 协调已保存文章的联网纠错、原文定位与草稿生成。
package correction

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/writing"
)

type span struct {
	start, end int // 原始 HTML 中的字节位置
	offset     int // 该行内解码后的字节位置
	text       string
	section    int // 每个链接起止标签都划开边界，空锚点也不可跨越
}
type document struct {
	// textOnly 表示历史提取文本，不具备网页定位与链接信息。
	textOnly    bool
	lines       []string
	nodes       [][]span
	raw         string
	omittedText bool  // 跳过的区域中存在可能属于正文的文字
	textLinks   []int // 原本有可见文字的链接，不含图标、图片等空文本链接
}

const hidden = "【该段已隐藏】"

func invalidDocument() error {
	return &ai.Error{Code: 422, Message: "文章正文为空、过长或无法解析。请先保存有效的正文。"}
}

// 记录原始字节范围。拆分段落与单元格，不要求表头，不把图片、属性、脚本发给模型。
func parse(title, body string) (*document, error) {
	if len(body) > 4<<20 || !utf8.ValidString(title+body) || strings.TrimSpace(title) == "" {
		return nil, invalidDocument()
	}
	d := &document{lines: []string{title}, nodes: [][]span{nil}, raw: body}
	var line strings.Builder
	var parts []span
	flush := func() {
		if strings.TrimSpace(line.String()) != "" {
			d.lines = append(d.lines, line.String())
			d.nodes = append(d.nodes, parts)
		}
		line.Reset()
		parts = nil
	}
	z := html.NewTokenizer(strings.NewReader(body))
	at := 0
	skip := ""
	depth, componentDepth := 0, 0
	link, section := 0, 0
	for {
		typ := z.Next()
		start := at
		at += len(z.Raw())
		if typ == html.ErrorToken {
			if z.Err() != io.EOF || skip != "" {
				return nil, invalidDocument()
			}
			break
		}
		if typ == html.TextToken {
			if skip != "" {
				// 非正文组件和空的隐藏容器不影响核查范围，不保存被跳过的原文。
				if componentDepth == 0 && len(bytes.TrimSpace(z.Text())) > 0 {
					d.omittedText = true
				}
				continue
			}
			txt := string(z.Text())
			if txt != "" {
				parts = append(parts, span{start, at, line.Len(), txt, section})
				if link != 0 && strings.TrimSpace(txt) != "" &&
					(len(d.textLinks) == 0 || d.textLinks[len(d.textLinks)-1] != link) {
					d.textLinks = append(d.textLinks, link)
				}
				line.WriteString(txt)
			}
			continue
		}
		if typ != html.StartTagToken && typ != html.EndTagToken && typ != html.SelfClosingTagToken {
			continue
		}
		node := z.Token()
		tag := node.Data
		if skip == "" && typ != html.EndTagToken && !readable(node) {
			flush()
			if typ != html.StartTagToken || voidTag(tag) {
				continue
			}
			skip = tag
		}
		if skip != "" {
			// 隐藏区域里也可能嵌有脚本、图标等组件，只有组件外的文字才算漏查。
			if nonBodyTag(tag) {
				switch typ {
				case html.StartTagToken:
					componentDepth++
				case html.EndTagToken:
					componentDepth = max(0, componentDepth-1)
				}
			}
			if typ == html.StartTagToken && tag == skip {
				depth++
			}
			if typ == html.EndTagToken && tag == skip {
				depth--
				if depth == 0 {
					skip, componentDepth = "", 0
				}
			}
			continue
		}
		switch tag {
		case "a":
			section++
			if typ == html.StartTagToken {
				link = section
			} else if typ == html.EndTagToken {
				link = 0
			}
		case "br", "img", "hr", "p", "div", "blockquote", "li", "ul", "ol", "td", "th", "tr", "table", "caption", "h1", "h2", "h3", "h4", "h5", "h6", "section", "article", "header", "footer", "address", "figure", "figcaption", "dl", "dt", "dd", "main", "aside":
			flush()
		}
	}
	flush()
	if len(d.lines) < 2 || len(d.lines) > 1200 || utf8.RuneCountInString(strings.Join(d.lines, "")) > 20000 {
		return nil, invalidDocument()
	}
	return d, nil
}

var (
	numberTail   = regexp.MustCompile(`[0-9０-９][0-9０-９\s.()（）+‑-]*$`)
	numberHead   = regexp.MustCompile(`^[\s.()（）+‑-]*[0-9０-９][0-9０-９\s.()（）+‑-]*`)
	dollarAmount = regexp.MustCompile(`^(?:US)?\$\s*[1-9]\d{0,2}(?:,\d{3}){1,3}(?:\.\d{2})?$`)
)

// 仅当两栏完全是千分位美元值和有效的日期区间时，保留各自的语义边界。
func amountAndDates(left, right string) bool {
	if !dollarAmount.MatchString(strings.TrimSpace(left)) {
		return false
	}
	start, end, ok := strings.Cut(right, "至")
	if !ok {
		return false
	}
	a, e := time.Parse(time.DateOnly, strings.TrimSpace(start))
	b, f := time.Parse(time.DateOnly, strings.TrimSpace(end))
	return e == nil && f == nil && !b.Before(a)
}

func scanBoundaries(lines []string) string {
	var out strings.Builder
	for i, line := range lines {
		if i > 0 {
			if amountAndDates(lines[i-1], line) {
				out.WriteString("。")
			} else {
				out.WriteByte('\n')
			}
		}
		out.WriteString(line)
	}
	return out.String()
}

// 电话可能被换行、粗体、表格拆分。连续数字按组检查，即使其中一段已被隐藏，
// 也不能把其余号码片段发给模型。
func splitNumbers(raw []string) map[int]bool {
	blocked := map[int]bool{}
	for i := 0; i+1 < len(raw); i++ {
		value := numberTail.FindString(raw[i])
		if value == "" {
			continue
		}
		for j := i + 1; j < len(raw) && len(value) <= 80; j++ {
			if amountAndDates(raw[j-1], raw[j]) {
				break
			}
			next := numberHead.FindString(raw[j])
			if next == "" {
				break
			}
			value += next
			if seo.Sensitive(value) {
				for k := i; k <= j; k++ {
					blocked[k] = true
				}
			}
			if next != raw[j] {
				break
			}
		}
	}
	return blocked
}

func (d *document) masked() ([]string, []string, error) {
	lines := make([]string, len(d.lines))
	var limits []string
	if d.omittedText {
		limits = append(limits, "【脱敏保护】隐藏、折叠等区域含有可能属于正文的文字，未送模型核查，已保留原文。")
	}
	visible := 0
	joined := splitNumbers(d.lines)
	for i, raw := range d.lines {
		txt, ok := writing.MaskArticleText(raw)
		if joined[i] || !ok || !ai.SafeText(txt) || strings.Contains(txt, hidden) {
			lines[i] = hidden
			limits = append(limits, fmt.Sprintf("【脱敏保护】第 %d 段含无法安全外发的内容，保留原文。", i))
		} else {
			lines[i] = txt
			if i > 0 {
				visible++
			}
		}
	}
	if visible == 0 || seo.HasCredential(strings.Join(lines, "")) || seo.Sensitive(scanBoundaries(lines)) {
		return nil, nil, &ai.Error{Code: 422, Message: "未能安全分离正文与私密内容，未发送文章。"}
	}
	return lines, limits, nil
}

type replacement struct {
	start, end int
	fix        string
}

func replace(raw string, edits []replacement) (string, error) {
	slices.SortFunc(edits, func(i, j replacement) int { return i.start - j.start })
	var b strings.Builder
	at := 0
	for _, e := range edits {
		if e.start < at || e.start >= e.end || e.end > len(raw) {
			return "", ai.ErrConflict
		}
		b.WriteString(raw[at:e.start])
		b.WriteString(e.fix)
		at = e.end
	}
	b.WriteString(raw[at:])
	return b.String(), nil
}

var errLink = &ai.Error{Code: 409, Message: "改动跨越链接边界或会清空链接文字，已保留原文。"}

// 引用常含定位所需的上下文，仅将真正变化的字符写回。所有坐标仍指向原行。
func textChange(line string, nodes []span, original replacement) (replacement, error) {
	e := original
	for e.start < e.end && len(e.fix) > 0 {
		c, n := utf8.DecodeRuneInString(line[e.start:e.end])
		d, _ := utf8.DecodeRuneInString(e.fix)
		if c != d {
			break
		}
		e.start += n
		e.fix = e.fix[n:]
	}
	for e.start < e.end && len(e.fix) > 0 {
		c, n := utf8.DecodeLastRuneInString(line[e.start:e.end])
		d, _ := utf8.DecodeLastRuneInString(e.fix)
		if c != d {
			break
		}
		e.end -= n
		e.fix = e.fix[:len(e.fix)-n]
	}
	lo, hi := e.start, e.end
	if lo == hi {
		// 纯插入借用引文中的一个相邻字符作锚点。两侧都在引文中时，
		// 需确认两者属于同一链接或均为正文，不猜测新字能否点击。
		if lo > original.start {
			_, n := utf8.DecodeLastRuneInString(line[original.start:lo])
			lo -= n
		}
		if hi < original.end {
			_, n := utf8.DecodeRuneInString(line[hi:original.end])
			hi += n
			e.fix += line[e.end:hi]
			e.end = hi
		} else {
			e.fix = line[lo:e.start] + e.fix
			e.start = lo
		}
	}
	section := -1
	for _, p := range nodes {
		if hi <= p.offset || lo >= p.offset+len(p.text) {
			continue
		}
		if section != -1 && section != p.section {
			return replacement{}, errLink
		}
		section = p.section
	}
	return e, nil
}

// 仅修改唯一定位的纯文本，不从模型接收标记。跨内联元素时保留所有原始标签和属性。
func (d *document) apply(items []ce.Finding) ([]string, string, error) {
	groups := make([][]replacement, len(d.lines))
	for _, f := range items {
		if f.Line < 0 || f.Line >= len(d.lines) || strings.TrimSpace(f.Quote) == "" || strings.TrimSpace(f.Fix) == "" ||
			!seo.ValidMaterialText(f.Fix, 5000) || strings.ContainsAny(f.Fix, "\r\n") || f.Quote == f.Fix {
			return nil, "", ai.ErrConflict
		}
		raw := d.lines[f.Line]
		start := strings.Index(raw, f.Quote)
		if start < 0 || start != strings.LastIndex(raw, f.Quote) {
			return nil, "", ai.ErrConflict
		}
		safe, ok := writing.MaskArticleText(raw)
		if !ok || !strings.Contains(safe, f.Quote) || strings.Contains(f.Fix, "已隐藏】") || strings.Contains(f.Fix, "【字符损坏】") {
			return nil, "", ai.ErrConflict
		}
		groups[f.Line] = append(groups[f.Line], replacement{start, start + len(f.Quote), f.Fix})
	}
	lines := slices.Clone(d.lines)
	var patches []replacement
	for i, g := range groups {
		if len(g) == 0 {
			continue
		}
		val, err := replace(lines[i], g)
		if err != nil || i == 0 && utf8.RuneCountInString(val) > 255 || strings.TrimSpace(val) == "" {
			return nil, "", ai.ErrConflict
		}
		masked, ok := writing.MaskArticleText(val)
		if !ok || !ai.SafeText(masked) || !preservesMasks(lines[i], masked, g) {
			return nil, "", ai.ErrConflict
		}
		lines[i] = val
		if d.textOnly {
			continue
		}
		for j, e := range g {
			g[j], err = textChange(d.lines[i], d.nodes[i], e)
			if err != nil {
				return nil, "", err
			}
		}
		for _, piece := range d.nodes[i] {
			var edits []replacement
			for _, e := range g {
				lo := max(0, e.start-piece.offset)
				hi := min(len(piece.text), e.end-piece.offset)
				if lo >= hi {
					continue
				}
				value := ""
				if e.start >= piece.offset {
					value = e.fix
				}
				edits = append(edits, replacement{lo, hi, value})
			}
			if len(edits) > 0 {
				text, err := replace(piece.text, edits)
				if err != nil {
					return nil, "", err
				}
				patches = append(patches, replacement{piece.start, piece.end, html.EscapeString(text)})
			}
		}
	}
	if d.textOnly {
		return lines, "", nil
	}
	htmlBody, err := replace(d.raw, patches)
	if err != nil {
		return nil, "", err
	}
	verify, err := parse(lines[0], htmlBody)
	if err != nil || !slices.Equal(verify.lines, lines) {
		return nil, "", ai.ErrConflict
	}
	if !slices.Equal(verify.textLinks, d.textLinks) {
		return nil, "", errLink
	}
	return lines, htmlBody, nil
}

// 脱敏后的改稿应当与脱敏底稿执行相同替换所得的文字完全一致。
// 可防止改动周边文字后，原电话、网址标记消失或新增。
func preservesMasks(before, masked string, changes []replacement) bool {
	safe, ok := writing.MaskArticleText(before)
	if !ok {
		return false
	}
	var edits []replacement
	for _, e := range changes {
		q := before[e.start:e.end]
		n := strings.Index(safe, q)
		if n < 0 || n != strings.LastIndex(safe, q) {
			return false
		}
		edits = append(edits, replacement{n, n + len(q), e.fix})
	}
	expected, err := replace(safe, edits)
	return err == nil && expected == masked
}

// 逐项排除歧义或相互覆盖的片段，避免一处不安全的建议阻断整篇。
func (d *document) vetted(result ce.Result) ce.Result {
	accepted := make([]ce.Finding, 0, len(result.Findings))
	for _, f := range result.Findings {
		tentative := append(accepted, f)
		if _, _, err := d.apply(tentative); err != nil || len(f.Sources) == 0 {
			result.Partial = true
			reason := "建议无法安全写回或缺少依据，已保留原文。"
			if d.textOnly {
				reason = "建议无法安全替换原文或缺少依据，已保留原文。"
			}
			if err == errLink {
				reason = errLink.Message
			}
			result.Limits = append(result.Limits, fmt.Sprintf("【写回校验】第 %d 段的%s", f.Line, reason))
			if f.Boundary != "" {
				result.Limits = append(result.Limits, fmt.Sprintf("【依据不足】第 %d 段保留原文时需核对：%s", f.Line, f.Boundary))
			}
			continue
		}
		accepted = tentative
	}
	result.Findings = accepted
	return result
}

func eligible(p model.Page) bool {
	return (p.PageType == "news" || p.PageType == "default") && strings.Trim(strings.TrimSpace(p.Slug), "/") != "about"
}
