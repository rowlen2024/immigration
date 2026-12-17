// ═══════════════════════════════════════════════
// JSON-LD 结构化数据纯函数工厂
// 无 Vue 依赖，可独立单测、跨项目复用
// ═══════════════════════════════════════════════

import { stripHtml } from './html'
import type { BreadcrumbItem } from './breadcrumb'

// ── 共享类型 ──────────────────────────────────

/** SiteConfig 中 JSON-LD 生成所需字段（子集） */
export interface JsonLdSiteConfig {
  siteName?: string | null
  canonicalBase?: string | null
  organizationName?: string | null
  organizationUrl?: string | null
  organizationDescription?: string | null
  organizationLogo?: string | null
  sameAs?: (string | null)[] | null
  contactPhone?: string | null
  contactEmail?: string | null
  contactAddress?: string | null
  /** ICP 备案号，用于 Organization.identifier。 */
  icpNumber?: string | null
  /** 服务覆盖地区（如"中国大陆"），用于 areaServed。 */
  areaServed?: string | null
  /** 经纬度，格式 "纬度,经度"。 */
  geo?: string | null
  /** 营业时间，如 "周一至周五 09:00-18:00"。 */
  openingHours?: string | null
  /** 价格区间，如 "￥10万-￥2000万"。 */
  priceRange?: string | null
}

export interface WebPageJsonLdInput {
  name: string
  description?: string
  url?: string
  datePublished?: string
  dateModified?: string
}

export interface ItemListJsonLdInput {
  name: string
  items: Array<{ name: string; url?: string; image?: string }>
}

export interface BlogPostingJsonLdInput {
  headline: string
  description: string
  url?: string
  image?: string
  datePublished?: string
  dateModified?: string
  authorName?: string
  publisherName?: string
  keywords?: string[]
  wordCount?: number
}

export interface ServiceJsonLdInput {
  name: string
  description: string
  category?: string
  url?: string
  image?: string
  investmentAmount?: string
  providerName?: string
}

export interface ArticleJsonLdInput {
  headline: string
  description: string
  url?: string
  image?: string
  datePublished?: string
  authorName?: string
  publisherName?: string
}

export interface FaqItem {
  question: string
  answer: string
}

// ── 工具函数 ──────────────────────────────────

const context = (type: string, body: Record<string, unknown>) => ({
  '@context': 'https://schema.org',
  '@type': type,
  ...body,
})

// ── 构建函数 ──────────────────────────────────

/** WebSite（不含 SearchAction：站内无 /search 路由，指向不存在的 URL 属于无效标记） */
export function buildWebSiteJsonLd(config: JsonLdSiteConfig): Record<string, unknown> | null {
  const name = config.siteName
  if (!name) return null

  const siteUrl = config.canonicalBase || config.organizationUrl || ''

  const result: Record<string, unknown> = {
    '@context': 'https://schema.org',
    '@type': 'WebSite',
    name,
    url: siteUrl,
  }

  if (config.organizationLogo) result.potentialImage = config.organizationLogo
  if (config.icpNumber) {
    result.identifier = {
      '@type': 'PropertyValue',
      name: 'ICP备案号',
      value: config.icpNumber,
    }
  }

  return result
}

/**
 * Organization + ContactPoint + PostalAddress。
 *
 * 移民咨询属于本地专业服务，使用 ProfessionalService（LocalBusiness 子类）
 * 比通用 Organization 更贴合百度本地商户与地图场景。
 */
