import type { SitemapUrlInput } from '@nuxtjs/sitemap'
import { ABOUT_PATH, LEGACY_ABOUT_SLUG, categoryIndexStatus, type CategoryDetail } from '../../utils/seo-indexing'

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

/** 仅复查汇总中有项目的类目，限制同时读取的详情数，避免下架窗口仍列出空类目。 */
async function indexableCategories(summaries: CategorySummary[]) {
  const visible: CategorySummary[] = []
  for (let start = 0; start < summaries.length; start += 4) {
    const batch = summaries.slice(start, start + 4)
    const results = await Promise.all(batch.map(async (item) => {
      if (!(item.project_count > 0)) return false
      const response = await $fetch<ApiResponse<CategoryDetail>>('/api/v1/project-categories/' + encodeURIComponent(item.slug), {
        retry: 0,
      }).catch(() => null)
      return categoryIndexStatus(item.id, item.slug, response?.data)
    }))
    visible.push(...batch.filter((_, i) => results[i]))
  }
  return visible
}

/** 公开类目摘要只提供核对身份和收录所需的字段。 */
interface CategorySummary extends SitemapResource {
  /** 类目编号。 */
  id: number
  /** 汇总时的公开项目数。 */
  project_count: number
}

export default defineSitemapEventHandler(async () => {
  const [{ data }, categories] = await Promise.all([
    $fetch<ApiResponse<SitemapResources>>('/api/v1/sitemap-resources'),
    $fetch<ApiResponse<CategorySummary[]>>('/api/v1/project-categories').then(response => indexableCategories(response.data)).catch(() => {
      console.warn('[sitemap] Failed to load project categories')
      return []
    }),
  ])

  return [
    ...STATIC_ENTRIES,
    ...mapSitemapEntries(data.projects, 'projects', 0.9),
    // 跳转由前端路由定义。保留公开资源接口中的旧记录，不把其更新时间转给独立页。
    ...mapSitemapEntries(data.pages.filter(page => page.slug !== LEGACY_ABOUT_SLUG), 'pages', 0.7),
    ...mapSitemapEntries(data.cases, 'case', 0.6),
    ...mapSitemapEntries(categories, 'projects/category', 0.7),
  ] satisfies SitemapUrlInput[]
})
