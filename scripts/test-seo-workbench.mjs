// 本机浏览器回归。模拟全部 API，不需要登录凭据、真实模型或业务库。
import assert from 'node:assert/strict'
import { testWritingOpportunities } from './test-seo-writing-opportunities-ui.mjs'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createRequire } from 'node:module'
import { createServer } from 'node:net'
import { setTimeout as sleep } from 'node:timers/promises'

const { chromium } = createRequire(new URL('../frontend/package.json', import.meta.url))('playwright-core')
const host = '127.0.0.1'
const listener = createServer().listen(0, host)
await once(listener, 'listening')
const { port } = listener.address()
await new Promise(resolve => listener.close(resolve))
const base = 'http://' + host + ':' + port
const server = spawn(process.execPath, ['.output/server/index.mjs'], {
  cwd: new URL('../frontend/', import.meta.url), windowsHide: true, stdio: 'inherit',
  env: { ...process.env, NITRO_HOST: host, NITRO_PORT: String(port), BACKEND_URL: 'http://127.0.0.1:1' },
})
let browser
const errors = []
const pages = [1, 2].map(id => ({
  id, status: 'published', updated_at: '2026-10-12', slug: 'a/' + id, base_revision: 'base',
  page_type: id === 1 ? 'news' : 'default', title: '青岚材料' + id, tags: [],
  content: '<p>申请人可按家庭情况准备材料。</p>', meta_title: '青岚申请说明', meta_description: '准备申请材料。',
  cover_image: '', template: 'default', is_pinned: false, sort_order: 0,
}))
const cat = { id: 5, name: '创业移民', slug: 'start', status: 'published', updated_at: '2026-10-12',
  intro: '说明创业要求。', seo_title: '', seo_description: '', guide_questions: [], project_count: 1 }
const allowed = { allowed: true, reason: '' }
const suggestion = { title: '青岚申请材料有哪些？', description: '按家庭情况准备青岚申请材料，了解申请条件。' }
const result = { request_id: 'mock', status: 'suggested', reason: '聚焦准备材料。', warnings: [],
  basis: [{ source: 'subject', quote: '青岚' }], suggestion, apply: { both: allowed, title: allowed, description: allowed } }
const perms = ['pages:read', 'pages:write', 'projects:read', 'projects:write', 'ai:seo']

async function open(permissions = perms, width = 1370) {
  const p = await browser.newPage({ viewport: { width, height: 900 }, reducedMotion: 'reduce' })
  p.setDefaultTimeout(20000)
  p.on('pageerror', e => errors.push(e.message))
  await p.addInitScript(() => localStorage.setItem('token', 'fixture'))
  const test = { p, permissions, pages: structuredClone(pages), category: { ...cat }, requests: [], calls: [], delay: 0, status: 200 }
  await p.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const api = pathname.replace('/api/v1/', '')
    test.requests.push(api)
    const ok = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    if (req.method() === 'GET') {
      if (api === 'admin/ai-writing/reviews') return ok({ items: [{ page_id: 1, title: pages[0].title, status: 'revise', reason: '依据已变化', suggestion: '按新公告更新文章中的材料清单' }], total: 1 })
      if (/^admin\/ai-writing\/pages\/\d+\/revision$/.test(api)) return ok({ base_revision: test.revision ?? 'base', updated_at: pages[0].updated_at })
      if (api === 'admin/me/permissions') return ok({ permissions: test.permissions })
      if (api === 'site-config') return ok({ site_name: '演示站点', seo_description: '站点描述', canonical_base: 'https://example.org' })
      if (api === 'admin/site-config') return ok({
        revision: 1,
        site_name: '演示站点',
        seo_title: '网站标题',
      })
      if (api === 'project-categories') return ok([{ id: 5, slug: 'start', project_count: 1 }])
      if (api === 'admin/projects/regions') return ok([])
      if (['admin/projects', 'admin/pages', 'admin/project-categories'].includes(api)) {
        const list = api.endsWith('/pages') ? test.pages : api.endsWith('/projects') ? [] : [test.category]
        return ok(list, { total: list.length, page: 1, per_page: Number(searchParams.get('per_page') || 20) })
      }
    }
    if (api === 'admin/ai-writing/tasks') {
      const input = req.postDataJSON()
      test.calls.push(input)
      test.task = { task_id: 'task-' + test.calls.length, state: 'ready', stage: input.mode === 'seo' ? 'seo' : 'plan', revision: '1',
        calls: 0, part: 1, budget: input.budget, expires_at: new Date(Date.now() + 60000).toISOString(), body_approved: false }
      return ok(test.task)
    }
    if (api.endsWith('/cancel')) return ok({ ...test.task, state: 'cancelled' })
    if (api.endsWith('/step')) {
      if (test.delay) await sleep(test.delay)
      const input = test.calls.at(-1)
      const task = { ...test.task, revision: '3', calls: 1, state: 'done', seo: result }
      if (input.mode === 'optimize') Object.assign(task, {
        article_title: '材料整理与准备', calls: 4, body_approved: true,
        blocks: input.blocks.map(b => ({ ...b, text: '按家庭情况整理材料。' })),
        coverage: { status: 'no_policy', total: 2, assessed: 2 },
      })
      return route.fulfill({ status: test.status, json: { code: test.status, data: task } }).catch(() => {})
    }
    errors.push(req.method() + ' ' + api)
    return route.abort()
  })
  await p.goto(base + '/admin/seo-workbench')
  test.button = name => p.getByRole('button', { name, exact: typeof name === 'string' })
  test.tab = name => p.getByRole('tab', { name }).click()
  if (!permissions.some(code => ['pages:read', 'projects:read', 'settings:read'].includes(code))) {
    await p.getByText('没有可查看的内容').waitFor()
    return test
  }
  await test.button('开始检查').click()
  await p.locator('.workbench .audit-row').first().waitFor()
  return test
}

