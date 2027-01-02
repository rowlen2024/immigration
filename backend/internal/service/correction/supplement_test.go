package correction

import (
	"context"
	"errors"
	"testing"

	"mygo-immigration/backend/internal/aigateway"
	ce "mygo-immigration/backend/internal/correctionengine"
)

func TestSupplementSharesBudgetAndCheckpoint(t *testing.T) {
	model := &fakeChannel{}
	s := &Service{models: model}
	var stages []string
	charged, tokens := 0, 0
	steps := callSteps{
		check:    func(context.Context) error { return nil },
		reserve:  func(ctx context.Context, stage string) error { stages = append(stages, stage); return nil },
		charged:  func(context.Context) error { charged++; return nil },
		received: func(_ context.Context, n int, _ string) error { tokens += n; return nil },
	}
	cache := stepCache{}
	call := s.stepCaller(1, 0, cache, steps)
	ctx := t.Context()
	if _, err := call(ctx, "全文", "原稿"); err != nil {
		t.Fatal(err)
	}
	sub := aigateway.EvidenceOnly(ctx)
	for range 2 {
		if _, err := call(sub, "补读", "片段"); err != nil {
			t.Fatal(err)
		}
	}
	if len(stages) != 2 || stages[1] != "核对补读的官方原文" || charged != 2 || tokens != 246 || model.calls != 2 {
		t.Fatal(stages, charged, tokens, model.calls)
	}
	model.dailyLimit = true
	if _, err := call(sub, "补读", "新资料"); !errors.Is(err, ce.ErrSupplementUnavailable) || charged != 2 {
		t.Fatal(err, charged)
	}
	if _, err := s.stepCaller(1, maxCalls, cache, steps)(sub, "补读", "其他资料"); !errors.Is(err, ce.ErrSupplementUnavailable) {
		t.Fatal(err)
	}
}
