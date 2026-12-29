#!/usr/bin/env node
// 在 frontend/ 运行 npm ci 和 npm run build 后执行 node scripts/test-project-compare.mjs。
// 使用本机 Chrome（或 CHROME_PATH）、生产 Nitro 构建以及仅监听回环地址的模拟后端。
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createServer } from 'node:http'
import { createRequire } from 'node:module'
import { setTimeout as sleep } from 'node:timers/promises'

const { chromium } = createRequire(new URL('../frontend/package.json', import.meta.url))('playwright-core')
const host = '127.0.0.1'
const pair = '/compare?a=alpha&b=beta'
const fields = ['investment_amount', 'processing_period']
const projects = ['alpha', 'beta', 'gamma', 'four', 'five', 'six', 'seven', 'eight'].map((slug, i) => ({
  id: i + 1, slug, name: ['甲项', '乙项', '丙项'][i] || '测试项' + i, country: '加拿大',
  investment_amount: (i + 1) * 100 + ' 万元', processing_period: (i + 1) * 3 + ' 个月',
  compare_config: { compare_with: i === 0 ? ['alpha', 'beta'] : [slug], compare_fields: fields },
}))
const comparison = {
  projects: projects.slice(0, 2).map(p => ({ slug: p.slug, title: p.name })),
  rows: [
    { label: '投资金额', values: ['100 万元', '200 万元'] },
    { label: '办理周期', values: ['3 个月', '6 个月'] },
  ],
}
const caseInfo = {
  id: 1, name: '客户案例', slug: 'client', country_from: '中国', photo_url: '/uploads/demo.png?v=1.2#photo',
  photo_variants: {
    original: { url: '/uploads/demo.png?v=1.2#photo', width: 1536, height: 1024 },
    sm: { url: '/uploads/demo_sm.webp?v=1.2#photo', width: 400, height: 225 },
    md: { url: '/uploads/demo_md.webp?v=1.2#photo', width: 800, height: 450 },
  },
}
const caseCard = { ...caseInfo, summary: '测试案例摘要' }
const projectLink = { id: 2, name: '乙项', slug: 'beta' }
const news = Array.from({ length: 8 }, (_, i) => ({
  id: i + 1, title: '资讯 ' + (i + 1), slug: 'fixture-news-' + (i + 1),
  cover_image: '', created_at: '2026-11-01T12:00:00Z',
}))
news[0].cover_image = 'https://www.northstarvisa.com/uploads/cover.jpg?v=1.2#tip'
news[0].cover_image_variants = { thumb: { url: 'https://www.northstarvisa.com/uploads/cover_thumb.jpg?v=1.2#tip', width: 200, height: 133 } }
news[1].cover_image = 'https://images.example.invalid/uploads/photo.jpg'
const fixtures = {
  cases: [{ ...caseCard, project: projectLink }],
  'cases/client': { ...caseInfo, project: projectLink, content: '<p>申请经过</p>' },
  'site-config': { site_name: '测试站点' },
  'project-regions': projects.map(p => ({ project_id: p.id, region: { id: 1, name: p.country } })),
  'project-categories': [{ id: 1, slug: 'demo', name: '测试类目', projects }],
  'projects/options': projects.map(({ id, slug, name }) => ({ id, slug, name })),
  'projects/compare': comparison,
  projects,
  ...Object.fromEntries(projects.map(p => ['projects/' + p.slug, p])),
  'projects/alpha': { ...projects[0], news, cases: [{ ...caseCard, investment_amount: '100 万元', processing_period: '3 个月' }] },
}
const versions = (params, updated = false) => Object.fromEntries(
  (params.get('keys') || '').split(',').map(key => [key, updated && key === 'public:compare:alpha:beta' ? 'v2' : 'v1']),
)
const queries = []
let betaPublished = true
const backend = createServer((req, res) => {
  const { pathname, searchParams } = new URL(req.url, 'http://localhost')
  const api = pathname.slice('/api/v1/'.length)
  if (api === 'projects/compare') queries.push(Object.fromEntries(searchParams))
  if (!betaPublished && ['projects/beta', 'projects/compare', 'cases/client'].includes(api)) {
    const code = api === 'projects/compare' ? 400 : 404
    res.writeHead(code, { 'Content-Type': 'application/json' })
    res.end(JSON.stringify({ code, message: '已下架' }))
    return
  }
  let data = api === 'public-versions' ? versions(searchParams) : fixtures[api] ?? []
  if (!betaPublished) {
    if (api === 'public-versions') {
      for (const key of Object.keys(data)) {
        if (/^public:(?:projects:list|project:|compare:|cases:list|case:)/.test(key)) data[key] = 'v-withdrawn'
      }
    }
    if (api === 'projects' || api === 'projects/options') data = data.filter(project => project.slug !== 'beta')
    if (api === 'projects/alpha') data = { ...data, compare_config: { compare_with: ['alpha'] } }
    if (api === 'cases') data = []
  }
  if (api === 'projects' && searchParams.has('name')) data = data.filter(p => p.name.includes(searchParams.get('name')))
  if (api === 'projects/options' && searchParams.has('slug')) {
    data = data.filter(p => searchParams.getAll('slug').includes(p.slug))
  }
  const pagination = searchParams.has('page')
    ? { total: data.length, page: Number(searchParams.get('page')), per_page: Number(searchParams.get('per_page')) }
    : undefined
  if (pagination) data = data.slice((pagination.page - 1) * pagination.per_page, pagination.page * pagination.per_page)
  res.writeHead(200, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify({ code: 200, data, pagination }))
})

