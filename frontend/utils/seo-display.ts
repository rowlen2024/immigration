import { extractSummary } from './richtext'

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
  /** 首页配置的标题，支持站名占位符。 */
  seo_title?: string
  seo_description?: string
}

/** 首页标题和描述均取自站点配置，留空时由最终展示层处理。 */
export function homeMetadata(site?: SeoDisplayConfig | null) {
  return {
    title: site?.seo_title?.trim() || '',
    description: site?.seo_description?.trim() || '',
    titleSource: '首页 SEO 标题',
    descriptionSource: '首页 SEO 描述',
  }
}

/** 普通页和新闻共用正文摘要。保留回退来源，方便工作台区分正文回退与全站默认值。 */
export function pageMetadata(page?: {
  /** 页面标题。 */
  title?: string
  /** 原始富文本。 */
  content?: string
  /** 页面 SEO 标题。 */
  meta_title?: string
  /** 页面 SEO 描述。 */
  meta_description?: string
} | null) {
  const description = page?.meta_description?.trim()
  return {
    subject: page?.title || '',
    title: page?.meta_title || page?.title || '',
    description: description || extractSummary(page?.content || '', 160),
    titleSource: page?.meta_title ? 'SEO 标题' : '页面标题',
    descriptionSource: description ? 'SEO 描述' : '正文摘要',
  }
}

/** 类目简介是纯文本，沿用官网完整简介回退规则。 */
export function categoryMetadata(category?: {
  /** 类目名称。 */
  name?: string
  /** 类目简介。 */
  intro?: string
  /** 类目 SEO 标题。 */
  seo_title?: string
  /** 类目 SEO 描述。 */
  seo_description?: string
}) {
  return {
    subject: category?.name || '',
    title: category?.seo_title || category?.name || '',
    description: category?.seo_description || category?.intro?.trim() || '',
    titleSource: category?.seo_title ? 'SEO 标题' : '类目名称',
    descriptionSource: category?.seo_description ? 'SEO 描述' : '类目简介',
  }
}

/** 官网项目详情与后台项目列表使用同一组字段。名称为空时沿用项目路径标识。 */
export function projectMetadata(project: {
  /** 项目名称。 */
  name?: string
  /** 宣传标语。 */
  tagline?: string
  /** 概览富文本。 */
  overview_text?: string
  /** 投资金额。 */
  investment_amount?: string
  /** 办理周期。 */
  processing_period?: string
  /** 适用人群。 */
  target_crowd?: string
}, slug: string) {
  const subject = project.name || slug
  const { investment_amount: amount, processing_period: period, target_crowd: crowd, tagline, overview_text: body } = project
  const parts = [subject.trim()]
  if (amount) parts.push(amount.trim())
  if (period) parts.push(period.trim())
  // 沿用原展示长度判断，名称和两项属性合计不足 20 个字符才追加标语。
  if (parts.join('｜').length < 20 && tagline) parts.push(tagline.trim())

  const segments: string[] = []
  if (tagline) segments.push(stripTrailingPunctuation(tagline))
  const summary = extractSummary(body || '', 120)
  if (summary && summary !== tagline) segments.push(stripTrailingPunctuation(summary))
  const facts: string[] = []
  if (amount) facts.push('投资金额 ' + amount)
  if (period) facts.push('办理周期 ' + period)
  if (crowd) facts.push('适合人群 ' + crowd)
  if (facts.length) segments.push(facts.join('，'))
  return {
    subject,
    title: parts.join('｜'),
    // 保留结尾句号，项目字段全空时最终格式化后视为描述缺失。
    description: segments.join('。') + '。',
    titleSource: '项目字段组合',
    descriptionSource: '项目字段组合',
  }
}

/** 清除展示文本末尾的中英文标点，避免连续句号。 */
function stripTrailingPunctuation(text: string) {
  return text.trim().replace(/[。．.，,、；;：:！!？?\s]+$/, '')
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
  return stripTrailingPunctuation(description?.trim() || config?.seo_description || '')
}
