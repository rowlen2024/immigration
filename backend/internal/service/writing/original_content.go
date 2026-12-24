//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  已保存原文的只读分段和送审检查
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/seo"
	"mygo-immigration/backend/internal/service/ai"
)

var (
	errOriginalStructure = &ai.Error{Code: 422, Message: "原文含隐藏内容或无法完整读取的结构，请先核对正文"}
	errOriginalTable     = &ai.Error{Code: 422, Message: "原文表格无法确定表头或列边界，请先核对表格"}
	errOriginalLength    = &ai.Error{Code: 422, Message: "原文超过 24 批，或有超过 4000 字且无法安全断句的内容"}
	originalFAQ          = regexp.MustCompile(`(?i)^[QA问答]\s*[:：]`)
	originalQuestion     = regexp.MustCompile(`(?i)^[Q问]\s*[:：]`)
	originalContinuation = regexp.MustCompile(`(?i)^(?:但|而|或|且|除|仅|不|否则|前提|条件|特别|注意|其中|例外|也|如|若|注[:：]|[A答]\s*[:：])`)
	originalVisibleStyle = regexp.MustCompile(`^(?:display\s*:\s*(?:block|inline|inline-block|flex|grid|table|list-item)|visibility\s*:\s*visible|opacity\s*:\s*1)\s*(?:!\s*important)?$`)
)

// originalReviewParts 只取数据库正文的文字节点，不回写 HTML，不读取图片、链接目标或嵌入地址。
func originalReviewParts(content string) ([][]dto.WritingBlock, error) {
	if !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return nil, errOriginalStructure
	}
	root, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return nil, errOriginalStructure
	}
	var doc originalDocument
	if err := doc.read(root, "paragraph"); err != nil {
		return nil, err
	}
	if len(doc.blocks) == 0 {
		return nil, &ai.Error{Code: 422, Message: "原文没有可审核的正文文字"}
	}
	return originalBatches(doc.blocks)
}

func originalBatches(blocks []dto.WritingBlock) ([][]dto.WritingBlock, error) {
	var parts [][]dto.WritingBlock
	for len(blocks) > 0 {
		if len(parts) == 24 {
			return nil, errOriginalLength
		}
		n, size := 0, 0
		for n < len(blocks) {
			block := blocks[n]
			count, cost := 1, utf8.RuneCountInString(block.Text)
			// 一问一答能够放入同一批时，不把问题留在上一批末尾。
			if n+1 < len(blocks) && originalQuestion.MatchString(block.Text) {
				next := blocks[n+1]
				pair := cost + 1 + utf8.RuneCountInString(next.Text)
				if next.Kind == "faq" && !originalQuestion.MatchString(next.Text) && pair <= 4000 {
					count, cost = 2, pair
				}
			}
			if n+count > 24 || size+cost > 4000 {
				break
			}
			n, size = n+count, size+cost+1
		}
		if n == 0 {
			return nil, errOriginalLength
		}
		if err := validateWritingBlocks(parts, blocks[:n]); err != nil {
			return nil, err
		}
		parts = append(parts, blocks[:n:n])
		blocks = blocks[n:]
	}
	// 逐块和整篇都要检查，避免段落、表格分隔符和批次拆散联系方式或凭据。
	// 正文有需要脱敏的部分时整篇拒绝，不能把删减后的稿件算作原文。
	text := writingText(parts)
	if !seo.ValidMaterialText(text, 24*4000+23) || redactWritingField(text) != strings.Join(strings.Fields(text), " ") ||
		strings.Contains(text, " / ") && seo.Sensitive(strings.ReplaceAll(text, " / ", "\n")) {
		return nil, ai.ErrBlocked
	}
	return parts, nil
}

type originalDocument struct {
	line   strings.Builder
	blocks []dto.WritingBlock
}

// 对无法确认可见性的内容整稿阻断，不静默跳段后签发全文审核记录。
func originalReadable(n *html.Node) bool {
	switch n.Data {
	case "script", "style", "template", "noscript", "title", "object", "svg", "form", "nav", "footer", "aside",
		"pre", "code", "details", "dialog", "select", "textarea", "datalist":
		return false
	}
	for _, a := range n.Attr {
		switch a.Key {
		case "inert", "hidden":
			return false
		case "aria-hidden":
			if strings.EqualFold(strings.TrimSpace(a.Val), "true") {
				return false
			}
		case "class":
			for _, name := range strings.Fields(a.Val) {
				switch name {
				case "hidden", "invisible", "sr-only", "visually-hidden", "d-none":
					return false
				}
			}
		case "style":
			// 保留旧格式的颜色、字号和排版，无法确认可见性时不外发。
			style := strings.ToLower(a.Val)
			if strings.Contains(style, "/*") || strings.Contains(style, "\\") {
				return false
			}
			for declaration := range strings.SplitSeq(style, ";") {
				name, _, _ := strings.Cut(declaration, ":")
				switch strings.TrimSpace(name) {
				case "display", "visibility", "content-visibility", "opacity":
					if !originalVisibleStyle.MatchString(strings.TrimSpace(declaration)) {
						return false
					}
				}
			}
		}
	}
	return true
}

