import { buildBreadcrumbListJsonLd, buildWebPageJsonLd, toJsonLdScript } from '~/utils/jsonld'
import type { Link, Meta, Script } from '@unhead/vue'
import type { MaybeRefOrGetter } from 'vue'
import type { BreadcrumbItem } from '~/utils/breadcrumb'

interface SeoOptions {
  title?: MaybeRefOrGetter<string | undefined>
  description?: MaybeRefOrGetter<string | undefined>
  /** 页面级社交分享图（项目封面 / 文章封面 / 案例照片）。 */
  image?: MaybeRefOrGetter<string | undefined>
  /** 页面级社交分享图替代文本。 */
  imageAlt?: MaybeRefOrGetter<string | undefined>
  /** @deprecated 请使用 utils/jsonld.ts 的纯函数 + useHead 替代 */
  jsonLd?: Record<string, unknown>
  /** 页面提供的稳定语义面包屑。 */
  breadcrumbs?: MaybeRefOrGetter<readonly BreadcrumbItem[] | null | undefined>
  robots?: MaybeRefOrGetter<string | undefined>
  canonicalPath?: MaybeRefOrGetter<string | undefined>
  /** 页面发布时间（ISO），用于 WebPage 结构化数据。 */
  datePublished?: MaybeRefOrGetter<string | undefined>
  /** 页面最后修改时间（ISO）。 */
  dateModified?: MaybeRefOrGetter<string | undefined>
}

/** 归一化路径：去掉首尾斜杠与结尾斜杠，保留根路径 '/'。 */
const normalizePath = (path: string): string => {
  if (!path) return '/'
  const trimmed = path.replace(/\/+$/, '')
  return trimmed || '/'
}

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

