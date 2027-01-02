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

type sourceRef struct {
	URL, Quote string
	Ref        *int
	// 只有服务器自行读取并逐字匹配过的材料能设置此字段。首轮同网址的其他引文仍需工具记录。
	verified *Source
}

type proposal struct {
	Line                                 *int
	Quote, Fix, Priority, Problem, Basis string
	Boundary                             *string
	Replace                              *int
	Sources                              []sourceRef
}

// 合并时缺省沿用原提示，显式空串表示模型复核后撤销。最终报告只需展示非空值。
func (p proposal) boundary() string {
	if p.Boundary == nil {
		return ""
	}
	return *p.Boundary
}

type survey struct {
	HasPolicy *bool `json:"has_policy"`
	Items     []proposal
	Limits    []string
	URLs      []string `json:"source_urls"`
	Reads     []readRequest
	// 按首轮限制下标记录已取回原文的复核结果。空字符串表示已核实，可以移除该条。
	reviewed map[int]string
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
		noPolicy && (len(answer.Items) != 0 || len(answer.Limits) != 0 || len(answer.Reads) != 0) {
		return answer, nil, ErrFormat
	}
	// 检索记录中没有安全可读的网址时，不能将两组空列表解释为已完成官方核查。
	if !noPolicy && len(refs) == 0 && len(answer.Items) == 0 && len(answer.Limits) == 0 {
		answer.Limits = []string{"本次检索未返回可安全复核的来源地址，请核对原文链接后重新检查。"}
	}
	// 引用编号只用于还原本轮所列地址。还原后仍须逐一匹配成功调用的工具记录。
	for _, item := range answer.Items {
		if item.Replace != nil {
			return answer, nil, ErrFormat
		}
		for i, src := range item.Sources {
			if src.Ref != nil {
				item.Sources[i].URL = answer.resolve(*src.Ref, src.URL)
			}
		}
	}
	return answer, refs, nil
}

func (s survey) resolve(id int, legacy string) string {
	if id < 1 || id > len(s.URLs) || legacy != "" && legacy != s.URLs[id-1] {
		return ""
	}
	return s.URLs[id-1]
}

const factCheck = `本次一次核查整篇 article，published 是入库日期，today 是核查日。技能中的旧阶段说明仅供自校。请完成全部可独立完成的查证、修订和复读。服务端校验工具记录和短引格式，仅对特定公开资料尝试补读，不保证成功。无需等待其他输入。
按技能判断全文是否有核查对象。有则 has_policy 为 true，须使用联网工具，可多次查证。只用公开政策关键词、原语术语或公开文号检索。无则为 false，可不联网，items 和 limits 均为空数组。
只输出一个完整 JSON 对象。line 取 article.line，0 为标题。quote 是同一行内只出现一次、不重叠且不含遮罩的连续原文，fix 将直接替换 quote。只返回纯文本。priority 可省略，如填写只用优先改、补限定或时效更新。sources 只列本次工具实际返回且支持改动必需的官方 HTTPS 网址及亲自读到的原语逐字连续短引。链接清单或搜索摘要不足以证明原文，若未看到支持改动的正文，须说明缺口，不可编造引文。保留繁简、数字和标点，不列延伸阅读。limits 每项不超过230字，无则空数组。
把本轮工具实际返回的公开原文完整 HTTPS 地址依次放在 source_urls，每个地址只抄一次，保持原语言路径和完整查询参数。sources 用从 1 起的 ref 引用它。按技能决定是否需要在对应 item 的可选字段 boundary 中写保留原句的风险（纯文本，最多 210 字）。独立疑点写入 limits，每项开头按原因用【原文未读】【官方资料冲突】【依据不足】之一。不同缺口分开写。
已定位但读不到的具体政府办事页、表格或 XLSX 先尝试用完整原文地址打开。仍读不到，保留该条限制并可在 reads 申请补读，最多三条。limit 和 ref 分别为从 1 起的限制编号和来源编号，lines 是相关原文行号，terms 是便于定位的原语公开短词。不要填入口、猜测链接、个人资料或原稿原句。
{"has_policy":true,"source_urls":["已读原文完整网址","未读到的原表完整网址"],"items":[{"line":0,"quote":"原句","fix":"替换文字","problem":"问题和影响","basis":"依据及适用条件","sources":[{"ref":1,"quote":"原语连续短引"}]}],"limits":["【原文未读】位置、未核实的具体事实、缺少的证据和原因"],"reads":[{"limit":1,"ref":2,"lines":[1],"terms":["原语术语"]}]}`
