// 本机浏览器回归。模拟全部 API，不需要登录凭据、真实模型或业务库。
import assert from 'node:assert/strict'
import { correctionFixture, testCorrectionWorkflow } from './test-policy-corrections-ui.mjs'
import { checkFixture, pathFixture, recordFixture } from './seo-workbench-fixture.mjs'
import { testSeoComparison } from './test-seo-comparison-ui.mjs'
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

/** 每个工作台用例使用相互独立的登录权限、文章和任务。 */
async function open(permissions = perms, width = 1370, articles = pages) {
  const p = await browser.newPage({ viewport: { width, height: 900 }, reducedMotion: 'reduce' })
  p.setDefaultTimeout(20000)
  p.on('pageerror', e => errors.push(e.message))
  await p.addInitScript(() => localStorage.setItem('token', 'fixture'))
  const test = { p, permissions, pages: structuredClone(articles), category: { ...cat }, requests: [], calls: [], delay: 0, status: 200 }
  // 区分工作台查询和预览前的原稿读取，避免浏览器遍历全站。
  test.checkRequests = []
  test.draftRequests = []
  test.editorRequests = []
  test.scopes = []
  test.pageRequests = []
  // 只记录页面和类目编辑器实际发出的更新请求。
  test.writes = []
  const corrections = correctionFixture(test)
  await p.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (pathname === '/old.jpg') return route.fulfill({ status: 204 })
    if (!pathname.startsWith('/api/')) return route.continue()
    const api = pathname.replace('/api/v1/', '')
    test.requests.push(api)
    const ok = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    if (api.startsWith('admin/ai-corrections/')) return corrections(route, api, ok, searchParams)
    if (api === 'admin/seo-workbench/check') {
      test.checkRequests.push(Object.fromEntries(searchParams))
      const scope = req.method() === 'POST' ? req.postDataJSON() : undefined
      if (scope) test.scopes.push(scope)
      if (test.pauseCheck) await test.pauseCheck.promise
      if (test.failCheck || (test.failProgress && searchParams.has('correction'))) return route.fulfill({ status: 500 })
      return ok(checkFixture(test, searchParams, scope?.keys))
    }
    if (api === 'admin/seo-workbench/paths') return ok(pathFixture(test))
    if (api === 'admin/seo-workbench/drafts') {
      const { items } = req.postDataJSON()
      test.draftRequests.push(items)
      return ok(items.map(ref => recordFixture(test, ref)).filter(Boolean))
    }
    if (api === 'admin/seo-workbench/editor') {
      const ref = req.postDataJSON()
      test.editorRequests.push(ref)
      const raw = recordFixture(test, ref, true)
      return raw ? ok(raw) : route.fulfill({ status: 409 })
    }
    if (req.method() === 'GET') {
      if (api === 'site-config') return ok({ site_name: '演示站点' })
      if (/^admin\/ai-writing\/pages\/\d+\/revision$/.test(api)) {
        const page = test.pages.find(row => row.id === Number(api.split('/')[3]))
        return ok({ base_revision: test.revision ?? page.base_revision, updated_at: page.updated_at })
      }
      if (api === 'admin/me/permissions') return ok({ permissions: test.permissions })
      if (api === 'admin/site-config') return ok({
        revision: 1,
        site_name: '演示站点',
        seo_title: '网站标题',
      })
      if (api === 'admin/projects/regions') return ok([])
      if (api === 'admin/project-categories/options') return ok({
        items: [test.category],
        total: 1,
      })
      if (['admin/projects', 'admin/pages', 'admin/project-categories'].includes(api)) {
        const page = Number(searchParams.get('page'))
        const size = Number(searchParams.get('per_page'))
        if (api === 'admin/pages') test.pageRequests.push(page)
        // 在首次列表响应时模拟编辑器超时。
        if (test.arrivalTime && api === 'admin/pages' && p.url() === base + '/admin/pages') {
          await p.clock.setFixedTime(test.arrivalTime)
        }
        const list = api.endsWith('/pages') ? test.pages : api.endsWith('/projects') ? [] : [test.category]
        return ok(list.slice((page - 1) * size, page * size), {
          total: list.length,
          page,
          per_page: size,
        })
      }
    }
    if (req.method() === 'PUT' && /^admin\/pages\/\d+\/seo$/.test(api)) {
      // 只更新两项搜索字段，重读列表时用新版本重算重复项。
      const body = req.postDataJSON()
      if (test.conflict) return route.fulfill({ status: 409 })
      test.writes.push({
        api,
        body,
      })
      Object.assign(test.pages.find(page => page.id === Number(api.split('/')[2])), body, { base_revision: 'new-revision' })
      return ok(null)
    }
    if (req.method() === 'PUT' && /^admin\/(pages|project-categories)\/\d+$/.test(api)) {
      test.writes.push({
        // 原始更新路径，核对目标记录。
        api,
        // 浏览器提交的完整表单，检查手工保存未附带采用凭证。
        body: req.postDataJSON(),
      })
      return ok(test.writes.at(-1).body)
    }
    if (api === 'admin/ai-writing/tasks') {
      const input = req.postDataJSON()
      test.calls.push(input)
      assert.equal(input.mode, 'seo')
      assert.equal(input.budget, 1)
      assert.deepEqual(Object.keys(input.seo).sort(), ['body', 'description', 'title'])
      test.task = {
        task_id: 'task-' + test.calls.length,
        state: 'ready',
        stage: 'seo',
        revision: '1',
        calls: 0,
        budget: input.budget,
        expires_at: new Date(Date.now() + 60000).toISOString(),
      }
      return ok(test.task)
    }
    if (req.method() === 'GET' && api === 'admin/ai-writing/tasks/' + test.task?.task_id) return ok(test.task)
    if (api.endsWith('/cancel')) return ok({ ...test.task, state: 'cancelled' })
    if (api.endsWith('/step')) {
      if (test.delay) await sleep(test.delay)
      const task = { ...test.task, revision: '3', calls: 1, state: 'done', seo: test.seoResult ?? result }
      if (test.needsInput) task.seo = {
        status: test.needsInput,
        basis: [],
        reason: '缺少可用于标题的正文依据',
        warnings: [],
      }
      test.task = task
      if (test.pauseStep) await test.pauseStep.promise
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
  await p.locator('.workbench .audit-row').first().waitFor()
  return test
}

/** 构造三页文章，只在首尾两页之间产生一组标题重复。 */
function articleList() {
  return Array.from({ length: 45 }, (_, index) => ({
    ...pages[1],
    id: index + 1,
    slug: 'case-' + (index + 1),
    title: '文章' + (index + 1),
    meta_title: '题目' + (index === 42 ? 1 : index + 1),
    meta_description: '描述' + (index + 1),
  }))
}

function matches(p, count, page = 1) {
  return p.getByText('共匹配 ' + count + ' 条 · 第 ' + page + ' 页').waitFor()
}

async function option(p, name, label) {
  // 多选可能保持展开，复用已打开的选择框，等待远程筛选结束再收起。
  const select = p.locator('.el-select').filter({ has: p.getByRole('combobox', { name }) })
  await select.locator('.el-select__wrapper:not(.is-disabled)').waitFor()
  if (await select.getByRole('combobox').getAttribute('aria-expanded') !== 'true') {
    await select.click()
  }
  await p.getByRole('option', { name: new RegExp('^' + label) }).click()
  await p.locator('.results .el-tag').getByText(label, { exact: true }).waitFor()
  await select.locator('.el-select__wrapper:not(.is-disabled)').waitFor()
  await p.keyboard.press('Escape')
}

/** 工作台单请求分页，跨页重复关系在筛选前已经确定。 */
async function paging() {
  const t = await open(perms, 1370, articleList())
  const { p, button } = t
  const rows = p.locator('.audit-row')
  await matches(p, 46)
  assert.equal(await rows.count(), 20)
  assert.deepEqual(t.checkRequests.map(q => q.page), ['1'])
  assert.deepEqual(t.requests.filter(path => path !== 'admin/me/permissions').sort(), ['admin/seo-workbench/check'])
  assert.equal(await rows.filter({ hasText: '标题重复' }).count(), 1)
  const comparison = rows.first().locator('details')
  await comparison.locator('summary').click()
  assert.match(await comparison.locator('.source').innerText(), /\/pages\/case-43/)
  await rows.first().locator('.el-checkbox').click()
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('3', { exact: true }).click()
  await matches(p, 46, 3)
  assert.equal(await rows.count(), 6)
  assert.deepEqual(t.checkRequests.map(q => q.page), ['1', '3'])
  assert.deepEqual(t.pageRequests, [])
  await rows.first().locator('.el-checkbox').click()
  await p.getByText('已选 2 / 20').waitFor()
  await button('批量优化 SEO').click()
  await button('确认生成 2 条').waitFor()
  assert.deepEqual(t.pageRequests, [])
  assert.equal(t.calls.length, 0)
  await t.tab('站内检查')
  assert.deepEqual(t.draftRequests.map(batch => batch.map(ref => ref.id)), [[1, 41]])
  await option(p, '页面类型', '项目类目')
  await rows.filter({ hasText: '创业移民' }).waitFor()
  assert.deepEqual(t.pageRequests, [])
  await button('重置').click()
  await matches(p, 46)
  await option(p, 'SEO 检查结果', '标题重复')
  assert.equal(await rows.count(), 2)
  assert.deepEqual(t.pageRequests, [])
  await p.close()
  console.log('工作台全局查重、跨页对照与勾选、跨来源全站检查通过')
}

/** 页面、类目和项目同号时分别预览与定位，跨来源对照不受编号碰撞影响。 */
async function sameID() {
  const t = await open(perms, 1370, articleList())
  const { p, button } = t
  t.category.seo_title = '题目5'
  t.project = {
    id: 5,
    status: 1,
    name: '第五个项目',
    slug: 'project-5',
    overview_text: '项目概览',
    categories: [t.category],
    category_ids: [5],
  }
  const search = p.getByRole('textbox', { name: '站内搜索' })
  await search.fill('#5')
  await search.press('Enter')
  await matches(p, 3)
  const rows = p.locator('.audit-row')
  await rows.first().locator('summary').click()
  assert.match(await rows.first().locator('.source').innerText(), /projects\/category\/start/)
  await p.getByText('选择本页可生成项').click()
  await button('批量优化 SEO').click()
  await button('确认生成 2 条').waitFor()
  assert.deepEqual(t.draftRequests[0].map(item => [item.kind, item.id]), [['page', 5], ['category', 5]])
  await t.tab('站内检查')
  await rows.filter({ hasText: '第五个项目' }).getByRole('button', { name: '回到编辑' }).click()
  const editor = p.getByRole('dialog', { name: '编辑项目' })
  await editor.waitFor()
  assert.equal(t.editorRequests[0].kind, 'project')
  assert.ok((await editor.locator('input').evaluateAll(all => all.map(e => e.value))).includes('第五个项目'))
  await editor.getByText(t.category.name, { exact: true }).first().waitFor()
  await p.close()
  console.log('同号文章、类目与项目的跨来源对照、合并取稿和编辑器关联通过')
}

/** 二十篇只合并预览一次，每轮发送前按版本读当前一条。 */
async function fullBatch() {
  const t = await open(perms, 1370, articleList())
  const { p, button } = t
  await p.getByText('选择本页可生成项').click()
  await button('批量优化 SEO').click()
  await button('确认生成 20 条').waitFor()
  assert.deepEqual(t.draftRequests.map(group => group.length), [20])
  assert.equal(t.calls.length, 0)
  await button('确认生成 20 条').click()
  await button('核对 SEO').nth(19).waitFor()
  assert.equal(t.calls.length, 20)
  assert.equal(t.draftRequests.length, 21)
  for (const [i, [item, ...others]] of t.draftRequests.slice(1).entries()) {
    assert.equal(others.length, 0)
    assert.deepEqual(item, {
      ...t.draftRequests[0][i],
      base_revision: 'base',
    })
  }
  assert.equal(t.checkRequests.length, 1)
  assert.deepEqual(t.pageRequests, [])
  await p.close()
  console.log('20 篇合并预览、逐篇复验与生成通过，后台整页读取为零')
}

/** 复查保留有效页码，保存使末页消失时切回最后一个有效页。 */
async function disappearingPage() {
  const articles = articleList().slice(0, 21)
  articles.push(articles.shift())
  for (const article of articles) article.meta_title = ''
  const t = await open(perms, 1370, articles)
  const { p, button } = t
  await option(p, '页面类型', '页面与新闻')
  await option(p, 'SEO 检查结果', '内容回退')
  await matches(p, 21)
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('2', { exact: true }).click()
  await matches(p, 21, 2)
  await button('全站检查').click()
  await matches(p, 21, 2)
  assert.equal(t.checkRequests.at(-1).refresh, 'true')
  assert.equal(t.checkRequests.at(-1).kind, 'page,news')
  await button('优化 SEO').click()
  await p.getByRole('textbox', { name: 'SEO 标题', exact: true }).fill('补齐末页标题')
  await button('保存并复查').click()
  await button('确定').click()
  await p.getByText(/已保存并复查/).waitFor()
  await button('返回列表').click()
  await matches(p, 20, 1)
  assert.equal(t.checkRequests.at(-2).page, '2')
  assert.equal(t.checkRequests.at(-2).issues, '内容回退')
  assert.equal(t.checkRequests.at(-1).focus_id, '1')
  assert.equal(await p.locator('.audit-row').count(), 20)
  assert.deepEqual(t.pageRequests, [])
  await p.close()
  console.log('手动检查保留筛选和页码，保存复查后末页消失自动返回通过')
}

/** 在后续页应用筛选条件，检查全局查重、页码和返回编辑后恢复条件。 */
async function articleFilter() {
  const articles = articleList()
  const target = articles[42]
  target.id = 96
  target.page_type = 'news'
  articles[20].meta_title = ''
  const t = await open(['pages:read', 'pages:write', 'ai:seo', 'ai:body'], 1370, articles)
  const { p, button } = t
  const rows = p.locator('.audit-row')
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('3', { exact: true }).click()
  await matches(p, 45, 3)
  await option(p, 'SEO 检查结果', '标题重复')
  await option(p, '页面类型', '新闻')
  await rows.first().waitFor()
  assert.equal(t.checkRequests.at(-1).kind, 'news')
  assert.equal(t.checkRequests.at(-1).issues, '标题重复')
  await matches(p, 1)
  assert.match(await rows.locator('.meta').innerText(), /\/pages\/case-43/)
  const search = p.getByRole('textbox', { name: '站内搜索' })
  await search.fill('不存在的文章')
  await search.press('Enter')
  await matches(p, 0)
  assert.equal(await rows.count(), 0)
  await button('重置').click()
  await matches(p, 45)
  await option(p, 'SEO 检查结果', '标题重复')
  await matches(p, 2)
  await option(p, 'SEO 检查结果', '内容回退')
  await matches(p, 3)
  assert.deepEqual(t.checkRequests.at(-1).issues.split(',').sort(), ['内容回退', '标题重复'])
  await search.fill('96')
  await button('搜索').click()
  await matches(p, 1)
  assert.equal(t.checkRequests.at(-1).q, '96')
  // 其他文章置顶后仍按编号取稿，目标记录不在编辑器第一页。
  t.pages.unshift(t.pages.pop())
  t.pages[0].is_pinned = true
  await button('回到编辑').click()
  await p.getByRole('dialog', { name: '编辑页面' }).waitFor()
  assert.deepEqual(t.pageRequests, [1])
  assert.equal(t.editorRequests[0].id, 96)
  assert.ok((await p.locator('.el-drawer input').evaluateAll(all => all.map(e => e.value))).includes(target.title))
  await p.goBack()
  await matches(p, 1)
  assert.equal(await search.inputValue(), '96')
  assert.equal(await rows.count(), 1)
  await Promise.all([p.waitForResponse('**/api/v1/admin/seo-workbench/check?*'), button('全站检查').click()])
  await rows.first().waitFor()
  assert.equal(t.checkRequests.at(-1).refresh, 'true')
  assert.equal(t.calls.length + t.writes.length, 0)
  await p.close()
  console.log('SEO 与类型组合筛选、全局 ID 搜索、清空条件和编辑返回通过')
}

/** 工作台首次只读取 SEO 检查和纠错状态。 */
async function automaticAudit() {
  // 额外加入一篇新闻，核对全站结果中两种操作的数量。
  const extra = {
    ...pages[0],
    id: 9,
    slug: 'a/9',
    title: '测试文章',
  }
  const t = await open(['settings:read', 'pages:read', 'pages:write', 'ai:seo', 'ai:body'], 1370,
    [pages[0], extra, pages[1]])
  const { p, button } = t
  await button('AI 政策纠错').first().waitFor()
  assert.ok(await p.locator('.audit-row input[type=checkbox]').first().isEnabled())
  assert.deepEqual(t.requests.filter(path => path !== 'admin/me/permissions'), ['admin/seo-workbench/check'])
  assert.equal(t.checkRequests[0].correction, 'all')

  // 首次进入已展示所有来源，暂缓检查以验证停止和恢复。
  await matches(p, 4)
  t.pauseCheck = Promise.withResolvers()
  await Promise.all([
    p.waitForRequest('**/api/v1/admin/seo-workbench/check?*'),
    button('全站检查').click(),
  ])
  await p.getByText(/正在检查全站/).waitFor()
  assert.ok(await button('全站检查').isDisabled())
  await button('停止').click()
  t.pauseCheck.resolve()
  await p.getByText(/站内检查已停止/).waitFor()
  t.pages[0].meta_title = '重新检查后显示的新标题'
  await button('全站检查').click()
  await p.locator('.audit-row h3').filter({ hasText: t.pages[0].meta_title }).waitFor()
  assert.equal(await button('AI 政策纠错').count(), 3)
  assert.equal(await button('优化 SEO').count(), 3)
  assert.equal(t.requests.filter(path => path === 'admin/pages').length, 0)

  // 从政策影响清单直达时仅定位所需文章，切回站内检查才读第一页。
  t.requests.length = 0
  t.checkRequests.length = 0
  await p.goto(base + '/admin/seo-workbench?review_page_id=1')
  await button('优化 SEO').waitFor()
  assert.equal(await p.locator('.audit-row').count(), 1)
  assert.deepEqual(t.checkRequests.map(q => q.focus_id), ['1'])
  assert.equal(t.requests.includes('admin/pages'), false)
  await button('重置').click()
  await p.locator('.audit-row').nth(1).waitFor()
  assert.deepEqual(t.checkRequests.map(q => q.focus_id), ['1', undefined])
  assert.equal(t.calls.length + t.writes.length, 0)
  await p.close()
  console.log('工作台自动检查、纠错入口、文章直达、检查进度、停止与手动重试通过')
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
    assert.deepEqual(t.requests.filter(path => path !== 'admin/me/permissions'), ['admin/seo-workbench/check'])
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

// 除两项 SEO 字段外，以打开抽屉时的原稿为准，包括正文、标题、发布状态和底稿版本。
function assertManualPageSave(t, row) {
  assert.equal(t.writes.length, 1)
  assert.equal(t.writes[0].api, 'admin/pages/' + row.id)
  assert.ok(!Object.hasOwn(t.writes[0].body, 'ai_adoption'))
  // 列表中的记录标识和更新时间不在手工更新表单内。
  const { id, updated_at, ...original } = row
  assert.deepEqual(t.writes[0].body, {
    ...original,
    // 手工填入的 SEO 标题。
    meta_title: suggestion.title,
    // 手工填入的 SEO 描述。
    meta_description: suggestion.description,
  })
}

async function workflow() {
  const t = await open()
  const { p, button, tab } = t
  assert.equal(await p.locator('.audit-row').count(), 3)
  assert.equal(await p.locator('.audit-row').filter({ hasText: '标题重复' }).count(), 2)
  // 重复提示只用于对照搜索字段，展开后标明未检查正文并列出关联页面。
  const comparison = p.locator('.audit-row details').first()
  await comparison.locator('summary').click()
  await comparison.getByText(/未比对正文/).waitFor()
  assert.match(await comparison.locator('.source').innerText(), /\/pages\/a\/2/)
  await tab('搜索表现')
  assert.ok(await button('导入 CSV').isDisabled())
  await p.getByText('我有权使用此文件中的搜索数据').click()
  await p.locator('input[type=file]').setInputFiles({ name: 'search.csv', mimeType: 'text/csv',
    buffer: Buffer.from('平台,日期,页面,曝光,点击,查询词\nGoogle,2026-01-01,/pages/a/1,700,3,绝对不允许外发的词\nGoogle,2026-01-02,/pages/a/1,300,7,另一词') })
  await button(/转到站内检查/).click()
  await p.getByText('来自搜索表现').waitFor()
  assert.deepEqual(t.scopes, [{ keys: [{
    kind: 'news',
    id: 1,
  }] }])
  await matches(p, 1)
  assert.equal(await p.locator('.audit-row').count(), 1)
  await p.getByText('选择本页可生成项').click()
  await button('批量优化 SEO').click()
  await button('确认生成 1 条').waitFor()
  assert.equal(t.calls.length, 0)
  await button('确认生成 1 条').click()
  await button('到编辑器核对').waitFor()
  assert.equal(t.calls.length, 1)
  assert.equal(t.calls[0].scene, 'seo-news')
  assert.equal(t.calls[0].mode, 'seo')
  assert.doesNotMatch(JSON.stringify(t.calls.map(({client_request_id, ...rest}) => rest)), /外发的词|另一词|700|<p>|example.org/)
  assert.equal(t.calls[0].seo.body, '申请人可按家庭情况准备材料。')
  await button('到编辑器核对').click()
  await p.getByText(/仅填入 SEO 标题和描述，按手工编辑保存/).waitFor()
  await button('仅采用标题').click()
  await button('撤销填入').waitFor()
  assert.equal(await p.locator('.seo-editor textarea').inputValue(), pages[0].meta_description)
  assert.ok((await p.locator('.el-drawer input').evaluateAll(all => all.map(e => e.value))).includes(suggestion.title))
  await button('撤销填入').click()
  assert.ok((await p.locator('.el-drawer input').evaluateAll(all => all.map(e => e.value))).includes(pages[0].meta_title))
  await p.keyboard.press('Escape')
  await button('返回 SEO 工作台').click()
  await p.getByText('已转交编辑器', { exact: false }).waitFor()
  await button('重新核对').click()
  await button('到编辑器核对').click()
  await button('填入建议').click()
  await button('撤销填入').waitFor()
  assert.equal(t.writes.length, 0)
  assert.equal(t.calls.length, 1)
  await button('保存').click()
  await p.getByText('更新成功').waitFor()
  assertManualPageSave(t, pages[0])
  await button('返回 SEO 工作台').click()
  await p.locator('.entry').getByText('已保存', { exact: true }).waitFor()
  await p.close()
  console.log('工作台诊断、CSV 本地隔离、新闻人工填入、撤销、原稿保存与返回通过')
}

// 普通页在导航交接、手工填入及保存三个节点分别检查时限、权限和材料。
async function pageHandoff() {
  for (const scenario of ['过期', '撤权', '失去页面权限', '原文变化', '正常保存']) {
    // 每轮独立打开工作台，避免复用前一轮的权限和交接状态。
    const t = await open(['pages:read', 'pages:write', 'ai:seo'])
    // 当前浏览器页和按钮定位器。
    const { p, button } = t
    await p.locator('.audit-row').filter({ has: p.locator('.meta').filter({ hasText: '/pages/a/2' }) }).locator('.el-checkbox').click()
    await button('批量优化 SEO').click()
    await button('确认生成 1 条').click()
    await button('到编辑器核对').waitFor()
    assert.equal(t.calls[0].scene, 'seo-page')
    if (scenario === '过期') {
      // 固定出发时点，避免依赖浏览器加载速度。
      const now = Date.now()
      await p.clock.setFixedTime(now)
      // 编辑器核对列表时已经超过 30 秒的一次性交接时限。
      t.arrivalTime = now + 31000
    }
    await button('到编辑器核对').click()
    if (scenario === '过期') {
      await p.getByText(/记录或权限已变化/).waitFor()
      assert.equal(await button('填入建议').count(), 0)
    } else {
      await button('填入建议').click()
      await button('撤销填入').waitFor()
      assert.equal(t.writes.length, 0)
      // 填入后才改变模拟服务端状态，确保保存前会再次复核。
      if (scenario === '撤权') {
        await p.locator('.el-drawer .el-form-item').filter({ hasText: /^标题/ }).locator('input').first().fill('手写未保存标题')
        await p.locator('.seo-editor input').fill('手工修改 SEO 标题')
        t.permissions = ['pages:read', 'pages:write']
      }
      if (scenario === '原文变化') t.pages[1].content = '<p>其他人刚修改了原文。</p>'
      if (scenario === '失去页面权限') t.permissions = ['ai:seo']
      await button('保存').click()
      if (scenario === '撤权') {
        await p.getByText(/权限已变化，工作台建议已停用/).waitFor()
        await p.getByRole('dialog', { name: '编辑页面' }).waitFor()
        assert.equal(await button('填入建议').count(), 0)
        assert.equal(await button('仅优化 SEO').count(), 0)
        await button('保存').click()
        await p.getByText('请先撤除已停用的建议，再按手工稿保存。').waitFor()
        assert.equal(t.writes.length, 0)
        // 转移焦点后关闭抽屉或直接离开页面，都应询问未保存的修改。
        assert.equal(await p.evaluate(() => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))), false)
        await p.keyboard.press('Escape')
        await p.getByText(/确定离开并丢弃本次修改/).waitFor()
        await p.locator('.el-message-box').getByRole('button', { name: '取消' }).click()
        await button('撤除建议，保留手改').click()
        assert.equal(await p.locator('.seo-editor input').inputValue(), '手工修改 SEO 标题')
        assert.equal(await p.locator('.seo-editor textarea').inputValue(), pages[1].meta_description)
        assert.equal(t.writes.length, 0)
        await button('保存').click()
        await p.getByText('更新成功').waitFor()
        assert.equal(t.writes.length, 1)
        assert.equal(t.writes[0].body.title, '手写未保存标题')
        assert.equal(t.writes[0].body.meta_title, '手工修改 SEO 标题')
        assert.equal(t.writes[0].body.meta_description, pages[1].meta_description)
        assert.ok(!Object.hasOwn(t.writes[0].body, 'ai_adoption'))
        // 恢复 AI 权限后返回工作台，不得复用已撤销的旧建议。
        t.permissions = ['pages:read', 'pages:write', 'ai:seo']
        await Promise.all([
          p.waitForResponse(r => r.url().endsWith('/admin/me/permissions')),
          button('返回 SEO 工作台').click(),
        ])
        await p.getByText('选择本页可生成项').waitFor()
        assert.equal(await button('继续当前批次').count(), 0)
        assert.equal(await button('重新核对').count(), 0)
      } else if (scenario === '失去页面权限') {
        await p.getByRole('dialog', { name: '编辑页面' }).waitFor({ state: 'hidden' })
        assert.equal(t.writes.length, 0)
      } else if (scenario === '原文变化') {
        await p.getByText(/原记录或权限无法核实，请返回工作台重新检查后再保存/).waitFor()
      } else {
        await p.getByText('更新成功').waitFor()
        assertManualPageSave(t, pages[1])
      }
    }
    if (scenario === '过期' || scenario === '原文变化') assert.equal(t.writes.length, 0)
    await p.close()
  }
  console.log('普通页交接过期、失权保留手改并阻止静默保存、离开确认、原文变化拒绝保存通过')
}

