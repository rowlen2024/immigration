package aigateway

import (
	"net/http"
	"time"
)

// PolicyTransport 复用逐个校验 DNS 结果、直连已核 IP 的公网限制。禁止
// 复用模型地址、内部渠道、系统代理或任何模型凭据。
func PolicyTransport() *http.Transport {
	return &http.Transport{
		DialContext:            publicDial,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 64 << 10,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  20 * time.Second,
	}
}
