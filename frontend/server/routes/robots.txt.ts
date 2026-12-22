/** 具名爬虫不会继承通配组规则，每组都要独立声明后台、预览和查询对比页限制。 */
const agents = [
  '*', 'Baiduspider', 'Baiduspider-render', 'Baiduspider-image',
  'Googlebot', 'Googlebot-Image', 'AdsBot-Google', 'Bingbot', 'BingPreview',
  'GPTBot', 'OAI-SearchBot', 'ChatGPT-User', 'ClaudeBot', 'Claude-User',
  'PerplexityBot', 'Perplexity-User', 'Bytespider', 'Applebot', 'meta-externalagent',
]

/** 按站点地图实际采用的首选域名生成爬虫入口。 */
export default defineEventHandler((event) => {
  setResponseHeader(event, 'Content-Type', 'text/plain; charset=utf-8')
  const groups = agents.map(agent => [
    'User-agent: ' + agent,
    'Allow: /',
    'Disallow: /admin',
    'Disallow: /admin/',
    'Disallow: /preview/',
    'Disallow: /preview',
    'Disallow: /compare?',
  ].join('\n'))
  return groups.join('\n\n') + '\n\nSitemap: ' + getSiteConfig(event).url + '/sitemap.xml\n'
})