// 类目成功保存只改两项 SEO 字段，原介绍发生变化时拒绝填入，失去 AI 权限后保留手工内容。
async function categoryHandoff(scenario) {
  const t = await open(['projects:read', 'projects:write', 'ai:seo'])
  const { p, button } = t
  await p.getByText('选择本页可生成项').click()
  await button('批量优化 SEO').click()
  await button('确认生成 1 条').click()
  await button('到编辑器核对').click()
  await p.getByText(/仅填入 SEO 标题和描述，按手工编辑保存/).waitFor()
  await button('填入建议').waitFor()
  assert.equal(t.calls[0].scene, 'seo-category')
  assert.equal(t.calls[0].seo.body, cat.intro)
  if (scenario === '原文变化') t.category.intro = '之后更新的介绍'
  await button('填入建议').click()
  if (scenario === '原文变化') {
    await p.getByText(/原记录或权限无法核实/).waitFor()
    assert.equal(await button('撤销填入').count(), 0)
    assert.equal(t.writes.length, 0)
  } else if (scenario === '撤权') {
    await button('撤销填入').waitFor()
    await p.locator('.seo-editor textarea').fill('人工描述')
    t.permissions = ['projects:read', 'projects:write']
    await button('保存').click()
    await p.getByText(/权限已变化，工作台建议已停用/).waitFor()
    await p.getByRole('dialog', { name: '编辑类目' }).waitFor()
    assert.equal(t.writes.length, 0)
    await button('撤除建议，保留手改').click()
    assert.equal(await p.locator('.seo-editor input').inputValue(), cat.seo_title)
    assert.equal(await p.locator('.seo-editor textarea').inputValue(), '人工描述')
    await button('保存').click()
    await p.getByText('类目已保存').waitFor()
    assert.equal(t.writes.length, 1)
    assert.equal(t.writes[0].body.seo_title, cat.seo_title)
    assert.equal(t.writes[0].body.seo_description, '人工描述')
    assert.equal(t.writes[0].body.intro, cat.intro)
  } else {
    await button('撤销填入').waitFor()
    assert.equal(t.writes.length, 0)
    await button('保存').click()
    await p.getByText('类目已保存').waitFor()
    assert.equal(t.writes.length, 1)
    assert.equal(t.writes[0].api, 'admin/project-categories/' + cat.id)
    // 不把列表记录标识、更新时间和关联项目计数写入类目。
    const { id, updated_at, project_count, ...original } = cat
    assert.deepEqual(t.writes[0].body, {
      ...original,
      // 类目保存使用原有 SEO 标题字段。
      seo_title: suggestion.title,
      // 类目保存使用原有 SEO 描述字段。
      seo_description: suggestion.description,
    })
  }
  await p.close()
  console.log('类目工作台交接、手工字段及保存范围检查通过', scenario)
}

