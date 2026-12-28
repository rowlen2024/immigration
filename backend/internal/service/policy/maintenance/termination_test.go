package maintenance

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/internal/policytest"
)

func TestTerminationRequiresIndependentEndAndQuote(t *testing.T) {
	old := officialTestPolicy()
	old.ValidFrom, old.EffectiveOn = "2030-01-01", "2030-01-01"
	sources := officialTestSources()
	sources[0].URL = old.Sources[0].URL
	const quote = "河岸署自2031年1月2日起废止培训报名费规定。"
	sources[0].Text += "\n" + quote
	first := `{"action":"retire","valid_until":"2031-01-02","source_index":1,"quote":"` + quote + `"}`
	second := strings.NewReplacer("create", "retire", `"action":`, `"expressly_ended":true,"valid_until":"2031-01-02","action":`).Replace(policytest.OfficialVerify)
	out, err := runOfficialReply(t, old, sources, first, second, 2)
	if err != nil || out.Action != "retire" || out.Rule.Sources[0].Quote != quote || old.Sources[0].Quote == quote {
		t.Fatal(out, err)
	}
	for _, bad := range []string{strings.Replace(first, "2031-01-02", "2031-01-04", 1), strings.Replace(first, "2031-01-02", "2031-01-01", 1), strings.Replace(first, "河岸署", "海岸署", 1), strings.Replace(first, "index\":1", "index\":0", 1)} {
		if _, err := runOfficialReply(t, old, sources, bad, second, 1); !errors.Is(err, errTermination) {
			t.Fatal("错误废止证据", err)
		}
	}
	for _, bad := range []string{strings.Replace(second, "true", "false", 1), strings.Replace(second, "2031-01-02", "2031-01-01", 1), strings.Replace(second, "retire", "unchanged", 1)} {
		if _, err := runOfficialReply(t, old, sources, first, bad, 2); !errors.Is(err, errVerify) {
			t.Fatal("缺少独立确认", err)
		}
	}
	for _, word := range []string{"拟废止", "部分废止", "暂时停止", "申请截止", "并未废止"} {
		doc := officialTestSources()
		doc[0].Text += "\n" + strings.Replace(quote, "废止", word, 1)
		if _, err := runOfficialReply(t, old, doc, strings.Replace(first, "废止", word, 1), second, 1); err == nil {
			t.Fatal(word)
		}
	}
	for _, clause := range []string{"The registration fee is repealed on May 2, 2030.", "The registration fee may be repealed on 2 May 2030."} {
		doc := officialTestSources()
		doc[0].Text += "\n" + clause
		raw := strings.NewReplacer(quote, clause, "2031-01-02", "2030-05-02").Replace(first)
		if parseTermination(raw, old, doc, policytest.OfficialDay, &Decision{}) != strings.Contains(clause, "is repealed") ||
			parseTermination(strings.Replace(raw, "2030-05-02", "2030-05-03", 1), old, doc, policytest.OfficialDay, &Decision{}) {
			t.Fatal(clause)
		}
	}
}

func TestPolicyRetryExplainsFailure(t *testing.T) {
	now := time.Now()
	for _, err := range []error{context.DeadlineExceeded, &ai.Error{Code: 502, Message: "upstream private"}, &ai.Error{Code: 504}} {
		run := model.PolicyRun{Attempts: 2}
		Retry(&run, err, now)
		if run.Attempts != 2 || run.Status != "retrying" || run.NextAttemptAt == nil || strings.Contains(run.Reason, "private") {
			t.Fatal(run)
		}
	}
	messages := map[string]bool{}
	for _, err := range []error{ai.ErrBlocked, errExtract, errVerify, errEvidence, errTermination, ai.ErrConflict} {
		run := model.PolicyRun{Attempts: 2}
		Retry(&run, err, now)
		if run.Status != "attention" || messages[run.Reason] || run.Reason == "" {
			t.Fatal(run)
		}
		messages[run.Reason] = true
	}
}
