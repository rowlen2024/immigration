package aigateway

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestGatewayAddress(t *testing.T) {
	for input, want := range map[string]string{
		"https://GATEWAY.example:443/api/v1/":    "https://gateway.example/api/v1",
		"http://gateway.example":                 "http://gateway.example",
		" HTTP://GATEWAY.example:80/v1/ ":        "http://gateway.example/v1",
		"http://gateway.example:443":             "http://gateway.example:443",
		"https://gateway.example:80":             "https://gateway.example:80",
		"http://gateway.example:08080/v1":        "http://gateway.example:8080/v1",
		"https://gateway.example:65535/api":      "https://gateway.example:65535/api",
		"http://1.1.1.1:1":                       "http://1.1.1.1:1",
		"http://[2606:4700:4700::1111]:80":       "http://[2606:4700:4700::1111]",
		"https://[2606:4700:4700::1111]:8443/v1": "https://[2606:4700:4700::1111]:8443/v1",
	} {
		if got, err := NormalizeBase(input); err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", input, got, err, want)
		}
	}
	for _, bad := range []string{
		"ftp://gateway.example", "//gateway.example", "https://localhost", "https://127.0.0.1",
		"http://10.0.0.1:8080", "http://[::1]:8080", "https://gateway.example:0", "http://gateway.example:65536",
		"https://gateway.example:-1", "http://gateway.example:", "http://gateway.example:http", "http://[gateway.example]:80",
		"https://user:pw@gateway.example", "http://gateway.example/v1?key=1", "https://gateway.example/#",
		"https://gateway.example/private/../v1", "https://gateway.example/%2f", "https://[::1]/v1", "https://gateway.example/v1/chat/completions",
	} {
		if _, err := NormalizeBase(bad); err == nil {
			t.Errorf("unexpected target %s", bad)
		}
	}
	for _, ip := range []string{"0.0.0.0", "100.64.1.1", "127.0.0.1", "192.168.0.1", "10.2.0.1", "169.254.169.254", "::1", "fc00::1", "fe80::1", "::ffff:172.16.0.1", "64:ff9b::a00:1", "2001:db8::1", "2002:7f00::1"} {
		if public(netip.MustParseAddr(ip)) {
			t.Errorf("not public: %s", ip)
		}
	}
	if !public(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("public IP rejected")
	}
	for _, address := range []string{"1.1.1.1:80", "1.1.1.1:443", "1.1.1.1:8080", "[2606:4700:4700::1111]:65535"} {
		targets, err := publicEndpoints(t.Context(), address)
		if err != nil || len(targets) != 1 || targets[0] != netip.MustParseAddrPort(address) {
			t.Errorf("resolved %s to %v: %v", address, targets, err)
		}
	}
	for _, address := range []string{"127.0.0.1:443", "127.0.0.1:80", "[::1]:8080", "10.0.0.2:65535", "1.1.1.1:0", "1.1.1.1:65536"} {
		if _, err := publicDial(t.Context(), "tcp", address); !errors.Is(err, ErrTarget) {
			t.Errorf("dial %s: %v", address, err)
		}
	}
}

func TestHTTPGateway(t *testing.T) {
	const host = "gateway.example:8080"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("unexpected HTTP gateway request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"sample"}}]}`)
	}))
	defer server.Close()
	// Route the test hostname to the fixture only in this test transport.
	transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != host {
			return nil, ErrTarget
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	in := Request{Provider: "sub2api", BaseURL: "http://" + host + "/v1/", Model: "test", Token: "fixture", Timeout: 3 * time.Second}
	out, err := (Client{}).complete(t.Context(), in, transport)
	if err != nil || out.Content != "sample" {
		t.Fatalf("HTTP gateway: %+v %v", out, err)
	}
}

type stubTransport func(*http.Request) (*http.Response, error)

func (f stubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHandshakeReconnectBoundaries(t *testing.T) {
	c := NewClient("http://proxy:7890", "")
	for _, tc := range []struct {
		name                      string
		direct, connected, cancel bool
		cause, want               error
		attempts                  int
	}{
		{"代理握手断开", false, false, false, io.ErrUnexpectedEOF, ErrHandshake, 2},
		{"直连", true, false, false, io.EOF, ErrTransport, 1},
		{"证书不可信", false, false, false, errors.New("certificate rejected"), ErrTransport, 1},
		{"连接状态不明", false, false, false, nil, ErrTransport, 1},
		{"已经取得连接", false, true, false, io.EOF, ErrTransport, 1},
		{"已取消", false, false, true, io.EOF, ErrTimeout, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			in := Request{Provider: "openai", BaseURL: OpenAIBase, UseProxy: !tc.direct, Timeout: time.Minute}
			count := 0
			var deadline time.Time
			_, err := c.complete(ctx, in, stubTransport(func(req *http.Request) (*http.Response, error) {
				count++
				end, ok := req.Context().Deadline()
				if !ok || count > 1 && !deadline.Equal(end) {
					t.Fatal("重连改变了请求时限")
				}
				deadline = end
				if trace := httptrace.ContextClientTrace(req.Context()); trace != nil && tc.cause != nil {
					trace.TLSHandshakeDone(tls.ConnectionState{}, tc.cause)
					if tc.connected {
						trace.GotConn(httptrace.GotConnInfo{})
					}
				}
				if tc.cancel {
					cancel()
				}
				return nil, io.EOF
			}))
			if count != tc.attempts || !errors.Is(err, tc.want) {
				t.Fatalf("建连 %d 次，错误 %v", count, err)
			}
		})
	}
}

func TestCompletionTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in := Request{Provider: "sub2api", BaseURL: "https://gateway.example/v1", Timeout: 300 * time.Second}
		start := time.Now()
		_, err := (Client{}).complete(t.Context(), in, stubTransport(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()
			return nil, req.Context().Err()
		}))
		if !errors.Is(err, ErrTimeout) || time.Since(start) != in.Timeout {
			t.Fatalf("timeout after %s: %v", time.Since(start), err)
		}
	})
}

func TestCompletionSlowResponse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in := Request{Provider: "sub2api", BaseURL: "https://gateway.example/v1", Timeout: 300 * time.Second}
		out, err := (Client{}).complete(t.Context(), in, stubTransport(func(req *http.Request) (*http.Response, error) {
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-time.After(in.Timeout - time.Second):
				const body = `{"choices":[{"finish_reason":"stop","message":{"content":"sample"}}]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			}
		}))
		if err != nil || out.Content != "sample" {
			t.Fatalf("slow response: %+v %v", out, err)
		}
	})
}

func TestCompletionContract(t *testing.T) {
	for _, base := range []string{"https://gateway.example/v1", "https://gateway.example:8443/v1", "http://gateway.example:8080/v1"} {
		t.Run(base+"/seo", func(t *testing.T) { testCompletionContract(t, base, false, 1800) })
		t.Run(base+"/policy", func(t *testing.T) { testCompletionContract(t, base, true, 6000) })
	}
}

// testCompletionContract 验证政策与 SEO 请求的输出上限和网关响应处理。
func testCompletionContract(t *testing.T, base string, policyOutput bool, expectedMax int) {
	const good = `{"choices":[{"finish_reason":"stop","message":{"content":"sample"}}],"usage":{"total_tokens":17}}`
	in := Request{
		Provider:     "sub2api",
		BaseURL:      base,
		Model:        "test",
		Token:        "dummy-secret",
		System:       "role",
		User:         "fixture",
		Timeout:      time.Second,
		PolicyOutput: policyOutput,
	}
	for _, tc := range []struct {
		code int
		body string
		want error
	}{
		{200, good, nil}, {200, strings.Replace(good, "stop", "length", 1), ErrTruncated}, {200, "not json", ErrResponse},
		{200, strings.Replace(good, "sample", in.Token, 1), ErrResponse}, {200, strings.Repeat("a", 129<<10), ErrResponse},
		{302, "", ErrRejected}, {400, in.Token, ErrRejected}, {401, in.Token, ErrAuth}, {403, "", ErrAuth}, {429, "", ErrBusy}, {504, "", ErrTimeout}, {500, in.Token, ErrUpstream},
	} {
		calls := 0
		out, err := (Client{}).complete(context.Background(), in, stubTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.URL.String() != base+"/chat/completions" || req.Method != "POST" || req.Header.Get("Authorization") != "Bearer "+in.Token {
				t.Fatal("request mismatch")
			}
			var body struct {
				Model     string
				Messages  []map[string]string
				Stream    bool
				MaxTokens int `json:"max_tokens"`
			}
			if json.NewDecoder(req.Body).Decode(&body) != nil || body.Model != in.Model || body.Stream || body.MaxTokens != expectedMax || len(body.Messages) != 2 || body.Messages[1]["content"] != in.User {
				t.Fatal("body mismatch")
			}
			return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{"Location": []string{"https://another.example/"}}}, nil
		}))
		if calls != 1 || !errors.Is(err, tc.want) {
			t.Fatalf("status=%d calls=%d error=%v", tc.code, calls, err)
		}
		if err != nil && (strings.Contains(err.Error(), in.Token) || out.Content != "") {
			t.Fatal("异常响应泄露了凭据或部分内容")
		}
		if err == nil && (out.Content != "sample" || out.Tokens == nil || *out.Tokens != 17) {
			t.Fatalf("%+v", out)
		}
	}
}

func TestVault(t *testing.T) {
	dir := t.TempDir()
	v := Vault{Directory: dir}
	a, err := v.Seal("synthetic-credential", "gateway-a", true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := v.Seal("synthetic-credential", "gateway-a", false)
	if err != nil || string(a) == string(b) {
		t.Fatal("expected independent sealing")
	}
	if plain, err := (Vault{Directory: dir}).Open(a, "gateway-a"); err != nil || plain != "synthetic-credential" {
		t.Fatalf("read after restart: %v", err)
	}
	if _, err := v.Open(a, "gateway-b"); err == nil {
		t.Fatal("target mismatch accepted")
	}
	if err := os.Remove(filepath.Join(dir, "master.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Seal("replacement", "gateway-a", false); err == nil {
		t.Fatal("missing key replaced")
	}
	if _, err := v.Open(b, "gateway-a"); err == nil {
		t.Fatal("expected fail closed")
	}
}
