// 直连 Nitro 时提供安全头。经过 Nginx 时，入口过滤这些同名头并统一发送。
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
