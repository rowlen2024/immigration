package policy

import (
	"unicode/utf16"
	"unicode/utf8"
)

// Span 的起止点是原块内的 UTF-16 半开区间，与浏览器 String.slice 一致。
type Span struct {
	StartUTF16 int `json:"start_utf16"`
	EndUTF16   int `json:"end_utf16"`
}

func NewSpan(text string, start, end int) *Span {
	if start < 0 || end <= start || end > len(text) || !utf8.ValidString(text) ||
		!utf8.RuneStart(text[start]) || end < len(text) && !utf8.RuneStart(text[end]) {
		return nil
	}
	n := 0
	s := &Span{}
	for i, r := range text[:end] {
		if i == start {
			s.StartUTF16 = n
		}
		n += utf16.RuneLen(r)
	}
	s.EndUTF16 = n
	return s
}

// 无效边界（包括代理对中间）绝不能回退到另一个同文位置。
func (s *Span) Text(text string) string {
	if s == nil || s.StartUTF16 < 0 || s.StartUTF16 >= s.EndUTF16 || !utf8.ValidString(text) {
		return ""
	}
	n, start := 0, -1
	for i, r := range text {
		if n == s.StartUTF16 {
			start = i
		}
		n += utf16.RuneLen(r)
		if n == s.EndUTF16 && start >= 0 {
			return text[start : i+utf8.RuneLen(r)]
		}
		if n > s.EndUTF16 {
			break
		}
	}
	return ""
}

// Actor 标记规则作用对象，与引述者等写作角色及政策库的适用范围分别核查。
type Actor struct {
	Target  string `json:"target"`
	Related string `json:"related"`
	Action  string `json:"action"`
	Basis   string `json:"basis"`
}
