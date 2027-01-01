package correctionengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"mygo-immigration/backend/internal/aigateway"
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
func TestManyFindingsAcrossParagraphs(t *testing.T) {
	const count = 72
	in := Input{Lines: []string{"申请须知"}}
	var claims []string
	for line := 1; line <= count; line++ {
		in.Lines = append(in.Lines, fmt.Sprintf("第%d项适用于所有人。", line))
		claims = append(claims, claim(line, "所有人", "参与登记的合格申请人", testLink))
	}
	res, err := Run(t.Context(), in, func(context.Context, string, string) ([]byte, error) {
		return toolRecord(report(claims...), testLink), nil
	})
	if err != nil || res.Partial || res.Proposed != count || len(res.Findings) != count || len(res.Limits) != 0 {
		t.Fatalf("候选 %d，可用 %d，限制 %v，错误 %v", res.Proposed, len(res.Findings), res.Limits, err)
	}
	for i, f := range res.Findings {
		if f.Line != i+1 || len(f.Sources) != 1 {
			t.Fatalf("第 %d 条定位或引用错误 %+v", i+1, f)
		}
	}
}

// TestUnsafeOrUnlocatableProposal 验证定位错误、占位符、非纯文本及拼接凭据不会进入建议。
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
		call := func(_ context.Context, _, _ string) ([]byte, error) {
			return toolRecord(report(item), testLink), nil
		}
		res, err := Run(t.Context(), in, call)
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
		{[]byte(`{"status":"incomplete","output":[]}`), ErrFormat},
		{toolRecord(`{"items":null}`, testLink), ErrFormat},
		{toolRecord(`{"items":[`, testLink), ErrFormat},
		{toolRecord("```json\n"+report()+"\n```", testLink), nil},
	}
	for i, c := range cases {
		res, err := Run(t.Context(), Input{Lines: []string{"公司活动回顾"}}, func(context.Context, string, string) ([]byte, error) { return c.raw, nil })
		if !errors.Is(err, c.want) || len(res.Findings) > 0 {
			t.Fatalf("%d 生成了错误的结果 %#v %v", i, res, err)
		}
	}
}