func (d *originalDocument) read(n *html.Node, kind string) error {
	switch n.Type {
	case html.TextNode:
		d.line.WriteString(n.Data)
		return nil
	case html.DocumentNode:
	case html.ElementNode:
		if !originalReadable(n) {
			return errOriginalStructure
		}
	default:
		return nil
	}
	next := ""
	switch n.Data {
	case "img", "iframe", "audio", "video", "source", "embed":
		return nil
	case "br":
		d.line.WriteByte('\n')
		return nil
	case "h1", "h2", "h3", "h4", "h5", "h6":
		next = "heading"
	case "li":
		next = "list_item"
	case "p", "div", "blockquote", "ul", "ol", "hr", "section", "article", "figure", "figcaption", "body", "table":
		next = kind
	}
	if next != "" {
		if err := d.flush(kind); err != nil {
			return err
		}
		if n.Data == "table" {
			return d.table(n)
		}
		kind = next
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if err := d.read(child, kind); err != nil {
			return err
		}
	}
	if next != "" {
		return d.flush(kind)
	}
	return nil
}

func (d *originalDocument) add(kind, text, header string) {
	d.blocks = append(d.blocks, dto.WritingBlock{
		ID: "B" + strconv.Itoa(len(d.blocks)+1), Kind: kind, Text: text, ReadOnly: true, TableHeader: header,
	})
}

func (d *originalDocument) flush(kind string) error {
	text := strings.TrimSpace(d.line.String())
	d.line.Reset()
	if text == "" {
		return nil
	}
	if len(d.blocks) >= 24*24 {
		return errOriginalLength
	}
	if kind != "heading" && originalFAQ.MatchString(text) {
		kind = "faq"
	}
	if size := utf8.RuneCountInString(text); size > 4000 {
		if size > 24*4000 || kind == "heading" || kind == "faq" {
			return errOriginalLength
		}
		// 复用审核的断句规则，保留原句之间的空白。条件、例外与前句不拆批。
		start, cursor, cut, used := 0, 0, 0, 0
		for _, sentence := range writingSentences(text) {
			end := cursor + strings.Index(text[cursor:], sentence) + len(sentence)
			used += utf8.RuneCountInString(text[cursor:end])
			if used > 4000 {
				if cut == start {
					return errOriginalLength
				}
				d.add(kind, text[start:cut], "")
				start = cut
				used = utf8.RuneCountInString(text[start:end])
				if used > 4000 {
					return errOriginalLength
				}
			}
			last, _ := utf8.DecodeLastRuneInString(sentence)
			if strings.ContainsRune("。！？!?", last) && !originalContinuation.MatchString(strings.TrimSpace(text[end:])) {
				cut = end
			}
			cursor = end
		}
		text = strings.TrimSpace(text[start:])
	}
	d.add(kind, text, "")
	return nil
}

// 只接受有明确表头、等宽且无合并单元格的表格。表头用全局块编号，跨批也能定位。
func (d *originalDocument) table(table *html.Node) error {
	var rows []*html.Node
	for n := range table.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if !originalReadable(n) || n.Data == "table" || n.Data == "caption" {
			return errOriginalTable
		}
		if n.Data == "tr" {
			rows = append(rows, n)
		}
	}
	if len(rows) < 2 {
		return errOriginalTable
	}
	if len(d.blocks)+len(rows) > 24*24 {
		return errOriginalLength
	}
	header := "B" + strconv.Itoa(len(d.blocks)+1)
	columns := 0
	for i, row := range rows {
		var cells []string
		for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type != html.ElementNode {
				continue
			}
			if i == 0 && cell.Data != "th" || i > 0 && cell.Data != "td" {
				return errOriginalTable
			}
			for _, attr := range cell.Attr {
				if (attr.Key == "rowspan" || attr.Key == "colspan") && attr.Val != "1" {
					return errOriginalTable
				}
			}
			var value originalDocument
			if err := value.read(cell, "paragraph"); err != nil {
				return err
			}
			if value.flush("paragraph") != nil || len(value.blocks) != 1 || strings.Contains(value.blocks[0].Text, " / ") {
				return errOriginalTable
			}
			cells = append(cells, value.blocks[0].Text)
		}
		if i == 0 {
			columns = len(cells)
		}
		if columns < 2 || columns > 12 || len(cells) != columns {
			return errOriginalTable
		}
		d.add("table_row", strings.Join(cells, " / "), header)
	}
	return nil
}
