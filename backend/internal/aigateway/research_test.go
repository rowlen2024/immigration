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
			if body["store"] != false || body["stream"] != false || body["tool_choice"] != "required" || body["model"] != in.Model || body["input"] != in.User || body["instructions"] != in.System ||
				fmt.Sprint(body["tools"]) != "[map[type:web_search]]" || fmt.Sprint(body["include"]) != "[web_search_call.action.sources]" {
				t.Fatal("缺少强制联网或来源追溯")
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
		in := Request{Provider: "sub2api", BaseURL: "https://gateway.example/v1", Model: "sample", Token: "dummy-secret", Timeout: time.Second}
		_, err := (Client{}).researchResponse(t.Context(), in, stubTransport(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}))
		if !errors.Is(err, ErrTimeout) {
			t.Fatal(err)
		}
	})
}
