package service

import (
	"context"
	"net/http"
	"strings"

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
	input := []string{clippedWriting(strings.Join(query, "\n"), 600)}
	for _, row := range lookup.catalogue {
		h := w.searchHints[row]
		input = append(input, clippedWriting(strings.Join([]string{h.title, row.Program, row.Topic, row.Jurisdiction, row.SubjectType, h.conclusion}, " "), 400))
	}
	retrieval.Rerank(ctx, model, transport, input, lookup.catalogue)
}
