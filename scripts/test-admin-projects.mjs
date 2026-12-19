#!/usr/bin/env node
/**
 * 在 frontend/ 先运行 npm ci 和 npm run build，再从仓库根目录运行
 * node scripts/test-admin-projects.mjs。默认使用系统 Chrome，可用 CHROME_PATH 指定浏览器。
 * 只运行本机 Nitro 构建，所有业务接口均为浏览器内模拟。
 */
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createRequire } from 'node:module'
import { createServer } from 'node:net'
import { setTimeout as sleep } from 'node:timers/promises'

const { chromium } = createRequire(new URL('../frontend/package.json', import.meta.url))('playwright-core')
const host = '127.0.0.1'
const reservation = createServer().listen(0, host)
await once(reservation, 'listening')
const { port } = reservation.address()
await new Promise(resolve => reservation.close(resolve))
const base = `http://${host}:${port}`
const path = '/admin/projects'
const server = spawn(process.execPath, ['.output/server/index.mjs'], {
  cwd: new URL('../frontend/', import.meta.url),
  windowsHide: true,
  stdio: 'inherit',
  env: { ...process.env, NITRO_HOST: host, NITRO_PORT: String(port), BACKEND_URL: 'http://127.0.0.1:1' },
})

const project = id => ({ id, name: '测试项目' + id, slug: 'p-' + id, region_id: 1, status: 1 })
const options = Array.from({ length: 501 }, (_, index) => project(index + 1))
const errors = []
let browser

async function checkLogin() {
  const page = await browser.newPage()
  page.setDefaultTimeout(10000)
  page.on('pageerror', e => errors.push(e.message))
  const authorizations = []
  await page.route('**/*', route => {
    const req = route.request()
    const { origin, pathname } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const ok = data => route.fulfill({ json: { code: 200, data } })
    if (pathname === '/api/v1/auth/login') return ok({ access_token: 'local-fixture' })
    if (pathname === '/api/v1/admin/me/permissions') {
      authorizations.push(req.headers().authorization)
      return ok({ permissions: ['projects:read'] })
    }
    return ok({})
  })
  await page.goto(base + path)
  await page.waitForURL(base + '/admin/login')
  // 从别的后台页面跳转时可能残留弹窗的样式。刷新后单独验证无布局的登录页。
  await page.reload()
  await page.getByPlaceholder('请输入用户名').fill('local-user')
  await page.getByPlaceholder('请输入密码').fill('local-test-only')
  // 缺少组件库样式时表单仍然可以提交，必须检查生产构建的实际渲染。
  const input = page.locator('.login-card .el-input__wrapper').first()
  assert.notEqual(await input.evaluate(el => getComputedStyle(el).boxShadow), 'none', '登录输入框缺少 Element Plus 样式')
  assert.match(await page.locator('.login-btn').evaluate(el => getComputedStyle(el).display),
    /^(inline-)?flex$/, '登录按钮缺少 Element Plus 样式')
  await page.locator('.login-btn').click()
  await page.waitForURL(base + '/admin', { waitUntil: 'networkidle' })
  assert.deepEqual(authorizations, ['Bearer local-fixture'])
  await page.close()
  console.log('未登录跳转、登录响应和权限令牌通过')
}

