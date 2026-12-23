package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/policyfetch"

	"mygo-immigration/backend/internal/service/policy"
)

func TestProbeGroupPages(t *testing.T) {
	input := `[{"draft":{"sources":[
        {"url":"https://www.gov.hk/p.pdf#page=1","quote":"首次公告"},
        {"url":"https://www.gov.hk/p.pdf#page=1","quote":"重复"},
        {"url":"https://www.gov.hk/p.pdf#page=2","quote":"首次公告"}
    ]}}]`
	sources, err := readSources(strings.NewReader(input))
	if err != nil || len(sources) != 1 {
		t.Fatal(sources, err)
	}
	var log, save bytes.Buffer
	calls := 0
	fetch := func(_ context.Context, raw string) (policyfetch.Document, int, error) {
		calls++
		if raw != "https://www.gov.hk/p.pdf" {
			t.Fatal(raw)
		}
		return policyfetch.Document{Text: "【第 1 页】\n首次公告 重复 重复\n【第 2 页】\n更新内容", Pages: []string{"首次公告 重复 重复", "更新内容"}}, http.StatusOK, nil
	}
	err = probe(t.Context(), sources, false, fetch, json.NewEncoder(&log), json.NewEncoder(&save))
	if err != nil || calls != 1 || strings.Count(save.String(), "\n") != 1 || !strings.Contains(save.String(), "首次公告") {
		t.Fatal(err, calls)
	}
	output := strings.Split(strings.TrimSpace(log.String()), "\n")
	if len(output) != 2 || !strings.Contains(output[0], `"hits":2`) || !strings.Contains(output[0], `"unique":1`) || !strings.Contains(output[1], `"hits":0`) || strings.Contains(log.String(), "公告") || strings.Contains(log.String(), "gov.hk") {
		t.Fatal(log.String())
	}
}

func TestProbeUnapproved(t *testing.T) {
	t.Setenv("AI_POLICY_SOURCE_URLS", "")
	t.Setenv("AI_POLICY_SOURCE_PREFIXES", "")
	sources := sourceList{"https://www.gov.hk/": {"https://www.gov.hk/": {"证据"}}}
	var log, save bytes.Buffer
	if probe(t.Context(), sources, true, policy.ProbePolicySource, json.NewEncoder(&log), json.NewEncoder(&save)) == nil || save.Len() > 0 || !strings.Contains(log.String(), "未核准") {
		t.Fatal(log.String())
	}
	if _, err := readSources(strings.NewReader(`[{"draft":{"sources":[{"url":"https://www.gov.hk/?a=1","quote":"q"}]}}]`)); err == nil {
		t.Fatal("接受了不安全请求")
	}
}
