package correctionengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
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

// policyFixture 从版本化迁移取得完整的初始文档，避免测试另写一套审核方法。
func policyFixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../database/migrations/000062_policy_correction_skill.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, tail, found := strings.Cut(string(raw), "SET @policy_v1 = '")
	doc, _, end := strings.Cut(tail, "';")
	if !found || !end || !strings.Contains(doc, "政策纠错终审") || !strings.Contains(doc, "政策事实核查") {
		t.Fatal("缺失完整首版规则")
	}
	return doc
}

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

// TestFullDraftAndUniqueSourceRead 验证带有观点、服务语境及不同标点的建议经原文复取后交给终审逐条决定。
func TestFullDraftAndUniqueSourceRead(t *testing.T) {
	in := Input{
		Trial: true,
		Rules: policyFixture(t),
		Lines: []string{
			"活动回顾：新趋势",
			"我们为客户提供方案，所有人均可参加，登记不限。",
			"如有疑问，请参阅公告！",
			"欢迎咨询【联系方式已隐藏】",
		},
		Date: "2026-12-27",
	}
	before := append([]string(nil), in.Lines...)
	var reads atomic.Int32
	callCount := 0
	// call 先模拟联网调查，再检查终审材料并按乱序编号返回决定。
	call := func(_ context.Context, system, user string, web bool) ([]byte, error) {
		if !strings.Contains(system, in.Rules) || web != strings.Contains(system, "当前阶段为政策事实核查") {
			t.Fatal("核查和终审未绑定完整文档或阶段错误")
		}
		callCount++
		if !strings.Contains(user, in.Lines[3]) {
			t.Fatal("没有发送完整的脱敏文章")
		}
		if web {
			return toolRecord(report(
				claim(1, "登记不限", "须先登记。", testLink),
				claim(0, "新趋势", "登记范围", testLink),
				claim(1, "所有人", "符合条件的人", testLink),
				claim(1, "所有人均", "登记后均", testLink),
				claim(2, "如有疑问", "如有需要", testLink),
				claim(2, "请参阅公告！", "请参阅公告!", testLink),
			), testLink), nil
		}
		var review struct {
			// Draft 是终审看到的完整改后稿。
			Draft []passage `json:"draft"`
			// Edits 包含原句、逐字改句和后端复取的证据。
			Edits []edit `json:"edits"`
		}
		if err := json.Unmarshal([]byte(user), &review); err != nil {
			t.Fatal(err)
		}
		// 相交的建议不能重复采用。句末重复标点与全半角变化均原样交给终审。
		if len(review.Edits) != 5 || len(review.Draft) != len(before) ||
			review.Draft[1].Text != "我们为客户提供方案，符合条件的人均可参加，须先登记。。" ||
			review.Draft[2].Text != "如有需要，请参阅公告!" {
			t.Fatal("终审前筛除了候选或改写了标点", review)
		}
		for i, fix := range []string{"登记范围", "符合条件的人", "须先登记。", "如有需要", "请参阅公告!"} {
			item := review.Edits[i]
			if item.ID != i+1 || item.Fix != fix || len(item.Sources) != 1 || !strings.Contains(item.Sources[0].Excerpt, "主管机关公告") {
				t.Fatalf("第 %d 项改句或实取证据不符 %+v", i+1, item)
			}
		}
		return []byte(`{"items":[
			{"id":4,"action":"uncertain","reason":"上下文无法确定"},
			{"id":5,"action":"discard"},
			{"id":3,"action":"discard"},
			{"id":1,"action":"keep","proof":[1]},
			{"id":2,"action":"keep","proof":[1]}
		],"limits":["其余事项未查清"]}`), nil
	}
	result, err := run(t.Context(), in, call, func(ctx context.Context, url string) (policyfetch.Document, error) {
		reads.Add(1)
		return readFixture(ctx, url)
	})
	if err != nil || reads.Load() != 1 || callCount != 2 || !result.Partial || len(result.Findings) != 2 || len(result.Limits) != 2 {
		t.Fatalf("结果 %#v / %v", result, err)
	}
	if len(result.Reviews) != 5 || result.Reviews[2].Action != "discard" || result.Reviews[3].Action != "uncertain" || result.Reviews[0].Action != "keep" {
		t.Fatal("未按原顺序返回实际进入终审的安全候选")
	}
	if !reflect.DeepEqual(before, in.Lines) || result.Findings[0].Line != 0 || result.Findings[0].Fix != "登记范围" ||
		result.Findings[1].Line != 1 || result.Findings[1].Fix != "符合条件的人" || result.Findings[0].Sources[0].Title != "办法公告" {
		t.Fatal("改动顺序、保留结果或标题来源错误", result)
	}
	limits := strings.Join(result.Limits, "\n")
	if !strings.Contains(limits, "其余事项未查清") || !strings.Contains(limits, "上下文无法确定") || !strings.Contains(limits, "如有疑问") {
		t.Fatal("未保留终审范围说明或未决项的位置及原因", result.Limits)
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

// TestUnsafeOrUnlocatableProposal 验证定位错误、占位符、非纯文本及拼接凭据不会进入取证或终审。
func TestUnsafeOrUnlocatableProposal(t *testing.T) {
	in := Input{
		Lines: []string{"标题", "政策与政策变化。详情见【网址已隐藏】。", "编号sk-abc甲"},
	}
	for _, item := range []string{
		claim(3, "政策", "说明", testLink),
		claim(1, "不存在的片段", "说明", testLink),
		claim(1, "政策", "规则", testLink),
		claim(1, "变化", "变化", testLink),
		claim(1, "详情见【网址已隐藏】", "详情另见附件", testLink),
		claim(1, "详情", "附加【该段已隐藏】", testLink),
		claim(1, "变化", "<b>调整</b>", testLink),
		claim(1, "变化", "调整\n说明", testLink),
		claim(2, "甲", "defgh", testLink),
	} {
		// call 每次只返回一项无效建议，避免其他项的限制提示掩盖漏检。
		call := func(_ context.Context, _, _ string, web bool) ([]byte, error) {
			if !web {
				t.Fatal("无效建议进入终审", item)
			}
			return toolRecord(report(item), testLink), nil
		}
		res, err := run(t.Context(), in, call, func(context.Context, string) (policyfetch.Document, error) {
			t.Error("无效建议触发取证", item)
			return policyfetch.Document{}, errors.New("未预期的取证")
		})
		if err != nil || len(res.Findings) != 0 || !res.Partial || len(res.Limits) != 1 {
			t.Fatalf("无效建议未被单独标记 %s %+v %v", item, res, err)
		}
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

// TestResearchNarrowRetryKeepsTheLimitation 验证重试调整调查重点并保留首次失败的限制说明。
func TestResearchNarrowRetryKeepsTheLimitation(t *testing.T) {
	for _, first := range []error{aigateway.ErrTimeout, nil} {
		calls := 0
		var initialFocus string
		doc := policyFixture(t)
		res, err := Run(t.Context(), Input{
			Rules: doc,
			Lines: []string{"问答", "资格条件"},
		}, func(_ context.Context, system, data string, web bool) ([]byte, error) {
			if !strings.Contains(system, doc) {
				t.Fatal("调查重试改变了规则")
			}
			calls++
			var request struct {
				// Focus 是本次调查的重点，重试须调整调查范围。
				Focus string `json:"focus"`
			}
			if err := json.Unmarshal([]byte(data), &request); err != nil || !web || !strings.Contains(data, "资格条件") {
				t.Fatal("调查须保留全文并联网", err)
			}
			if calls == 1 {
				initialFocus = request.Focus
				return toolRecord(`{"items":null}`, testLink), first
			}
			if request.Focus == "" || request.Focus == initialFocus {
				t.Fatal("重试未调整调查重点")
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
	doc := policyFixture(t)
	result, err := run(t.Context(), Input{
		Rules: doc,
		Lines: lines,
	}, func(_ context.Context, system, user string, web bool) ([]byte, error) {
		if !strings.Contains(system, doc) {
			t.Fatal("分段、补查或终审丢失了完整规则")
		}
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
	doc := policyFixture(t)
	res, err := run(t.Context(), Input{
		Rules: doc,
		Lines: []string{"办理条件", "所有人"},
	}, func(_ context.Context, system, _ string, web bool) ([]byte, error) {
		if !strings.Contains(system, doc) {
			t.Fatal("终审重试丢失了规则")
		}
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

// TestDiscardRechecksMergedPrivacy 验证终审撤回中间改句后，拼接出号码的修改整段撤回。
func TestDiscardRechecksMergedPrivacy(t *testing.T) {
	input := Input{
		Lines: []string{"登记说明", "所有人", "编号138甲5乙"},
	}
	res, err := run(t.Context(), input, func(_ context.Context, _, data string, web bool) ([]byte, error) {
		if web {
			return toolRecord(report(
				claim(1, "所有人", "合格申请人", testLink),
				claim(2, "甲", "1234", testLink),
				claim(2, "5", "及", testLink),
				claim(2, "乙", "678", testLink),
			), testLink), nil
		}
		// 所有建议同时应用时两组数字有分隔，撤回第三项才会拼成完整号码。
		if !strings.Contains(data, "编号1381234及678") {
			t.Fatal("终审未收到完整的安全候选")
		}
		return []byte(report(
			`{"id":1,"action":"keep","proof":[1]}`,
			`{"id":2,"action":"keep","proof":[1]}`,
			`{"id":3,"action":"discard"}`,
			`{"id":4,"action":"keep","proof":[1]}`,
		)), nil
	}, readFixture)
	if err != nil || !res.Partial || len(res.Limits) != 1 || len(res.Findings) != 1 ||
		res.Findings[0].Line != 1 || res.Findings[0].Fix != "合格申请人" {
		t.Fatalf("终审后的拼接风险未按段隔离 %+v %v", res, err)
	}
}
