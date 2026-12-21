package service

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

func validEmbeddingModel(model string) bool {
	return writingEmbeddingModel.MatchString(model) && !strings.Contains(strings.ToLower(model), "cloud")
}

func (w *writingWork) rerankWriting(ctx context.Context, lookup *writingSearch, model string, transport http.RoundTripper) {
	if len(lookup.catalogue) < 2 || !validEmbeddingModel(model) {
		return
	}
	query := []string{w.in.Subject, w.in.Brief}
	for _, q := range lookup.questions {
		query = append(query, q.question)
	}
	input := []string{clippedWriting(strings.Join(query, "\n"), 600)}
	for _, row := range lookup.catalogue {
		h := w.searchHints[row]
		input = append(input, clippedWriting(strings.Join([]string{h.title, row.Program, row.Topic, row.Jurisdiction, row.SubjectType, h.conclusion}, " "), 400))
	}
	data, _ := json.Marshal(map[string]any{"model": model, "input": input, "truncate": false})
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1:11434/api/embed", bytes.NewReader(data))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	const maxResponse = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	var result struct {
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
		scores[lookup.catalogue[i]] = cosine - float64(i)*.1
	}
	slices.SortStableFunc(lookup.catalogue, func(a, b repository.WritingScope) int { return cmp.Compare(scores[b], scores[a]) })
}
