package service

import (
	"testing"
	"time"
)

func executeWritingStep(t *testing.T, f *writingFlow, want string, result writingOutcome) {
	t.Helper()
	step, err := f.begin(f.revision, f.state == "failed", time.Now())
	if err != nil || step.stage != want {
		t.Fatalf("expected %s, got %+v, err=%v", want, step, err)
	}
	if f.charge(step) != nil || f.finish(step, result) != nil {
		t.Fatalf("failed to complete %s", want)
	}
}

func TestWritingFlowShortDraft(t *testing.T) {
	for _, mode := range []string{"create", "optimize"} {
		for _, check := range []writingOutcome{writingOK, writingFixable, writingBlocked} {
			f, err := newWritingFlow(mode, 1, 6)
			if err != nil {
				t.Fatal(err)
			}
			executeWritingStep(t, &f, "plan", writingOK)
			executeWritingStep(t, &f, mode, writingOK)
			executeWritingStep(t, &f, "review", check)
			if check == writingBlocked {
				if f.state != "needs_review" || f.approved || f.calls != 3 {
					t.Fatal(f)
				}
				if _, err = f.begin(f.revision, false, time.Now()); err != aiConflict {
					t.Fatal(err)
				}
				continue
			}
			want := 4
			if check == writingFixable {
				want = 6
				executeWritingStep(t, &f, "revise", writingOK)
				if f.approved {
					t.Fatal("unreviewed revision")
				}
				executeWritingStep(t, &f, "recheck", writingOK)
			}
			if !f.approved {
				t.Fatal("no approved body")
			}
			executeWritingStep(t, &f, "seo", writingOK)
			if f.calls != want || f.state != "done" {
				t.Fatal(f)
			}
		}
	}
}

func TestWritingFlowLongDraft(t *testing.T) {
	f, err := newWritingFlow("optimize", 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	executeWritingStep(t, &f, "plan", writingOK)
	for _, stage := range []string{"optimize", "review", "revise", "recheck"} {
		for i := 1; i <= 2; i++ {
			if f.part != i || f.approved {
				t.Fatal(f)
			}
			r := writingOK
			if stage == "review" && i == 1 || stage == "recheck" && i == 2 {
				r = writingFixable
			}
			executeWritingStep(t, &f, stage, r)
		}
	}
	if f.state != "needs_review" || f.calls != 9 || f.approved {
		t.Fatal(f)
	}
}

func TestWritingFlowQuotaAndCancellation(t *testing.T) {
	now := time.Now()
	f, err := newWritingFlow("seo", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	rev := f.revision
	step, err := f.begin(rev, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.begin(rev, false, now); err != aiConflict {
		t.Fatal("duplicate step")
	}
	if err = f.deferStep(step, now.Add(time.Minute)); err != nil || f.calls != 0 {
		t.Fatal(f, err)
	}
	if _, err = f.begin(f.revision, false, now); err != aiRateLimited {
		t.Fatal(err)
	}
	late, err := f.begin(f.revision, false, now.Add(time.Minute))
	if err != nil || f.charge(step) != aiConflict || f.charge(late) != nil || f.charge(late) != aiConflict {
		t.Fatal(f, err)
	}
	if f.deferStep(late, now) != aiConflict {
		t.Fatal("refunded a sent call")
	}
	if f.cancel(f.revision) != nil || f.finish(late, writingOK) != aiConflict || f.calls != 1 || f.state != "cancelled" {
		t.Fatal(f)
	}
}

func TestWritingFlowRetrySEO(t *testing.T) {
	f, err := newWritingFlow("optimize", 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"plan", "optimize", "review"} {
		executeWritingStep(t, &f, stage, writingOK)
	}
	executeWritingStep(t, &f, "seo", writingFailed)
	if !f.approved || f.state != "failed" {
		t.Fatal(f)
	}
	if _, err = f.begin(f.revision, true, time.Now()); err != aiRateLimited {
		t.Fatal(err)
	}
	if f.extend(f.revision, 1) != nil {
		t.Fatal(f)
	}
	if _, err = f.begin(f.revision, false, time.Now()); err != aiBadRequest {
		t.Fatal("unexpected implicit retry")
	}
	executeWritingStep(t, &f, "seo", writingOK)
	if f.state != "done" || f.calls != 5 || !f.approved {
		t.Fatal(f)
	}
}

func TestWritingFlowBudgetBounds(t *testing.T) {
	for _, tc := range []struct {
		mode          string
		parts, budget int
	}{
		{"unknown", 1, 4}, {"create", 2, 6}, {"optimize", 0, 4}, {"optimize", 2, 5}, {"create", 1, 7}, {"seo", 1, 2}, {"seo", 2, 1}, {"optimize", 2, 11},
	} {
		if _, err := newWritingFlow(tc.mode, tc.parts, tc.budget); err != aiBadRequest {
			t.Fatal(tc)
		}
	}
	f, _ := newWritingFlow("seo", 1, 1)
	executeWritingStep(t, &f, "seo", writingOK)
	if f.approved || f.state != "done" {
		t.Fatal("SEO cannot approve the body")
	}
}
