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
	"strings"

	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/writing/retrieval"
)

// rerankWriting 将问题和检索短名单裁剪为本机重排所需的最少材料。
func (w *writingWork) rerankWriting(ctx context.Context, lookup *writingSearch, model string, transport http.RoundTripper) {
	if len(lookup.catalogue) < 2 || !retrieval.ValidEmbeddingModel(model) {
		return
	}
	query := []string{w.in.Subject, w.in.Brief}
	for _, q := range lookup.questions {
		query = append(query, q.question)
	}
	input := []string{ai.Clip(strings.Join(query, "\n"), 600)}
	for _, row := range lookup.catalogue {
		h := w.searchHints[row]
		input = append(input, ai.Clip(strings.Join([]string{h.title, row.Program, row.Topic, row.Jurisdiction, row.SubjectType, h.conclusion}, " "), 400))
	}
	retrieval.Rerank(ctx, model, transport, input, lookup.catalogue)
}