/** 单篇与批量保留完整长段、活动信息和文末限制，过滤非可见内容与联系方式。 */
async function fullBodySeo() {
  // 单段超过旧上限，确保整段不会被跳过。
  const longParagraph = '按季度核对申请材料。'.repeat(420)
  // 预期外发材料保留营销语和末尾条件。
  const lines = ['申请说明', longParagraph, '联系我们了解活动安排。', '仅限本轮收到邀请的家庭。']
  // 将可见段落与隐藏节点、邮箱混排。
  const articles = structuredClone(pages)
  articles[0].content = '<h2>' + lines[0] + '</h2><p>' + longParagraph + '</p><p hidden>内部备注</p>'
    + '<p>' + lines[2] + '</p><p>test@example.org</p><p>' + lines[3] + '</p>'
  // 在同一会话内比较两条生成路径。
  const t = await open(perms, 1370, articles)
  const { p, button } = t
  await button('优化 SEO').first().click()
  // 展开发送内容，不触发模型请求。
  const panel = p.locator('.review-panel')
  await panel.getByText('查看将发送的内容').click()
  assert.ok((await panel.locator('.body-text').textContent()).endsWith(lines.join('\n')))
  assert.equal(t.calls.length, 0)
  await button('生成 SEO 建议').click()
  await button('全部采用').waitFor()
  assert.equal(t.calls[0].seo.body, lines.join('\n'))
  await button('返回列表').click()
  await p.locator('.audit-row .el-checkbox').first().click()
  await button('批量优化 SEO').click()
  await p.locator('.entry').getByText('查看将发送的内容').click()
  assert.ok((await p.locator('.entry .source p').last().textContent()).endsWith(lines.join('\n')))
  assert.equal(t.calls.length, 1)
  await button('确认生成 1 条').click()
  await button('核对 SEO').click()
  await button('全部采用').waitFor()
  assert.equal(t.calls.length, 2)
  assert.deepEqual(t.calls[1].seo, t.calls[0].seo)
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log('单篇和批量使用一致的完整脱敏正文，核对建议不重复生成通过')
}

