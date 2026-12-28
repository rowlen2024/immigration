package correctionengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"mygo-immigration/backend/internal/aigateway"
	"mygo-immigration/backend/internal/policyfetch"
)

const (
	testLink      = "https://www.info.gov.hk/notice-a.html"
	otherLink     = "https://www.info.gov.hk/notice-b.html"
	officialQuote = "新办法规定只适用于参与登记的合格申请人。"
)

func toolRecord(text string, urls ...string) []byte {
	sources := make([]map[string]string, 0, len(urls))
	for _, url := range urls {
		sources = append(sources, map[string]string{"url": url})
	}
	data, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{
		map[string]any{"type": "web_search_call", "status": "completed", "action": map[string]any{"type": "search", "sources": sources}},
		map[string]any{"type": "message", "content": []map[string]string{{"type": "output_text", "text": text}}},
	}})
	return data
}

func claim(line int, from, to, link string) string {
	return fmt.Sprintf(`{"line":%d,"quote":%q,"fix":%q,"problem":"未区分资格","priority":"优先改","basis":"新办法另有资格要求","sources":[{"quote":%q,"url":%q}]}`, line, from, to, officialQuote, link)
}

func report(claims ...string) string {
	return `{"items":[` + strings.Join(claims, ",") + `],"limits":[]}`
}
func readFixture(context.Context, string) (policyfetch.Document, error) {
	return policyfetch.Document{Text: "主管机关公告。" + officialQuote + "如有调整，另行通知。", Title: "办法公告"}, nil
}
func TestFullDraftAndUniqueSourceRead(t *testing.T) {
	in := Input{Lines: []string{"所有人均可参加", "所有人均可参加，登记不限。", "欢迎咨询【联系方式已隐藏】"}, Date: "2026-12-27"}
	before := append([]string(nil), in.Lines...)
	var reads atomic.Int32
	callCount := 0
	call := func(_ context.Context, system, user string, web bool) ([]byte, error) {
		callCount++
		if !strings.Contains(user, "欢迎咨询【联系方式已隐藏】") {
			t.Fatal("没有发送完整的脱敏文章")
		}
		if web {
			return toolRecord(report(
				claim(1, "登记不限", "须先登记。", testLink),
				claim(0, "所有人", "符合条件的人", testLink),
				claim(1, "所有人", "符合条件的人", testLink),
				claim(1, "所有人均", "登记后均", testLink),
				claim(2, "【联系方式已隐藏】", "已更新", testLink),
			), testLink), nil
		}
		if system != finalRead || !strings.Contains(user, "符合条件的人均可参加，须先登记。") || !strings.Contains(user, "主管机关公告") {
			t.Fatalf("校稿缺少完整改后稿或实取证据 %s", user)
		}
		return []byte(report(`{"id":3,"action":"uncertain","reason":"未说明登记期限"}`, `{"id":1,"action":"keep","proof":[1]}`, `{"id":2,"action":"keep","proof":[1]}`)), nil
	}
	result, err := run(t.Context(), in, call, func(ctx context.Context, url string) (policyfetch.Document, error) {
		reads.Add(1)
		return readFixture(ctx, url)
	})
	if err != nil || reads.Load() != 1 || callCount != 2 || !result.Partial || len(result.Findings) != 2 || len(result.Limits) != 1 {
		t.Fatalf("结果 %#v / %v", result, err)
	}
	if !reflect.DeepEqual(before, in.Lines) || result.Findings[0].Line != 0 || result.Findings[1].Line != 1 || result.Findings[0].Sources[0].Title != "办法公告" {
		t.Fatal("改动顺序或标题来源错误")
	}
}

func TestMissingEvidenceRequiresSecondLiveLookup(t *testing.T) {
	for _, ok := range []bool{false, true} {
		calls := 0
		call := func(_ context.Context, _, user string, web bool) ([]byte, error) {
			calls++
			if calls == 1 {
				return toolRecord(report(claim(1, "所有人", "合格申请人", otherLink)), testLink), nil
			}
			if calls == 2 {
				if !web || !strings.Contains(user, `"recheck":[{"line":1,"text":"所有人"}]`) {
					t.Fatal("补查位置有误")
				}
				if ok {
					return toolRecord(report(claim(1, "所有人", "合格申请人", otherLink)), otherLink), nil
				}
				return toolRecord(report(), testLink), nil
			}
			if web {
				t.Fatal("终审不应继承联网会话")
			}
			return []byte(report(`{"id":1,"action":"keep","proof":[1]}`)), nil
		}
		var reads atomic.Int32
		res, err := run(t.Context(), Input{Lines: []string{"办理", "所有人均可申请。"}}, call, func(ctx context.Context, url string) (policyfetch.Document, error) {
			reads.Add(1)
			if url != otherLink {
				return policyfetch.Document{}, errors.New("错误的取证地址")
			}
			return readFixture(ctx, url)
		})
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			if reads.Load() != 1 || calls != 3 || res.Partial || len(res.Findings) != 1 {
				t.Fatalf("补证失败 %#v", res)
			}
		} else if reads.Load() != 0 || calls != 2 || !res.Partial || len(res.Findings) != 0 || !strings.Contains(res.Limits[0], "所有人") {
			t.Fatalf("缺少工具轨迹不能读页或采纳 %#v", res)
		}
	}
}

