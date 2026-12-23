//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  正文展示图片的尺寸与变体处理
//
//  Date: 2026-12-23
//  Author: mixlinker

package media

import (
	"fmt"
	"strconv"
	"strings"

	"mygo-immigration/backend/internal/model"

	"golang.org/x/net/html"
)

// DisplayRichText 只用于详情和预览。保留非图片标签及正文原文，不修改后台编辑数据。
func DisplayRichText(content string) string {
	if !strings.Contains(content, "<") {
		return content
	}
	z := html.NewTokenizer(strings.NewReader(content))
	var out strings.Builder
	offset, copied := 0, 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		start := offset
		offset += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		if tag.Data != "img" {
			continue
		}
		out.WriteString(content[copied:start])
		prepareBodyImage(&tag)
		out.WriteString(tag.String())
		copied = offset
	}
	if copied == 0 {
		return content
	}
	out.WriteString(content[copied:])
	return out.String()
}

// prepareBodyImage 为展示图片补充缺少的加载提示与可推导的尺寸和候选地址。
func prepareBodyImage(tag *html.Token) {
	attrs := make(map[string]string, len(tag.Attr))
	for _, a := range tag.Attr {
		attrs[a.Key] = a.Val
	}
	// 作者指定的尺寸、加载策略和替代文本（含 alt=""）均保留。
	add := func(key, value string) {
		if _, exists := attrs[key]; !exists {
			tag.Attr = append(tag.Attr, html.Attribute{
				Key: key,
				Val: value,
			})
		}
	}
	add("loading", "lazy")
	add("decoding", "async")

	variants := ResolveImageVariants(attrs["src"], UploadContextGeneral)
	original := variants["original"]
	if original.Width <= 0 || original.Height <= 0 {
		return
	}

	width, height := original.Width, original.Height
	if value, ok := attrs["width"]; ok {
		n, err := strconv.ParseUint(value, 10, 31)
		if err != nil || n == 0 {
			return
		}
		width = int(n)
		height = max(1, (width*original.Height+original.Width/2)/original.Width)
	} else if value, ok := attrs["height"]; ok {
		n, err := strconv.ParseUint(value, 10, 31)
		if err != nil || n == 0 {
			return
		}
		height = int(n)
		width = max(1, (height*original.Width+original.Height/2)/original.Height)
	}
	add("width", strconv.Itoa(width))
	add("height", strconv.Itoa(height))
	if _, exists := attrs["srcset"]; exists {
		return
	}
	if candidates := bodyImageCandidates(variants); candidates != "" {
		add("srcset", candidates)
		add("sizes", fmt.Sprintf("(max-width: %dpx) 100vw, %dpx", width, width))
	}
}

// 正文只能选等比图片。排除裁剪缩略图、重复宽度和可能被解读为多个候选项的地址。
func bodyImageCandidates(variants map[string]model.ImageVariantInfo) string {
	original := variants["original"]
	var entries []string
	lastWidth := 0
	for _, spec := range specsFor(UploadContextGeneral) {
		if spec.Mode != "fit" {
			continue
		}
		v := variants[spec.Name]
		if v.URL == "" || v.Width <= lastWidth || v.Width > original.Width || v.Height <= 0 ||
			strings.ContainsAny(v.URL, ", \t\r\n\f") {
			continue
		}
		delta := v.Width*original.Height - v.Height*original.Width
		if tolerance := max(original.Width, original.Height); delta < -tolerance || delta > tolerance {
			continue
		}
		entries = append(entries, fmt.Sprintf("%s %dw", v.URL, v.Width))
		lastWidth = v.Width
	}
	return strings.Join(entries, ", ")
}
