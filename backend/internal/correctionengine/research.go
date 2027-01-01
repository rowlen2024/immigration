package correctionengine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// 调用失败或结构损坏不等同于“没发现错误”。错误文本只使用固定消息。
var (
	ErrInput  = errors.New("文章材料不适合本次核查")
	ErrWeb    = errors.New("模型未返回可确认的联网工具记录")
	ErrFormat = errors.New("模型返回的政策纠错结果不完整")
)

type references map[string]string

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

// 仅对路径中的括号做等价匹配，保留文号、斜杠、参数及其他编码。
func referenceKey(target string) string {
	path, query, _ := strings.Cut(target, "?")
	path = strings.ReplaceAll(strings.ReplaceAll(path, "%28", "("), "%29", ")")
	if query != "" {
		return path + "?" + query
	}
	return path
}

// 只认工具实际搜索或打开的来源；回答中的脚注、模型复述的网址不能作为检索记录。
func research(raw []byte) ([]byte, references, error) {
	var res response
	if len(raw) > 6<<20 || json.Unmarshal(raw, &res) != nil || res.Status == "incomplete" {
		return nil, nil, ErrFormat
	}
	if res.Status != "completed" {
		return nil, nil, ErrWeb
	}
	var text strings.Builder
	refs := make(references)
	connected, attempted := false, false
	record := func(value string) {
		if strings.HasPrefix(value, "https://") && len(value) > len("https://") {
			connected = true
		}
		if target := approved(value); target != "" {
			refs[referenceKey(target)] = target
		}
	}
	for _, x := range res.Output {
		switch x.Type {
		case "message":
			if x.Status != "" && x.Status != "completed" {
				return nil, nil, ErrFormat
			}
			for _, c := range x.Content {
				if c.Type == "output_text" {
					text.WriteString(c.Text)
				}
			}
		case "web_search_call":
			attempted = true
			if x.Status != "completed" {
				continue
			}
			switch x.Action.Type {
			case "open_page", "find_in_page":
				record(x.Action.URL)
			case "search":
				for _, s := range x.Action.Sources {
					record(s.URL)
				}
			}
		}
	}
	if !connected && (attempted || text.Len() == 0) {
		return nil, nil, ErrWeb
	}
	if !connected {
		refs = nil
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
	HasPolicy *bool `json:"has_policy"`
	Items     []proposal
	Limits    []string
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

// inquire 单次交付全文。仅明确声明全文无核查对象的空结果可以没有工具记录。
func inquire(ctx context.Context, call Call, in Input) (survey, references, error) {
	var answer survey
	data, _ := json.Marshal(map[string]any{"today": in.Date, "published": in.Published, "article": passages(in.Lines)})
	raw, err := call(ctx, in.system(factCheck), string(data))
	if err != nil {
		return answer, nil, err
	}
	text, refs, err := research(raw)
	if err != nil {
		return answer, nil, err
	}
	err = decode(text, &answer)
	noPolicy := answer.HasPolicy != nil && !*answer.HasPolicy
	if err != nil {
		return answer, nil, ErrFormat
	}
	if refs == nil && !noPolicy {
		return answer, nil, ErrWeb
	}
	if answer.Items == nil || answer.Limits == nil ||
		noPolicy && (len(answer.Items) != 0 || len(answer.Limits) != 0) {
		return answer, nil, ErrFormat
	}
	// 检索记录中没有安全可读的网址时，不能将两组空列表解释为已完成官方核查。
	if !noPolicy && len(refs) == 0 && len(answer.Items) == 0 && len(answer.Limits) == 0 {
		answer.Limits = []string{"本次检索未返回可安全复核的来源地址，请核对原文链接后重新检查。"}
	}
	return answer, refs, nil
}

const factCheck = `本次一次核查整篇 article，published 是入库日期，today 是核查日。技能中的旧阶段说明仅供自校，所有查证、补证、修订和复读都在本次回答内完成。服务端仅核对引用网址是否出现在工具记录中及短引格式，不会再次下载网页或核对原文。无需等待其他输入。
按技能判断全文是否有核查对象。有则 has_policy 为 true，须使用联网工具，可多次查证。只用公开政策关键词、原语术语或公开文号检索。无则为 false，可不联网，items 和 limits 均为空数组。
只输出一个完整 JSON 对象。line 取 article.line，0 为标题。quote 是同一行内只出现一次、不重叠且不含遮罩的连续原文，fix 将直接替换 quote。只返回纯文本。priority 可省略，如填写只用优先改、补限定或时效更新。sources 只列本次工具实际返回且支持改动必需的官方 HTTPS 网址及亲自读到的原语逐字连续短引。链接清单或搜索摘要不足以证明原文，若未看到支持改动的正文，须说明缺口，不可编造引文。保留繁简、数字和标点，不列延伸阅读。limits 每项不超过230字，无则空数组。
{"has_policy":true,"items":[{"line":0,"quote":"原句","fix":"替换文字","problem":"问题和影响","basis":"依据及适用条件","sources":[{"url":"完整网址","quote":"原语连续短引"}]}],"limits":["位置、未核实的具体事实、缺少的证据和原因"]}`
