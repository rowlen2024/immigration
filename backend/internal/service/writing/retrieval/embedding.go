//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  通过固定回环地址进行候选资料的可选语义排序
//
//  Date: 2026-12-22
//  Author: mixlinker

package retrieval

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"mygo-immigration/backend/internal/repository"
)

// 可选的本机多语言嵌入服务，只对词法短名单重排。固定回环地址，
// 禁用环境代理和跳转，不使用网关凭据，不传来源网址、原文或未审核资料。
var writingEmbeddingModel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}(:[a-zA-Z0-9_.-]{1,32})?$`)

// ValidEmbeddingModel 只允许本地模型名及其版本标签。
func ValidEmbeddingModel(model string) bool {
	return writingEmbeddingModel.MatchString(model) && !strings.Contains(strings.ToLower(model), "cloud")
}

// Rerank 仅在获得完整且有效的本地向量后重排候选，失败保留词法顺序。
// input 由问题和与 catalogue 一一对应的脱敏材料组成。
func Rerank(ctx context.Context, model string, transport http.RoundTripper, input []string, catalogue []repository.WritingScope) {
	data, _ := json.Marshal(map[string]any{
		"model":    model,
		"input":    input,
		"truncate": false,
	})
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:11434/api/embed", bytes.NewReader(data))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	// maxResponse 限制本机模型响应的最大字节数。
	const maxResponse = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	var result struct {
		// Embeddings 的首个向量表示问题，其余按候选的原顺序返回。
		Embeddings [][]float64 `json:"embeddings"`
	}
	if err != nil || len(raw) > maxResponse || json.Unmarshal(raw, &result) != nil || len(result.Embeddings) != len(input) {
		return
	}
	queryVector := result.Embeddings[0]
	if len(queryVector) == 0 || len(queryVector) > 4096 {
		return
	}
	scores := map[repository.WritingScope]float64{}
	for i, vector := range result.Embeddings[1:] {
		if len(vector) != len(queryVector) {
			return
		}
		var xy, xx, yy float64
		for j, y := range vector {
			x := queryVector[j]
			xy += x * y
			xx += x * x
			yy += y * y
		}
		cosine := xy / math.Sqrt(xx*yy)
		if math.IsNaN(cosine) || math.IsInf(cosine, 0) || math.Abs(cosine) > 1.000001 {
			return
		}
		// 保留原排名的贡献，确保某一主题不会占用其他主题的候选名额。
		scores[catalogue[i]] = cosine - float64(i)*.1
	}
	slices.SortStableFunc(catalogue, func(a, b repository.WritingScope) int { return cmp.Compare(scores[b], scores[a]) })
}
