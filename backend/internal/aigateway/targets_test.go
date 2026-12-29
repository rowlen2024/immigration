package aigateway

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const privateBase = "http://172.18.0.1:18080/v1"

func TestTargetPolicy(t *testing.T) {
	c := NewClient("http://proxy:7890", privateBase+"/")
	if c.InternalBaseURL() != privateBase || !c.ProxyAvailable() {
		t.Fatal("valid presets missing")
	}
	for _, tc := range []struct {
		provider, base string
		proxy          bool
		want           string
	}{
		{"openai", "https://API.OpenAI.com:443/v1/", false, OpenAIBase},
		{"openai", OpenAIBase, true, OpenAIBase},
		{"openai", "http://api.openai.com/v1", false, ""},
		{"openai", "https://api.openai.com:80/v1", true, ""},
		{"openai", "https://api.openai.com.example/v1", true, ""},
		{"openai", "https://api.openai.com/other", false, ""},
		{"openai", privateBase, true, ""},
		{"openai", privateBase, false, ""},
		{"openai", "", true, ""},
		{"sub2api", "http://gateway.example:8080/v1", false, "http://gateway.example:8080/v1"},
		{"sub2api", "https://gateway.example/v1", true, ""},
		{"sub2api", "HTTP://172.18.0.1:018080/v1/", false, privateBase},
		{"sub2api", privateBase, true, ""},
		{"sub2api", "http://172.18.0.1:18081/v1", false, ""},
		{"sub2api", "https://172.18.0.1:18080/v1", false, ""},
		{"sub2api", "http://172.18.0.2:18080/v1", false, ""},
		{"sub2api", privateBase + "/other", false, ""},
		{"sub2api", privateBase + "?key=sensitive", false, ""},
		{"sub2api", "http://name:pwd@172.18.0.1:18080/v1", false, ""},
		{"sub2api", "http://[::ffff:172.18.0.1]:18080/v1", false, ""},
		{"", OpenAIBase, false, ""},
		{"other", OpenAIBase, true, ""},
	} {
		base, err := c.NormalizeTarget(tc.provider, tc.base, tc.proxy)
		if base != tc.want || (tc.want != "" && err != nil) || (tc.want == "" && !errors.Is(err, ErrTarget)) {
			t.Errorf("%+v: got %q %v", tc, base, err)
		}
		if tc.want == "" {
			in := Request{Provider: tc.provider, BaseURL: tc.base, UseProxy: tc.proxy}
			_, err := c.complete(t.Context(), in, stubTransport(func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid target reached transport")
				return nil, nil
			}))
			if !errors.Is(err, ErrTarget) {
				t.Errorf("invalid target accepted: %+v", tc)
			}
		}
	}
}

func TestUnavailablePresets(t *testing.T) {
	for _, c := range []Client{{}, NewClient("", ""), NewClient("not a URL", "https://gateway.example/v1")} {
		if c.ProxyAvailable() || c.InternalBaseURL() != "" {
			t.Fatal("unexpected preset")
		}
		for _, in := range []Request{
			{Provider: "openai", BaseURL: OpenAIBase, UseProxy: true},
			{Provider: "sub2api", BaseURL: privateBase},
		} {
			if _, err := c.Complete(t.Context(), in); !errors.Is(err, ErrTarget) {
				t.Fatal("missing preset must not fall back", err)
			}
		}
		if _, err := c.NormalizeTarget("sub2api", "https://gateway.example/v1", false); err != nil {
			t.Fatal("invalid optional config affected direct requests", err)
		}
		if _, err := c.NormalizeTarget("openai", OpenAIBase, false); err != nil {
			t.Fatal("invalid optional config affected OpenAI direct requests", err)
		}
	}
}

