// 后台与官网域名不同。用官网地址解析相对链接，按实际目标主机判断。
const SITE_URL = 'https://www.northstarvisa.com'
const SITE_HOSTS = ['northstarvisa.com', 'www.northstarvisa.com']

export function isInternalLink(href: string): boolean {
  if (!href?.trim()) return false
  try {
    const { protocol, hostname } = new URL(href, SITE_URL)
    return (protocol === 'http:' || protocol === 'https:') && SITE_HOSTS.includes(hostname)
  } catch {
    return false
  }
}

interface LinkAttributes {
  target?: string | null
  rel?: string | null
}

// 保留作者明确设置的属性，只给外链补齐默认值。
export function linkRelAttrs(href: string, attrs: LinkAttributes = {}): LinkAttributes {
  if (isInternalLink(href)) return {}
  const tokens = attrs.rel?.trim().split(/\s+/).filter(Boolean) ?? []
  for (const token of ['noopener', 'nofollow']) {
    if (!tokens.some(item => item.toLowerCase() === token)) tokens.push(token)
  }
  return { target: attrs.target || '_blank', rel: tokens.join(' ') }
}
