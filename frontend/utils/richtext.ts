/**
 * 归一化路由路径：去掉结尾斜杠，保留根路径 '/'。
 * canonical 与 sitemap 的 loc 必须用同一种形式，否则同一页会出现两个 canonical。
 */
export function normalizeRoutePath(path: string): string {
  if (!path) return '/'
  const trimmed = path.replace(/\/+$/, '')
  return trimmed || '/'
}

/**
 * 提取富文本正文首段作为摘要（去掉标签、压缩空白）。
 */
export function extractSummary(html: string, maxLen = 160): string {
  if (!html) return ''
  const text = html
    .replace(/<script[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style[\s\S]*?<\/style>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/gi, ' ')
    .replace(/&amp;/gi, '&')
    .replace(/&lt;/gi, '<')
    .replace(/&gt;/gi, '>')
    .replace(/&quot;/gi, '"')
    .replace(/\s+/g, ' ')
    .trim()

  if (text.length <= maxLen) return text
  return text.slice(0, maxLen).replace(/[，,、。;；\s]+$/, '') + '…'
}
