// Package correctionengine 从已脱敏的文章生成经联网取证和独立校稿的局部修改。
// 不直接访问数据库，不写回原文，调用方负责额度、取消和底稿版本校验。
package correctionengine

import "context"

// Call 在 web 为 true 时返回 Responses 原始响应，否则返回纯文本 JSON。
type Call func(ctx context.Context, system, user string, web bool) ([]byte, error)

type Input struct {
	Lines     []string `json:"lines"` // 标题为 0，正文从 1 开始。行号在各轮保持不变。
	Date      string   `json:"date"`
	Published string   `json:"published"`
}

type Result struct {
	Findings []Finding `json:"findings"`
	Limits   []string  `json:"limits"`
	Partial  bool      `json:"partial"`
}

type Finding struct {
	Line     int      `json:"line"`
	Quote    string   `json:"quote"`
	Fix      string   `json:"fix"`
	Problem  string   `json:"problem"`
	Basis    string   `json:"basis"`
	Priority string   `json:"priority"`
	Sources  []Source `json:"sources"`
}

type Source struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Excerpt string `json:"excerpt"`
	Page    int    `json:"page"`
}
