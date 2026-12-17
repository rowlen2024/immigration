/**
 * 富文本 HTML 渲染前的清洗与增强工具。
 *
 * 原则：这里只做【技术性】处理（图片懒加载解码、路径归一），
 * 不做【内容性】改写。
 *
 * 标题层级（H1/H2/H3…）属于运营的正文内容，
 * 在后台编辑器里写对即可；生产代码不替运营降级或提升标题层级。
 * 存量数据的层级问题用 scripts/sql/seo-content-cleanup.sql 一次性清洗。
 */

/**
 * 给富文本里的 <img> 注入 loading/decoding，并尽量补 width/height。
 * 爬虫看到的 SSR HTML 里没有这些属性，会影响 LCP 与 CLS。
 */
export function enhanceRichTextImages(html: string): string {
  if (!html) return ''
  return html.replace(/<img\b([^>]*)>/gi, (full, attrs: string) => {
    let next = attrs

    if (!/\bloading=/i.test(next)) {
      next += ' loading="lazy"'
    }
    if (!/\bdecoding=/i.test(next)) {
      next += ' decoding="async"'
    }
    // 有原始尺寸信息时补 width/height，减少布局偏移
    if (/\bwidth="\d+"/i.test(next) && !/\bheight="\d+"/i.test(next)) {
      const w = Number(next.match(/\bwidth="(\d+)"/i)?.[1] || 0)
      if (w > 0) {
        const h = Math.round((w * 9) / 16)
        next += ` height="${h}"`
      }
    }

    return `<img${next}>`
  })
}

/**
 * 富文本渲染前的统一处理：图片属性增强。
 */
export function prepareRichText(html: string): string {
  if (!html) return ''
  return enhanceRichTextImages(html)
}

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
