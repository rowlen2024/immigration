//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  目录检索嵌入排序
//
//  Date: 2026-12-22
//  Author: mixlinker

package writing

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/writing/retrieval"
)

// rerankWriting 将问题和检索短名单裁剪为本机重排所需的最少材料。
func (w *writingWork) rerankWriting(ctx context.Context, lookup *writingSearch, model string, transport http.RoundTripper) {
	if len(lookup.catalogue) < 2 || !retrieval.ValidEmbeddingModel(model) {
		return
	}
	eligible := lookup.catalogue
	if lookup.allowed != nil {
		eligible, _ = lookup.referenceOptions(w.article())
	}
	if len(eligible) < 2 {
		return
	}
	// 先重排通过范围核验的短名单，再截取目录。仅供发现的线索不参与，
	// 不提供正文、资料网址、官方引文或版本链。
	pool := slices.Concat(eligible, lookup.reserve)
	query := []string{w.in.Subject, w.in.Brief}
	for _, q := range lookup.questions {
		query = append(query, q.question)
	}
	input := []string{ai.Clip(strings.Join(query, "\n"), 600)}
	for _, row := range pool {
		h := w.searchHints[row]
		input = append(input, ai.Clip(strings.Join([]string{h.title, row.Program, row.Topic, row.Jurisdiction, row.SubjectType, h.conclusion}, " "), 400))
	}
	for _, text := range input {
		if !ai.SafeText(text) {
			return
		}
	}
	retrieval.Rerank(ctx, model, transport, input, pool)
	// 允许弱候选竞争剩余名额，不得挤掉已逐项核对的自动候选。
	n := len(eligible)
	for i := n; i < len(pool); i++ {
		if !slices.Contains(lookup.automatic, pool[i]) {
			continue
		}
		for j := n - 1; j >= 0; j-- {
			if !slices.Contains(lookup.automatic, pool[j]) {
				pool[i], pool[j] = pool[j], pool[i]
				break
			}
		}
	}
	next := 0
	for i, row := range lookup.catalogue {
		if slices.Contains(eligible, row) {
			lookup.catalogue[i] = pool[next]
			next++
		}
	}
	lookup.reserve = pool[n:]
}
