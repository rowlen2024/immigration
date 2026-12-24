//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  已保存原文的文本、可见性及分批回归
//
//  Date: 2026-12-24
//  Author: mixlinker

package writing

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/service/ai"
)

func TestOriginalReviewPartsSavedHTML(t *testing.T) {
	// 存量稿中的五处段首空格与六张图片不能导致整稿被判不可读。
	content := strings.Repeat(`<p><strong> 传言三：材料如何准备？</strong></p>`, 4) +
		`<p> <strong>补充说明</strong></p>` +
		strings.Repeat(`<img src="/uploads/private.jpg" alt="不发送图片描述">`, 6) +
		strings.Repeat(`<p class="legacy">正文保留 30 万数字与单位。</p>`, 84)
	parts, err := originalReviewParts(content)
	if err != nil || len(parts) != 4 || len(parts[3]) != 17 {
		t.Fatalf("89 段应完整分为 4 批，实际 %d 批，%v", len(parts), err)
	}
	index := 0
	for _, batch := range parts {
		for _, block := range batch {
			index++
			if block.Kind != "paragraph" || block.ID != fmt.Sprintf("B%d", index) || !block.ReadOnly {
				t.Fatal(block)
			}
		}
	}
	if index != 89 || parts[0][0].Text != "传言三：材料如何准备？" || parts[0][4].Text != "补充说明" ||
		parts[3][16].Text != "正文保留 30 万数字与单位。" || strings.Contains(writingText(parts), "图片描述") {
		t.Fatal("正文、空白或图片属性处理错误")
	}
}

func TestOriginalReviewPartsRichText(t *testing.T) {
	content := `<div class="legacy"><h4 id="anchor">标题</h4><p>查阅<a href="https://example.org">办法</a> &amp; <em>示例</em><br>下一行</p>
		<blockquote><span style="color:red; display:inline; opacity:1">摘要</span></blockquote><ol><li><p>清单</p></li><li>办理环节</li></ol>
		<iframe src="https://example.org">不外发</iframe><video controls>不外发</video><p>问：何时？</p><p>答：稍后。</p></div>`
	got, err := originalReviewParts(content)
	want := [][]dto.WritingBlock{{
		{ID: "B1", Kind: "heading", Text: "标题", ReadOnly: true},
		{ID: "B2", Kind: "paragraph", Text: "查阅办法 & 示例\n下一行", ReadOnly: true},
		{ID: "B3", Kind: "paragraph", Text: "摘要", ReadOnly: true},
		{ID: "B4", Kind: "list_item", Text: "清单", ReadOnly: true},
		{ID: "B5", Kind: "list_item", Text: "办理环节", ReadOnly: true},
		{ID: "B6", Kind: "faq", Text: "问：何时？", ReadOnly: true},
		{ID: "B7", Kind: "faq", Text: "答：稍后。", ReadOnly: true},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
}

func TestOriginalReviewPartsCrossBatch(t *testing.T) {
	const head = `<table><thead><tr><th><p>条件</p></th><th><p>期限</p></th></tr></thead>`
	const row = `<tbody><tr><td><strong>材料</strong></td><td>三天</td></tr></tbody></table>`
	parts, err := originalReviewParts(strings.Repeat("<p>内容</p>", 23) + head + row)
	if err != nil || len(parts) != 2 || len(parts[0]) != 24 || len(parts[1]) != 1 {
		t.Fatal(parts, err)
	}
	header, data := parts[0][23], parts[1][0]
	if header.TableHeader != "B24" || data.TableHeader != header.ID || header.Text != "条件 / 期限" || data.Text != "材料 / 三天" ||
		data.Kind != "table_row" || !data.ReadOnly {
		t.Fatal(header, data)
	}
	parts, err = originalReviewParts(strings.Repeat("<p>内容</p>", 23) + "<p>Q: 如何申请？</p><p>A: 准备资料。</p>")
	if err != nil || len(parts) != 2 || len(parts[1]) != 2 {
		t.Fatal("问答不应分批", parts, err)
	}
}

func TestOriginalReviewPartsLong(t *testing.T) {
	first := strings.Repeat("行", 3999) + "。"
	parts, err := originalReviewParts("<p>" + first + "完整下一句。</p>")
	if err != nil || len(parts) != 2 || parts[0][0].Text != first || parts[1][0].Text != "完整下一句。" {
		t.Fatal("超长段落应只按句末分批，保留完整文字", err)
	}
	parts, err = originalReviewParts("<p>" + strings.Repeat("她", 3998) + "</p><p>甲</p><p>乙</p>")
	if err != nil || len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 1 {
		t.Fatal("每批需计入块间换行", err)
	}
	parts, err = originalReviewParts(strings.Repeat("<p>甲</p>", 24*24))
	if err != nil || len(parts) != 24 || parts[23][23].ID != "B576" {
		t.Fatal("24 批边界", err)
	}
}

func TestOriginalReviewPartsRejectIncomplete(t *testing.T) {
	for name, content := range map[string]string{
		"empty":     `<p>  </p><img src="image.jpg"/>`,
		"hidden":    `<p>可见</p><p hidden>不公开</p>`,
		"style":     `<span style="display: none !important">不公开</span>`,
		"opacity":   `<p style="opacity:0">不公开</p>`,
		"aria":      `<p>可见<span aria-hidden="true">不公开</span></p>`,
		"inert":     `<section inert>不公开</section>`,
		"script":    `<p>可见</p><script>不公开</script>`,
		"noHead":    `<table><tr><td>甲</td><td>乙</td></tr></table>`,
		"merged":    `<table><tr><th>甲</th><th>乙</th></tr><tr><td colspan="2">合并</td></tr></table>`,
		"cell":      `<table><tr><th>甲</th><th>乙</th></tr><tr><td hidden>不公开</td><td>公开</td></tr></table>`,
		"splitCell": `<table><tr><th>甲</th><th>乙</th></tr><tr><td>1380013</td><td>8000</td></tr></table>`,
		"nested":    `<table><tr><th>甲</th><th>乙</th></tr><tr><td><table><tr><td>丙</td></tr></table></td><td>丁</td></tr></table>`,
		"contact":   `<p>电话 138<strong>0013</strong></p><p>8000</p>`,
		"mail":      `<p>邮箱 abcde</p>`,
		"splitKey":  strings.Repeat("<p>内容</p>", 23) + "<p>sk-abc</p><p>defghijkl</p>",
		"link":      `<p>https://example.org</p>`,
		"noCut":     strings.Repeat("甲", 4001),
		"condition": strings.Repeat("甲", 3999) + "。但有例外。",
		"overflow":  strings.Repeat("<p>甲</p>", 24*24+1),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := originalReviewParts(content)
			var problem *ai.Error
			if got != nil || !errors.As(err, &problem) || problem.Code != 422 || strings.Contains(err.Error(), content) {
				t.Fatalf("原文不完整时必须拒绝整稿，不返回部分数据或原始内容，批次 %d，错误 %v", len(got), err)
			}
		})
	}
}
