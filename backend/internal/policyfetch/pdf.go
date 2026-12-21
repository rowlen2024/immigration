package policyfetch

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 单独限制提取进程的输出，避免小文件展开后耗尽内存。
type pdfBuffer struct {
	buf      bytes.Buffer
	overflow bool
}

func (b *pdfBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > TextBytes {
		b.overflow = true
		return 0, tooLarge
	}
	return b.buf.Write(p)
}

func parsePDF(ctx context.Context, body []byte) (Document, error) {
	if !bytes.HasPrefix(body, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(body), []byte("%%EOF")) {
		return Document{}, invalidPDF
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	// 使用随机私有文件兼容 Windows 的 pdftotext，不接受来源提供的文件名或命令行参数。
	dir, err := os.MkdirTemp("", "policy-pdf-*")
	if err != nil {
		return Document{}, pdfFailure
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "input.pdf"), body, 0600); err != nil {
		return Document{}, pdfFailure
	}
	var output pdfBuffer
	cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "input.pdf", "-")
	cmd.Dir = dir
	cmd.Stdout = &output
	err = cmd.Run()
	if ctx.Err() != nil {
		return Document{}, ctx.Err()
	}
	if output.overflow {
		return Document{}, tooLarge
	}
	if err != nil {
		return Document{}, pdfFailure
	}
	return pdfText(output.buf.String())
}

func pdfText(material string) (Document, error) {
	if !utf8.ValidString(material) || strings.ContainsRune(material, 0) {
		return Document{}, badEncoding
	}
	material = strings.TrimRight(material, "\r\n")
	if !strings.HasSuffix(material, "\f") {
		return Document{}, incomplete
	}
	var b strings.Builder
	var pages []string
	letters := 0
	shortPages := map[string]int{}
	for raw := range strings.SplitSeq(strings.TrimSuffix(material, "\f"), "\f") {
		page := lines(raw)
		var words strings.Builder
		pageLetters := 0
		for _, r := range page {
			if unicode.IsLetter(r) {
				pageLetters++
				if pageLetters <= 120 {
					words.WriteRune(r)
				}
			}
		}
		letters += pageLetters
		// 扫描件可能只有带页码的数字页眉可复制。保留原页序，但拒绝多数页
		// 都只提取到同一短行（忽略页码、标点、空白）或完全没有文字的文件。
		if pageLetters <= 120 {
			shortPages[words.String()]++
		}
		pages = append(pages, page)
		fmt.Fprintf(&b, "【第 %d 页】\n%s\n", len(pages), page)
		if b.Len() > TextBytes {
			return Document{}, tooLarge
		}
	}
	if letters < 20 || letters < len(pages)*5 {
		return Document{}, scanned
	}
	for _, count := range shortPages {
		if count >= 2 && count*2 > len(pages) {
			return Document{}, scanned
		}
	}
	return Document{Text: strings.TrimSpace(b.String()), Pages: pages}, nil
}