async function scenario(permissions, target = path) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 940 } })
  page.setDefaultTimeout(10000)
  page.on('pageerror', e => errors.push(e.message))
  await page.addInitScript(() => localStorage.setItem('token', 'local-fixture'))
  const calls = []
  const release = Promise.withResolvers()
  const user = { id: 1, username: '测试用户', role: 'viewer', status: 1 }
  const news = { id: 8, title: '测试资讯', slug: 'news-8', page_type: 'news', status: 'published', tags: [] }
  const ordinary = { ...news, id: 9, title: '普通页面', slug: 'ordinary', page_type: 'default' }
  const newsProjects = Array.from({ length: 522 }, (_, i) => ({
    id: i + 1, name: '测试项目' + (i + 1), slug: 'p-' + (i + 1), status: i === 501 ? 0 : 1,
  }))
  const linkedProjects = new Set(newsProjects.slice(501).map(item => item.id))
  const projects = [project(1), { ...project(2), status: 0 }]
  let rejectBatch = true
  let failOnce = true
  await page.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const api = pathname.replace('/api/v1/admin/', '')
    calls.push({ api, query: Object.fromEntries(searchParams), req })
    const respond = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    const paginate = items => {
      const page = Number(searchParams.get('page'))
      const per_page = Number(searchParams.get('per_page'))
      return respond(items.slice((page - 1) * per_page, page * per_page), { page, per_page, total: items.length })
    }
    if (api === 'me/permissions') return respond({ permissions })
    if (api === 'roles' || api === 'permissions') return respond([])
    if (api === 'users') return paginate([user])
    if (api === 'pages') return paginate([news, ordinary])
    if (api === 'pages/8/projects' && req.method() === 'GET') {
      const linked = searchParams.get('linked') === 'true'
      const name = searchParams.get('name') || ''
      return paginate(newsProjects.filter(item => linkedProjects.has(item.id) === linked && item.name.includes(name)))
    }
    if (api === 'pages/8/projects' && req.method() === 'POST') {
      if (rejectBatch) {
        rejectBatch = false
        return route.fulfill({ status: 400, json: { code: 400, message: '模拟整批关联失败' } })
      }
      for (const id of req.postDataJSON().project_ids) linkedProjects.add(id)
      return respond()
    }
    if (req.method() === 'PUT' && (api === 'users/1' || api === 'pages/8')) {
      const row = api === 'users/1' ? user : news
      row.status = req.postDataJSON().status
      return respond(row)
    }
    if (api === 'projects') return paginate(projects)
    if (api === 'projects/1/unpublish' && req.method() === 'PUT') {
      projects[0].status = 0
      return respond()
    }
    if (api === 'projects/regions') return respond([{ id: 1, name: '测试地区' }])
    if (api === 'projects/1/requirements') return respond([{ id: 1, label: '测试申请条件' }])
    if (api === 'projects/1/cost-items') {
      if (failOnce) {
        failOnce = false
        return route.fulfill({ status: 400, json: { code: 400, message: '模拟加载失败' } })
      }
      return respond([{ id: 2, name: '测试费用' }])
    }
    if (api === 'projects/1/cases') {
      await release.promise
      return respond([{ id: 3, name: '项目一的迟到响应' }])
    }
    if (api === 'projects/2/cases') return respond([{ id: 4, name: '项目二案例' }])
    if (api === 'projects/2/timeline-phases') return respond([{ id: 5, title: '测试步骤' }])
    if (api === 'projects/2/advantages') return respond([{ id: 6, title: '测试优势' }])
    if (api === 'projects/2/testimonials') return respond([{ id: 7, nickname: '测试评价' }])
    if (api === 'projects/2/news') return respond([news])
    if (api === 'compare-fields') return respond([{ key: 'country', label: '国家' }])
    if (api === 'projects/2/compare-config') {
      return respond({ compare_with: ['p-1', 'p-420'], compare_fields: ['country'] })
    }
    if (api === 'projects/options') {
      const keyword = searchParams.get('name') || ''
      return paginate(options.filter(item => item.name.includes(keyword)))
    }
    errors.push('意料外的请求 ' + api)
    return route.fulfill({ status: 400, json: { code: 400 } })
  })
  await page.goto(base + target)
  const tab = name => page.getByRole('tab', { name, exact: true })
  const button = name => page.getByRole('button', { name, exact: true })
  const visible = text => page.getByText(text, { exact: true }).first().waitFor()
  return { page, calls, release, tab, button, visible }
}

async function checkActionIcon(action) {
  const shape = action.locator('svg > :first-child')
  await shape.waitFor()
  const stroke = await shape.evaluate(el => getComputedStyle(el).stroke)
  assert.ok(!['none', 'rgb(255, 255, 255)', 'rgba(0, 0, 0, 0)'].includes(stroke), `操作图标不可见：${stroke}`)
}