export function buildOrganizationJsonLd(config: JsonLdSiteConfig): Record<string, unknown> | null {
  if (!config.organizationName) return null

  const org: Record<string, unknown> = context('ProfessionalService', {
    name: config.organizationName,
    url: config.organizationUrl || '',
  })

  if (config.organizationDescription) org.description = config.organizationDescription
  if (config.organizationLogo) org.logo = config.organizationLogo
  if (config.icpNumber) {
    org.identifier = {
      '@type': 'PropertyValue',
      name: 'ICP备案号',
      value: config.icpNumber,
    }
  }

  if (config.sameAs?.length) {
    const filtered = config.sameAs.filter((s): s is string => typeof s === 'string' && s.trim() !== '')
    if (filtered.length) org.sameAs = filtered
  }

  if (config.contactPhone || config.contactEmail) {
    org.contactPoint = {
      '@type': 'ContactPoint',
      telephone: config.contactPhone || '',
      email: config.contactEmail || '',
      contactType: 'customer service',
      areaServed: 'CN',
      availableLanguage: ['zh-CN', 'en'],
    }
  }

  if (config.contactAddress) {
    org.address = {
      '@type': 'PostalAddress',
      streetAddress: config.contactAddress,
      addressCountry: 'CN',
    }
  }

  if (config.areaServed) {
    org.areaServed = {
      '@type': 'Country',
      name: config.areaServed,
    }
  }
  if (config.geo) {
    const [lat, lng] = config.geo.split(',').map((v) => v.trim())
    if (lat && lng) {
      org.geo = { '@type': 'GeoCoordinates', latitude: lat, longitude: lng }
    }
  }
  if (config.openingHours) {
    org.openingHours = config.openingHours
  }
  if (config.priceRange) {
    org.priceRange = config.priceRange
  }

  return org
}

/** Service（移民项目） */
export function buildServiceJsonLd(
  input: ServiceJsonLdInput,
  config: JsonLdSiteConfig,
): Record<string, unknown> | null {
  if (!input.name) return null

  const service: Record<string, unknown> = context('Service', {
    name: input.name,
    description: stripHtml(input.description, 300),
    category: input.category,
    provider: {
      '@type': 'Organization',
      name: input.providerName || config.organizationName,
    },
  })

  if (input.image) service.image = input.image
  if (input.url) service.url = input.url

  if (input.investmentAmount) {
    service.offers = {
      '@type': 'Offer',
      description: `投资金额: ${input.investmentAmount}`,
      availability: 'https://schema.org/InStock',
    }
  }

  return service
}

/** Article（成功案例详情） */
export function buildArticleJsonLd(
  input: ArticleJsonLdInput,
  config: JsonLdSiteConfig,
): Record<string, unknown> | null {
  if (!input.headline) return null

  const orgName = config.organizationName
  const article: Record<string, unknown> = context('Article', {
    headline: input.headline,
    description: input.description,
    author: { '@type': 'Organization', name: input.authorName || orgName },
    publisher: { '@type': 'Organization', name: input.publisherName || orgName },
  })

  if (input.url) article.url = input.url
  if (input.image) article.image = input.image
  if (input.datePublished) article.datePublished = input.datePublished

  return article
}

/** FAQPage */
export function buildFAQPageJsonLd(items: FaqItem[]): Record<string, unknown> | null {
  if (!items.length) return null

  return context('FAQPage', {
    mainEntity: items.map((faq) => ({
      '@type': 'Question',
      name: faq.question,
      acceptedAnswer: { '@type': 'Answer', text: stripHtml(faq.answer, 500) },
    })),
  })
}

/** 构建 BreadcrumbList 结构化数据。 */
export function buildBreadcrumbListJsonLd(
  items: readonly BreadcrumbItem[],
  baseUrl: string,
): Record<string, unknown> | null {
  if (items.length < 2 || !baseUrl) return null

  return context('BreadcrumbList', {
    itemListElement: items.map((item, index) => ({
      '@type': 'ListItem',
      position: index + 1,
      name: item.label,
      item: new URL(item.href, baseUrl).href,
    })),
  })
}

/** AboutPage */
export function buildAboutPageJsonLd(
  name: string,
  description: string,
  aboutOrg?: Record<string, unknown>,
): Record<string, unknown> {
  const page: Record<string, unknown> = context('AboutPage', { name, description })
  if (aboutOrg) page.about = aboutOrg
  return page
}

/** WebPage：补充 datePublished / dateModified / isPartOf，帮助搜索引擎理解页面时效性。 */
export function buildWebPageJsonLd(input: WebPageJsonLdInput): Record<string, unknown> | null {
  if (!input.name) return null

  const page: Record<string, unknown> = context('WebPage', {
    name: input.name,
  })
  if (input.description) page.description = input.description
  if (input.url) page.url = input.url
  if (input.datePublished) page.datePublished = input.datePublished
  if (input.dateModified) page.dateModified = input.dateModified
  page.inLanguage = 'zh-CN'

  return page
}

