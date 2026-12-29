// 从生产构建启动独立 Nitro 服务，所有 API 请求只发往本机模拟后端。
import assert from 'node:assert/strict'
import { execFile, spawn } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'
import { once } from 'node:events'
import { cpSync, existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { createServer } from 'node:http'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { displaySite, displayPage, displayNews, displayCategory, displayProject, displayRows, aboutRedirect, withdrawnProject } from './seo-display-fixture.mjs'

const output = new URL('../frontend/.output/', import.meta.url)
assert(existsSync(new URL('server/index.mjs', output)), '请先在 frontend 下运行 npm run build')

const calls = []
// 单独记录文章候选分页与未压缩的响应体字节，不计布局导航请求。
const candidatePages = []
// 已发布的人工关联按接口返回顺序排列。
const manualProjects = Array.from({ length: 4 }, (_, i) => ({
  id: i + 1,
  slug: 'manual-' + (i + 1),
  name: '人工项目' + (i + 1),
}))
// 测量和浏览器回归使用同一组分页候选。
let useProjectPages = false
// 模拟同一篇文章的关联项目下架、恢复。
let articleVersion = 1
// 只更新候选列表时，文章本身的版本保持不变。
let projectVersion = 1
/** 仅咨询用例临时撤下指定项目。 */
let withdrawnOption = ''
/** 保留同名查询参数，核对两个项目能在一次请求中按路径定位。 */
const optionQueries = []
let siteVersion = 'baseline-public:site-config'
// homeVersion 代表与首页内容一同返回的版本。
let homeVersion = 'baseline-public:home'
// beforeVersionRead 在渲染结束时模拟另一位编辑刚刚完成保存。
let beforeVersionRead
let unavailable = ''
let failureStatus = 503
const fixtures = {
  'site-config': { site_name: 'Fixture Site', hero_title: 'Fixture Hero', contact_email: 'support@example.com' },
  'pages/audit-news': {
    id: 1, slug: 'audit-news', title: 'SSR Test Headline', content: '<p>Fixture article body</p>',
    page_type: 'news', cover_image: '/uploads/cover.jpg',
    projects: [{ id: 1, slug: 'alpha', name: '项目一' }, { id: 2, slug: 'beta', name: '项目二' }],
  },
  'pages/general': { id: 2, slug: 'general', title: 'CMS Page', content: '<p>General content</p>', page_type: 'page' },
  'pages/browser-news': {
    id: 4, slug: 'browser-news', title: '香港优才', page_type: 'news',
    content: '<p>香港身份</p><img src="/uploads/source.svg" srcset="/uploads/missing.webp 320w" alt="申请示意图" loading="eager" width="640" height="480">',
  },
  'pages/related': {
    id: 3,
    slug: 'related',
    title: 'Second Article',
    content: '<p>香港优才</p>',
    page_type: 'news',
    projects: manualProjects,
  },
  'related-pages': [{ id: 3, title: 'Fixture Related', slug: 'related' }],
  'project-categories': [{
    id: 1,
    slug: 'demo',
    name: 'Category Demo',
    intro: '',
    project_count: 1,
  }],
  'project-categories/demo': {
    id: 1,
    slug: 'demo',
    name: 'Category Demo',
    intro: '',
    projects: [manualProjects[0]],
  },
  'projects/options': [{ slug: 'alpha', name: 'Alpha' }, { slug: 'beta', name: 'Beta' }],
  'projects/compare': { projects: [{ slug: 'alpha', title: 'Alpha' }, { slug: 'beta', title: 'Beta' }], rows: [{ label: 'Test Row', values: ['100', '200'] }] },
  get 'sitemap-resources'() {
    const link = ({ slug }) => ({ slug })
    return {
      projects: (this.projects || []).map(link),
      pages: [
        { slug: 'audit-news', created_at: '2025-03-01T00:00:00Z' },
        { slug: 'nested/guide', created_at: '2025-03-01T00:00:00Z', updated_at: '2026-02-01T00:00:00Z' },
        { slug: 'about' },
        { slug: 'nested/about' },
        { slug: ' ' },
      ],
      cases: (this.cases || []).map(link),
    }
  },
  home: {},
  'home-config': {},
}
const backend = createServer((req, res) => {
  const url = new URL(req.url, 'http://localhost')
  const name = url.pathname.slice('/api/v1/'.length)
  calls.push(name)
  if (name === unavailable) {
    res.writeHead(failureStatus, { 'Content-Type': 'application/json' })
    res.end(JSON.stringify({ code: failureStatus, message: 'fixture-internal-error' }))
    return
  }
  if (name === 'projects/options') {
    const params = url.searchParams
    optionQueries.push(params)
    const page = Number(params.get('page'))
    const perPage = Number(params.get('per_page'))
    const slugs = params.getAll('slug')
    const keyword = params.get('keyword') || ''
    const options = [
      ...Array.from({ length: 500 }, (_, i) => ({
        slug: 'choice-' + (i + 1),
        name: '候选项目' + (i + 1),
      })),
      ...fixtures[name],
    ].filter(item => item.slug !== withdrawnOption && (!slugs.length || slugs.includes(item.slug))
      && (item.slug.includes(keyword) || item.name.includes(keyword)))
    res.writeHead(200, { 'Content-Type': 'application/json' })
    res.end(JSON.stringify({
      code: 200,
      data: options.slice((page - 1) * perPage, page * perPage),
      pagination: { total: options.length },
    }))
    return
  }
  if (useProjectPages && name === 'projects' && url.searchParams.get('per_page') === '100') {
    const first = url.searchParams.get('page') === '1'
    const data = first
      ? Array.from({ length: 100 }, (_, i) => ({ name: 'Unused ' + i, slug: 'other-' + i, content: 'excluded-field' }))
      : [{ name: '香港优才计划', slug: projectVersion === 1 ? 'project-101' : 'project-new' }]
    res.writeHead(200, { 'Content-Type': 'application/json' })
    const body = JSON.stringify({ code: 200, data, pagination: { total: 101 } })
    candidatePages.push([url.searchParams.get('page'), Buffer.byteLength(body)])
    res.end(body)
    return
  }
  const keys = (url.searchParams.get('keys') || '').split(',')
  if (name === 'public-versions' && beforeVersionRead) beforeVersionRead(keys)
  if (name === 'home-config') res.setHeader('X-Public-Version', homeVersion)
  if (name === 'site-config') res.setHeader('X-Public-Version', siteVersion)
  const data = name === 'public-versions'
    ? Object.fromEntries(keys.map(key => [key, key === 'public:site-config' ? siteVersion
      : key === 'public:home' ? homeVersion
      : key === 'public:page:related' ? String(articleVersion)
      : key === 'public:projects:list' ? 'baseline-' + key + '-' + projectVersion : 'baseline-' + key]))
    : name === 'related-pages' && url.searchParams.get('slug') === 'related'
    ? [{ id: 4, title: 'First Article', slug: 'browser-news' }]
    : fixtures[name] ?? []
  const status = name === 'project-categories/gone' || (['projects/recalled', 'cases/recalled'].includes(name) && !fixtures[name]) ? 404 : 200
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify({ code: status, message: status === 404 ? 'withdrawn' : 'ok', data }))
})