async function checkStatusActions() {
  for (const [resource, id, steps] of [
    ['users', 1, [['禁用', 0], ['启用', 1]]],
    ['pages', 8, [['下架', 'draft'], ['发布', 'published']]],
  ]) {
    const { page, button } = await scenario([`${resource}:read`, `${resource}:write`], '/admin/' + resource)
    const row = page.locator('.el-table__row').first()
    for (const [label, status] of steps) {
      const action = row.getByRole('button', { name: label, exact: true })
      await checkActionIcon(action)
      const saved = page.waitForRequest(req => req.method() === 'PUT' && req.url().endsWith(`/${resource}/${id}`))
      await action.click()
      assert.equal((await saved).postDataJSON().status, status)
    }
    await row.getByRole('button', { name: steps[0][0], exact: true }).waitFor()
    if (resource === 'pages') assert.equal(await button('关联项目').count(), 0, '无项目读取权限时不显示关联入口')
    await page.close()
  }
  console.log('用户禁用与启用、页面下架与发布的图标和状态切换通过')
}

async function checkNewsProjects() {
  for (const writable of [false, true]) {
    const permissions = ['pages:read', 'projects:read']
    if (writable) permissions.push('pages:write')
    const { page, button, tab, calls, visible } = await scenario(permissions, '/admin/pages')
    const drawer = page.getByRole('dialog', { name: '关联项目' })
    const select = page.getByRole('combobox', { name: '选择关联项目' })
    const status = (id, text) => drawer.locator('.el-table__row')
      .filter({ has: page.getByText('测试项目' + id, { exact: true }) }).getByText(text, { exact: true }).waitFor()
    const go = n => drawer.locator('.el-pager:visible').getByText(String(n), { exact: true }).click()
    const mark = id => drawer.getByRole('checkbox', { name: '选择 测试项目' + id, exact: true }).press('Space')
    const requests = method => calls.filter(({ api, req }) => api === 'pages/8/projects' && req.method() === method)
    await visible('普通页面')
    const ordinary = page.locator('.el-table__row').filter({ hasText: '普通页面' })
    assert.equal(await ordinary.getByRole('button', { name: '关联项目' }).count(), 0)
    await button('关联项目').click()
    await status(502, '草稿')
    await status(521, '已发布')
    assert.equal(requests('GET').length, 1)
    assert.equal(requests('GET')[0].query.linked, 'true')
    assert.equal(await drawer.getByRole('checkbox').count(), 0)
    await go(2)
    await status(522, '已发布')
    if (!writable) {
      assert.equal(await tab('可关联项目').count(), 0)
      assert.equal(await select.count(), 0)
      assert.equal(await button('确认关联').count(), 0)
      assert.ok(requests('GET').every(({ query }) => query.linked === 'true'))
      await page.close()
      continue
    }

    await tab('可关联项目').click()
    await status(1, '已发布')
    const togglePage = drawer.getByRole('checkbox', { name: /全选本页/ })
    await togglePage.press('Space')
    await visible('待关联 20 项')
    await go(2)
    await status(21, '已发布')
    await mark(21)
    await visible('待关联 21 项')
    await go(1)
    await status(1, '已发布')
    await togglePage.press('Space')
    await visible('待关联 1 项')

    const picker = drawer.locator('.el-select__wrapper').filter({ has: select })
    const option = id => page.getByRole('option', { name: '测试项目' + id, exact: true })
    await picker.click()
    await option(1).click()
    await page.locator('.el-select-dropdown:visible .el-pager').getByText('26', { exact: true }).click()
    await option(501).click()
    await select.fill('项目322')
    await option(322).click()
    await select.press('Escape')
    await visible('待关联 4 项')
    assert.ok(requests('GET').some(({ query }) => query.linked === 'false' && query.name === '项目322' && query.page === '1'))

    // 首次整批失败，四项都应保留。重试成功后自动回到已关联列表。
    await button('确认关联').click()
    await visible('模拟整批关联失败')
    await visible('待关联 4 项')
    assert.equal(requests('POST').length, 1)
    await button('确认关联').click()
    await visible('待关联 0 项')
    await status(501, '已发布')
    await status(502, '草稿')
    assert.equal(await tab('已关联项目').getAttribute('aria-selected'), 'true')
    assert.equal(requests('POST').length, 2)
    for (const { req } of requests('POST')) {
      const body = req.postDataJSON()
      body.project_ids.sort((a, b) => a - b)
      assert.deepEqual(body, { project_ids: [1, 21, 322, 501] })
    }
    await picker.click()
    await option(2).waitFor()
    assert.equal(await option(1).count(), 0, '保存后不再复用旧候选页')
    await select.press('Escape')

    // 取消不写入，重开后从服务器重新取数，候选列表不再包含刚刚关联的项目。
    await tab('可关联项目').click()
    await status(2, '已发布')
    await mark(2)
    await visible('待关联 1 项')
    await button('取消').click()
    await drawer.waitFor({ state: 'hidden' })
    const before = requests('GET').length
    await button('关联项目').click()
    await status(1, '已发布')
    await visible('待关联 0 项')
    assert.equal(requests('GET').length, before + 1)
    await tab('可关联项目').click()
    await status(2, '已发布')
    assert.equal(await drawer.getByText('测试项目1', { exact: true }).count(), 0)
    assert.equal(requests('POST').length, 2)
    assert.ok(requests('GET').every(({ query }) => query.per_page === '20' && ['true', 'false'].includes(query.linked)))
    assert.equal(calls.some(({ api }) => api.startsWith('projects/')), false)
    await page.close()
  }
  console.log('新闻关联权限、分页回显、跨页全选、整批重试与重开刷新通过')
}

