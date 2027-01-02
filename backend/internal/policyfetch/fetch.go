package policyfetch

import (
	"context"
	"errors"
	"io"
	"net"

	"mygo-immigration/backend/internal/aigateway"
)

// 不对外透出 URL、响应内容、连接地址或解析器报错。
type failure string

func (f failure) Error() string { return string(f) }

const (
	Unapproved  failure = "来源地址未核准或格式不安全"
	tooLarge    failure = "文件或提取正文超过上限"
	badFormat   failure = "不支持的响应类型或压缩编码"
	badEncoding failure = "正文不是有效 UTF-8"
	empty       failure = "未提取到有效正文"
	wall        failure = "来源处于维护、登录或访问验证页面"
	incomplete  failure = "文件下载或提取不完整"
	timedOut    failure = "来源请求或提取超时"
)

func classify(err error) failure {
	var f failure
	var n net.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &f):
		return f
	case errors.Is(err, context.Canceled):
		return "来源请求已取消"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &n) && n.Timeout():
		return timedOut
	case errors.Is(err, aigateway.ErrTarget):
		return "来源 DNS 解析失败或包含非公网地址"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return incomplete
	default:
		return "来源连接或读取失败"
	}
}