async function listen(server) {
  server.listen(0, host)
  await once(server, 'listening')
  return server.address().port
}

const backendPort = await listen(backend)
const reservation = createServer()
const port = await listen(reservation)
await new Promise(resolve => reservation.close(resolve))
const base = `http://${host}:${port}`
const server = spawn(process.execPath, ['.output/server/index.mjs'], {
  cwd: new URL('../frontend/', import.meta.url),
  windowsHide: true,
  stdio: ['ignore', 'ignore', 'pipe'],
  env: {
    ...process.env, NITRO_HOST: host, NITRO_PORT: String(port),
    BACKEND_URL: `http://${host}:${backendPort}`,
  },
})
let serverErrors = ''
server.stderr.on('data', buf => { serverErrors = (serverErrors + buf).slice(-800) })
let browser

async function check(viewport) {
  const mobile = viewport.width < 768
  const page = await browser.newPage({ viewport, hasTouch: mobile, isMobile: mobile, serviceWorkers: 'block' })
  const errors = []
  const clientQueries = []
  let detailRequests = 0
  let updated = false
  page.setDefaultTimeout(10000)
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', msg => {
    if (/hydration.*mismatch/i.test(msg.text())) errors.push(msg.text())
  })
  await page.route('**/*', route => {
    const { origin, pathname, searchParams } = new URL(route.request().url())
    if (origin !== base) return route.abort()
    if (pathname === '/uploads/demo.png') return route.fulfill({
      contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg" width="1536" height="1024"/>',
    })
    if (pathname.startsWith('/uploads/')) return route.fulfill({ status: 404 })
    if (pathname === '/api/v1/projects/alpha') detailRequests++
    if (updated && pathname === '/api/v1/public-versions') {
      return route.fulfill({ json: { code: 200, data: versions(searchParams, true) } })
    }
    if (pathname === '/api/v1/projects/compare') {
      clientQueries.push(Object.fromEntries(searchParams))
      if (updated && clientQueries.length === 1) {
        return route.fulfill({ status: 400, json: { code: 400, message: '模拟刷新失败' } })
      }
    }
    return route.continue()
  })
  const click = locator => mobile ? locator.tap() : locator.click()
  const texts = selector => page.locator(selector).allInnerTexts()
  const open = async path => {
    const response = await page.goto(base + path, { waitUntil: 'networkidle' })
    assert.equal(response.status(), 200, path)
    await page.locator('main h1').first().waitFor()
    return response
  }
  const checkWidth = async () => {
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), '页面出现横向溢出')
  }
  const checkResults = async swapped => {
    const visible = page.locator(mobile ? '.comparison-groups' : '.comparison-table')
    await visible.waitFor()
    assert.equal(await page.locator(mobile ? '.comparison-table' : '.comparison-groups').isVisible(), false)
    const header = mobile ? '.comparison-groups section:first-child dt' : '.comparison-table thead th:not(:first-child)'
    const values = mobile ? '.comparison-groups section:first-child dd' : '.comparison-table tbody tr:first-child td'
    const names = swapped ? ['乙项', '甲项'] : ['甲项', '乙项']
    await page.locator(header).first().filter({ hasText: names[0] }).waitFor()
    assert.deepEqual(await texts(header), names)
    assert.deepEqual(await texts(values), swapped ? ['200 万元', '100 万元'] : ['100 万元', '200 万元'])
    const contact = new URL(await page.locator('.compare-consult-bar a').getAttribute('href'), base)
    assert.equal(contact.searchParams.get('project'), swapped ? 'beta' : 'alpha')
    assert.equal(contact.searchParams.get('compare'), swapped ? 'alpha' : 'beta')
    await checkWidth()
  }

  // 先查详情首屏，验证 SSR 已等待对比结果。
  const response = await open('/projects/alpha')
  const html = (await response.text()).replace(/<script[\s\S]*?<\/script>/gi, '')
  assert.match(html, /id="compare"[\s\S]*class="compare-table"[\s\S]*100 万元[\s\S]*200 万元/)
  assert(!html.includes('class="compare-loading"'), 'SSR 未等待内嵌对比结果')
  assert(html.includes(caseCard.summary) && html.includes(caseCard.photo_variants.sm.url))
  const caseImage = html.match(/<img[^>]*demo_sm\.webp[^>]*>/)?.[0] || ''
  assert(caseImage.includes('width="400"') && caseImage.includes('height="225"'), 'SSR 应输出实际裁剪尺寸')
  assert(caseImage.includes(caseCard.photo_variants.md.url + ' 800w') && !caseImage.includes('1536w'), '候选图不能混入不同宽高比的原图')
  assert(html.includes('https://www.northstarvisa.com/uploads/cover_thumb.jpg?v=1.2#tip'))
  assert(html.includes(news[1].cover_image), '外链应保留原图地址')
  const expectedQuery = { slugs: 'alpha,beta', fields: fields.join(',') }
  assert(queries.some(q => q.fields === expectedQuery.fields && q.slugs === expectedQuery.slugs))
  assert.deepEqual(clientQueries, [], '接管 SSR 内容时不应重复请求对比接口')
  const table = page.locator('#compare .compare-table')
  const switcher = page.locator('#compare .compare-switcher')
  const active = mobile ? switcher : table
  await active.waitFor()
  await active.scrollIntoViewIfNeeded()
  assert.equal(await (mobile ? table : switcher).isVisible(), false)
  if (mobile) {
    assert.deepEqual(await texts('.cmp-switch-proj'), ['甲项', '乙项'])
    assert.deepEqual(await texts('.cmp-switch-val'), ['100 万元', '200 万元'])
    await page.locator('#project-compare-dimension').selectOption({ index: 1 })
    assert.deepEqual(await texts('.cmp-switch-val'), ['3 个月', '6 个月'])
  } else {
    assert.deepEqual(await texts('#compare .compare-col-header'), ['甲项', '乙项'])
    assert.deepEqual(await texts('#compare .compare-value'), ['100 万元', '200 万元', '3 个月', '6 个月'])
  }
  await checkWidth()
  // 全部卡片共用详情响应，SSR 只渲染第一页，翻页时不重新请求详情。
  assert(html.includes('/pages/fixture-news-6') && !html.includes('/pages/fixture-news-7'))
  const titles = news.map(n => n.title)
  const requestsBeforePaging = detailRequests
  assert.deepEqual(await texts('#news .news-title'), titles.slice(0, 6))
  await click(page.locator('#news .pg-btn').last())
  await page.locator('#news a[href="/pages/fixture-news-8"]').waitFor()
  assert.deepEqual(await texts('#news .news-title'), titles.slice(6))
  assert.equal((await texts('#news .news-date')).length, 2)
  await click(page.locator('#news .pg-btn').first())
  await page.locator('#news a[href="/pages/fixture-news-1"]').waitFor()
  assert.deepEqual(await texts('#news .news-title'), titles.slice(0, 6))
  assert.equal(detailRequests, requestsBeforePaging)
  await open('/projects/beta')
  assert.equal(await page.locator('#news').count(), 0)
  assert.equal(await page.locator('#compare').count(), 0)
  assert(queries.every(q => q.slugs === 'alpha,beta'), '不足两项时不应请求对比数据')

  // 保持页面版本不变，仅改变对比项目的版本，首次刷新失败后手动重试。
  updated = true
  await open('/projects/alpha')
  await click(page.locator('#compare').getByRole('button', { name: '重试' }))
  await active.waitFor()
  assert.deepEqual(clientQueries, [expectedQuery, expectedQuery])
  updated = false
  console.log(viewport.width, '详情首屏、展示阈值、维度、刷新与重试通过')

  await open('/projects')
  const second = page.locator('#compare-choice-beta')
  const third = page.locator('#compare-choice-gamma')
  const link = page.locator('.compare-tray a')
  await click(page.locator('#compare-choice-alpha'))
  await page.locator('.compare-tray .compare-hint').waitFor()
  assert.equal(await link.count(), 0)
  await click(second)
  await link.waitFor()
  assert.equal(await third.isDisabled(), true)
  assert.equal(await link.getAttribute('href'), pair)
  await click(page.getByRole('button', { name: '移除 乙项' }))
  await page.locator('.compare-tray .compare-hint').waitFor()
  assert.equal(await third.isEnabled(), true)
  assert.equal(await page.evaluate(() => document.activeElement?.id), 'compare-choice-beta')
  await click(second)
  await link.waitFor()
  await checkWidth()
  await click(link)
  await page.waitForURL(base + pair)
  await checkResults(false)
  console.log(viewport.width, '列表选择、禁选、移除、恢复焦点与对比跳转通过')

  for (const path of [pair, '/compare/alpha-vs-beta']) {
    await open(path)
    await checkResults(false)
    await click(page.getByRole('button', { name: '交换两个项目' }))
    await page.waitForURL(base + '/compare?a=beta&b=alpha')
    await checkResults(true)
    console.log(viewport.width, path, '项目交换、数据顺序与咨询参数通过')
  }

  // 访问已发布数据后模拟下架，向页面发送聚焦通知触发现有版本检查。
  const withdraw = async () => {
    betaPublished = false
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  }
  // 从对比页站内跳转，核对交换后的主项目和对比方。主项目下架时撤销预填。
  await click(page.locator('.compare-consult-bar a'))
  await page.waitForURL(base + '/contact?project=beta&compare=alpha')
  await page.locator('#contact-project').filter({ hasText: '乙项' }).waitFor()
  assert.match(await page.locator('#message').inputValue(), /乙项.*甲项/)
  await withdraw()
  await page.locator('#contact-project').filter({ hasText: '请选择意向项目' }).waitFor()
  assert.equal(await page.locator('#message').inputValue(), '')
  betaPublished = true
  console.log(viewport.width, '对比页跳转咨询、项目预填与下架刷新通过')
  const gone = page.locator('.error-code').filter({ hasText: '404' })
  await open('/projects/beta')
  await withdraw()
  await gone.waitFor()
  assert.equal(await page.locator('.detail-title').count(), 0)
  betaPublished = true
  await open('/projects')
  betaPublished = false
  await click(page.locator('.projects-grid a[href="/projects/beta"]'))
  await gone.waitFor()
  console.log(viewport.width, '详情下架刷新和站内旧链接 404 通过')

  betaPublished = true
  await open('/cases')
  assert.equal(await page.locator('.case-desc').innerText(), caseCard.summary)
  const fallback = page.locator(`.case-card img[src="${caseCard.photo_url}"]`)
  await fallback.waitFor()
  await fallback.evaluate(img => img.decode())
  assert.deepEqual(await fallback.evaluate(img => [img.srcset, img.sizes, img.getAttribute('width'), img.getAttribute('height')]),
    ['', '', '1536', '1024'], 'WebP 失败时应使用原图及其实际尺寸')
  await open('/case/client')
  await page.locator('.case-detail a[href="/projects/beta"]').first().waitFor()
  await withdraw()
  await gone.waitFor()
  assert.equal(await page.locator('.case-detail').count(), 0)
  console.log(viewport.width, '关联项目下架后当前案例失效')

  betaPublished = true
  await open('/projects/alpha')
  await active.waitFor()
  await withdraw()
  await page.locator('#compare').waitFor({ state: 'detached' })
  await page.locator('.detail-title').filter({ hasText: '甲项' }).waitFor()
  for (const path of [pair, '/compare/alpha-vs-beta']) {
    betaPublished = true
    await open(path)
    await checkResults(false)
    await withdraw()
    await page.locator('.comparison-state--error').waitFor()
    assert.equal(await page.locator('.compare-consult-bar, .comparison-table').count(), 0)
    await page.getByText('乙项', { exact: true }).first().waitFor({ state: 'hidden' })
  }
  console.log(viewport.width, '详情内嵌对比和两个对比地址下架后不再显示旧数据')

  betaPublished = true
  await open('/projects')
  await click(page.locator('#compare-choice-alpha'))
  await click(second)
  await link.waitFor()
  await page.locator('#project-name').fill('乙')
  await click(page.getByRole('button', { name: '查找项目' }))
  await page.locator('.result-count').filter({ hasText: '1 个项目' }).waitFor()
  await withdraw()
  await page.locator('.result-count').filter({ hasText: '0 个项目' }).waitFor()
  await page.locator('.compare-tray .compare-hint').waitFor()
  await page.getByRole('button', { name: '移除 甲项' }).waitFor()
  assert.equal(await second.count(), 0)
  assert.equal(await link.count(), 0)
  betaPublished = true
  console.log(viewport.width, '筛选结果与对比栏按发布状态刷新，其他已选项目保留')

  await open('/projects')
  await page.locator('#project-name').fill('项')
  await click(page.getByRole('button', { name: '查找项目' }))
  await page.locator('.applied-filter').waitFor()
  await click(page.locator('.more-projects button'))
  await page.locator('#compare-choice-eight').waitFor()
  await click(page.locator('.projects-grid a[href="/projects/eight"]'))
  await page.locator('.detail-title').waitFor()
  betaPublished = false
  await page.goBack()
  await page.locator('#compare-choice-eight').waitFor()
  assert.equal(await page.locator('#project-name').inputValue(), '项')
  assert.equal(await page.locator('.projects-grid article').count(), 7)
  assert.equal(await second.count(), 0)
  betaPublished = true
  console.log(viewport.width, '返回列表保留筛选和翻页进度，不还原已下架的卡片')
  assert.deepEqual(errors, [])
  await page.close()
}

try {
  for (let i = 0; i < 100; i++) {
    if (server.exitCode !== null) throw new Error('Nuxt 启动失败，请先在 frontend/ 构建')
    if (await fetch(base + '/robots.txt', { signal: AbortSignal.timeout(2000) }).then(r => r.ok, () => false)) break
    if (i === 99) throw new Error('等待 Nuxt 就绪超时')
    await sleep(100)
  }
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  await check({ width: 1440, height: 960 })
  await check({ width: 390, height: 844 })
} catch (err) {
  console.error(serverErrors)
  throw err
} finally {
  await browser?.close()
  server.kill()
  backend.closeAllConnections()
  backend.close()
}
