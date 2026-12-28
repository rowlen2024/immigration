//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  纠错副本的脱敏与编辑稿占位符检查
//
//  Date: 2026-12-27
//  Author: mixlinker

package writing

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"mygo-immigration/backend/internal/seo"
)

const (
	originalURLMask     = "【网址已隐藏】"
	originalContactMask = "【联系方式已隐藏】"
	originalEmptyHeader = "【空表头】"
	originalDamageMask  = "【字符损坏】"
)

var (
	// 只匹配具有完整主机名的 ASCII 网址，不吞掉紧邻的中文政策句。
	originalURL         = regexp.MustCompile(`(?i)(?:https?://|www\.)(?:[a-z0-9-]+\.)+[a-z]{2,}(?::\d{1,5})?(?:[/?#](?:[a-z0-9._~!$&'()*+=:@%/?#-]|[\p{Han}]{1,12}/)*)?`)
	originalURLTail     = regexp.MustCompile(`^[,;][a-zA-Z0-9_./?&=%#-]+`)
	originalURLAmount   = regexp.MustCompile(`^[,;]\d{1,6}(?:\.\d+)?(?:年|月|日|天|周|岁|万|元|%|％)`)
	originalEmail       = regexp.MustCompile(`(?i)[\w.+%-]+\s*[@＠]\s*(?:[\w-]+\.)+[a-z]{2,}`)
	originalPhone       = regexp.MustCompile(`(?:\+?86[\s-]?)?1[3-9]\d[\s-]?\d{4}[\s-]?\d{4}|0\d{2,3}[-\s]?\d{7,8}|\d{3}[-\s‑]\d{3,4}[-\s‑]\d{4}|(?:[（(]\d{3}[）)]\s*)?\d{4}[-\s]\d{4}`)
	originalPhoneBefore = regexp.MustCompile(`(?:电话(?:查询系统)?|手机(?:号)?|热线|致电|拨打|客服|联系方式|咨询(?:[\p{Han}]{2,10}移民)?)[:：\s（(]*$`)
	originalPhoneAfter  = regexp.MustCompile(`^\s*(?:服务热线|咨询热线|联系电话|客服电话)`)
	originalPhoneJoin   = regexp.MustCompile(`^\s*(?:[/、，,]|或)\s*$`)
	originalOffice      = regexp.MustCompile(`(地址(?:位于|就在|在)?[：:\s]*|前往\s*|[，、（])[\p{Han}]{2,8}市?[\p{Han}]{2,6}区[\p{Han}]{2,24}(?:中心|大厦|广场|写字楼)\s*\d{1,3}\s*楼(?:\s*[A-Za-z]?\d{2,5}[A-Za-z]?室?)?`)
	// 仅接纳明确的中文段首乱码、百分数之间的损坏字符和短类别编号中的损坏字符。
	// 不推测原符号，不接纳其他控制字符、拼接凭据、号码或损坏的链接。
	originalDamage      = regexp.MustCompile(`^\x{fffd}[\p{Han}]|(?:^|[^a-zA-Z0-9+.-])(?:\d{1,3}\x1e\d{1,3}[%％]|[A-Z]{1,3}\x1e\d\b)`)
	originalDamageMarks = strings.NewReplacer("\x1e", originalDamageMask, "\ufffd", originalDamageMask)
)

func containsOriginalMask(text string) bool {
	return strings.Contains(text, originalURLMask) || strings.Contains(text, originalContactMask) ||
		strings.Contains(text, originalEmptyHeader) || strings.Contains(text, originalDamageMask)
}

// 无法辨别数字是政策数据、证件还是联系电话时交给统一检查拦截，不按长度删除。
func maskOriginalPhones(text string) string {
	var out strings.Builder
	start := 0
	for _, loc := range originalPhone.FindAllStringIndex(text, -1) {
		before, after := text[start:loc[0]], text[loc[1]:]
		if !originalPhoneBefore.MatchString(before) && !originalPhoneAfter.MatchString(after) &&
			!(start > 0 && originalPhoneJoin.MatchString(before)) {
			continue
		}
		next, _ := utf8.DecodeRuneInString(strings.TrimSpace(after))
		if next >= '0' && next <= '9' || strings.ContainsRune("-年月日万亿元%％", next) {
			continue
		}
		out.WriteString(before)
		out.WriteString(originalContactMask)
		start = loc[1]
	}
	if start == 0 {
		return text
	}
	out.WriteString(text[start:])
	return out.String()
}

// MaskArticleText 仅用于外发副本。无法确定边界的单段由纠错服务单独跳过。
func MaskArticleText(text string) (string, bool) {
	if containsOriginalMask(text) || seo.HasCredential(text) {
		return "", false
	}
	clean := originalCopyText(text)
	return clean, seo.ValidMaterialText(clean, 20000)
}

func originalCopyText(text string) string {
	if strings.ContainsAny(text, "\x1e\ufffd") {
		// 损坏块不叠加联系方式等脱敏。残留未识别的异常字符交给纯文本检查拒绝。
		return originalDamage.ReplaceAllStringFunc(text, originalDamageMarks.Replace)
	}
	if strings.ContainsAny(text, "./") {
		// 查询参数后紧连非 ASCII 值时无法确定边界，保留原串交由统一检查拒绝。
		for _, loc := range originalURL.FindAllStringIndex(text, -1) {
			after := text[loc[1]:]
			next, _ := utf8.DecodeRuneInString(after)
			if strings.ContainsAny(text[loc[0]:loc[1]], "?#") && unicode.IsLetter(next) ||
				originalURLTail.MatchString(after) && !originalURLAmount.MatchString(after) {
				return text
			}
		}
		text = originalURL.ReplaceAllString(text, originalURLMask)
	}
	text = originalEmail.ReplaceAllString(text, originalContactMask)
	text = originalOffice.ReplaceAllString(text, "$1"+originalContactMask)
	return maskOriginalPhones(text)
}
