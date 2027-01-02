package aigateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestEvidenceOnlyOmitsNetworkTools(t *testing.T) {
	in := Request{Provider: "sub2api", BaseURL: "https://gateway.example/v1", Model: "sample", Token: "dummy-secret", Timeout: time.Second}
	_, err := (Client{}).researchResponse(EvidenceOnly(t.Context()), in, stubTransport(func(req *http.Request) (*http.Response, error) {
		var body map[string]any
		if json.NewDecoder(req.Body).Decode(&body) != nil || body["tools"] != nil || body["tool_choice"] != nil || body["include"] != nil || body["store"] != false {
			t.Fatal("补读复核不能开启联网工具")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed"}`))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestResearchResponseContract(t *testing.T) {
	in := Request{Provider: "sub2api", BaseURL: "https://gateway.example/v1", Model: "sample", Token: "dummy-secret", System: "research", User: "mock", Timeout: time.Second}
	for _, tc := range []struct {
		code int
		body string
		want error
	}{
		{200, `{"status":"completed"}`, nil},
		{200, `{"text":"dummy-secret"}`, ErrResponse},
		{200, "invalid", ErrResponse},
		{200, strings.Repeat(" ", (6<<20)+1) + "{}", ErrResponse},
		{302, in.Token, ErrRejected}, {400, in.Token, ErrRejected}, {401, in.Token, ErrAuth}, {403, in.Token, ErrAuth},
		{408, in.Token, ErrTimeout}, {429, in.Token, ErrBusy}, {502, in.Token, ErrUpstream}, {504, in.Token, ErrTimeout},
	} {
		calls := 0
		got, err := (Client{}).researchResponse(t.Context(), in, stubTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			var body map[string]any
			if req.Method != "POST" || req.URL.String() != in.BaseURL+"/responses" || req.Header.Get("Authorization") != "Bearer "+in.Token || json.NewDecoder(req.Body).Decode(&body) != nil {
				t.Fatal("model request changed")
			}
			if body["store"] != false || body["stream"] != false || body["tool_choice"] != "auto" || body["model"] != in.Model || body["input"] != in.User || body["instructions"] != in.System ||
				fmt.Sprint(body["tools"]) != "[map[type:web_search]]" || fmt.Sprint(body["include"]) != "[web_search_call.action.sources]" {
				t.Fatal("缺少按需联网或来源追溯")
			}
			return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": []string{"https://untrusted.example/path"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}))
		if calls != 1 || !errors.Is(err, tc.want) {
			t.Fatalf("HTTP %d 被误分类或发生跳转 %v", tc.code, err)
		}
		if err != nil {
			if got != nil || strings.Contains(err.Error(), in.Token) {
				t.Fatalf("HTTP %d 返回了错误正文或泄露了凭据", tc.code)
			}
			continue
		}
		if string(got) != tc.body {
			t.Fatal("联网响应正文发生变化")
		}
	}
	for _, base := range []string{"https://localhost", "http://127.0.0.1", "https://gateway.example/v1/", "https://example.invalid?leak=1"} {
		blocked := in
		blocked.BaseURL = base
		if _, err := (Client{}).ResearchResponse(t.Context(), blocked); !errors.Is(err, ErrTarget) {
			t.Fatal(err)
		}
	}
}

func TestResearchResponseTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, timeout := range []time.Duration{time.Second, 120 * time.Second, 300 * time.Second, 480 * time.Second} {
			in := Request{Provider: "sub2api", BaseURL: "https://gateway.example/v1", Model: "sample", Token: "dummy-secret", Timeout: timeout}
			start := time.Now()
			_, err := (Client{}).researchResponse(t.Context(), in, stubTransport(func(req *http.Request) (*http.Response, error) {
				<-req.Context().Done()
				return nil, req.Context().Err()
			}))
			if !errors.Is(err, ErrTimeout) || time.Since(start) != timeout {
				t.Fatalf("期望 %s 超时，实际 %s，错误 %v", timeout, time.Since(start), err)
			}
		}
	})
}

func TestReasoningEffortProtocols(t *testing.T) {
	for _, effort := range []string{"", "none", "minimal", "low", "medium", "high", "xhigh", "max", "unsupported"} {
		in := Request{Provider: "sub2api", BaseURL: "https://gateway.example/v1", Model: "m", Token: "test-key", Timeout: time.Second, ReasoningEffort: effort}
		calls := 0
		transport := stubTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			var body map[string]any
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			_, hasChat := body["reasoning_effort"]
			_, hasResearch := body["reasoning"]
			if strings.HasSuffix(req.URL.Path, "/responses") {
				expected := effort
				if expected == "" {
					expected = "xhigh"
				}
				if hasChat || fmt.Sprint(body["reasoning"]) != "map[effort:"+expected+"]" {
					t.Fatalf("Responses 推理设置错误 %q", effort)
				}
			} else if hasResearch || hasChat != (effort != "") || (hasChat && body["reasoning_effort"] != effort) {
				t.Fatalf("Chat 推理设置错误 %q", effort)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`))}, nil
		})
		_, chatErr := (Client{}).complete(t.Context(), in, transport)
		_, researchErr := (Client{}).researchResponse(t.Context(), in, transport)
		if effort == "unsupported" {
			if calls != 0 || !errors.Is(chatErr, ErrTarget) || !errors.Is(researchErr, ErrTarget) {
				t.Fatal("无效参数发到了模型")
			}
		} else if calls != 2 || chatErr != nil || researchErr != nil {
			t.Fatalf("%q %d %v %v", effort, calls, chatErr, researchErr)
		}
	}
}