func TestScopeAndLineBoundaries(t *testing.T) {
	call := func(_ context.Context, _, _ string, _ bool) ([]byte, error) {
		return toolRecord(report(
			claim(1, "我们建议", "我们认为", testLink),
			claim(1, "成功率", "受理情况", testLink),
			claim(2, "政策", "政策规定", testLink),
			claim(2, "业务", "附加【该段已隐藏】", testLink),
			claim(2, "变化", "<b>调整</b>", testLink),
			claim(3, "申请人可获得资格", "申请人就可能", testLink),
			claim(4, "所有人", "申请人", testLink),
		), testLink), nil
	}
	res, err := run(t.Context(), Input{Lines: []string{"活动", "我们建议关注成功率。", "政策与政策变化、业务更新。", "申请人可获得资格，办理时间不变。"}}, call, nil)
	if err != nil || len(res.Findings) != 0 || !res.Partial {
		t.Fatalf("范围校验失效 %#v", res)
	}
}

func TestNoIssueAndUntrustedResult(t *testing.T) {
	cases := []struct {
		raw  []byte
		want error
	}{
		{[]byte(`{"status":"completed","output":[]}`), ErrWeb},
		{[]byte(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"items\":[]}","annotations":[{"url":"https://www.info.gov.hk/"}]}]}]}`), ErrWeb},
		{toolRecord(report()), ErrWeb},
		{toolRecord(`{"items":null}`, testLink), ErrFormat},
		{toolRecord(`{"items":[`, testLink), ErrFormat},
		{toolRecord("```json\n"+report()+"\n```", testLink), nil},
	}
	for i, c := range cases {
		res, err := Run(t.Context(), Input{Lines: []string{"公司活动回顾"}}, func(context.Context, string, string, bool) ([]byte, error) { return c.raw, nil })
		if !errors.Is(err, c.want) || len(res.Findings) > 0 {
			t.Fatalf("%d 生成了错误的结果 %#v %v", i, res, err)
		}
	}
}

func TestFailureAndCancellation(t *testing.T) {
	errSentinel := errors.New("渠道中断")
	call := func(context.Context, string, string, bool) ([]byte, error) { return nil, errSentinel }
	for _, input := range []Input{{}, {Lines: []string{"sk-xxxxxxxxxxxxx"}}, {Lines: []string{strings.Repeat("文", 25000)}}} {
		if _, err := Run(t.Context(), input, call); !errors.Is(err, ErrInput) {
			t.Fatalf("材料边界错误 %v", err)
		}
	}
	valid := Input{Lines: []string{"主题", "说明"}}
	if _, err := Run(t.Context(), valid, call); !errors.Is(err, errSentinel) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Run(ctx, valid, call); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	_, err := run(ctx, Input{Lines: []string{"所有人"}}, func(context.Context, string, string, bool) ([]byte, error) {
		return toolRecord(report(claim(0, "所有人", "合格申请人", testLink)), testLink), nil
	}, func(ctx context.Context, s string) (policyfetch.Document, error) {
		cancel()
		return readFixture(ctx, s)
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestResearchNarrowRetryKeepsTheLimitation(t *testing.T) {
	for _, first := range []error{aigateway.ErrTimeout, nil} {
		calls := 0
		res, err := Run(t.Context(), Input{Lines: []string{"问答", "资格条件"}}, func(_ context.Context, _, data string, web bool) ([]byte, error) {
			calls++
			if calls == 1 {
				return toolRecord(`{"items":null}`, testLink), first
			}
			if !web || !strings.Contains(data, "本轮只查") || !strings.Contains(data, "资格条件") {
				t.Fatal("重试须保留全文、缩小调查范围并继续联网")
			}
			return toolRecord(report(), testLink), nil
		})
		if err != nil || calls != 2 || !res.Partial || len(res.Limits) != 1 {
			t.Fatal(err, calls, res)
		}
	}
}

func TestLongArticleCoversAllLinesWithinBudget(t *testing.T) {
	lines := make([]string, 400)
	for i := range lines {
		lines[i] = strings.Repeat("文", 48) + "所有人"
	}
	spans := plan(lines, 20400)
	if len(spans) != 4 || spans[0].start != 0 || spans[3].end != 399 {
		t.Fatal(spans)
	}
	for i := 1; i < len(spans); i++ {
		if spans[i].start != spans[i-1].end+1 {
			t.Fatal(spans)
		}
	}
	calls := 0
	result, err := run(t.Context(), Input{Lines: lines}, func(_ context.Context, _, user string, web bool) ([]byte, error) {
		calls++
		if calls <= 4 {
			if !web || !strings.Contains(user, spans[calls-1].instruction()) {
				t.Fatal("缺少重点范围")
			}
			return toolRecord(report(claim(0, "所有人", "合格申请人", testLink), claim(399, "所有人", "合格申请人", otherLink)), testLink), nil
		}
		if web {
			return toolRecord(report(), otherLink), nil
		}
		return []byte(report(`{"id":1,"action":"keep","proof":[1]}`)), nil
	}, readFixture)
	if err != nil || calls != 6 || len(result.Findings) != 1 || !result.Partial {
		t.Fatalf("%v %d %#v", err, calls, result)
	}
}

func TestIncompleteProofreadNeverDeliversUncheckedDraft(t *testing.T) {
	for _, v := range []string{
		report(),
		report(`{"id":1,"action":"keep","proof":[1]}`, `{"id":1,"action":"keep","proof":[1]}`),
		report(`{"id":1,"action":"keep","proof":[2]}`, `{"id":2,"action":"discard"}`),
		report(`{"id":1,"action":"invalid"}`, `{"id":2,"action":"discard"}`),
	} {
		res, err := run(t.Context(), Input{Lines: []string{"所有人", "所有人"}}, func(_ context.Context, _, _ string, web bool) ([]byte, error) {
			if web {
				return toolRecord(report(claim(0, "所有人", "合格申请人", testLink), claim(1, "所有人", "合格申请人", testLink)), testLink), nil
			}
			return []byte(v), nil
		}, readFixture)
		if !errors.Is(err, ErrFormat) || len(res.Findings) > 0 {
			t.Fatalf("%v %#v", err, res)
		}
	}
}

func TestRetryOnlyMalformedFinalReview(t *testing.T) {
	webCalls, reviews := 0, 0
	res, err := run(t.Context(), Input{Lines: []string{"办理条件", "所有人"}}, func(_ context.Context, _, _ string, web bool) ([]byte, error) {
		if web {
			webCalls++
			return toolRecord(report(claim(1, "所有人", "合格申请人", testLink)), testLink), nil
		}
		reviews++
		if reviews == 1 {
			return []byte(report(`{"id":1,"action":"keep","proof":[2]}`)), nil
		}
		return []byte(report(`{"id":1,"action":"keep","proof":[1]}`)), nil
	}, readFixture)
	if err != nil || webCalls != 1 || reviews != 2 || len(res.Findings) != 1 {
		t.Fatalf("终审重试次数或结果不符 %v %d %d %+v", err, webCalls, reviews, res)
	}
}

func TestNoCaseInferenceOrNewUrgency(t *testing.T) {
	text := "导致客户7年无法顺利转永居，但下段另有法定条件。"
	if !caseNarrative(text, "7年无法顺利转永居") || caseNarrative(text, "法定条件") {
		t.Fatal("未区分个案和独立规则")
	}
	res, err := run(t.Context(), Input{Lines: []string{"报道", text, "法定条款到期"}}, func(_ context.Context, _, _ string, web bool) ([]byte, error) {
		if !web {
			t.Fatal("不应生成候选改句")
		}
		return toolRecord(report(claim(1, "客户7年无法顺利转永居", "客户未满足连续居住的条件", testLink),
			claim(2, "法定条款到期", "递件截止日临近", testLink)), testLink), nil
	}, nil)
	if err != nil || !res.Partial || len(res.Findings) != 0 {
		t.Fatal("不应推断个案或制造紧迫感", err, res)
	}
}

func TestMergedSensitiveProposalDoesNotBlockOtherParagraph(t *testing.T) {
	input := Input{Lines: []string{"标题", "所有人", "编号138甲"}}
	checked := false
	res, err := run(t.Context(), input, func(_ context.Context, _, data string, web bool) ([]byte, error) {
		if web {
			return toolRecord(report(claim(1, "所有人", "合格申请人", testLink), claim(2, "甲", "12345678", testLink)), testLink), nil
		}
		if strings.Contains(data, "12345678") || !strings.Contains(data, "合格申请人") {
			t.Fatal("终审不应收到有风险的建议")
		}
		checked = true
		return []byte(report(`{"id":1,"action":"keep","proof":[1]}`)), nil
	}, readFixture)
	if err != nil || !checked || !res.Partial || len(res.Findings) != 1 || res.Findings[0].Line != 1 {
		t.Fatal(err, checked, res)
	}
}