func TestFailureAndCancellation(t *testing.T) {
	errSentinel := errors.New("渠道中断")
	call := func(context.Context, string, string) ([]byte, error) { return nil, errSentinel }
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
	_, err := Run(ctx, Input{Lines: []string{"所有人"}}, func(context.Context, string, string) ([]byte, error) {
		cancel()
		return toolRecord(report(claim(0, "所有人", "合格申请人", testLink)), testLink), nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestOneFullArticleAndObservedSources(t *testing.T) {
	in := Input{Rules: policyFixture(t), Lines: []string{"所有人", strings.Repeat("甲", 21000), "需登记"}}
	var calls atomic.Int32
	target := "https://www.immd.gov.hk/pdforms/id(c)982.pdf"
	link := "https://www.immd.gov.hk/pdforms/id%28c%29982.pdf#page=21"
	a := strings.Replace(claim(0, "所有人", "合格申请人", link), `"priority":"优先改",`, "", 1)
	b := claim(2, "需登记", "仅需登记一次", target)
	res, err := Run(t.Context(), in, func(_ context.Context, sys, user string) ([]byte, error) {
		calls.Add(1)
		if !strings.Contains(sys, in.Rules) || !strings.Contains(user, in.Lines[1]) || !strings.Contains(user, `"line":2`) || strings.Contains(user, "focus") || strings.Contains(user, "recheck") {
			t.Fatal("必须提交整篇原稿和完整技能")
		}
		return toolRecord(report(b, a, a), target), nil
	})
	if err != nil || calls.Load() != 1 || res.Proposed != 3 || len(res.Findings) != 2 || res.Partial || res.Findings[0].Priority != "" || res.Findings[0].Line != 0 {
		t.Fatalf("%v %+v", err, res)
	}
	if got := res.Findings[0].Sources[0]; got.URL != target || got.Title != "www.immd.gov.hk" || got.Page != 0 || got.Excerpt != officialQuote {
		t.Fatal("应使用工具原始地址及模型短引，不推断标题或页码", got)
	}
	for _, different := range []string{"id(c)983.pdf", "id%2528c%2529982.pdf", "id%2Fc%29982.pdf", "id(c)982.pdf/"} {
		if referenceKey(approved(target)) == referenceKey(approved(strings.Replace(target, "id(c)982.pdf", different, 1))) {
			t.Fatal(different)
		}
	}
}

func TestConflictsAndMissingEvidenceAreLocal(t *testing.T) {
	in := Input{Lines: []string{"甲乙丙丁", "所有人", "有效期"}}
	a, b, c := claim(0, "甲乙", "一", testLink), claim(0, "乙丙", "二", testLink), claim(0, "丙丁", "三", testLink)
	missing := strings.Replace(claim(1, "所有人", "合格申请人", testLink), `]}`, `,{"url":"`+otherLink+`","quote":""}]}`, 1)
	for _, set := range [][]string{{a, b, c}, {c, b, a}, {a, claim(0, "甲乙", "不同替换", testLink)}} {
		calls := 0
		res, err := Run(t.Context(), in, func(context.Context, string, string) ([]byte, error) {
			calls++
			return toolRecord(report(append(set, missing, claim(2, "有效期", "申请期", testLink))...), testLink, otherLink), nil
		})
		if err != nil || calls != 1 || !res.Partial || len(res.Limits) != 2 || len(res.Findings) != 1 || res.Findings[0].Line != 2 {
			t.Fatalf("%v %+v", err, res)
		}
	}
}

func TestOnlyExplicitNoPolicyMaySkipTools(t *testing.T) {
	empty := `{"has_policy":false,"items":[],"limits":[]}`
	noTools := func(answer string) []byte {
		return []byte(fmt.Sprintf(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":%q}]}]}`, answer))
	}
	for _, c := range []struct {
		raw  []byte
		want error
	}{
		{noTools(empty), nil},
		{noTools(report()), ErrWeb},
		{noTools(strings.Replace(empty, "false", "true", 1)), ErrWeb},
		{noTools(`{"has_policy":false,"items":[]}`), ErrFormat},
		{noTools(`{"has_policy":false,"items":[],"limits":["缺少依据"]}`), ErrFormat},
		{toolRecord(empty), ErrWeb},
		{[]byte(strings.ReplaceAll(string(toolRecord(empty, testLink)), `"status":"completed","type":"web_search_call"`, `"status":"failed","type":"web_search_call"`)), ErrWeb},
	} {
		res, err := Run(t.Context(), Input{Lines: []string{"个人经历"}}, func(context.Context, string, string) ([]byte, error) { return c.raw, nil })
		if !errors.Is(err, c.want) || res.Partial || len(res.Findings) != 0 {
			t.Fatalf("%v %s", err, c.raw)
		}
	}
}

func TestTimeoutAndInvalidOutputDoNotNarrowCoverage(t *testing.T) {
	for _, want := range []error{aigateway.ErrTimeout, ErrFormat} {
		calls := 0
		_, err := Run(t.Context(), Input{Lines: []string{"标题"}}, func(context.Context, string, string) ([]byte, error) {
			calls++
			if want == ErrFormat {
				return toolRecord(`{"items":[`, testLink), nil
			}
			return nil, want
		})
		if !errors.Is(err, want) || calls != 1 {
			t.Fatal(calls, err)
		}
	}
}

func TestMergedSensitiveProposalDoesNotBlockOtherParagraph(t *testing.T) {
	input := Input{Lines: []string{"标题", "所有人", "编号138甲乙"}}
	res, err := Run(t.Context(), input, func(context.Context, string, string) ([]byte, error) {
		return toolRecord(report(claim(1, "所有人", "合格申请人", testLink), claim(2, "甲", "1234", testLink), claim(2, "乙", "5678", testLink)), testLink), nil
	})
	if err != nil || !res.Partial || len(res.Findings) != 1 || res.Findings[0].Line != 1 {
		t.Fatal(err, res)
	}
}

func TestOfficialCoverageAndRequiredReferences(t *testing.T) {
	runReport := func(body string, urls ...string) Result {
		t.Helper()
		r, err := Run(t.Context(), Input{Lines: []string{"所有人"}}, func(context.Context, string, string) ([]byte, error) {
			return toolRecord(body, urls...), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := runReport(report(), "https://example.org/login"); !r.Partial || len(r.Limits) != 1 {
		t.Fatal("无安全的来源链接不能报完成", r)
	}
	base := claim(0, "所有人", "部分人", testLink)
	var urls []string
	var citations []string
	for i := range 4 {
		url := fmt.Sprintf("https://www.info.gov.hk/file-%d.html", i)
		urls = append(urls, url)
		citations = append(citations, fmt.Sprintf(`{"url":%q,"quote":%q}`, url, officialQuote))
	}
	item := strings.Split(base, `"sources":`)[0] + `"sources":[` + strings.Join(citations, ",") + `]}`
	if r := runReport(report(item), urls...); r.Partial || len(r.Findings) != 1 || len(r.Findings[0].Sources) != 4 {
		t.Fatal("应校验并保留全部必要来源", r)
	}
	if r := runReport(report(item), urls[:3]...); !r.Partial || len(r.Findings) != 0 || !strings.Contains(r.Limits[0], "检索记录") {
		t.Fatal("不能跳过未匹配的必要来源", r)
	}
}
