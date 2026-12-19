/**
 * 品牌后缀去重。
 *
 * 历史问题：标题拼接模板为 `{标题} - {站点名}`，而文章标题里常已含
 * 「北极星移民」，拼出来变成「…｜北极星移民 - 北极星移民官网」，
 * 浪费 6-8 个字的标题预算。这里在拼接前先剥离标题里已有的品牌表述。
 *
 * 这一条是标题拼接机制，不涉及具体文案内容，故保留在代码里。
 */
const stripBrandSuffix = (title: string, brandNames: string[]): string => {
  let result = title.trim()
  for (const brand of brandNames) {
    const name = brand?.trim()
    if (!name) continue
    // 剥离尾部品牌后缀：「标题 | 品牌」「标题 - 品牌」「标题 - 品牌名」
    const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    result = result.replace(new RegExp(`\\s*[|｜\\-–—·]\\s*${escaped}\\s*$`), '')
    // 剥离尾部「品牌官网 / 品牌中文名」这类更长的写法（逐级去掉"官网"再试一次）
    const shortName = name.replace(/官网$/, '')
    if (shortName && shortName !== name) {
      const escapedShort = shortName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
      result = result.replace(new RegExp(`\\s*[|｜\\-–—·]\\s*${escapedShort}(官网)?\\s*$`), '')
    }
  }
  return result.trim()
}

export interface SeoDisplayConfig {
  site_name?: string
  organization_name?: string
  seo_description?: string
}

/** 官网与后台搜索示意共用。品牌后缀只在展示时生成，不写入内容。 */
export function formatSeoTitle(title: string | undefined, config?: SeoDisplayConfig | null): string {
  const siteName = config?.site_name?.trim() || ''
  const rawTitle = title?.trim()
  if (!rawTitle) return siteName
  const names = [siteName, config?.site_name?.replace(/官网$/, ''), config?.organization_name]
  const brands = [...new Set(names.map(value => value?.trim() || '').filter(Boolean))]
  const target = stripBrandSuffix(rawTitle, brands) || rawTitle
  // 先展开占位符，再判断标题中是否已有品牌，避免重复拼接。
  const resolved = target.replace(/\{site_name\}/g, siteName)
  if (!siteName || brands.some(brand => resolved.includes(brand.replace(/官网$/, '')))) return resolved
  return resolved + ' - ' + siteName
}

export function formatSeoDescription(description: string | undefined, config?: SeoDisplayConfig | null): string {
  return (description?.trim() || config?.seo_description?.trim() || '').replace(/[。．.，,、；;：:！!？?\s]+$/, '')
}
