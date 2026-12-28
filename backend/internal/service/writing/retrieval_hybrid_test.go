//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  多语言检索、候选配额与本机向量重排

package writing

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/policytest"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

func TestWritingBilingualRetrievalDoesNotAuthorize(t *testing.T) {
	r := policytest.Example()
	r.Scope = retrievalScope(7, "青松计划", "净资产", "申请人").Scope
	r.Title = "青松计划资产评估"
	r.Sources[0].Quote = "Documented ownership requires independent financial verification."
	v := policytest.Version(1, r, evidence.ScopeIndex(r.Scope))
	w := exampleReviewWork()
	w.indexWritingVersions([]repository.VersionState{v}, "2026-12-20")
	for _, tc := range []struct {
		text    string
		allowed bool
	}{
		{"甲区青松计划申请人的 net assets", true},
		{"甲区青松计划申请人的淨資產", true},
		{"甲区青松计划申请人的 documented ownership independent financial verification", true},
		{"甲区青松计划申请人的 magnet assets", false},
		{"甲区申请人的 net assets", false},
		{"去年甲区青松计划申请人的 net assets", false},
	} {
		w.in.Subject = tc.text
		got := w.searchWritingScopes(w.scopes, false)
		if (len(got.allowed) == 1) != tc.allowed || len(got.automatic) > 0 {
			t.Errorf("检索词扩展不应改变计划、身份、日期或自动入证 %s %+v", tc.text, got)
		}
	}
	v.Withdrawn = true
	w.in.Subject = "甲区青松计划申请人的 net assets"
	w.indexWritingVersions([]repository.VersionState{v}, "2026-12-20")
	if got := w.searchWritingScopes(w.scopes, false); len(got.catalogue) > 0 {
		t.Fatal("撤回版本进入词法索引")
	}
}

func TestWritingCataloguePrioritizesEligiblePassages(t *testing.T) {
	w := exampleReviewWork()
	w.in.Subject = "青山计划学员"
	var rows []repository.WritingScope
	for i := 1; i <= writingCatalogueLimit+1; i++ {
		row := retrievalScope(uint64(i), "青山计划", fmt.Sprintf("流程%d", i), "学员")
		rows = append(rows, row)
		w.in.Brief += fmt.Sprintf("去年%s。", row.Topic)
	}
	valid := retrievalScope(92, "青山计划", "就读期限", "学员")
	other := retrievalScope(93, "松林计划", "就读期限", "学员")
	rows = append(rows, valid, other)
	w.original = [][]dto.WritingBlock{{{ID: "B1", Text: "甲区就读期限有多久？"}}}
	got := w.searchWritingScopes(rows, false)
	shown, opts := got.referenceOptions(w.article())
	if len(opts) != 1 || !slices.Equal(shown, []repository.WritingScope{valid}) || got.catalogue[0] != valid {
		t.Fatalf("后文可用事项被无日期、不同计划的候选挤出 %+v", got)
	}
}

func TestWritingReviewSupplementMultipleTopicsWithinScope(t *testing.T) {
	w := exampleReviewWork()
	w.in.Mode, w.in.Subject = "review", "甲区青松计划"
	w.original = [][]dto.WritingBlock{{{ID: "B1", Text: "申请时必须提交住宿证明和财务报表。"}, {ID: "B2", Text: "去年办理时必须提交健康证明。"}}}
	first := retrievalScope(1, "青松计划", "住宿证明", "申请人")
	second := retrievalScope(2, "青松计划", "财务报表", "申请人")
	past := retrievalScope(3, "青松计划", "健康证明", "申请人")
	other := retrievalScope(4, "远山计划", "财务报表", "申请人")
	w.scopes = []repository.WritingScope{first, second, past, other}
	w.searchHints = map[repository.WritingScope]writingHint{first: {}, second: {}, past: {}, other: {}}
	lookup := w.searchWritingScopes(w.scopes, false)
	w.lookup, w.questions = &lookup, lookup.questions
	refs, _ := w.reviewSupplement(nil)
	if len(lookup.automatic) > 0 || len(refs) != 2 || !slices.Contains(refs, writingReference{Key: 1}) || !slices.Contains(refs, writingReference{Key: 2}) {
		t.Fatalf("未能将同句的两个明确事项交给审核，或混入历史、其他计划 %+v", refs)
	}
	// 当前权限一旦消失，即使被选入补查列表也不得交给审核。
	delete(lookup.allowed, writingReference{Key: 1})
	refs, _ = w.reviewSupplement(nil)
	if !slices.Equal(refs, []writingReference{{Key: 2}}) {
		t.Fatalf("初检权限未被复验 %+v", refs)
	}
}

func TestWritingEmbeddingReranksBeforeCatalogueCut(t *testing.T) {
	w := exampleReviewWork()
	w.in.Subject = "甲区青山计划"
	w.searchHints = map[repository.WritingScope]writingHint{}
	var rows []repository.WritingScope
	for i := 1; i <= writingCatalogueLimit+1; i++ {
		row := retrievalScope(uint64(i), "青山计划", fmt.Sprintf("批次%02d", i), "学员")
		rows = append(rows, row)
		w.in.Brief += row.Topic + "。"
		w.searchHints[row] = writingHint{quotes: "不发送官方引文"}
	}
	got := w.searchWritingScopes(rows, false)
	if len(got.reserve) != 1 || got.reserve[0] != rows[len(rows)-1] {
		t.Fatalf("未保留重排候选 %+v", got)
	}
	// 合成本地协议响应，最后一条相关度最高。实际走回环 HTTP，
	// 测试不占用 Ollama 端口，不需要安装模型，也不访问外部服务。
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, req *http.Request) {
		var payload struct {
			Model string
			Input []string
		}
		if req.Host != "127.0.0.1:11434" || req.URL.Path != "/api/embed" || req.Method != "POST" ||
			req.Header.Get("Authorization") != "" || json.NewDecoder(req.Body).Decode(&payload) != nil ||
			payload.Model != "local-multilingual" || len(payload.Input) != len(rows)+1 ||
			strings.Contains(strings.Join(payload.Input, ""), "不发送官方引文") {
			t.Error("本地嵌入请求异常")
			http.Error(out, "invalid", 400)
			return
		}
		vectors := make([][]float64, len(payload.Input))
		for i := range vectors {
			vectors[i] = []float64{1, 0}
		}
		vectors[0], vectors[len(vectors)-1] = []float64{0, 1}, []float64{0, 1}
		_ = json.NewEncoder(out).Encode(map[string]any{"embeddings": vectors})
	}))
	defer server.Close()
	transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "127.0.0.1:11434" {
			return nil, fmt.Errorf("意外地址 %s", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	w.rerankWriting(t.Context(), &got, "local-multilingual", transport)
	shown, opts := got.referenceOptions(w.article())
	if len(opts) != writingCatalogueLimit || !slices.Contains(shown, rows[len(rows)-1]) || len(got.automatic) != 0 {
		t.Fatal("回环重排未能改变第12名之外的可选项，或越权添加引用")
	}
}
