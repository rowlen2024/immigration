/**
 * 安全响应头中间件。
 *
 * 背景：审计发现站点对外返回 `x-powered-by: Nuxt`（暴露框架）且完全没有
 * 安全响应头（HSTS / nosniff / X-Frame-Options / Referrer-Policy 均缺失）。
 * 移民咨询业务涉及护照、资产证明等敏感材料，等保测评与支付、广告平台对接
 * 都会检查这组响应头。
 *
 * nginx 侧也配置了同一组头（双保险）；此处保证直连容器时同样生效。
 */

const SECURITY_HEADERS: Record<string, string> = {
  'x-content-type-options': 'nosniff',
  'x-frame-options': 'SAMEORIGIN',
  'referrer-policy': 'strict-origin-when-cross-origin',
  'permissions-policy': 'camera=(), microphone=(), geolocation=(), interest-cohort=()',
  'x-dns-prefetch-control': 'off',
}

export default defineEventHandler((event) => {
  const headers = event.node.res

  for (const [key, value] of Object.entries(SECURITY_HEADERS)) {
    headers.setHeader(key, value)
  }

  // HSTS 只在 HTTPS 下有意义，且必须由最外层反向代理确认协议
  const forwardedProto = getHeader(event, 'x-forwarded-proto')
  if (forwardedProto === 'https') {
    headers.setHeader('strict-transport-security', 'max-age=31536000; includeSubDomains')
  }
})
