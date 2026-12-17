/**
 * 站内链接判定。
 *
 * 背景（SEO 权重传递）：
 * 站内链接必须保持可传递权重，不能带 nofollow；外链才需要 nofollow + noopener。
 *
 * 历史问题：后台编辑器用 `url.startsWith(location.origin)` 判断站内链接。
 * 但后台跑在 admin.northstarvisa.com，官网是 www.northstarvisa.com，
 * 编辑器里粘贴的官网绝对链接（https://www.northstarvisa.com/xxx）
 * 与 location.origin 不匹配，会被误判成外链并加上 nofollow，
 * 导致站内权重无法流动。
 *
 * 这里改为按【站点主域名】判定，与 useSeo.ts 的 canonical_base 口径一致。
 */

/** 站点主域名（含 www. 与裸域两种形态）。 */
const SITE_HOSTS = [
  'northstarvisa.com',
  'www.northstarvisa.com',
]

/**
 * 判断一个 href 是否指向本站。
 *
 * 判定规则：
 *   · 以 / 开头且不是 // 开头 → 站内相对路径
 *   · 绝对 URL 的 host 在 SITE_HOSTS 内 → 站内
 *   · 其余 → 外链
 */
export function isInternalLink(href: string): boolean {
  const value = (href || '').trim()
  if (!value) return false

  // 相对路径（排除协议相对 URL //example.com）
  if (value.startsWith('/')) {
    return !value.startsWith('//')
  }

  // 绝对 URL
  const match = value.match(/^https?:\/\/([^/?#]+)/i)
  if (!match) {
    // mailto: / tel: / javascript: 等不是站内页面，按外链处理
    return false
  }

  const host = match[1].toLowerCase().split(':')[0]
  return SITE_HOSTS.includes(host)
}

/**
 * 为链接生成 rel 属性。
 *
 * 站内链接返回空字符串（不加任何 rel，保证权重可传递）；
 * 外链返回 'noopener nofollow'。
 */
export function linkRelAttrs(href: string): { target?: string; rel?: string } {
  if (isInternalLink(href)) return {}
  return { target: '_blank', rel: 'noopener nofollow' }
}
