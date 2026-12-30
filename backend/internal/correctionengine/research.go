package correctionengine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"mygo-immigration/backend/internal/aigateway"
)

// 调用失败或结构损坏不等同于“没发现错误”。错误文本只使用固定消息。
var (
	ErrInput  = errors.New("文章材料不适合本次核查")
	ErrWeb    = errors.New("模型未返回可确认的联网工具记录")
	ErrFormat = errors.New("模型返回的政策纠错结果不完整")
)

type trace struct {
	target string
	opened bool
}

type references map[string]trace

type response struct {
	Status string
	Output []struct {
		Type, Status string
		Action       struct {
			Type, URL string
			Sources   []struct{ URL string }
		}
		Content []struct{ Type, Text string }
	}
}

// 只认工具实际搜索或打开的来源；回答中的脚注、模型复述的网址均不产生访问权限。
func research(raw []byte) ([]byte, references, error) {
	var res response
	if len(raw) > 6<<20 || json.Unmarshal(raw, &res) != nil || res.Status != "completed" {
		return nil, nil, ErrWeb
	}
	var text strings.Builder
	refs := make(references)
	connected := false
	record := func(value string, opened bool) {
		if strings.HasPrefix(value, "https://") && len(value) > len("https://") {
			connected = true
		}
		if target := approved(value); target != "" {
			key := strings.TrimSuffix(target, "/")
			if prev, ok := refs[key]; !ok || !prev.opened && opened {
				refs[key] = trace{target, opened}
			}
		}
	}
	for _, x := range res.Output {
		switch x.Type {
		case "message":
			for _, c := range x.Content {
				if c.Type == "output_text" {
					text.WriteString(c.Text)
				}
			}
		case "web_search_call":
			if x.Status != "completed" {
				continue
			}
			switch x.Action.Type {
			case "open_page", "find_in_page":
				record(x.Action.URL, true)
			case "search":
				for _, s := range x.Action.Sources {
					record(s.URL, false)
				}
			}
		}
	}
	if !connected {
		return nil, nil, ErrWeb
	}
	return []byte(text.String()), refs, nil
}

func decode(text []byte, dest any) error {
	text = bytes.TrimSpace(text)
	if bytes.HasPrefix(text, []byte("```")) && bytes.HasSuffix(text, []byte("```")) {
		if i := bytes.IndexByte(text, '\n'); i >= 0 && i < len(text)-3 {
			text = bytes.TrimSpace(text[i+1 : len(text)-3])
		}
	}
	if len(text) > 128<<10 || len(text) < 2 || text[0] != '{' || json.Unmarshal(text, dest) != nil {
		return ErrFormat
	}
	return nil
}

type proposal struct {
	Line                                 *int
	Quote, Fix, Priority, Problem, Basis string
	Sources                              []struct{ URL, Quote string }
}
type survey struct {
	Items  []proposal
	Limits []string
}
type passage struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

func passages(lines []string) []passage {
	parts := make([]passage, len(lines))
	for i, t := range lines {
		parts[i] = passage{i, t}
	}
	return parts
}

// 超时或结果结构损坏时，重发完全相同的长查询通常仍会失败。
// 仅缩小本轮调查目标，独立取证、全文校稿与总额度不变。
func (d *draft) investigate(ctx context.Context, call Call, focus string, gaps []passage) (survey, references, error) {
	answer, refs, err := inquire(ctx, call, d.in, focus, gaps)
	if ctx.Err() != nil || (!errors.Is(err, aigateway.ErrTimeout) && !errors.Is(err, ErrFormat)) {
		return answer, refs, err
	}
	area := "定向补查"
	if len(gaps) == 0 {
		area = strings.TrimPrefix(strings.SplitN(focus, "（", 2)[0], "本轮纠正")
	}
	cause := "超时"
	if errors.Is(err, ErrFormat) {
		cause = "返回格式不完整"
	}
	d.limit(area + "首次查询" + cause + "，重试只核查影响最大的几项，其他事项可能遗漏。")
	return inquire(ctx, call, d.in, focus+"上轮未能完成。本轮只查最影响资格、金额或时点的一项规定，优先同一主管机构的一份正式文件，工具调用不超过三次。最多返回四处修正和三条范围说明。严格按照原 JSON 格式，不附加脚注。", gaps)
}

func inquire(ctx context.Context, call Call, in Input, focus string, gaps []passage) (survey, references, error) {
	var answer survey
	data, _ := json.Marshal(map[string]any{"today": in.Date, "published": in.Published, "article": passages(in.Lines), "focus": focus, "recheck": gaps})
	raw, err := call(ctx, in.system(factCheck), string(data), true)
	if err != nil {
		return answer, nil, err
	}
	text, refs, err := research(raw)
	if err != nil {
		return answer, nil, err
	}
	if decode(text, &answer) != nil || answer.Items == nil || len(answer.Items) > 60 {
		return answer, nil, ErrFormat
	}
	return answer, refs, nil
}

// factCheck 固定联网阶段的输入与返回协议，审核标准由本次绑定的技能提供。
const factCheck = `当前阶段为政策事实核查。使用联网工具取证，只核查 focus 或 recheck 指定的范围。article 是只读全文，published 是入库日期，today 是核查日期。
只输出紧凑JSON，行号取 article.line，0 为标题。quote 必须是该行逐字连续且只出现一次的最小完整片段，不能重叠或含脱敏占位。fix 将逐字替换 quote，检查替换后的语法、标点和上下文衔接，不添加批注或免责声明。problem 与 basis 各用一句不超55字。每项引用本轮工具真实返回的1至2个最有力的官方 HTTPS 网址及其连续短引，保留原文语言、繁简、数字及标点，引用关键事实而非标题，外文每处8到16词。禁止Markdown和脚注。
{"items":[{"line":0,"quote":"原句","fix":"替换文字","priority":"优先改或补限定或时效更新","problem":"具体错误和影响","basis":"官方依据和适用条件","sources":[{"url":"完整网址","quote":"原语连续短引"}]}],"limits":["仍未查清的具体政策事实，同类事实合并段号，每项只写未核实的条件和原因，不声称已经修改，无则空数组"]}`

type interval struct{ start, end int }

func (p interval) instruction() string {
	return fmt.Sprintf("本轮纠正第%d至%d行（含两端）。其他行仅用于核对全文语境与一致性。", p.start, p.end)
}
