import { formatSeoDescription, formatSeoTitle } from '~/utils/seo-display'
import { buildBreadcrumbListJsonLd, buildWebPageJsonLd, toJsonLdScripts } from '~/utils/jsonld'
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

  const fullTitle = computed(() => {
    const rawTitle = toValue(options.title)?.trim()
    if (rawTitle || normalizePath(route.path) !== '/') return formatSeoTitle(rawTitle, siteConfig.value)

    // 首页标题只从后台 seo_title 读取；未配置时回落到后台站点名。
    const homeTitle = siteConfig.value?.seo_title?.trim() || ''
    return homeTitle.replace(/\{site_name\}/g, siteName.value) || siteName.value
  })

  const head = computed(() => {
    const metas: Array<{ name: string; content: string } | { property: string; content: string }> = []

    // 百度统计
    metas.push({ name: 'baidu-site-verification', content: 'codeva-spiwx4inGs' })

    // 必应
    metas.push({ name: 'msvalidate.01', content: 'EFC906F85E9EE0CA6B69D87204515B66' })

    // ── Description / OG / Twitter ──
    // description 只从页面自身传入或后台站点配置读取，
    // 不在代码里内置各路由的中文描述文案 —— 那属于可运营内容，
    // 应由运营在后台配置（站点设置 → SEO 设置）。
    const desc = formatSeoDescription(toValue(options.description), siteConfig.value)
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

    // ── Robots ──
    metas.push({ name: 'robots', content: toValue(options.robots) || 'index, follow' })

    // ── JSON-LD: WebPage ──
    const webPageLd = buildWebPageJsonLd({
      name: fullTitle.value,
      description: desc,
      url: canonicalUrl.value,
      datePublished: toValue(options.datePublished),
      dateModified: toValue(options.dateModified),
    })
    const breadcrumbs = toValue(options.breadcrumbs) ?? []
    const breadcrumbLd = breadcrumbs.length > 1
      ? buildBreadcrumbListJsonLd(breadcrumbs, canonicalBase.value)
      : null

    return {
      title: fullTitle.value,
      meta: metas,
      link: [{ rel: 'canonical' as const, href: canonicalUrl.value }],
      script: toJsonLdScripts(options.jsonLd ?? null, webPageLd, breadcrumbLd),
    }
  })

  useHead(head)
}
