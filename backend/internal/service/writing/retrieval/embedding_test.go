//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  验证向量分数与原排名的组合及异常响应回退
//
//  Date: 2026-12-22
//  Author: mixlinker

package retrieval

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/repository"
)

// embeddingResponse 用预设响应体代替本机向量服务。
type embeddingResponse string

// RoundTrip 仅返回内存中的响应，不访问网络。
func (body embeddingResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(string(body))),
	}, nil
}

// TestRerank 验证完整响应才可重排，尾项异常时也须保留全部候选的原顺序。
func TestRerank(t *testing.T) {
	input := []string{"申请条件", "甲", "乙", "丙"}
	original := []repository.WritingScope{
		{PolicyID: 1},
		{PolicyID: 2},
		{PolicyID: 3},
	}
	// 余弦相似度依次为 0.8、1 和约 0.95。丙仅凭相似度能超过甲，计入原排名后仍落后于甲。
	const valid = `{"embeddings":[[1,0],[4,3],[1,0],[3,1]]}`
	got := slices.Clone(original)
	Rerank(t.Context(), "local-model", embeddingResponse(valid), input, got)
	if !slices.Equal(got, []repository.WritingScope{original[1], original[0], original[2]}) {
		t.Fatalf("重排未同时考虑相似度和原排名 %v", got)
	}

	for name, body := range map[string]string{
		"响应截断":   `{"embeddings":[[1,0],[4,3],[1,0],`,
		"候选不足":   `{"embeddings":[[1,0],[4,3],[1,0]]}`,
		"尾项维度不符": `{"embeddings":[[1,0],[4,3],[1,0],[1]]}`,
		"尾项零向量":  `{"embeddings":[[1,0],[4,3],[1,0],[0,0]]}`,
		"响应超限":   valid + strings.Repeat(" ", 1<<20),
	} {
		got := slices.Clone(original)
		Rerank(t.Context(), "local-model", embeddingResponse(body), input, got)
		if !slices.Equal(got, original) {
			t.Errorf("%s 时改变了原顺序 %v", name, got)
		}
	}
}