async function checkNoAccess() {
  const { page, calls, visible } = await scenario(['pages:read'])
  await visible('无权查看项目')
  assert.deepEqual(calls.map(call => call.api), ['me/permissions'])
  await page.close()
  console.log('无项目读取权限时不请求项目列表')
}

async function checkUnpublish() {
  const { page, button, calls } = await scenario(['projects:read', 'projects:write'])
  const action = page.locator('.table-actions [aria-label="下架"]')
  await checkActionIcon(action)
  assert.equal(await action.count(), 1, '草稿不应显示下架按钮')
  await action.click()
  await button('取消').click()
  assert.equal(calls.some(({ req }) => req.method() === 'PUT'), false)
  await action.press('Enter')
  const saved = page.waitForRequest(req => req.method() === 'PUT' && req.url().endsWith('/projects/1/unpublish'))
  await page.locator('.el-popconfirm:visible').getByRole('button', { name: '下架' }).click()
  assert.equal((await saved).postData(), null, '下架不应提交项目表单')
  await action.waitFor({ state: 'hidden' })
  assert.equal(calls.filter(({ req }) => req.method() === 'PUT').length, 1)
  assert.equal(await page.locator('.el-table .status-pill').filter({ hasText: /^草稿$/ }).count(), 2)
  await page.close()
  console.log('项目下架确认、取消、无请求体与刷新通过')
}

