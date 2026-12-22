import { canonicalOrigin } from '../../utils/seo-indexing'

/** 仅生成搜索入口时读取本次请求的站点地址，避免影响普通页面的 SSR 请求合并。 */
export default defineNitroPlugin((app) => {
  app.hooks.hook('site-config:init', async ({ event, siteConfig }) => {
    const path = getRequestURL(event).pathname
    if (path !== '/sitemap.xml' && path !== '/robots.txt') return
    const response = await $fetch<{ data: { canonical_base?: string } }>('/api/v1/site-config')
    const url = canonicalOrigin(response.data.canonical_base) || canonicalOrigin(useRuntimeConfig(event).public.siteUrl)
    siteConfig.push({
      _context: 'public:site-config',
      url,
    })
  })
})