/** BlogPosting：CMS 文章页专用，比 Article 更贴合长文内容。 */
export function buildBlogPostingJsonLd(
  input: BlogPostingJsonLdInput,
  config: JsonLdSiteConfig,
): Record<string, unknown> | null {
  if (!input.headline) return null

  const orgName = config.organizationName
  const posting: Record<string, unknown> = context('BlogPosting', {
    headline: input.headline,
    description: input.description,
    inLanguage: 'zh-CN',
    isPartOf: {
      '@type': 'WebSite',
      name: config.siteName || orgName,
      url: config.canonicalBase || '',
    },
    author: { '@type': 'Organization', name: input.authorName || orgName },
    publisher: {
      '@type': 'Organization',
      name: input.publisherName || orgName,
      ...(config.organizationLogo ? { logo: { '@type': 'ImageObject', url: config.organizationLogo } } : {}),
    },
  })

  if (input.url) posting.url = input.url
  if (input.image) posting.image = input.image
  if (input.datePublished) posting.datePublished = input.datePublished
  if (input.dateModified) posting.dateModified = input.dateModified
  if (input.keywords?.length) posting.keywords = input.keywords.join(',')
  if (input.wordCount) posting.wordCount = input.wordCount

  return posting
}

/** ItemList：列表页（项目列表 / 案例列表）的富结果。 */
export function buildItemListJsonLd(input: ItemListJsonLdInput): Record<string, unknown> | null {
  if (!input.items.length) return null

  return context('ItemList', {
    name: input.name,
    numberOfItems: input.items.length,
    itemListElement: input.items.map((item, index) => ({
      '@type': 'ListItem',
      position: index + 1,
      name: item.name,
      ...(item.url ? { url: item.url } : {}),
      ...(item.image ? { image: item.image } : {}),
    })),
  })
}

/** ContactPage：联系页专用。 */
export function buildContactPageJsonLd(
  name: string,
  description: string,
  contactPoint?: Record<string, unknown>,
): Record<string, unknown> {
  const page: Record<string, unknown> = context('ContactPage', { name, description })
  if (contactPoint) page.mainEntity = contactPoint
  return page
}

// ── 辅助：将 JSON-LD 对象转为 Nuxt useHead script 条目 ──

/** 从站点配置原始对象提取 JSON-LD 所需字段 */
export function toJsonLdConfig(raw: unknown): JsonLdSiteConfig {
  const r = raw as Record<string, unknown> | null | undefined
  if (!r) return {}
  return {
    siteName: (r.site_name as string) ?? null,
    canonicalBase: (r.canonical_base as string) ?? null,
    organizationName: (r.organization_name as string) ?? null,
    organizationUrl: (r.organization_url as string) ?? null,
    organizationDescription: (r.organization_description as string) ?? null,
    organizationLogo: (r.organization_logo as string) ?? null,
    sameAs: (r.same_as as (string | null)[]) ?? null,
    contactPhone: (r.contact_phone as string) ?? null,
    contactEmail: (r.contact_email as string) ?? null,
    contactAddress: (r.contact_address as string) ?? null,
    icpNumber: (r.icp_number as string) ?? null,
    // areaServed 默认「中国」：移民咨询业务的服务对象为中国大陆客户，
    // 后台未显式配置时也保持结构化数据完整。
    areaServed: (r.area_served as string) ?? '中国',
    geo: (r.geo as string) ?? null,
    openingHours: (r.opening_hours as string) ?? null,
    priceRange: (r.price_range as string) ?? null,
  }
}

export function toJsonLdScript(ld: Record<string, unknown> | null): { type: string; innerHTML: string } | null {
  if (!ld) return null
  return { type: 'application/ld+json', innerHTML: JSON.stringify(ld) }
}

/** 批量转换，过滤 null */
export function toJsonLdScripts(...items: (Record<string, unknown> | null)[]): { type: string; innerHTML: string }[] {
  return items.map(toJsonLdScript).filter((s): s is { type: string; innerHTML: string } => s !== null)
}