// 首页只沿用基础读取权限。交接给网站编辑器时再检查 SEO 读写。
async function homePermissions() {
  for (const permissions of [[], ['seo:read', 'seo:write'], ['notification:read'], ['integration:read'], ['canonical:read']]) {
    const t = await open(permissions)
    assert.equal(await t.p.locator('a[href="/admin/seo-workbench"]').count(), 0)
    assert.ok(t.requests.every(path => path === 'admin/me/permissions'))
    await t.p.close()
  }
  for (const extra of [[], ['settings:write'], ['seo:read'], ['seo:write'], ['seo:read', 'seo:write']]) {
    const t = await open(['settings:read', ...extra])
    assert.equal(await t.p.locator('.audit-row').count(), 1)
    assert.deepEqual(t.requests.filter(path => path !== 'admin/me/permissions'), ['site-config'])
    const edit = t.button('回到编辑')
    if (extra.length === 2) {
      await edit.click()
      await t.p.getByPlaceholder('{site_name} - 业务描述').waitFor()
      assert.ok(await t.p.getByPlaceholder('北极星移民').isDisabled())
      assert.ok(await t.p.getByPlaceholder('{site_name} - 业务描述').isEnabled())
      assert.equal(t.requests.at(-1), 'admin/site-config')
    } else assert.equal(await edit.count(), 0)
    await t.p.close()
  }
  console.log('工作台首页可见范围、SEO 读写和网站编辑定位通过')
}

async function workflow() {
  const t = await open()
  const { p, button, tab } = t
  assert.equal(await p.locator('.audit-row').count(), 3)
  assert.equal(await p.locator('.audit-row').filter({ hasText: '标题重复' }).count(), 2)
  await tab('搜索表现')
  assert.ok(await button('导入 CSV').isDisabled())
  await p.getByText('我有权使用此文件中的搜索数据').click()
  await p.locator('input[type=file]').setInputFiles({ name: 'search.csv', mimeType: 'text/csv',
    buffer: Buffer.from('平台,日期,页面,曝光,点击,查询词\nGoogle,2026-01-01,/pages/a/1,700,3,绝对不允许外发的词\nGoogle,2026-01-02,/pages/a/1,300,7,另一词') })
  await button(/转到站内检查/).click()
  await p.getByText('来自搜索表现').waitFor()
  assert.equal(await p.locator('.audit-row').count(), 1)
  await p.getByText('选择本页可生成项').click()
  await button('预览发送材料').click()
  await button('确认生成 1 条').waitFor()
  assert.equal(t.calls.length, 0)
  await button('确认生成 1 条').click()
  await button('到编辑器核对').waitFor()
  assert.equal(t.calls.length, 1)
  assert.equal(t.calls[0].scene, 'seo-news')
  assert.equal(t.calls[0].mode, 'seo')
  assert.doesNotMatch(JSON.stringify(t.calls.map(({client_request_id, ...rest}) => rest)), /外发的词|另一词|700|<p>|example.org/)
  await button('到编辑器核对').click()
  await button('填入建议').click()
  await button('撤销填入').waitFor()
  assert.ok((await p.locator('.el-drawer input').evaluateAll(all => all.map(e => e.value))).includes(suggestion.title))
  await button('撤销填入').click()
  assert.ok((await p.locator('.el-drawer input').evaluateAll(all => all.map(e => e.value))).includes(pages[0].meta_title))
  await p.keyboard.press('Escape')
  await button('返回 SEO 工作台').click()
  await p.getByText('已转交编辑器', { exact: false }).waitFor()
  await p.close()
  console.log('工作台诊断、CSV 本地隔离、生成、人工填入、撤销与返回通过')
}