func TestPrivatePreset(t *testing.T) {
	for _, bad := range []string{
		"http://gateway.example/v1", "http://sub2api:8080/v1", "https://1.1.1.1/v1",
		"http://127.0.0.1:18080/v1", "https://[::1]/v1", "http://169.254.169.254/v1",
		"http://100.64.0.1/v1", "http://[fe80::1]/v1", "http://[fd00::1%25eth0]/v1",
		"http://10.0.0.1", "http://10.0.0.1:65536/v1", "ftp://10.0.0.1/v1",
		"http://user:secret@10.0.0.1/v1", "http://10.0.0.1/secret/v1",
		privateBase + "?secret", privateBase + "#secret", privateBase + "/%2f",
	} {
		if NewClient("", bad).InternalBaseURL() != "" {
			t.Errorf("accepted private preset %q", bad)
		}
	}
	for _, base := range []string{privateBase, "https://[fd00::1]/v1", "https://192.168.1.1/v1", "http://10.0.0.1/v1"} {
		c := NewClient("http://proxy:8080", base)
		got, err := c.NormalizeTarget("sub2api", base, false)
		if err != nil || got != base {
			t.Errorf("%s: got %q %v", base, got, err)
		}
		if tr := c.transport(got, false); tr.Proxy != nil || tr.DialContext != nil {
			t.Fatal("exact private IP must dial directly")
		}
		for _, publicBase := range []string{OpenAIBase, "https://gateway.example/v1"} {
			tr := c.transport(publicBase, false)
			if tr.Proxy != nil || tr.DialContext == nil {
				t.Fatal("public requests lost their direct IP guard")
			}
			if _, err := tr.DialContext(t.Context(), "tcp", "10.0.0.1:80"); !errors.Is(err, ErrTarget) {
				t.Fatal("public request dialed a private IP")
			}
		}
	}
}

func TestProxyConfig(t *testing.T) {
	for _, good := range []string{"https://proxy.example", "http://proxy:7890/", "http://[fd00::1]:8080", "https://user:p%40ss@172.18.0.1:7890"} {
		if !NewClient(good, "").ProxyAvailable() {
			t.Errorf("valid proxy rejected %q", good)
		}
	}
	for _, bad := range []string{
		"ftp://proxy:80", "proxy:7890", "http://", "http://:7890", "https://proxy:0",
		"http://proxy:65536", "http://proxy:", "http://[proxy]:80", "http://0.0.0.0:7890",
		"http://proxy/a", "http://proxy?x=1", "http://proxy#", "http://proxy/%2f",
		"http://:password@proxy", "http://a%3Ab:p@proxy", "http://user:a%0db@proxy",
	} {
		if NewClient(bad, "").ProxyAvailable() {
			t.Errorf("invalid proxy accepted %q", bad)
		}
	}
}

func TestOpenAIProxyConnect(t *testing.T) {
	var attempts atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		if r.Method != http.MethodConnect || r.Host != "api.openai.com:443" || r.Header.Get("Authorization") != "" {
			t.Error("expected a CONNECT tunnel without the OpenAI credential")
		}
		auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:p@ss"))
		if r.Header.Get("Proxy-Authorization") != auth {
			t.Error("missing proxy authentication")
		}
		http.Error(w, "private proxy detail", http.StatusProxyAuthRequired)
	}))
	defer proxy.Close()
	c := NewClient(strings.Replace(proxy.URL, "://", "://user:p%40ss@", 1), "")
	in := Request{Provider: "openai", BaseURL: OpenAIBase, UseProxy: true, Token: "api-secret", Timeout: 3 * time.Second}
	if _, err := c.Complete(t.Context(), in); !errors.Is(err, ErrTransport) || !errors.Is(err, ErrResponse) || attempts.Load() != 1 {
		t.Fatalf("proxy error should be sanitized with no retry: calls=%d err=%v", attempts.Load(), err)
	}
}

func TestOpenAICompletion(t *testing.T) {
	c := NewClient("http://proxy:7890", "")
	for _, useProxy := range []bool{false, true} {
		for policyOutput, want := range map[bool]int{
			false: 1800,
			true:  6000,
		} {
			in := Request{
				Provider:     "openai",
				BaseURL:      OpenAIBase,
				Model:        "gpt-fixture",
				Token:        "fixture",
				UseProxy:     useProxy,
				PolicyOutput: policyOutput,
				Timeout:      time.Second,
			}
			out, err := c.complete(t.Context(), in, stubTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != "POST" || r.URL.String() != OpenAIBase+"/chat/completions" ||
					r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Proxy-Authorization") != "" {
					t.Fatal("unexpected API request")
				}
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["max_completion_tokens"] != float64(want) ||
					body["max_tokens"] != nil || body["model"] != in.Model || body["stream"] != false {
					t.Fatalf("unexpected OpenAI body: %v", body)
				}
				const reply = `{"choices":[{"finish_reason":"stop","message":{"content":"sample"}}]}`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
			}))
			if err != nil || out.Content != "sample" {
				t.Fatalf("unexpected result: %+v %v", out, err)
			}
		}
	}
}