async function listen(server) {
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  return server.address().port
}

function checkCaching(response, path) {
  // Nitro 对错误页固定返回 no-cache，重发前必须重新验证。
  const expected = response.status >= 400 ? /no-cache|no-store/ : /no-store/
  assert.match(response.headers.get('cache-control') ?? '', expected, path + ' 必须核对当前发布状态')
}

function checkPublicResources(html, path) {
  const head = html.match(/<head\b[\s\S]*?<\/head>/i)?.[0]
  assert(head, path + ' 缺少 SSR head')
  assert.doesNotMatch(head, /\.el-rate\b/, path + ' 不应内联评分控件样式')
  assert.doesNotMatch(head, /fonts\.(?:googleapis|gstatic)\.com/i, path + ' 不应连接 Google Fonts')
  for (const family of ['NotoSansSC', 'NotoSerifSC']) {
    assert.match(head, new RegExp('/_nuxt/' + family + '\\.[\\w-]+\\.woff2'), path + ' 缺少同源字体 ' + family)
  }
  const links = head.match(/<link\b[^>]*>/gi) ?? []
  const preloads = links.filter(link => link.includes('rel="preload"') && link.includes('as="image"'))
  const image = html.match(/<img\b[^>]*fetchpriority="high"[^>]*>/)?.[0]
  assert(image, path + ' 缺少高优先级首图')
  assert.equal(preloads.length, 1, path + ' 应只预加载首图')
  if (path === '/') {
    const candidates = image.match(/ srcset="([^"]+)"/)?.[1]
    assert(candidates && preloads[0].includes(`imagesrcset="${candidates}"`))
    assert(preloads[0].includes('imagesizes="100vw"') && image.includes(' sizes="100vw"'))
    assert(!preloads[0].includes(' href='), '有响应式候选时不应额外预载默认大图')
  } else {
    assert(preloads[0].includes('href="/uploads/cover.jpg"') && image.includes('src="/uploads/cover.jpg"'))
  }
  for (const link of links) {
    if (/\sdisabled\b/i.test(link)) continue
    assert.doesNotMatch(link, /-extra\.[\w-]+\.woff2/i, path + ' 不应预取扩展字库')
    if (!/\srel="(?:stylesheet|prefetch|preload)"/i.test(link)) continue
    const href = link.match(/\shref="(\/_nuxt\/[\w.-]+\.css)(?:\?[^"]*)?"/i)?.[1]
    if (!href) continue
    assert.doesNotMatch(href, /\/admin\..*\.css$/, path + ' 不应加载或预取后台布局样式')
    if (link.includes('rel="stylesheet"')) {
      assert.doesNotMatch(href, /\/(?:entry|PageSkeleton)\./, path + ' 不应阻塞首屏 ' + href)
    }
    // Element Plus 的样式文件名可能只含构建哈希，按实际选择器检查。
    const css = readFileSync(join(work, '.output/public', href), 'utf8')
    assert.doesNotMatch(css, /\.el-rate\b/, path + ' 不应引入评分控件样式 ' + href)
  }
}

function sitemapPaths(xml) {
  return Array.from(xml.matchAll(/<loc>([^<]+)<\/loc>/g), ([, loc]) => new URL(loc).pathname).sort()
}

/** 域名动态变更和恢复后，页面、爬虫入口与每个 XML 地址都必须同步。 */
async function checkCanonicalOrigin(base) {
  const initial = fixtures['site-config']
  try {
    for (const [value, expected] of [
      ['https://new.example.org/', 'https://new.example.org'],
      ['', 'https://www.northstarvisa.com'],
    ]) {
      fixtures['site-config'] = { ...initial, canonical_base: value }
      const page = await (await fetch(base + '/projects')).text()
      assert.equal(page.match(/<link rel="canonical" href="([^"]+)"/)?.[1], expected + '/projects')
      const xml = await (await fetch(base + '/sitemap.xml')).text()
      const locations = Array.from(xml.matchAll(/<loc>([^<]+)<\/loc>/g), match => match[1])
      assert(locations.length && locations.every(loc => new URL(loc).origin === expected), locations.join(','))
      const robots = await (await fetch(base + '/robots.txt')).text()
      assert.equal(robots.match(/^Sitemap: (.+)$/m)?.[1], expected + '/sitemap.xml')
      assert.equal(robots.match(/^User-agent:/gm)?.length, 19)
      assert.equal(robots.match(/^Disallow: \/compare\?$/gm)?.length, 19)
    }
  } finally {
    fixtures['site-config'] = initial
  }
}

