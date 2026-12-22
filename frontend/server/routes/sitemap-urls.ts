import type { SitemapUrlInput } from '@nuxtjs/sitemap'
import { ABOUT_PATH, LEGACY_ABOUT_SLUG } from '../../utils/seo-indexing'

interface ApiResponse<T> {
  data: T
}

interface SitemapResource {
  slug: string
  updated_at?: string
  created_at?: string
}

interface SitemapResources {
  projects: SitemapResource[]
  pages: SitemapResource[]
  cases: SitemapResource[]
}

/** sitemap priority 只接受 0~1 的固定档位。 */
type SitemapPriority = 0 | 0.1 | 0.2 | 0.3 | 0.4 | 0.5 | 0.6 | 0.7 | 0.8 | 0.9 | 1

/**
 * 静态页面。
 *
 * 历史问题：sitemap 里的静态页完全依赖 @nuxtjs/sitemap 的自动发现，
 * 一旦模块行为或 routeRules 变化就会静默丢失。显式声明，保证核心落地页一定被提交。
 */
const STATIC_ENTRIES: SitemapUrlInput[] = [
  { loc: '/', changefreq: 'daily', priority: 1 },
  { loc: '/projects', changefreq: 'weekly', priority: 0.9 },
  { loc: '/cases', changefreq: 'weekly', priority: 0.8 },
  { loc: '/faq', changefreq: 'weekly', priority: 0.8 },
  { loc: ABOUT_PATH, changefreq: 'monthly', priority: 0.7 },
  { loc: '/contact', changefreq: 'monthly', priority: 0.8 },
  { loc: '/compare', changefreq: 'monthly', priority: 0.6 },
]

function mapSitemapEntries(
  resources: SitemapResource[],
  prefix: string,
  priority: SitemapPriority,
): SitemapUrlInput[] {
  return resources
    .filter((resource) => resource.slug?.trim())
    .map((resource) => ({
      loc: `/${prefix}/${resource.slug}`,
      lastmod: resource.updated_at || resource.created_at,
      changefreq: 'weekly' as const,
      priority,
    }))
}

export default defineSitemapEventHandler(async () => {
  const [{ data }, categories] = await Promise.all([
    $fetch<ApiResponse<SitemapResources>>('/api/v1/sitemap-resources'),
    $fetch<ApiResponse<SitemapResource[]>>('/api/v1/project-categories').catch(() => {
      console.warn('[sitemap] Failed to load project categories')
      return { data: [] }
    }),
  ])

  return [
    ...STATIC_ENTRIES,
    ...mapSitemapEntries(data.projects, 'projects', 0.9),
    // 跳转由前端路由定义。保留公开资源接口中的旧记录，不把其更新时间转给独立页。
    ...mapSitemapEntries(data.pages.filter(page => page.slug !== LEGACY_ABOUT_SLUG), 'pages', 0.7),
    ...mapSitemapEntries(data.cases, 'case', 0.6),
    ...mapSitemapEntries(categories.data, 'projects/category', 0.7),
  ] satisfies SitemapUrlInput[]
})