async function categoryHandoff() {
  const t = await open(['projects:read', 'projects:write', 'ai:seo'])
  const { p, button } = t
  await p.getByText('选择本页可生成项').click()
  await button('预览发送材料').click()
  await button('确认生成 1 条').click()
  await button('到编辑器核对').click()
  await button('填入建议').waitFor()
  assert.equal(t.calls[0].scene, 'seo-category')
  assert.deepEqual(Object.keys(t.calls[0].seo).sort(), ['description', 'excerpt', 'partial', 'title'])
  t.category.intro = '之后更新的介绍'
  await button('填入建议').click()
  await p.getByText(/原记录或权限无法核实/).waitFor()
  assert.equal(await button('撤销填入').count(), 0)
  await p.close()
  console.log('类目仅发送允许字段，重新核对后拒绝填入过期建议通过')
}

async function writingBatch() {
  const t = await open([...perms, 'ai:body'])
  const {p, tab, button} = t
  await tab('待复查文章')
  await p.getByText('依据已变化').waitFor()
  await p.getByText('按新公告更新文章中的材料清单').waitFor()
  await p.locator('.reviews article .el-checkbox').first().click()
  await button('预览全文优化（1）').click()
  await button('确认生成 1 条').waitFor()
  assert.equal(t.calls.length, 0)
  assert.equal(await p.getByRole('spinbutton').inputValue(), '6')
  await button('确认生成 1 条').click()
  await p.getByText('正文通过审核').waitFor()
  assert.equal(t.calls[0].mode, 'optimize')
  assert.equal(t.calls[0].base_revision, 'base')
  assert.equal(t.calls[0].blocks[0].text, '申请人可按家庭情况准备材料。')
  await button('到编辑器核对').click()
  await button('采用整稿').waitFor()
  assert.ok(!t.requests.some(r => r.includes('suggestions')))
  await p.close()
  console.log('待复查清单、预算、全文任务和候选稿交接通过')
}

async function staleRevision() {
  const t = await open([...perms, 'ai:body'])
  const { p, tab, button } = t
  await tab('待复查文章')
  await p.locator('.reviews article .el-checkbox').first().click()
  t.revision = 'newer'
  await button('预览全文优化（1）').click()
  await p.getByText(/页面已变化，请重新检查/).waitFor()
  assert.equal(t.calls.length, 0)
  await p.close()
  console.log('工作台拒绝将新版凭据与旧稿混用通过')
}

async function guards() {
  const read = await open(['pages:read'], 375)
  assert.equal(await read.p.locator('.audit-row').count(), 2)
  assert.ok(!read.requests.some(r => r.includes('projects') || r.includes('categories')))
  assert.equal(await read.button('回到编辑').count(), 0)
  assert.equal(await read.button('预览发送材料').count(), 0)
  assert.ok(await read.p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
  await read.p.close()
  const t = await open()
  const { p, button } = t
  await p.getByText('选择本页可生成项').click()
  await button('预览发送材料').click()
  await button('确认生成 3 条').waitFor()
  await p.getByRole('spinbutton').fill('1')
  await p.getByRole('spinbutton').blur()
  t.pages[0].content = '新版正文'
  await button('确认生成 1 条').click()
  await p.getByText('无法核对当前记录', { exact: false }).waitFor()
  assert.equal(t.calls.length, 0)
  t.delay = 1500
  await button('确认生成 1 条').click()
  for (let i = 0; i < 100 && !t.calls.length; i++) await sleep(25)
  await button('停止本轮').click()
  await sleep(1700)
  assert.equal(t.calls.length, 1)
  assert.equal(await button('到编辑器核对').count(), 0)
  t.permissions = ['pages:read']
  await button('确认生成 1 条').click()
  await p.getByText('权限或会话变化', { exact: false }).waitFor()
  assert.equal(t.calls.length, 1)
  await p.close()
  console.log('工作台移动端只读、材料变化、预算、停止及撤权保护通过')
}

try {
  for (let i = 0; i < 100; i++) {
    if (await fetch(base + '/admin/seo-workbench').then(r => r.ok, () => false)) break
    await sleep(100)
  }
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  await homePermissions()
  await workflow()
  await categoryHandoff()
  await writingBatch()
  await staleRevision()
  await testWritingOpportunities(open)
  await guards()
  assert.deepEqual(errors, [])
} catch (err) {
  console.error(errors)
  throw err
} finally {
  await browser?.close()
  server.kill()
}