/** 单篇复核只有原因和引文，必须明确说明如何保存，不能把提示写入搜索字段。 */
async function reviewWithoutSuggestion() {
  const t = await open()
  const { p, button } = t
  await button('优化 SEO').first().click()
  const drawer = p.getByRole('dialog', { name: '优化 SEO 标题与描述' })
  const title = drawer.getByRole('textbox', { name: 'SEO 标题', exact: true })
  const reason = '该组合会丢失适用人群限定，请保留适用人群。'
  t.seoResult = {
    status: 'needs_review', reason, warnings: [], basis: result.basis,
    issues: [{ code: 'verify', quote: '申请人可按家庭情况准备材料。', reason, blocking: true }],
  }
  t.pauseStep = Promise.withResolvers()
  const step = p.waitForRequest(req => req.url().endsWith('/step'))
  await button('生成 SEO 建议').click()
  await step
  const loading = button('生成中…')
  await loading.locator('.is-loading').waitFor()
  assert.ok(await loading.isDisabled())
  assert.ok(await title.isDisabled())
  assert.ok(await button('停止生成').isEnabled())
  assert.equal(t.calls.length, 1)
  t.pauseStep.resolve()
  await drawer.getByRole('status').filter({ hasText: /没有可采用的建议.*手动修改标题或描述/ }).waitFor()
  assert.equal(await drawer.getByText(reason, { exact: true }).count(), 1)
  assert.equal(await button('全部采用').count(), 0)
  assert.equal(await title.inputValue(), pages[0].meta_title)
  assert.ok(await button('保存并复查').isDisabled())
  assert.equal(t.writes.length, 0)
  await title.fill('手工核对后的标题')
  await button('保存并复查').click()
  await button('确定').click()
  await drawer.getByText(/已保存并复查/).waitFor()
  assert.deepEqual(t.writes, [{ api: 'admin/pages/1/seo', body: {
    base_revision: 'base', meta_title: '手工核对后的标题', meta_description: pages[0].meta_description,
  } }])
  await p.close()
  console.log('单篇 SEO 等待提示、复核原因去重、手工修改和保存复查通过')
}