/** 用真实 CLI 预演本机生产构建，确保 XML、首屏标签和推送解析器能配合使用。 */
async function checkLocalSubmission(base) {
  const original = fixtures['site-config']
  const article = fixtures['pages/audit-news']
  const cli = fileURLToPath(new URL('./baidu-push.mjs', import.meta.url))
  // 只允许访问本地模拟站点，不继承用户配置的推送凭据或历史回执。
  const preview = path => promisify(execFile)(process.execPath, [
    cli, '--dry-run', '--site', base, '--state', join(work, 'preview.json'), '--url', path,
  ], { windowsHide: true, env: { ...process.env, BAIDU_TOKEN: '' } })
  try {
    fixtures['site-config'] = { ...original, canonical_base: base }
    for (const path of ['/', '/pages/audit-news', '/projects/category/demo', '/compare']) {
      const { stdout } = await preview(path)
      assert(stdout.includes('[预演] ' + base + path + ' '), stdout)
    }
    fixtures['pages/audit-news'] = { ...article, template: 'v2' }
    await assert.rejects(preview('/pages/audit-news'), /HTTP 502/)
    assert(!existsSync(join(work, 'preview.json')))
    console.log('本地生产构建的首页、文章、类目、对比预演及异常正文阻断通过')
  } finally {
    fixtures['site-config'] = original
    fixtures['pages/audit-news'] = article
  }
}

async function checkSitemapSource(base) {
  calls.length = 0
  const source = () => fetch(base + '/sitemap-urls')
  const entries = await (await source()).json()
  assert.deepEqual(calls.slice().sort(), ['project-categories', 'project-categories/demo', 'sitemap-resources'], '站点地图不应请求业务列表')
  assert.equal(entries.find(item => item.loc === '/pages/audit-news')?.lastmod, '2025-03-01T00:00:00Z')
  assert.equal(entries.find(item => item.loc === '/pages/nested/guide')?.lastmod, '2026-02-01T00:00:00Z')
  assert.equal(entries.filter(item => item.loc === '/about').length, 1)
  assert(!entries.some(item => item.loc === '/pages/about'))
  assert(entries.some(item => item.loc === '/pages/nested/about'))
  const legacy = await fetch(base + aboutRedirect[0], { redirect: 'manual' })
  assert.equal(legacy.status, 307)
  assert.equal(legacy.headers.get('location'), aboutRedirect[1])
  await legacy.text()
  try {
    // 公开列表仍有旧计数时，空详情必须从两种地图消失，恢复后重新收录。
    const detail = fixtures['project-categories/demo']
    try {
      fixtures['project-categories/demo'] = { ...detail, projects: [] }
      const path = '/projects/category/demo'
      const page = await (await fetch(base + path)).text()
      assert.match(page, /name="robots" content="noindex, follow"/)
      assert(!(await (await source()).json()).some(item => item.loc === path))
      assert(!sitemapPaths(await (await fetch(base + '/sitemap.xml')).text()).includes(path))
    } finally {
      fixtures['project-categories/demo'] = detail
    }
    assert.deepEqual(await (await source()).json(), entries)
    unavailable = 'project-categories'
    const partial = await (await source()).json()
    assert.deepEqual(partial, entries.filter(item => !item.loc.startsWith('/projects/category/')))
    unavailable = 'sitemap-resources'
    const failed = await source()
    assert(failed.status >= 500, '必需数据源查询失败时不可静默删除动态页面')
    await failed.text()
  } finally {
    unavailable = ''
  }
}

async function checkWithdrawal(base) {
  const project = withdrawnProject
  const target = '/projects/' + project.slug
  const preview = { id: 9, slug: 'recalled', name: 'Related Case', country_from: '香港', photo_url: '' }
  const card = { ...preview, summary: 'Visible case summary' }
  const testimonial = { id: 1, nickname: 'Test User', content: 'Visible testimonial', rating: 4, avatar_url: '' }
  const caseMeta = { investment_amount: '10万元', processing_period: '3个月' }
  const detail = { ...preview, ...caseMeta, project, content: '<p>Full case body</p>' }
  const paths = [target, '/projects', '/', '/pages/audit-news', '/about', '/case/recalled', '/cases', '/sitemap.xml', '/sitemap-urls']
  for (const published of [true, false, true]) {
    let xmlPaths
    fixtures['projects/recalled'] = published ? {
      ...project, cases: [{ ...card, ...caseMeta }], testimonials: [testimonial], cover_image: '/uploads/cover.jpg',
    } : undefined
    fixtures.projects = published ? [project] : []
    fixtures['cases/recalled'] = published ? detail : undefined
    fixtures.cases = published ? [{ ...card, project }] : []
    fixtures.navigation = published ? [{ id: 8, link: target, label: project.name, children: [], status: true }] : []
    fixtures['home-config'] = published ? {
      hero_slides: [{
        project_slug: project.slug, title: project.name, image: '/uploads/hero.jpg',
        image_variants: {
          md: { url: '/uploads/hero-md.webp', width: 960, height: 540 },
          lg: { url: '/uploads/hero-lg.webp', width: 1920, height: 1080 },
        },
      }],
      project_showcase: { featured_projects: [project] },
      case_showcase: { featured_cases: [{ ...card, project_name: project.name }] },
      testimonial_showcase: { featured_testimonials: [{ ...testimonial, project_name: project.name }] },
    } : { hero_slides: [], project_showcase: { featured_projects: [] }, case_showcase: { featured_cases: [] } }
    for (const path of paths) {
      const response = await fetch(base + path, { headers: { accept: path.startsWith('/sitemap') ? '*/*' : 'text/html' } })
      const html = await response.text()
      const hidden = (path === target || path === '/case/recalled') && !published
      assert.equal(response.status, hidden ? 404 : 200, path)
      checkCaching(response, path)
      if (published && ['/', target, '/pages/audit-news'].includes(path)) checkPublicResources(html, path)
      if (path === '/' || path === target) {
        assert.equal(html.includes('>' + testimonial.content + '</blockquote>'), published, path + ' 应按发布状态渲染客户评价')
        if (published) assert(html.includes('aria-label="评分 4 分，满分 5 分"'), path + ' 应提供可读的评分')
      }
      if (hidden) assert.match(html, /noindex/)
      const marker = path.startsWith('/sitemap') ? target : project.name
      assert.equal(html.includes(marker), published, path + ' 当前发布状态应为 ' + published)
      if (path === '/sitemap.xml') xmlPaths = sitemapPaths(html)
      if (path === '/sitemap-urls') {
        const sourcePaths = JSON.parse(html).map(item => item.loc).sort()
        assert.equal(sourcePaths.includes('/case/recalled'), published)
        assert.deepEqual(xmlPaths, sourcePaths, '站点地图应与公开页面数据源一致')
      }
      if (path.startsWith('/case')) assert.equal(html.includes(preview.name), published)
      if (['/', '/cases', target].includes(path)) {
        assert.equal(html.includes('>' + card.summary + '</p>'), published, path + ' 案例卡片应渲染摘要')
        assert(!html.includes('Full case body'), path + ' 卡片不应包含案例正文')
      }
      if (path === '/case/recalled') assert.equal(html.includes(detail.content), published, '案例详情应渲染正文')
    }
  }
  for (const path of ['/api/v1/projects', '/api/v1/projects/recalled', '/api/v1/sitemap-resources', '/api/v1/public-versions?keys=public:projects:list']) {
    const response = await fetch(base + path)
    assert.equal(response.status, 200)
    checkCaching(response, path)
    await response.json()
  }
  fixtures.navigation = []
  fixtures.projects = []
  fixtures.cases = []
  fixtures['home-config'] = {}
  console.log('项目发布、下架、重发的详情、列表、首页、导航、文章、案例、站点地图与 API 缓存策略通过')
}

