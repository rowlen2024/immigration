//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  政策短引复核、页码定位和模型材料边界测试
//
//  Date: 2026-12-22
//  Author: mixlinker

package evidence

import (
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/service/internal/policytest"
)

// TestPolicyExcerptContext 核对多字节字符边界、排版空白和敏感上下文的摘录规则。
func TestPolicyExcerptContext(t *testing.T) {
	quote := "费用 10.50 元"
	body := strings.Repeat("前", 3000) + "费用\t　10.50\u00a0元" + strings.Repeat("𠮷", 3000)
	want := strings.Repeat("前", 95) + quote + strings.Repeat("𠮷", 110)
	if status, excerpt := Excerpt(body, quote); status != "ok" || excerpt != want {
		t.Fatalf("截取窗口不符，状态 %s，摘录 %q", status, excerpt)
	}
	if status, excerpt := Excerpt("联系 contact@example.org，"+quote, quote); status != "ok" || excerpt != quote {
		t.Fatalf("包含联系方式的上下文应仅保留短引，状态 %s，摘录 %q", status, excerpt)
	}
}

// TestPolicyEvidenceBoundaries 检查原文脱敏、歧义和数字精度。
func TestPolicyEvidenceBoundaries(t *testing.T) {
	rule := policytest.Example()
	raw := "请联系 contact@example.org\n" + strings.Repeat("官方联系方式 https://www.gov.hk\n", 500) + "第一章\n申请人年龄须满 18 岁。\n未成年人除外。"
	part := ModelExcerpt(raw, "申请人年龄", rule.Scope)
	if !strings.Contains(part, "未成年人除外") || strings.Contains(part, "@") || !Text(part, ModelCharacters) {
		t.Fatalf("模型材料越界 %q", part)
	}
	if ModelExcerpt(raw, "第二章", rule.Scope) != "" {
		t.Fatal("未命中定位仍然入模")
	}
	for _, tc := range []struct {
		// document 为用于核验的全文。
		document string
		// quote 为待定位短引。
		quote string
		// want 是期望定位结果。
		want string
	}{
		{
			document: "表一\n18  岁",
			quote:    "18 岁",
			want:     "ok",
		},
		{
			document: "不低于 10.50 万元",
			quote:    "10.5 万元",
			want:     "missing",
		},
		{
			document: "表一免收；表二免收",
			quote:    "免收",
			want:     "ambiguous",
		},
		{
			document: "AAA",
			quote:    "AA",
			want:     "ambiguous",
		},
		{
			document: "文件未下载完成",
			quote:    "",
			want:     "missing",
		},
	} {
		state, _ := Excerpt(tc.document, tc.quote)
		if state != tc.want {
			t.Fatal(state, tc)
		}
	}
}

// TestPolicyProposalPageFromLatestDocument 依照最新快照定位 PDF 引文，拒绝重复命中。
func TestPolicyProposalPageFromLatestDocument(t *testing.T) {
	body := "【第 1 页】\n指南目录\n【第 2 页】\n第二章\n【第 3 页】\n申请人须提交有效证件"
	src := policy.Source{
		URL:   "https://www.immd.gov.hk/hks/manual.pdf",
		Quote: "申请人须提交有效证件",
	}
	if !LocateQuote(body, &src) || !strings.HasSuffix(src.URL, "#page=3") {
		t.Fatal(src)
	}
	src.URL = "https://www.immd.gov.hk/hks/manual.pdf"
	if LocateQuote(body+"\n【第 4 页】\n"+src.Quote, &src) {
		t.Fatal("重复短引不能推断页码")
	}
}

// TestPolicyResearchExcerpt 要求定位词在全文唯一命中且截取结果不含联系方式。
func TestPolicyResearchExcerpt(t *testing.T) {
	scope := policytest.Example().Scope
	if ModelExcerpt("第 111 页", "11", scope) != "" {
		t.Fatal("重叠定位词不能确定章节")
	}
	if ModelExcerpt("联络 contact@example.org\n网站导航", "", scope) != "" {
		t.Fatal("无关段落不能作为默认候选")
	}
	for _, raw := range []string{
		"第一章 申请条件\n第二章 申请条件",
		"申请条件和申请条件分别列示",
		strings.Repeat("说明文字", ModelCharacters) + "\n申请条件与申请条件",
		"官方联络 contact@example.org 申请条件\n申请条件",
		"申请  条件\n申请\t条件",
	} {
		anchor := "申请条件"
		if strings.Contains(raw, "\t") {
			anchor = "申请 条件"
		}
		if ModelExcerpt(raw, anchor, scope) != "" {
			t.Fatal("重复定位词不能确定章节")
		}
	}
	material := ModelExcerpt("联络 contact@example.org\n申请\t条件\n申请人须提交材料。", "申请 条件", scope)
	if !strings.Contains(material, "提交材料") || strings.Contains(material, "@") {
		t.Fatal("无法安全定位表格正文")
	}
}