export const useSeo = (options: SeoOptions) => {
  const { siteConfig } = useMygoSiteConfig()
  const route = useRoute()
  const runtimeConfig = useRuntimeConfig()

  // 站点名只从后台读取。代码里不内置品牌名兜底 ——
  // 后端 GetSiteConfig 在配置缺失时已返回 DefaultSiteConfig（含 site_name）。
  const siteName = computed(() => siteConfig.value?.site_name?.trim() || '')
  const canonicalBase = computed(() => {
    const configuredBase = siteConfig.value?.canonical_base?.trim()
    const fallbackBase = String(runtimeConfig.public.siteUrl || '').trim()
    return (configuredBase || fallbackBase).replace(/\/+$/, '')
  })
  const canonicalPath = computed(() => normalizePath(toValue(options.canonicalPath) || route.path))
  const canonicalUrl = computed(() => `${canonicalBase.value}${canonicalPath.value}`)

  /** 品牌名候选：站点名 + 其去"官网"短名 + 组织名。 */
  const brandNames = computed(() => {
    const list: string[] = []
    const push = (v?: string | null) => {
      const s = v?.trim()
      if (s && !list.includes(s)) list.push(s)
    }
    push(siteConfig.value?.site_name)
    push(siteConfig.value?.site_name?.replace(/官网$/, ''))
    push(siteConfig.value?.organization_name)
    return list
  })

  const fullTitle = computed(() => {
    const rawTitle = toValue(options.title)?.trim()

    if (rawTitle) {
      const cleaned = stripBrandSuffix(rawTitle, brandNames.value)
      const target = cleaned || rawTitle
      // 先把 {site_name} 占位符替换成真实站点名，再判断是否已含品牌名。
      // 顺序很重要：后台 seo_title 普遍写成「{site_name} - xxx」，
      // 若在替换前判断，target 里只有占位符而不含「北极星移民」字面量，
      // 会误判为「未含品牌」而追加后缀，拼出「北极星移民 - xxx - 北极星移民」。
      const withSite = target.replace(/\{site_name\}/g, siteName.value)
      const alreadyBranded = brandNames.value.some(
        (b) => b && withSite.includes(b.replace(/官网$/, '')),
      )
      if (alreadyBranded) return withSite
      // 站点名为空时不要拼出「标题 - 」这种悬空分隔符。
      return siteName.value ? `${withSite} - ${siteName.value}` : withSite
    }

    if (normalizePath(route.path) !== '/') return siteName.value

    // 首页标题只从后台 seo_title 读取；未配置时回落到后台站点名，
    // 保证页面始终有 title 标签（不内置任何业务文案兜底）。
    const homeTitle = siteConfig.value?.seo_title?.trim() || ''
    const resolved = homeTitle.replace(/\{site_name\}/g, siteName.value)
    return resolved || siteName.value
  })

  const head = computed(() => {
    const metas: Meta[] = []
    const links: Link[] = []
    const scripts: Script[] = []

    // 百度统计
    metas.push({ name: 'baidu-site-verification', content: 'codeva-spiwx4inGs' })

    // 必应
    metas.push({ name: 'msvalidate.01', content: 'EFC906F85E9EE0CA6B69D87204515B66' })

    // ── Description / OG / Twitter ──
    // description 只从页面自身传入或后台站点配置读取，
    // 不在代码里内置各路由的中文描述文案 —— 那属于可运营内容，
    // 应由运营在后台配置（站点设置 → SEO 设置）。
    const desc = (
      toValue(options.description)?.trim() ||
      siteConfig.value?.seo_description?.trim() ||
      ''
    ).replace(/[。．.，,、；;：:！!？?\s]+$/, '')
    if (desc) {
      metas.push(
        { name: 'description', content: desc },
        { property: 'og:description', content: desc },
        { name: 'twitter:description', content: desc },
      )
    }
    // og:title / twitter:title 来自 title，属于技术性元数据，
    // 只要有标题就输出（不依赖 description 是否配置）。
    if (fullTitle.value) {
      metas.push(
        { property: 'og:title', content: fullTitle.value },
        { name: 'twitter:title', content: fullTitle.value },
      )
    }

    // ── Keywords ──
    if (siteConfig.value?.seo_keywords) {
      metas.push({ name: 'keywords', content: siteConfig.value.seo_keywords })
    }

    // ── Open Graph ──
    metas.push({ property: 'og:type', content: 'website' })
    if (siteName.value) {
      metas.push({ property: 'og:site_name', content: siteName.value })
    }
    metas.push({ property: 'og:locale', content: 'zh_CN' })
    metas.push({ property: 'og:url', content: canonicalUrl.value })

    const ogImage = toValue(options.image)?.trim() || siteConfig.value?.og_image?.trim() || ''
    if (ogImage) {
      const imageUrl = ogImage.startsWith('http') ? ogImage : `${canonicalBase.value}${ogImage.startsWith('/') ? '' : '/'}${ogImage}`
      const imageAlt = toValue(options.imageAlt)?.trim() || fullTitle.value
      metas.push(
        { property: 'og:image', content: imageUrl },
        { property: 'og:image:alt', content: imageAlt },
        { property: 'og:image:width', content: '1200' },
        { property: 'og:image:height', content: '630' },
      )
    }

    // ── Twitter Card ──
    metas.push({ name: 'twitter:card', content: 'summary_large_image' })
    if (ogImage) {
      const imageUrl = ogImage.startsWith('http') ? ogImage : `${canonicalBase.value}${ogImage.startsWith('/') ? '' : '/'}${ogImage}`
      metas.push(
        { name: 'twitter:image', content: imageUrl },
        { name: 'twitter:image:alt', content: toValue(options.imageAlt)?.trim() || fullTitle.value },
      )
    }

    // ── Canonical ──
    links.push({ rel: 'canonical', href: canonicalUrl.value })

    // ── Robots ──
    metas.push({ name: 'robots', content: toValue(options.robots) || 'index, follow' })

    // ── JSON-LD: custom (兼容旧用法) ──
    if (options.jsonLd) {
      scripts.push(toJsonLdScript(options.jsonLd)!)
    }

    // ── JSON-LD: WebPage ──
    const webPageLd = buildWebPageJsonLd({
      name: fullTitle.value,
      description: desc,
      url: canonicalUrl.value,
      datePublished: toValue(options.datePublished),
      dateModified: toValue(options.dateModified),
    })
    const webPageScript = toJsonLdScript(webPageLd)
    if (webPageScript) scripts.push(webPageScript)

    // ── JSON-LD: BreadcrumbList ──
    const breadcrumbs = toValue(options.breadcrumbs) ?? []
    if (breadcrumbs.length > 1) {
      const breadcrumbLd = buildBreadcrumbListJsonLd(breadcrumbs, canonicalBase.value)
      const script = toJsonLdScript(breadcrumbLd)
      if (script) scripts.push(script)
    }

    return {
      title: fullTitle.value,
      meta: metas,
      link: links,
      script: scripts,
    }
  })

  useHead(head)
}