async function checkDetailErrors(base) {
  const html = async path => {
    const response = await fetch(base + path, { headers: { accept: 'text/html' } })
    checkCaching(response, path)
    return { status: response.status, markup: (await response.text()).replace(/<script[\s\S]*?<\/script>/gi, '') }
  }
  try {
    const article = fixtures['pages/audit-news']
    try {
      for (const broken of [
        { template: 'v2' }, { content: '' }, { content: '<p>&nbsp;<br>&#160;</p>' },
        { title: '  ' }, { content: '<img alt="无地址">' }, { content: null },
        { content: '<img src=" " alt="无地址">' }, { content: '<source src="a.mp4">' },
      ]) {
        fixtures['pages/audit-news'] = { ...article, ...broken }
        const { status, markup } = await html('/pages/audit-news')
        assert.equal(status, 502, JSON.stringify(broken))
        assert.match(markup, /<meta[^>]+name="robots"[^>]+content="noindex/)
      }
      fixtures['pages/audit-news'] = { ...article, content: '<img src="/uploads/valid.webp">' }
      const image = await html('/pages/audit-news')
      assert.equal(image.status, 200)
      assert.match(image.markup, /<img [^>]*src="\/uploads\/valid.webp"/)
    } finally {
      fixtures['pages/audit-news'] = article
    }
    for (const [path, endpoint, body] of [
      ['/pages/audit-news', 'pages/audit-news', 'Fixture article body'],
      ['/projects/recalled', 'projects/recalled', '项目概览'],
      ['/case/recalled', 'cases/recalled', 'Full case body'],
    ]) {
      unavailable = endpoint
      for (failureStatus of [404, 500, 502, 503, 200]) {
        const expected = failureStatus === 200 ? 502 : failureStatus
        const { status, markup } = await html(path)
        assert.equal(status, expected, path + ' 上游 ' + failureStatus)
        assert.match(markup, /<meta[^>]+name="robots"[^>]+content="noindex/)
        assert(markup.includes(expected === 404 ? '页面不存在或已迁移' : '服务暂时不可用'), path)
        assert(!markup.includes(body) && !markup.includes('fixture-internal-error'), path)
      }
    }
    failureStatus = 503
    fixtures['projects/recalled'].compare_config = { compare_with: ['alpha', 'beta'] }
    for (const [endpoint, path, body] of [
      ['related-pages', '/pages/audit-news', 'Fixture article body'],
      ['projects', '/pages/audit-news', 'Fixture article body'],
      ['projects/compare', '/projects/recalled', '项目概览'],
    ]) {
      unavailable = endpoint
      calls.length = 0
      const { status, markup } = await html(path)
      assert(calls.includes(endpoint), '未触发辅助接口 ' + endpoint)
      assert.equal(status, 200, endpoint)
      assert(markup.includes(body), endpoint + ' 不应影响主体')
      assert.doesNotMatch(markup, /name="robots"[^>]+content="noindex/)
    }
  } finally {
    unavailable = ''
    failureStatus = 503
    delete fixtures['projects/recalled'].compare_config
  }
  console.log('三类详情的 404、500、502、503、异常空响应与辅助请求降级通过')
}

/** 固定 101 个项目，仅第二页有匹配项。每场景预热一次，再记录五次 SSR 取完 HTML 的耗时中位数。 */
async function checkArticleRecommendations(base) {
  useProjectPages = true
  const failures = []
  const manual = manualProjects.map(item => item.slug)
  try {
    for (const [template, projects, expected, pages] of [
      ['fullwidth', [], [], []],
      ['landing', [], [], []],
      ['default', [], ['project-101'], ['1', '2']],
      ['default', manualProjects.slice(0, 3), [...manual.slice(0, 3), 'project-101'], ['1', '2']],
      ['default', manualProjects, manual, []],
      ['default', [...manualProjects.slice(0, 3), manualProjects[0]], [...manual.slice(0, 3), 'project-101'], ['1', '2']],
    ]) {
      fixtures['pages/recommend'] = {
        ...fixtures['pages/browser-news'],
        slug: 'recommend',
        template,
        projects,
      }
      const times = []
      let html
      for (let i = 0; i <= 5; i++) {
        candidatePages.length = 0
        const start = performance.now()
        const response = await fetch(base + '/pages/recommend')
        html = await response.text()
        assert.equal(response.status, 200)
        if (i) times.push(performance.now() - start)
        const order = candidatePages.map(([page]) => page)
        if (order.join() !== pages.join()) failures.push([template, projects.length, order, pages])
      }
      const cards = [...html.matchAll(/<a\b[^>]*class="related-card"[^>]*>/g)]
        .map(([link]) => link.match(/href="\/projects\/([^"]+)"/)[1])
      if (cards.join() !== expected.join()) failures.push([template, projects.length, cards, expected])
      const bytes = candidatePages.reduce((sum, [, size]) => sum + size, 0)
      console.log(template, projects.length, '人工关联，候选请求', candidatePages.length,
        '次', bytes, '字节，HTML', Buffer.byteLength(html), '字节，SSR', times.sort((a, b) => a - b)[2].toFixed(1), 'ms', cards)
    }
    assert.deepEqual(failures, [], '文章候选请求或关联项目顺序不符')
  } finally {
    useProjectPages = false
    delete fixtures['pages/recommend']
  }
}

/** 使用工作台同一批后台字段和期望值，逐页断言实际 HTML 的搜索标签。 */
async function checkSeoDisplay(base) {
  const initial = fixtures['site-config']
  fixtures['site-config'] = displaySite
  fixtures['pages/current'] = displayPage
  fixtures['pages/bulletin'] = displayNews
  fixtures['projects/current'] = displayProject
  fixtures['project-categories/current'] = {
    ...displayCategory,
    slug: 'current',
    projects: [],
  }
  try {
    for (const [path, title, description] of displayRows) {
      const response = await fetch(base + path)
      assert.equal(response.status, 200, path)
      const html = await response.text()
      assert.equal(html.match(/<title>([^<]+)<\/title>/)?.[1], title, path)
      assert.equal(html.match(/<meta name="description" content="([^"]+)"/)?.[1], description, path)
      assert.equal(html.match(/<link rel="canonical" href="([^"]+)"/)?.[1], displaySite.canonical_base + path, path)
      if (path === '/projects/category/current') assert.match(html, /name="robots" content="noindex, follow"/)
    }
    console.log('首页、普通页、新闻、类目和项目的 SSR 标题与描述符合工作台同一组样例')
  } finally {
    fixtures['site-config'] = initial
    delete fixtures['pages/current']
    delete fixtures['pages/bulletin']
    delete fixtures['projects/current']
    delete fixtures['project-categories/current']
  }
}

/** 确认后台预览在异步加载正文后更新搜索文案，同时保留禁止索引。 */
async function checkPreviewMetadata(browser, base) {
  const page = await browser.newPage()
  page.setDefaultTimeout(8000)
  const initial = fixtures['site-config']
  fixtures['site-config'] = displaySite
  try {
    await page.route('**/*', route => new URL(route.request().url()).origin === base ? route.continue() : route.abort())
    for (const [input, row] of [[displayPage, displayRows[1]], [displayNews, displayRows[2]]]) {
      fixtures['admin/pages/preview'] = input
      await page.goto(base + '/preview/page/' + row[0].split('/').at(-1), { waitUntil: 'networkidle' })
      assert.equal(await page.title(), row[1])
      assert.equal(await page.locator('meta[name="description"]').getAttribute('content'), row[2])
      assert.equal(await page.locator('meta[name="robots"]').getAttribute('content'), 'noindex, nofollow')
    }
    console.log('普通页与新闻的后台预览标题、描述和禁止索引通过')
  } finally {
    delete fixtures['admin/pages/preview']
    fixtures['site-config'] = initial
    await page.close()
  }
}

async function checkArticleFonts(page) {
  await page.evaluate(async () => { await document.fonts.ready })
  const session = await page.context().newCDPSession(page)
  await session.send('DOM.enable')
  await session.send('CSS.enable')
  const { root } = await session.send('DOM.getDocument')
  for (const [selector, family] of [['.news-title', 'Noto Serif SC'], ['.news-content p', 'Noto Sans SC']]) {
    const { nodeId } = await session.send('DOM.querySelector', { nodeId: root.nodeId, selector })
    const { fonts } = await session.send('CSS.getPlatformFontsForNode', { nodeId })
    assert(fonts.length && fonts.every(f => f.isCustomFont && f.familyName.startsWith(family)),
      selector + ' 中文应使用网站提供的 ' + family + '，实际为 ' + JSON.stringify(fonts))
  }
  await session.detach()
}

/** 页面取数后、序列化前保存新配置，接管时必须能发现版本落后。 */
async function checkSnapshotRace(browser, base) {
  const page = await browser.newPage({ reducedMotion: 'reduce' })
  const site = fixtures['site-config']
  const home = fixtures['home-config']
  const initialSite = siteVersion
  const initialHome = homeVersion
  try {
    await page.route('**/*', route => new URL(route.request().url()).origin === base ? route.continue() : route.abort())
    fixtures['home-config'] = { hero_trust: [{ number: '15', label: '更新前的内容' }] }
    let requested
    beforeVersionRead = keys => {
      beforeVersionRead = undefined
      requested = keys
      siteVersion = 'updated-site'
      homeVersion = 'updated-home'
      fixtures['site-config'] = { ...site, site_name: '更新后的站名' }
      fixtures['home-config'] = { hero_trust: [{ number: '16', label: '更新后的内容' }] }
    }
    const initial = await page.goto(base + '/', { waitUntil: 'networkidle' })
    const html = await initial.text()
    assert(html.includes('更新前的内容') && html.includes(site.site_name))
    assert(html.includes(initialSite) && html.includes(initialHome))
    assert(!requested.includes('public:site-config') && !requested.includes('public:home'), '配置响应已有快照版本，SSR 不应事后重查')
    await page.locator('.trust-bar-label').filter({ hasText: '更新后的内容' }).first().waitFor({ state: 'attached', timeout: 8000 })
    await page.locator('.footer-logo-text').filter({ hasText: '更新后的站名' }).first().waitFor({ state: 'attached', timeout: 8000 })
    console.log('SSR 取数和版本查询之间并发保存后，首页和网站设置接管刷新通过')
  } finally {
    beforeVersionRead = undefined
    fixtures['home-config'] = home
    fixtures['site-config'] = site
    homeVersion = initialHome
    siteVersion = initialSite
    await page.context().close()
  }
}

async function checkSiteRefresh(browser, base) {
  const page = await browser.newPage({ reducedMotion: 'reduce' })
  const initial = fixtures['site-config']
  const previousVersion = siteVersion
  try {
    await page.route('**/*', route => new URL(route.request().url()).origin === base ? route.continue() : route.abort())
    const first = await page.goto(base + '/pages/general', { waitUntil: 'networkidle' })
    assert.ok((await first.text()).includes(initial.site_name))
    for (const revision of [1, 2]) {
      const name = 'Updated Site ' + revision
      siteVersion = '2026-12-22T01:00:00Z:' + (revision + 1)
      fixtures['site-config'] = { ...initial, site_name: name }
      await page.evaluate(() => window.dispatchEvent(new Event('focus')))
      await page.locator('.footer-logo-text').filter({ hasText: name }).first().waitFor({ state: 'attached', timeout: 8000 })
      const html = await (await fetch(base + '/pages/general')).text()
      assert.ok(html.includes(name) && !html.includes('notification_email'))
    }
    console.log('网站设置同秒连续更新后，SSR 和已打开页面均同步最新站名')
  } finally {
    fixtures['site-config'] = initial
    siteVersion = previousVersion
    await page.context().close()
  }
}

async function checkDetailNavigation(browser, base) {
  const page = await browser.newPage({ reducedMotion: 'reduce' })
  page.setDefaultTimeout(10000)
  await page.route('**/*', route => new URL(route.request().url()).origin === base ? route.continue() : route.abort())
  for (const [from, selector, endpoint, previous] of [
    ['/pages/audit-news', '.related-item[href="/pages/related"]', 'pages/related', 'Fixture article body'],
    ['/case/recalled', '.case-meta a[href="/projects/recalled"]', 'projects/recalled', 'Full case body'],
    ['/projects/recalled', '.case-card[href="/case/recalled"]', 'cases/recalled', '项目概览'],
  ]) {
    for (const status of [404, 503]) {
      await page.goto(base + from, { waitUntil: 'networkidle' })
      const api = base + '/api/v1/' + endpoint
      await page.route(api, route => route.fulfill({ status, json: { code: status, message: 'fixture-internal-error' } }))
      await page.locator(selector).click()
      await page.locator('.error-code').waitFor()
      assert.equal(await page.locator('.error-code').innerText(), String(status), endpoint)
      await page.locator('meta[name="robots"][content^="noindex"]').waitFor({ state: 'attached' })
      const text = await page.locator('body').innerText()
      assert(!text.includes(previous) && !text.includes('fixture-internal-error'), endpoint)
      await page.unroute(api)
    }
  }
  await page.close()
  console.log('三类详情站内跳转的 404、503、noindex 及旧正文清理通过')
}

async function checkArticleNavigation(base) {
  const { chromium } = createRequire(new URL('../frontend/package.json', import.meta.url))('playwright-core')
  const browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  useProjectPages = true
  try {
    await checkDetailNavigation(browser, base)
    await checkSnapshotRace(browser, base)
    await checkSiteRefresh(browser, base)
    await checkPreviewMetadata(browser, base)
    for (const viewport of [{ width: 1440, height: 960 }, { width: 390, height: 844 }]) {
      // 禁用脚本，确认首屏不需要等 matchMedia 执行后再收起多余的链接。
      const ssr = await browser.newPage({ viewport, javaScriptEnabled: false })
      await ssr.route('**/*', route => new URL(route.request().url()).origin === base ? route.continue() : route.abort())
      await ssr.goto(base + '/pages/audit-news')
      const picker = ssr.locator('.news-projects')
      assert.equal(await picker.getByRole('link').count(), viewport.width < 768 ? 1 : 2)
      assert.equal(await picker.getByRole('button', { name: /更多项目\s*1/ }).isVisible(), viewport.width < 768)
      await ssr.context().close()

      const page = await browser.newPage({ viewport, reducedMotion: 'reduce' })
      page.setDefaultTimeout(10000)
      const errors = []
      const requests = []
      const imageRequests = []
      const leads = []
      page.on('pageerror', err => errors.push(err.message))
      page.on('console', msg => {
        if (/hydration.*mismatch/i.test(msg.text())) errors.push(msg.text())
      })
      await page.route('**/*', route => {
        const url = new URL(route.request().url())
        if (url.origin !== base) return route.abort()
        if (url.pathname === '/uploads/missing.webp') {
          imageRequests.push(url.pathname)
          return route.fulfill({ status: 404 })
        }
        if (url.pathname === '/uploads/source.svg') {
          imageRequests.push(url.pathname)
          return route.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="640" height="480"></svg>' })
        }
        if (/\/pages\/browser-news\/_payload\./.test(url.pathname)) errors.push('接管时重复渲染文章')
        if (url.pathname === '/api/v1/related-pages') requests.push(url.searchParams.get('slug'))
        if (url.pathname === '/api/v1/leads') {
          leads.push(route.request().postDataJSON())
          if (leads.at(-1).interested_project === withdrawnOption && withdrawnOption) {
            return route.fulfill({
              status: 409,
              json: { code: 409 },
            })
          }
          return route.fulfill({ json: { code: 200, data: { id: 1 } } })
        }
        return route.continue()
      })
      candidatePages.length = 0
      const initial = await page.goto(base + '/pages/browser-news', { waitUntil: 'networkidle' })
      await checkArticleFonts(page)
      const html = await initial.text()
      assert(!html.includes('excluded-field'))
      assert.match(html, /<img [^>]*srcset="\/uploads\/missing\.webp 320w"[^>]*width="640" height="480"/)
      const image = page.getByRole('img', { name: '申请示意图' })
      await image.evaluate(img => img.decode())
      assert(imageRequests.includes('/uploads/missing.webp'), '浏览器应先尝试加载变体')
      assert.equal(await image.evaluate(img => new URL(img.currentSrc).pathname), '/uploads/source.svg', '正文变体失败应回退主图')
      assert.equal(await image.getAttribute('srcset'), null)
      assert.equal(await image.getAttribute('loading'), 'eager')
      const bounds = await image.boundingBox()
      assert(bounds.width <= viewport.width && Math.abs(bounds.width * 3 / 4 - bounds.height) <= 1, '正文图适应窄屏并保持比例')
      const adminStyles = await page.evaluate(() => Array.from(document.styleSheets)
        .filter(sheet => !sheet.href || new URL(sheet.href).origin === location.origin)
        .some(sheet => Array.from(sheet.cssRules).some(rule =>
          rule.selectorText === '.admin-layout' || rule.selectorText === '.el-table__inner-wrapper')))
      assert.equal(adminStyles, false, '公开文章不应加载后台主题或整套 Element Plus 样式')
      await page.locator('.related-card[href="/projects/project-101"]').waitFor()
      assert.deepEqual(requests, [], '接管 SSR 结果时重复请求相关文章')
      assert.deepEqual(candidatePages.map(([number]) => number), ['1', '2'], '接管时复用两页 SSR 候选')
      candidatePages.length = 0
      await page.locator('.related-item[href="/pages/related"]').press('Enter')
      await page.getByRole('heading', { name: 'Second Article', level: 1 }).waitFor()
      await page.locator('.related-item[href="/pages/browser-news"]').waitFor()
      await page.waitForLoadState('networkidle')
      assert.deepEqual(requests, ['related'])
      assert.deepEqual(candidatePages, [], '进入已满四项的文章后不应请求候选')
      // 文章版本包含人工关联的公开状态，焦点恢复后可从已满变成需要补位，再恢复。
      for (const count of [3, 4]) {
        fixtures['pages/related'].projects = manualProjects.slice(0, count)
        articleVersion++
        candidatePages.length = 0
        await page.evaluate(() => window.dispatchEvent(new Event('focus')))
        const expected = fixtures['pages/related'].projects.map(p => '/projects/' + p.slug)
        if (count === 3) expected.push('/projects/project-101')
        await page.locator('.related-card[href="' + expected.at(-1) + '"]').waitFor()
        assert.deepEqual(await page.locator('.related-card').evaluateAll(links => links.map(a => a.getAttribute('href'))), expected)
        assert.deepEqual(candidatePages.map(([number]) => number), count === 3 ? ['1', '2'] : [])
      }
      await page.locator('.related-item[href="/pages/browser-news"]').press('Enter')
      await page.locator('.related-card[href="/projects/project-101"]').waitFor()
      await page.waitForLoadState('networkidle')
      candidatePages.length = 0
      projectVersion++
      await page.evaluate(() => window.dispatchEvent(new Event('focus')))
      await page.locator('.related-card[href="/projects/project-new"]').waitFor()
      assert.equal(await page.locator('.related-card[href="/projects/project-101"]').count(), 0)
      assert.deepEqual(candidatePages.map(([number]) => number), ['1', '2'])
      projectVersion = 1
      console.log('文章接管、候选跨页和客户端导航通过', viewport.width)
      optionQueries.length = 0
      await page.goto(base + '/contact?project=alpha&compare=beta', { waitUntil: 'networkidle' })
      assert.deepEqual(optionQueries.map(query => query.getAll('slug')), [['alpha', 'beta']])
      const form = page.locator('form.contact-form')
      const trigger = form.locator('#contact-project')
      await trigger.press('Enter')
      const dialog = page.locator('#contact-project-options')
      await dialog.getByRole('button', { name: '候选项目1', exact: true }).waitFor()
      await dialog.getByRole('button', { name: '下一页' }).click()
      await dialog.getByRole('button', { name: '候选项目21', exact: true }).waitFor()
      const search = dialog.getByRole('searchbox')
      await search.fill('choice-322')
      await dialog.getByRole('button', { name: '候选项目322' }).waitFor()
      await search.press('Escape')
      await trigger.filter({ hasText: 'Alpha' }).waitFor()
      assert.ok(optionQueries.some(q => q.get('page') === '2' && q.get('per_page') === '20'))
      assert.ok(optionQueries.some(q => q.get('page') === '1' && q.get('keyword') === 'choice-322'))
      assert.equal(leads.length, 0)
      await form.locator('input[type="text"]').first().fill('测试顾客')
      await form.locator('input[type="tel"]').fill('+1 202 555 0142')
      await form.evaluate(el => {
        el.requestSubmit()
        el.requestSubmit()
      })
      await page.locator('.success-message').waitFor()
      assert.equal(leads.length, 1)
      assert.equal(leads[0].interested_project, 'alpha')
      assert.match(leads[0].message, /Alpha.*Beta/)
      await page.getByRole('button', { name: '再次提交' }).click()
      await trigger.click()
      await search.fill('候选项目322')
      await dialog.getByRole('button', { name: '候选项目322' }).waitFor()
      await search.press('ArrowDown')
      await page.keyboard.press('Enter')
      await trigger.filter({ hasText: '候选项目322' }).waitFor()
      await form.locator('#message').fill('保留手写咨询')
      withdrawnOption = 'choice-322'
      projectVersion++
      await page.evaluate(() => window.dispatchEvent(new Event('focus')))
      await form.getByText(/原意向项目已不可用/).waitFor()
      await trigger.filter({ hasText: '请选择意向项目' }).waitFor()
      assert.equal(await form.locator('#message').inputValue(), '保留手写咨询')
      await trigger.click()
      await search.fill('Alpha')
      await dialog.getByRole('button', { name: 'Alpha' }).click()
      await trigger.filter({ hasText: 'Alpha' }).waitFor()
      await form.locator('#name').fill('测试顾客')
      await form.locator('#phone').fill('+1 202 555 0142')
      withdrawnOption = 'alpha'
      await form.getByRole('button', { name: '提交咨询' }).click()
      await form.getByText(/原意向项目已不可用/).waitFor()
      assert.equal(leads.length, 2)
      assert.equal(await form.locator('#message').inputValue(), '保留手写咨询')
      assert.equal(await form.locator('#name').inputValue(), '测试顾客')
      assert.equal(await page.locator('.success-message').count(), 0)
      withdrawnOption = ''
      projectVersion = 1
      assert.deepEqual(errors, [])
      console.log('咨询预填与防重复提交通过', viewport.width)
      await page.close()
    }
  } finally {
    await browser.close()
  }
}

const temp = resolve(tmpdir())
const work = mkdtempSync(join(temp, 'mygo-ssr-'))
let proc
let errors = ''
try {
  cpSync(output, join(work, '.output'), { recursive: true })
  const backendPort = await listen(backend)
  const reserve = createServer()
  const port = await listen(reserve)
  await new Promise(done => reserve.close(done))
  proc = spawn(process.execPath, ['.output/server/index.mjs'], {
    cwd: work, windowsHide: true, stdio: ['ignore', 'ignore', 'pipe'],
    env: {
      ...process.env, NODE_PATH: '', NITRO_HOST: '127.0.0.1', NITRO_PORT: String(port),
      BACKEND_URL: 'http://127.0.0.1:' + backendPort,
    },
  })
  proc.stderr.on('data', buf => { errors = (errors + buf).slice(-2000) })
  for (const path of [
    '/pages/audit-news', '/pages/audit-news', '/pages/general', '/projects', '/projects',
    '/admin/login', '/', '/projects/category/demo', '/projects/category/gone',
    '/compare?a=alpha&b=beta', '/compare/alpha-vs-beta', '/sitemap.xml',
    '/about', '/faq', '/contact', '/contact?project=alpha&compare=beta', '/contact?project=missing&compare=beta', '/cases', '/robots.txt',
  ]) {
    calls.length = 0
    let response
    for (let i = 0; i < 60 && !response && proc.exitCode === null; i++) {
      try {
        response = await fetch('http://127.0.0.1:' + port + path, { redirect: 'manual', signal: AbortSignal.timeout(12000) })
      } catch (err) {
        if (err.cause?.code !== 'ECONNREFUSED') throw err
        await sleep(150)
      }
    }
    assert(response, '独立 Nitro 服务启动失败')
    const html = await response.text()
    const markup = html.replace(/<script[\s\S]*?<\/script>/gi, '')
    const count = name => calls.filter(item => item === name).length
    console.log(path, response.status, 'requests', calls.length, 'site-config', count('site-config'), 'versions', count('public-versions'))
    assert.equal(response.status, path.endsWith('/gone') ? 404 : 200, path)
    if (!['/admin/login', '/robots.txt'].includes(path)) {
      checkCaching(response, path)
      assert(!markup.includes('href="/projects/eb5"'), '空导航不能回填固定的项目入口')
    }
    if (path === '/pages/audit-news' || path === '/projects') {
      assert.equal(count('site-config'), 1, path)
      assert(html.includes('support@example.com') && !html.includes('notification_email'), 'SSR 只应使用公开站点配置')
      assert.equal(count('public-versions'), 1, path)
      assert(html.includes('baseline-public:site-config'), 'SSR 应把版本基线序列化到页面')
      assert(html.includes('baseline-public:projects:list'), '项目列表与推荐候选都应有版本基线')
    }
    if (path === '/pages/audit-news') {
      assert.match(markup, /<h1[^>]*>[^<]*SSR Test Headline/)
      assert.equal(markup.match(/<h1\b/gi)?.length, 1)
      const schemas = Array.from(html.matchAll(/<script\b[^>]*type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/gi),
        ([, json]) => JSON.parse(json)['@type'])
      for (const type of ['BlogPosting', 'WebPage', 'BreadcrumbList']) assert(schemas.includes(type), '文章缺少 ' + type)
      assert(markup.includes('Fixture article body') && markup.includes('Fixture Related'))
    }
    if (path === '/pages/general') assert.equal(count('related-pages'), 0)
    if (path === '/contact') assert.equal(count('projects/options'), 0)
    if (path.startsWith('/contact?')) {
      assert.equal(count('projects/options'), 1)
      assert(!html.includes('候选项目1'))
      if (path.includes('project=alpha')) {
        assert.match(markup, /已根据您浏览的项目预选/)
        assert.match(markup, /我想咨询「Alpha」与「Beta」的对比/)
      } else assert.doesNotMatch(markup, /已根据您浏览的项目预选|我想咨询/)
    }
    if (path === '/projects/category/demo') {
      assert(markup.includes('Category Demo'))
      assert.match(markup, /name="robots" content="index, follow"/)
    }
    if (path.startsWith('/compare')) assert(markup.includes('Test Row'))
    if (path === '/sitemap.xml') {
      assert.deepEqual(sitemapPaths(markup), [
        '/', '/projects', '/cases', '/faq', '/about', '/contact', '/compare',
        '/projects/category/demo', '/pages/audit-news', '/pages/nested/guide', '/pages/nested/about',
      ].sort(), '只收录公开页面，排除 /sitemap-urls、后台和预览路径')
    }
    if (path === '/admin/login') {
      assert(html.includes('__nuxt') && !calls.length)
      assert.doesNotMatch(html, /Noto(?:Sans|Serif)SC[^"']*\.woff2/, '后台不应引入官网字体')
    }
  }
  const base = 'http://127.0.0.1:' + port
  await checkSitemapSource(base)
  await checkCanonicalOrigin(base)
  await checkLocalSubmission(base)
  await checkWithdrawal(base)
  await checkDetailErrors(base)
  await checkSeoDisplay(base)
  await checkArticleRecommendations(base)
  if (process.argv.includes('--browser')) await checkArticleNavigation(base)
} catch (err) {
  console.error(errors)
  throw err
} finally {
  if (proc?.pid && proc.exitCode === null && proc.signalCode === null) {
    const exited = once(proc, 'exit')
    proc.kill()
    await exited
  }
  backend.closeAllConnections()
  backend.close()
  if (dirname(work) === temp && basename(work).startsWith('mygo-ssr-')) {
    rmSync(work, { recursive: true, force: true, maxRetries: 3 })
  }
}