async function checkReadOnly() {
  const { page, calls, tab, button, visible } = await scenario(['projects:read'])
  const table = page.locator('.el-table__inner-wrapper').first()
  await table.waitFor()
  assert.equal(await button('下架').count(), 0)
  assert.equal(await table.evaluate(el => getComputedStyle(el).display), 'flex', '直接进入项目管理时表格缺少组件样式')
  await button('查看').first().click()
  await tab('申请条件').waitFor()
  const drawer = page.getByRole('dialog', { name: '查看项目' })
  assert.equal(await drawer.evaluate(el => getComputedStyle(el.closest('.el-overlay')).position),
    'fixed', '抽屉遮罩没有覆盖视口')
  assert.equal(await button('新建项目').count(), 0)
  assert.equal(await button('保存').count(), 0)
  // 必填标记由 Element Plus 的 CSS 生成，Chrome 会把星号计入可访问名称。
  assert.equal(await page.getByRole('textbox', { name: /^\*?\s*项目名称$/ }).isDisabled(), true)
  for (const name of ['成功案例', '客户评价', '资讯']) assert.equal(await tab(name).count(), 0)
  assert.equal(calls.some(({ api }) => /^projects\/\d+\//.test(api)), false)
  await tab('申请条件').click()
  await visible('测试申请条件')
  assert.equal(await button('添加条件').count(), 0)
  await tab('费用明细').click()
  await visible('当前页签加载失败')
  await tab('申请条件').click()
  await visible('测试申请条件')
  await tab('费用明细').click()
  await button('重试').click()
  await visible('测试费用')
  assert.equal(calls.filter(({ api }) => api.endsWith('/requirements')).length, 1)
  assert.equal(calls.filter(({ api }) => api.endsWith('/cost-items')).length, 2)
  await page.close()
  console.log('项目只读权限、按需请求、单独重试通过')
}

async function checkEditing() {
  const { page, calls, tab, button, visible, release } = await scenario([
    'projects:read', 'projects:write', 'cases:read', 'testimonials:read', 'pages:read',
  ])
  await button('编辑').first().click()
  const started = page.waitForRequest(req => req.url().endsWith('/projects/1/cases'))
  await tab('成功案例').click()
  await started
  await button('取消').click()
  await page.getByRole('dialog', { name: '编辑项目' }).waitFor({ state: 'hidden' })
  await button('编辑').nth(1).click()
  await tab('成功案例').click()
  await visible('项目二案例')
  const late = page.waitForResponse(res => res.url().endsWith('/projects/1/cases'))
  release.resolve()
  await (await late).finished()
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  await visible('项目二案例')
  assert.equal(await page.getByText('项目一的迟到响应').count(), 0)
  assert.equal(await button('添加案例').count(), 0)
  for (const [name, text] of [['申请流程', '测试步骤'], ['项目优势', '测试优势'], ['客户评价', '测试评价'], ['资讯', '测试资讯']]) {
    await tab(name).click()
    await visible(text)
  }
  console.log('项目切换后的迟到响应隔离、子表与资讯加载通过')

  await tab('项目对比').click()
  await visible('已选择 3 个项目')
  const labels = page.getByRole('dialog', { name: '编辑项目' }).locator('.el-select__tags-text:visible')
  assert.deepEqual(await labels.allTextContents(), ['测试项目2', '测试项目1', 'p-420'])
  const queries = () => calls.filter(({ api }) => api === 'projects/options').map(({ query }) => query)
  assert.equal(queries().length, 0)
  const select = page.getByRole('combobox', { name: '选择对比项目' })
  // 未激活的搜索输入框会收窄，点击用户看到的多选框打开选项。
  await page.locator('.el-select__wrapper').filter({ has: select }).click()
  await page.getByRole('option', { name: '测试项目1', exact: true }).waitFor()
  await page.locator('.el-select-dropdown:visible .el-pager').getByText('26', { exact: true }).click()
  await page.getByRole('option', { name: '测试项目501', exact: true }).click()
  await visible('已选择 4 个项目')
  assert.deepEqual(queries().map(q => [q.page, q.per_page]), [['1', '20'], ['26', '20']])
  await select.fill('项目322')
  await page.getByRole('option', { name: '测试项目322', exact: true }).click()
  await select.press('Escape')
  await visible('已选择 5 个项目')
  assert.deepEqual(await labels.allTextContents(), ['测试项目2', '测试项目1', 'p-420', '测试项目501', '测试项目322'])
  assert.ok(queries().some(q => q.page === '1' && q.name === '项目322'))
  const saved = page.waitForRequest(req => req.method() === 'PUT' && req.url().endsWith('/projects/2/compare-config'))
  await button('保存对比配置').click()
  assert.deepEqual((await saved).postDataJSON(), {
    project_id: 2, compare_with: ['p-2', 'p-1', 'p-420', 'p-501', 'p-322'], compare_fields: ['country'],
  })
  await page.close()
  console.log('对比多选的第 501 项、关键词搜索、跨页回显与保存顺序通过')
}

try {
  for (let i = 0; i < 100; i++) {
    if (server.exitCode !== null) throw new Error('Nuxt 启动失败，请先在 frontend/ 构建')
    if (await fetch(base + path, { redirect: 'manual', signal: AbortSignal.timeout(2000) }).then(r => r.ok, () => false)) break
    if (i === 99) throw new Error('等待 Nuxt 就绪超时')
    await sleep(100)
  }
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  await checkLogin()
  await checkStatusActions()
  await checkNewsProjects()
  await checkUnpublish()
  await checkNoAccess()
  await checkReadOnly()
  await checkEditing()
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  server.kill()
}