/** 小屏幕展开较长的对照内容时，操作区仍能看到停止、失败和未填入状态。 */
async function singleSeoRetry() {
  const t = await open(perms, 375)
  const { p, button } = t
  await button('优化 SEO').first().click()
  const drawer = p.getByRole('dialog', { name: '优化 SEO 标题与描述' })
  const footer = drawer.locator('.el-drawer__footer')
  t.pauseStep = Promise.withResolvers()
  const step = p.waitForRequest(req => req.url().endsWith('/step'))
  await button('生成 SEO 建议').click()
  await step
  await button('停止生成').click()
  t.pauseStep.resolve()
  await footer.getByText(/已停止生成/).waitFor()
  assert.equal(await button('全部采用').count(), 0)
  t.status = 504
  await button('生成 SEO 建议').click()
  await footer.getByRole('alert').filter({ hasText: /超时/ }).waitFor()
  t.status = 200
  t.seoResult = { status: 'keep', reason: '当前文案已包含申请条件。', basis: [], warnings: [] }
  await button('生成 SEO 建议').click()
  await footer.getByText(/无需保存/).waitFor()
  assert.ok(await button('保存并复查').isDisabled())
  t.seoResult = result
  await button('生成 SEO 建议').click()
  await footer.getByText(/采用只会填入编辑框/).waitFor()
  assert.ok(await button('保存并复查').isDisabled())
  await p.keyboard.press('Tab')
  assert.ok(await button('全部采用').evaluate(el => el === document.activeElement))
  await p.keyboard.press('Enter')
  assert.ok(await button('保存并复查').isEnabled())
  assert.equal(t.calls.length, 4)
  assert.equal(t.writes.length, 0)
  assert.ok(await footer.evaluate(el => el.scrollWidth <= el.clientWidth))
  await p.close()
  console.log('小屏单篇 SEO 停止、失败、重试和显式填入通过')
}

