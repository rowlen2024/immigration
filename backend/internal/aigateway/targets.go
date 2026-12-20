package aigateway

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

const OpenAIBase = "https://api.openai.com/v1"

// Only server configuration can authorize a proxy or a private destination.
// The zero value retains the original public-only, direct connection policy.
type Client struct {
	proxy        *url.URL
	internalBase string
}

func NewClient(proxyURL, internalBaseURL string) Client {
	internal, _ := normalizeBase(internalBaseURL, true)
	return Client{proxy: parseProxy(proxyURL), internalBase: internal}
}

func (c Client) ProxyAvailable() bool    { return c.proxy != nil }
func (c Client) InternalBaseURL() string { return c.internalBase }

// A proxy may be a single-label Docker service name. Never return parser
// errors to callers: they can contain the original URL including credentials.
func parseProxy(raw string) *url.URL {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || strings.ContainsAny(raw, "?#\\") ||
		(u.Path != "" && u.Path != "/") || u.RawPath != "" {
		return nil
	}
	if u.Port() != "" {
		if _, err := gatewayPort(u.Port()); err != nil {
			return nil
		}
	}
	host := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" || ip.Is6() != strings.HasPrefix(u.Host, "[") || ip.IsUnspecified() || ip.IsMulticast() {
			return nil
		}
	} else if strings.HasPrefix(u.Host, "[") || (!hostname.MatchString(host) && !serviceName.MatchString(host)) {
		return nil
	}
	if u.User != nil {
		password, _ := u.User.Password()
		if u.User.Username() == "" || strings.ContainsAny(u.User.Username(), ":\r\n") || strings.ContainsAny(password, "\r\n") {
			return nil
		}
	}
	return u
}

// NormalizeTarget applies the same policy to a connection test, settings save,
// and every actual request. Losing a preset must never select another route.
func (c Client) NormalizeTarget(provider, rawBase string, useProxy bool) (string, error) {
	switch provider {
	case "openai":
		base, err := NormalizeBase(rawBase)
		if err != nil || base != OpenAIBase || (useProxy && !c.ProxyAvailable()) {
			return "", ErrTarget
		}
		return base, nil
	case "sub2api":
		if useProxy {
			return "", ErrTarget
		}
		if c.internalBase != "" {
			if base, err := normalizeBase(rawBase, true); err == nil && base == c.internalBase {
				return base, nil
			}
		}
		return NormalizeBase(rawBase)
	default:
		return "", ErrTarget
	}
}

// base and useProxy have already been checked together by NormalizeTarget.
// Keep the public DNS/IP guard everywhere except the exact private IP literal
// and the server-provided proxy. None of the routes inherit system proxies.
func (c Client) transport(base string, useProxy bool) *http.Transport {
	t := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10}
	if useProxy {
		t.Proxy = http.ProxyURL(c.proxy)
	} else if base != c.internalBase {
		t.DialContext = publicDial
	}
	return t
}
