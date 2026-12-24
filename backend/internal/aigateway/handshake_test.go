package aigateway

import (
	"bufio"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestOpenAIProxyTLSHandshakeEOF(t *testing.T) {
	// 仅复用本地测试证书及其信任池，所有 CONNECT 隧道都在本机终止。
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	for _, tc := range []struct {
		name            string
		failHandshakes  int32
		disconnect      string
		connects, posts int32
		wantErr         error
	}{
		{"recover", 1, "", 2, 1, nil},
		{"retry once", 2, "", 2, 0, ErrHandshake},
		{"after handshake", 0, "connected", 1, 0, ErrTransport},
		{"after POST", 0, "posted", 1, 1, ErrTransport},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var connects, posts atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodConnect || r.Host != "api.openai.com:443" || r.Header.Get("Authorization") != "" {
					t.Error("unexpected CONNECT or leaked model credential")
					return
				}
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(3 * time.Second))
				io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
				if connects.Add(1) <= tc.failHandshakes {
					// 读完 ClientHello 再断开，确保 EOF 发生在 TLS 握手期间。
					tls.Server(conn, &tls.Config{GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
						conn.Close()
						return nil, io.EOF
					}}).Handshake()
					return
				}
				tunnel := tls.Server(conn, fixture.TLS)
				if err := tunnel.Handshake(); err != nil {
					t.Error(err)
					return
				}
				if tc.disconnect == "connected" {
					return
				}
				req, err := http.ReadRequest(bufio.NewReader(tunnel))
				if err != nil {
					t.Error(err)
					return
				}
				defer req.Body.Close()
				n, err := io.Copy(io.Discard, req.Body)
				if err != nil || n == 0 || req.Method != http.MethodPost || req.URL.Path != "/v1/chat/completions" ||
					req.Header.Get("Authorization") != "Bearer fixture" {
					t.Error("missing or invalid model POST")
				}
				posts.Add(1)
				if tc.disconnect != "posted" {
					io.WriteString(tunnel, "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n"+`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}]}`)
				}
			}))
			defer proxy.Close()
			client := NewClient(proxy.URL, "")
			tr := client.transport(OpenAIBase, true)
			tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				if address != proxy.Listener.Addr().String() {
					return nil, ErrTarget
				}
				return (&net.Dialer{}).DialContext(ctx, network, address)
			}
			tr.TLSClientConfig = fixture.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
			tr.TLSClientConfig.ServerName = "127.0.0.1"
			in := Request{Provider: "openai", BaseURL: OpenAIBase, UseProxy: true, Token: "fixture", Timeout: 3 * time.Second}
			out, err := client.complete(t.Context(), in, tr)
			if err != tc.wantErr || err == nil && out.Content != "ok" || connects.Load() != tc.connects || posts.Load() != tc.posts {
				t.Fatalf("CONNECT=%d POST=%d content=%q err=%v", connects.Load(), posts.Load(), out.Content, err)
			}
		})
	}
}