/** 单篇按当前列表继续。跳过暂存手改，保留原文清除手改，继续本身不调用模型。 */
async function singleChoices() {
  const t = await open(['pages:read', 'pages:write', 'ai:seo'], 375)
  const { p, button } = t
  const drawer = p.getByRole('dialog', { name: '优化 SEO 标题与描述' })
  const title = drawer.getByRole('textbox', { name: 'SEO 标题', exact: true })
  const description = drawer.getByRole('textbox', { name: 'SEO 描述', exact: true })
  await button('优化 SEO').first().click()
  t.seoResult = { ...result, basis: [], issues: [{ code: 'reference', reason: '有一条引文已省略。', blocking: false }] }
  await button('生成 SEO 建议').click()
  await drawer.getByText('有一条引文已省略。').waitFor()
  await button('采用标题').click()
  assert.equal(await title.inputValue(), suggestion.title)
  assert.equal(await description.inputValue(), pages[0].meta_description)
  await title.fill('保留这段手改')
  await button('采用描述').click()
  assert.equal(await title.inputValue(), '保留这段手改')
  assert.equal(await description.inputValue(), suggestion.description)
  await button('暂时跳过').click()
  await drawer.getByText(pages[1].title, { exact: true }).waitFor()
  await button('返回列表').click()
  await button('优化 SEO').first().click()
  assert.equal(await title.inputValue(), '保留这段手改')
  await button('保留原文并继续').click()
  await button('取消').click()
  assert.equal(await title.inputValue(), '保留这段手改')
  await button('保留原文并继续').click()
  await button('确定').click()
  await drawer.getByText(pages[1].title, { exact: true }).waitFor()
  await button('保留原文').click()
  await drawer.waitFor({ state: 'hidden' })
  await button('优化 SEO').first().click()
  assert.equal(await title.inputValue(), pages[0].meta_title)
  assert.equal(await description.inputValue(), pages[0].meta_description)
  await button('采用描述').click()
  await button('保存并继续').click()
  await button('确定').click()
  await drawer.getByText(pages[1].title, { exact: true }).waitFor()
  assert.equal(t.calls.length, 1)
  assert.deepEqual(t.writes, [{ api: 'admin/pages/1/seo', body: {
    base_revision: 'base', meta_title: pages[0].meta_title, meta_description: suggestion.description,
  } }])
  await p.close()
  console.log('单篇分字段采用、保留手改、跳过、放弃确认及保存后继续通过')
}

/** 纠错保存后只恢复未保存的字段，旧建议不可再采用，保存时绑定最新底稿。 */
async function recoverSeoEdits() {
  const t = await open(['pages:read', 'pages:write', 'ai:seo', 'ai:body'])
  const { p, button } = t
  const title = p.getByRole('textbox', { name: 'SEO 标题', exact: true })
  const description = p.getByRole('textbox', { name: 'SEO 描述', exact: true })
  const edit = () => button('优化 SEO').first().click()
  await edit()
  await button('生成 SEO 建议').click()
  await button('采用标题').click()
  await title.fill('暂存的手写标题')
  await button('返回列表').click()
  await button('AI 政策纠错').first().click()
  await button('开始核查').click()
  await button('选用').nth(1).click()
  await button('保存已选（1）').click()
  await button('保存并更新官网').click()
  const panel = p.getByRole('dialog', { name: 'AI 政策纠错', exact: true })
  await panel.getByText('已保存 1 处修改。已更新官网。').waitFor()
  await p.locator('.audit-row').first().getByText('待处理 · 已采纳 1/2', { exact: true }).waitFor()
  await panel.getByRole('button', { name: '关闭', exact: true }).click()
  await edit()
  await button('恢复上次修改').waitFor()
  await p.keyboard.press('Escape')
  await button('恢复上次修改').waitFor({ state: 'hidden' })
  assert.equal(await title.count(), 0)
  Object.assign(t.pages[0], { meta_description: '另一位编辑的新描述', base_revision: 'updated' })
  await button('全站检查').click()
  await edit()
  await button('恢复上次修改').click()
  assert.equal(await title.inputValue(), '暂存的手写标题')
  assert.equal(await description.inputValue(), '另一位编辑的新描述')
  assert.equal(await button('采用标题').count(), 0)
  assert.equal(t.writes.length, 0)
  await button('保存并复查').click()
  await button('确定').click()
  await p.getByText(/已保存并复查/).waitFor()
  assert.deepEqual(t.writes[0].body, {
    base_revision: 'updated', meta_title: '暂存的手写标题', meta_description: '另一位编辑的新描述',
  })
  await button('返回列表').click()
  await edit()
  await description.fill('')
  await button('返回列表').click()
  t.pages[0].base_revision = 'third'
  await button('全站检查').click()
  await edit()
  await button('恢复上次修改').click()
  assert.equal(await description.inputValue(), '')
  await button('返回列表').click()
  t.pages[0].base_revision = 'fourth'
  await button('全站检查').click()
  await edit()
  await button('使用最新原文').click()
  assert.equal(await description.inputValue(), '另一位编辑的新描述')
  assert.equal(t.calls.length, 1)
  assert.equal(t.writes.length, 1)
  await p.close()
  console.log('纠错保存后手改恢复、关闭保稿、旧建议失效、主动清空与使用最新原文通过')
}

async function regenerateWithUrl() {
  const original = '准备申请材料。详情 https://example.org/guide'
  const t = await open(perms, 1370, [{ ...pages[0], meta_description: original }])
  const { p, button } = t
  t.seoResult = {
    ...result, suggestion: { ...suggestion, description: '准备申请材料。详情' },
    apply: { ...result.apply, description: { allowed: false, reason: '该字段没有变化。' } },
  }
  await p.locator('.audit-row .el-checkbox').first().click()
  await button('批量优化 SEO').click()
  await button('确认生成 1 条').click()
  await button('核对 SEO').click()
  t.seoResult.suggestion.title = '新标题再生成'
  await button('生成 SEO 建议').click()
  await p.locator('.review-panel').getByText('新标题再生成', { exact: true }).waitFor()
  await button('返回列表').click()
  assert.equal(t.calls[1].seo.description, '准备申请材料。详情')
  await button('到编辑器核对').click()
  await button('填入建议').click()
  await button('撤销填入').waitFor()
  assert.equal(await p.locator('.seo-editor textarea').inputValue(), original)
  await button('保存').click()
  await p.getByText('更新成功').waitFor()
  assert.equal(t.writes[0].body.meta_description, original)
  assert.equal(t.writes[0].body.meta_title, '新标题再生成')
  await p.close()
  console.log('批量重新生成并转交编辑器后保留未修改的原始网址通过')
}

/** 混合批次在失败时停留，完成时跳过已处理项，类目单项交接保留空字段。 */
async function batchChoices() {
  const t = await open()
  const { p, button } = t
  await p.getByText('选择本页可生成项').click()
  await button('批量优化 SEO').click()
  await button('确认生成 3 条').click()
  const progress = (n, saved, kept) => p.locator('.batch-progress')
    .filter({ hasText: '待处理 ' + n + ' 条 · 已保存 ' + saved + ' 条 · 已保留原文 ' + kept + ' 条' })
  const drawer = p.getByRole('dialog', { name: '优化 SEO 标题与描述' })
  const entries = p.locator('.entry')
  await progress(3, 0, 0).waitFor()
  await entries.first().getByRole('button', { name: '保留原文', exact: true }).click()
  await progress(2, 0, 1).waitFor()
  assert.equal(t.writes.length, 0)
  await entries.first().getByRole('button', { name: '撤销保留' }).click()
  await progress(3, 0, 0).waitFor()
  await button('处理下一篇').click()
  await button('保留原文并继续').click()
  await drawer.getByText(pages[1].title, { exact: true }).waitFor()
  await button('返回列表').click()
  await progress(2, 0, 1).waitFor()
  await entries.first().getByRole('button', { name: '撤销保留' }).click()
  await progress(3, 0, 0).waitFor()
  await button('处理下一篇').click()
  await button('保留原文并继续').click()
  await drawer.getByText(pages[1].title, { exact: true }).waitFor()
  await button('采用标题').click()
  t.pages[1].base_revision = 'other-version'
  await button('保存并继续').click()
  await button('确定').click()
  await drawer.getByText(/原稿已变更或不可用/).waitFor()
  assert.equal(t.writes.length, 0)
  t.pages[1].base_revision = pages[1].base_revision
  t.conflict = true
  await button('保存并继续').click()
  await button('确定').click()
  await drawer.getByText(/页面已被修改/).waitFor()
  assert.equal(t.writes.length, 0)
  assert.equal(await drawer.getByRole('textbox', { name: 'SEO 标题', exact: true }).inputValue(), suggestion.title)
  t.conflict = false
  await button('保存并继续').click()
  await button('确定').click()
  await drawer.getByText(cat.name, { exact: true }).waitFor()
  assert.deepEqual(t.writes, [{ api: 'admin/pages/2/seo', body: {
    base_revision: 'base', meta_title: suggestion.title, meta_description: pages[1].meta_description,
  } }])
  await button('采用描述').click()
  await button('到类目编辑器核对').click()
  await button('填入建议').click()
  await button('撤销填入').waitFor()
  await button('保存').click()
  await p.getByText('类目已保存').waitFor()
  assert.equal(t.writes.length, 2)
  assert.equal(t.writes[1].body.seo_title, '')
  assert.equal(t.writes[1].body.seo_description, suggestion.description)
  await button('返回 SEO 工作台').click()
  await progress(0, 2, 1).waitFor()
  assert.equal(await button('处理下一篇').count(), 0)
  assert.equal(t.calls.length, 3)
  await p.close()
  console.log('混合批次保留及撤销、冲突保稿、保存继续、类目单字段交接及完成统计通过')
}

/** 标题格式异常不牵连描述。保存成功但复查失败时不能跳走或再次提交。 */
async function partialAdoption() {
  const articles = structuredClone(pages)
  articles[0].meta_title += ' | {site_name}'
  const t = await open(perms, 1370, articles)
  const { p, button } = t
  const blocked = { allowed: false, reason: '请保留站点名称占位符。' }
  t.seoResult = { ...result, apply: { title: blocked, description: allowed, both: blocked } }
  await button('优化 SEO').first().click()
  await button('生成 SEO 建议').click()
  await button('采用描述').waitFor()
  assert.ok(await button('采用标题').isDisabled())
  assert.ok(await button('全部采用').isDisabled())
  await button('采用描述').click()
  t.failCheck = true
  await button('保存并继续').click()
  await button('确定').click()
  const drawer = p.getByRole('dialog', { name: '优化 SEO 标题与描述' })
  await drawer.getByText(/已保存，尚未取得最新检查结果/).waitFor()
  assert.equal(await button('保存并继续').count(), 0)
  assert.equal(t.writes.length, 1)
  assert.equal(t.writes[0].body.meta_title, articles[0].meta_title)
  assert.equal(t.writes[0].body.meta_description, suggestion.description)
  await p.close()
  console.log('标题模板限制、仅采用描述和保存后复查失败停留通过')
}

/** 批量结果缺少依据可手工修正，重新生成和保存须维持原文及版本约束。 */
async function editSEO() {
  const t = await open()
  const { p, button } = t
  await option(p, 'SEO 检查结果', '标题重复')
  await matches(p, 2)
  assert.equal(await p.locator('.audit-row').count(), 2)
  await p.locator('.audit-row .el-checkbox').first().click()
  await button('批量优化 SEO').click()
  t.needsInput = 'needs_review'
  await button('确认生成 1 条').click()
  await button('核对 SEO').click()
  await p.locator('.review-panel').getByText('缺少可用于标题的正文依据').waitFor()
  // 验证关闭重开后及版本冲突时手改与建议均未丢失。
  const title = p.getByRole('textbox', { name: 'SEO 标题', exact: true })
  await title.fill('青岚手写标题')
  await button('返回列表').click()
  await button('核对 SEO').click()
  assert.equal(await title.inputValue(), '青岚手写标题')
  assert.equal(t.calls.length, 1)
  t.needsInput = ''
  await button('生成 SEO 建议').click()
  await button('全部采用').click()
  assert.equal(t.calls[1].seo.title, '青岚手写标题')
  assert.equal(t.calls[1].seo.body, '申请人可按家庭情况准备材料。')
  assert.ok(!t.requests.some(path => path.startsWith('admin/ai-policies')))
  assert.equal(t.writes.length, 0)
  t.conflict = true
  await button('保存并复查').click()
  await button('确定').click()
  await p.getByRole('dialog', { name: '优化 SEO 标题与描述' }).getByText(/页面已被修改/).waitFor()
  assert.equal(await title.inputValue(), suggestion.title)
  t.conflict = false
  await button('保存并复查').click()
  await button('确定').click()
  await p.getByText(/已保存并复查/).waitFor()
  assert.deepEqual(t.writes[0].body, {
    base_revision: 'base',
    meta_title: suggestion.title,
    meta_description: suggestion.description,
  })
  assert.equal(t.pages[0].content, pages[0].content)
  await button('返回列表').click()
  await t.tab('站内检查')
  assert.equal(await p.locator('.audit-row').count(), 0)
  await p.close()
  console.log('批量建议、手动修改、单篇重新生成、冲突保稿和保存复查通过')
}

/** 清空批次只撤下本批建议，保留手写稿和忽略后另行生成的单篇结果。 */
async function clearSeoBatch() {
  const t = await open(['pages:read', 'pages:write', 'ai:seo'])
  const { p, button } = t
  await p.getByText('选择本页可生成项').click()
  await button('批量优化 SEO').click()
  await button('确认生成 2 条').click()
  await button('核对 SEO').nth(1).waitFor()
  await button('核对 SEO').first().click()
  await button('全部采用').waitFor()
  const title = p.getByRole('textbox', { name: 'SEO 标题', exact: true })
  const description = p.getByRole('textbox', { name: 'SEO 描述', exact: true })
  await title.fill('手写标题')
  await description.fill('手写描述')
  await button('返回列表').click()

  // 从批次列表保留原文也先确认放弃手改。取消后不影响后续忽略和恢复。
  await button('保留原文').first().click()
  await button('取消').click()
  // 第一篇忽略后撤销，仍应能查看原建议。第二篇忽略后在站内检查中单独生成。
  await button('忽略此条').first().click()
  await button('撤销忽略').click()
  await button('核对 SEO').first().click()
  await button('全部采用').waitFor()
  await button('返回列表').click()
  await button('忽略此条').nth(1).click()
  await t.tab('站内检查')
  await button('优化 SEO').nth(1).click()
  await button('生成 SEO 建议').click()
  await button('全部采用').waitFor()
  await button('返回列表').click()
  await button('继续当前批次').click()
  await button('清空批次').click()
  await p.locator('.el-message-box .el-button--primary').click()

  await button('优化 SEO').first().click()
  assert.equal(await title.inputValue(), '手写标题')
  assert.equal(await description.inputValue(), '手写描述')
  assert.equal(await button('全部采用').count(), 0)
  await button('返回列表').click()
  await button('优化 SEO').nth(1).click()
  await button('全部采用').waitFor()
  assert.equal(t.calls.length, 3)
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log('清空批次移除本批建议、保留手写稿及独立单篇建议通过')
}

/** 按浏览器实际渲染颜色校验文字，避免按钮存在且可点击、文字却与背景同色。 */
async function checkButtonContrast(button) {
  await button.waitFor()
  const ratio = await button.evaluate(async element => {
    // 读布局后等待悬停等颜色过渡结束，透明链接取最近的非透明底色。
    const style = getComputedStyle(element)
    await Promise.allSettled(element.getAnimations({ subtree: true }).map(animation => animation.finished))
    let background = style.backgroundColor
    for (let parent = element.parentElement; parent && background === 'rgba(0, 0, 0, 0)'; parent = parent.parentElement) {
      background = getComputedStyle(parent).backgroundColor
    }
    /** 将浏览器返回的 sRGB 色值转换为相对亮度。 */
    function luminance(color) {
      const [r, g, b] = color.match(/\d+/g).map(channel => {
        const v = Number(channel) / 255
        return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
      })
      return r * 0.2126 + g * 0.7152 + b * 0.0722
    }
    const text = luminance(getComputedStyle(element.querySelector('span') || element).color)
    const base = luminance(background)
    return (Math.max(text, base) + 0.05) / (Math.min(text, base) + 0.05)
  })
  assert.ok(ratio >= 4.5, (await button.innerText()) + ' 文字对比度不足，实际为 ' + ratio.toFixed(2))
}

/** 无法自动建议的结果仍允许直接修改搜索文案，检查操作对比度和键盘返回。 */
async function batchReviewEntry() {
  const t = await open([...perms, 'ai:body'])
  const { p, button } = t
  await p.locator('.audit-row .el-checkbox').first().click()
  // 入口在普通与悬停状态均需可读。
  const preview = button('批量优化 SEO')
  await checkButtonContrast(preview)
  await preview.hover()
  await checkButtonContrast(preview)
  await button('优化 SEO').first().hover()
  await checkButtonContrast(button('优化 SEO').first())
  await preview.click()
  t.needsInput = 'needs_input'
  await button('确认生成 1 条').click()
  await checkButtonContrast(button('核对 SEO'))
  await button('核对 SEO').click()
  await p.locator('.review-panel').getByText('缺少可用于标题的正文依据').waitFor()
  await p.getByRole('status').filter({ hasText: /没有可采用的建议.*手动修改/ }).waitFor()
  await p.keyboard.press('Escape')
  await p.locator('.review-panel').waitFor({ state: 'detached' })
  assert.equal(t.calls.length, 1)
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log('批量 SEO 缺少依据提示、按钮对比度和键盘返回通过')
}

async function guards() {
  const read = await open(['pages:read'], 375)
  assert.equal(await read.p.locator('.audit-row').count(), 2)
  assert.ok(!read.requests.some(r => r.includes('projects') || r.includes('categories')))
  assert.equal(await read.button('回到编辑').count(), 0)
  assert.equal(await read.button('批量优化 SEO').count(), 0)
  assert.ok(await read.p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
  await read.p.close()
  const t = await open()
  const { p, button } = t
  await p.getByText('选择本页可生成项').click()
  await button('批量优化 SEO').click()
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
  await recoverSeoEdits()
  await regenerateWithUrl()
  await paging()
  await articleFilter()
  await sameID()
  await fullBatch()
  await disappearingPage()
  await testCorrectionWorkflow(open, articleList())
  await batchReviewEntry()
  await fullBodySeo()
  await reviewWithoutSuggestion()
  await singleSeoRetry()
  await singleChoices()
  await batchChoices()
  await partialAdoption()
  await editSEO()
  await clearSeoBatch()
  await homePermissions()
  await automaticAudit()
  await workflow()
  await pageHandoff()
  await categoryHandoff('原文变化')
  await categoryHandoff('撤权')
  await categoryHandoff('正常保存')
  await testSeoComparison(open, articleList())
  await guards()
  assert.deepEqual(errors, [])
} catch (err) {
  console.error(errors)
  throw err
} finally {
  await browser?.close()
  server.kill()
}
