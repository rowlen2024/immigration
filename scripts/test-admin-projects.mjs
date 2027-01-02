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
  // 客户端先切换 URL，后台布局挂载后才读取菜单权限。等待这次请求而非前一页的空闲状态。
  await Promise.all([
    page.waitForResponse(base + '/api/v1/admin/me/permissions'),
    page.locator('.login-btn').click(),
  ])
  await page.waitForURL(base + '/admin')
  assert.deepEqual(authorizations, ['Bearer local-fixture'])
  await page.close()
  console.log('未登录跳转、登录响应和权限令牌通过')
}

function homeConfig() {
  const image = '/favicon.ico'
  const image_variants = { thumb: { url: image, width: 64, height: 64 } }
  return {
    hero_slides: [1, 2].map(id => ({
      title: '轮播' + id,
      desc: '',
      project_slug: id === 1 ? 'p-420' : '',
      gradient: '',
      link: '',
      image,
      image_variants,
    })),
    advantage_items: [1, 2].map(id => ({ title: '优势' + id, icon: 'star', icon_type: 'lucide', description: '' })),
    advantage_section: { section_title: '优势', section_subtitle: '服务', image, image_variants },
    hero_trust: [1, 2].map(id => ({ number: String(id), label: '数据' + id })),
    project_showcase: { section_title: '项目', section_subtitle: '项目介绍', featured_project_ids: [1, 501],
      featured_projects: [{ name: '测试项目1' }, { name: '已下架项目501' }] },
    case_showcase: { section_title: '案例', section_subtitle: '案例介绍', featured_case_ids: [5, 3],
      featured_cases: [{ id: 5, name: '案例五' }, { id: 3, name: '案例三' }] },
    testimonial_showcase: { section_title: '评价', section_subtitle: '评价介绍', featured_testimonial_ids: [7, 9],
      featured_testimonials: [{ id: 7, nickname: '甲', project_name: '项目一' }, { id: 9, nickname: '乙', project_name: '' }] },
  }
}

async function scenario(permissions, target = path) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 940 } })
  page.setDefaultTimeout(10000)
  page.on('pageerror', e => errors.push(e.message))
  await page.addInitScript(() => localStorage.setItem('token', 'local-fixture'))
  const calls = []
  const release = Promise.withResolvers()
  const user = { id: 1, username: '测试用户', role: 'viewer', status: 1 }
  const news = { id: 8, title: '测试资讯', slug: 'news-8', page_type: 'news', status: 'published', tags: [], base_revision: 'initial' }
  const ordinary = { ...news, id: 9, title: '普通页面', slug: 'ordinary', page_type: 'default' }
  const newsProjects = Array.from({ length: 522 }, (_, i) => ({
    id: i + 1, name: '测试项目' + (i + 1), slug: 'p-' + (i + 1), status: i === 501 ? 0 : 1,
  }))
  const linkedProjects = new Set(newsProjects.slice(501).map(item => item.id))
  const projects = [project(1), { ...project(2), status: 0 }]
  let rejectBatch = true
  let rejectRemoval = true
  let rejectAdvantages = true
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
    if (api === 'operation-logs') {
      const items = Array.from({ length: 21 }, (_, i) => ({
        id: 21 - i, operator: 'editor', module: 'pages', action: 'update', object: '示例文章', target_id: 21 - i,
        created_at: new Date().toISOString(), ip: '192.0.2.5', client: 'Windows / Chrome', result: i ? 'success' : 'failed',
      }))
      return paginate(searchParams.get('keyword') === '无结果' ? [] : items)
    }
    if (api === 'home-config' && req.method() === 'GET') return respond(homeConfig())
    if (api === 'home-config' && req.method() === 'PUT') {
      if (rejectAdvantages && req.postDataJSON().advantage_items) {
        rejectAdvantages = false
        return route.fulfill({ status: 500, json: { code: 500, message: '模拟优势保存失败' } })
      }
      return respond()
    }
    if (api === 'roles' || api === 'permissions') return respond([])
    if (api === 'users') return paginate([user])
    if (api === 'pages') return paginate(news.deleted_at ? [ordinary] : [news, ordinary])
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
    if (api === 'projects/522/news/8' && req.method() === 'DELETE') {
      if (rejectRemoval) {
        rejectRemoval = false
        return route.fulfill({ status: 400, json: { code: 400, message: '模拟解除关联失败' } })
      }
      linkedProjects.delete(522)
      return respond()
    }
    if (api === 'users/1' && req.method() === 'PUT') {
      user.status = req.postDataJSON().status
      return respond(user)
    }
    if (api === 'pages/8/status' && req.method() === 'PUT') {
      if (news.deleted_at) return route.fulfill({ status: 404, json: { code: 404 } })
      const { status, base_revision } = req.postDataJSON()
      if (base_revision !== news.base_revision) return route.fulfill({ status: 409, json: { code: 409 } })
      news.status = status
      news.base_revision = 'updated-' + status
      return respond()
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
      const search = searchParams.get('keyword') || ''
      const id = searchParams.get('id')
      const slug = searchParams.get('slug')
      return paginate(options.filter(item => (!id || String(item.id) === id) && (!slug || item.slug === slug)
        && item.name.includes(keyword) && (item.slug.includes(search) || item.name.includes(search))))
    }
    if (api === 'cases') return paginate([{
      id: 12,
      name: '编辑案例样本',
      country_from: '中国',
      content: '<p>项目选择</p>',
      project_id: 420,
      project: project(420),
    }])
    if (api === 'faqs') return paginate([{
      id: 12,
      question: '编辑问答样本',
      answer: '答复',
      project_id: 420,
      project_name: '测试项目420',
    }])
    if (api === 'navigation') return respond([{
      id: 12,
      label: '编辑导航样本',
      link: '/projects/p-420',
      link_type: 'project',
      project_id: 420,
      status: true,
      sort_order: 0,
      display_position: 'header',
      children: [],
    }])
    if (['cases/12', 'faqs/12', 'navigation/12'].includes(api) && req.method() === 'PUT') return respond()
    errors.push('意料外的请求 ' + api)
    return route.fulfill({ status: 400, json: { code: 400 } })
  })
  await page.goto(base + target)
  const tab = name => page.getByRole('tab', { name, exact: true })
  const button = name => page.getByRole('button', { name, exact: true })
  const visible = text => page.getByText(text, { exact: true }).first().waitFor()
  return { page, calls, release, tab, button, visible, news }
}

async function checkActionIcon(action) {
  const shape = action.locator('svg > :first-child')
  await shape.waitFor()
  const stroke = await shape.evaluate(el => getComputedStyle(el).stroke)
  assert.ok(!['none', 'rgb(255, 255, 255)', 'rgba(0, 0, 0, 0)'].includes(stroke), `操作图标不可见：${stroke}`)
}

async function checkOperationLogs() {
  const target = '/admin/operation-logs'
  const permissions = ['operation_logs:read', 'ai:manage', 'ai:skills']
  const { page, calls, visible, button } = await scenario(permissions, target)
  const logs = () => calls.filter(c => c.api === 'operation-logs')
  await visible('示例文章 #21')
  assert.equal(logs()[0].query.per_page, '20')
  const aiGroup = page.locator('.nav-group').filter({ hasText: 'AI 管理' })
  await aiGroup.getByRole('button', { name: 'AI 管理' }).click()
  assert.deepEqual(await aiGroup.locator('a').allTextContents(), ['AI 模型设置', 'AI 技能管理'])
  assert.deepEqual(await page.locator('.nav-group').filter({ hasText: '系统设置' }).locator('a').allTextContents(), ['操作日志'])
  await page.locator('.btn-next').click()
  await visible('示例文章 #1')
  assert.equal(logs().at(-1).query.page, '2')
  const date = page.getByPlaceholder('结束日期')
  await date.fill('2026-12-31')
  await date.press('Enter')
  await page.getByPlaceholder('操作人账号或编号').fill('editor')
  await page.locator('.log-filters .el-select').last().click()
  await page.getByRole('option', { name: '失败', exact: true }).click()
  await page.getByPlaceholder('操作对象、编号或 IP').fill('无结果')
  await button('查询').click()
  await visible('暂无匹配的操作记录')
  const filter = logs().at(-1).query
  assert.equal(filter.to, new Date(2027, 0, 1).toISOString())
  assert.equal(filter.operator, 'editor')
  assert.equal(filter.result, 'failed')
  assert.equal(filter.page, '1')
  await button('重置').click()
  await visible('示例文章 #21')
  assert.ok(!logs().at(-1).query.result)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.waitForFunction(() => document.querySelector('.admin-sidebar')?.getBoundingClientRect().right <= 0)
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  permissions.splice(0, permissions.length, 'ai:manage')
  const count = logs().length
  await page.reload()
  await visible('无权查看操作日志')
  assert.equal(logs().length, count)
  assert.deepEqual(await aiGroup.locator('a').allTextContents(), ['AI 模型设置'])
  assert.equal(await page.locator('.nav-group').filter({ hasText: '系统设置' }).count(), 0)
  await page.close()
  console.log('操作日志分页、筛选、重置、直达权限和 AI 菜单分组通过')
}

async function checkStatusActions() {
  for (const [resource, id, steps] of [
    ['users', 1, [['禁用', 0], ['启用', 1]]],
    ['pages', 8, [['下架', 'draft'], ['发布', 'published']]],
  ]) {
    const { page, button, calls, news } = await scenario([`${resource}:read`, `${resource}:write`], '/admin/' + resource)
    const row = page.locator('.el-table__row').first()
    const endpoint = `/${resource}/${id}` + (resource === 'pages' ? '/status' : '')
    for (const [label, status] of steps) {
      const action = row.getByRole('button', { name: label, exact: true })
      await checkActionIcon(action)
      const base_revision = news.base_revision
      const saved = page.waitForRequest(req => req.method() === 'PUT' && req.url().endsWith(endpoint))
      await action.click()
      const body = (await saved).postDataJSON()
      if (resource === 'pages') assert.deepEqual(body, { status, base_revision })
      else assert.equal(body.status, status)
    }
    await row.getByRole('button', { name: steps[0][0], exact: true }).waitFor()
    if (resource === 'pages') {
      assert.equal(await button('关联项目').count(), 0, '无项目读取权限时不显示关联入口')
      news.base_revision = 'other-editor'
      news.title = '另一窗口更新的标题'
      await row.getByRole('button', { name: '下架', exact: true }).click()
      await page.getByText(/未切换状态/).waitFor()
      await row.getByText(news.title).waitFor()
      assert.equal(news.status, 'published')
      const changes = calls.filter(({ req }) => req.method() === 'PUT')
      assert.equal(changes.length, 3)
      assert.deepEqual(changes.at(-1).req.postDataJSON(), { status: 'draft', base_revision: 'updated-published' })
      news.deleted_at = new Date().toISOString()
      await row.getByRole('button', { name: '下架', exact: true }).click()
      await page.getByText(/页面已不存在/).waitFor()
      await row.getByText('普通页面').waitFor()
      assert.equal(await page.getByText(news.title).count(), 0)
    }
    await page.close()
  }
  console.log('用户禁用与启用、页面下架与发布、版本冲突和已删除记录刷新通过')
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
      assert.equal(await button('移除').count(), 0)
      assert.ok(requests('GET').every(({ query }) => query.linked === 'true'))
      await page.close()
      continue
    }

    await tab('可关联项目').click()
    await status(1, '已发布')
    assert.equal(await button('移除').count(), 0)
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

async function checkNewsProjectRemoval() {
  const { page, button, tab, calls, visible } = await scenario(['pages:read', 'projects:read', 'pages:write'], '/admin/pages')
  const drawer = page.getByRole('dialog', { name: '关联项目' })
  const picker = drawer.locator('.el-select__wrapper')
  const option = id => page.getByRole('option', { name: '测试项目' + id, exact: true })
  const lastPage = page.locator('.el-select-dropdown:visible .el-pager').getByText('26', { exact: true })
  const remove = drawer.getByRole('button', { name: '移除', exact: true })
  const confirm = name => page.locator('.el-popconfirm:visible').getByRole('button', { name, exact: true }).click()
  const deletes = () => calls.filter(({ req }) => req.method() === 'DELETE')

  await button('关联项目').click()
  await visible('测试项目502')
  await picker.click()
  await option(1).click()
  await lastPage.click()
  await option(501).waitFor()
  assert.equal(await option(522).count(), 0)
  await drawer.getByRole('combobox').press('Escape')
  await drawer.locator('.el-pager').getByText('2', { exact: true }).click()
  await visible('测试项目522')
  await remove.click()
  await confirm('取消')
  assert.equal(deletes().length, 0)
  await remove.press('Enter')
  await confirm('移除')
  await visible('模拟解除关联失败')
  await visible('测试项目522')
  await visible('待关联 1 项')
  await remove.click()
  await confirm('移除')
  await visible('已解除关联')
  await visible('测试项目502')
  assert.equal(await drawer.locator('.el-pager').count(), 0, '移除末页唯一一项后回到上一页')
  assert.deepEqual(deletes().map(({ api, req }) => [api, req.postData()]), Array(2).fill(['projects/522/news/8', null]))
  await visible('待关联 1 项')
  await picker.click()
  await lastPage.click()
  await option(522).waitFor()
  await drawer.getByRole('combobox').press('Escape')
  await tab('可关联项目').click()
  assert.ok(await drawer.getByRole('checkbox', { name: '选择 测试项目1', exact: true }).isChecked())
  await page.close()
  console.log('新闻移除关联的取消、失败重试、末页回退、候选刷新与待选保留通过')
}

async function checkNoAccess() {
  const { page, calls, visible } = await scenario(['pages:read'])
  await visible('无权查看项目')
  assert.deepEqual(calls.map(call => call.api), ['me/permissions'])
  await page.close()
  console.log('无项目读取权限时不请求项目列表')
}

async function checkHomepage() {
  const target = '/admin/homepage'
  const denied = await scenario(['settings:read', 'settings:write', 'homepage:write'], target)
  await denied.visible('无权查看首页配置')
  assert.equal(await denied.page.locator('a[href="/admin/homepage"]').count(), 0)
  assert.deepEqual(denied.calls.map(c => c.api), ['me/permissions'])
  await denied.page.close()

  const read = await scenario(['homepage:read'], target)
  await read.visible('轮播1')
  await read.page.locator('a[href="/admin/homepage"]').waitFor()
  await read.tab('项目展示区').click()
  await read.visible('已下架项目501')
  const tabs = read.page.locator('.homepage-tabs')
  assert.equal(await tabs.getByRole('tab').count(), 6)
  assert.equal(await tabs.locator('.config-item-actions, .card-footer, .config-list-actions, input:enabled').count(), 0)
  assert.deepEqual(read.calls.map(c => c.api), ['me/permissions', 'home-config'])
  await read.page.close()

  const { page, tab, calls } = await scenario(['homepage:read', 'homepage:write', 'projects:read'], target)
  const config = homeConfig()
  const active = page.locator('.homepage-tabs .el-tab-pane:visible')
  const action = name => active.getByRole('button', { name, exact: true })
  const submit = async (label, expected, status = 200) => {
    const saved = page.waitForResponse(r => r.url().endsWith('/admin/home-config') && r.request().method() === 'PUT')
    await action(label).click()
    const response = await saved
    assert.equal(response.status(), status)
    assert.deepEqual(response.request().postDataJSON(), expected)
  }
  await tab('轮播管理').waitFor()
  assert.equal(await page.locator('a[href="/admin/settings"]').count(), 0)
  await page.route('**/admin/home-config', route => route.fulfill({ status: 500, json: { code: 500 } }))
  await page.reload()
  await page.getByRole('button', { name: '重新加载首页配置' }).waitFor()
  assert.equal(await page.locator('.homepage-tabs').count(), 0)
  assert.equal(await page.getByRole('button', { name: /保存/ }).count(), 0)
  assert.equal(await page.getByRole('dialog').count(), 0)
  await page.unroute('**/admin/home-config')
  await page.getByRole('button', { name: '重新加载首页配置' }).click()
  for (const [label, key, save] of [
    ['轮播管理', 'hero_slides', '保存轮播'], ['优势管理', 'advantage_items', '保存优势设置'], ['信任数据', 'hero_trust', '保存'],
  ]) {
    await tab(label).click()
    await action('下移').first().click()
    const items = config[key].map(({ image_variants, ...item }) => item).reverse()
    const body = { [key]: items }
    if (key === 'advantage_items') {
      await active.getByLabel('区域标题').fill('新优势')
      body.advantage_section = { section_title: '新优势', section_subtitle: '服务', image: config.advantage_section.image }
      await submit(save, body, 500)
      await page.getByText('模拟优势保存失败').waitFor()
    }
    await submit(save, body)
    for (const _ of items) await action('删除').first().click()
    await submit(save, { ...body, [key]: [] })
  }
  for (const [label, kind, empty] of [
    ['项目展示区', 'project', '暂无精选项目'],
    ['案例展示区', 'case', '暂无成功案例'],
    ['评价展示区', 'testimonial', '暂无客户评价'],
  ]) {
    await tab(label).click()
    const key = kind + '_showcase'
    const ids = 'featured_' + kind + '_ids'
    const { section_title, section_subtitle } = config[key]
    if (kind === 'project') {
      await active.locator('.el-select__wrapper').click()
      await page.getByRole('option', { name: '测试项目1', exact: true }).click()
      assert.equal(await active.locator('.config-item').count(), 2)
    }
    await action('上移').last().click()
    const payload = values => ({ [key]: { section_title, section_subtitle, [ids]: values } })
    await submit('保存', payload([...config[key][ids]].reverse()))
    for (const _ of config[key][ids]) await action('移除').first().click()
    assert.ok((await active.locator('.admin-empty-hint').innerText()).includes(empty))
    await submit('保存', payload([]))
  }
  const writes = calls.filter(c => c.req.method() === 'PUT')
  assert.equal(writes.length, 13)
  assert.ok(writes.every(c => c.api === 'home-config'))
  assert.deepEqual(new Set(writes.flatMap(c => Object.keys(c.req.postDataJSON()))), new Set(Object.keys(config)))
  await page.close()
  console.log('首页读取权限、只读展示、六入口七键保存、排序与清空、项目去重和优势双键失败重试通过')
}

/** 逐个验证项目单选框的编辑回显、分页、搜索和保存字段。 */
async function checkProjectSelectors() {
  for (const resource of ['cases', 'faqs', 'navigation', 'homepage']) {
    const { page, calls } = await scenario([resource + ':read', resource + ':write', 'projects:read'], '/admin/' + resource)
    const nav = resource === 'navigation'
    const slide = resource === 'homepage'
    const queries = () => calls.filter(call => call.api === 'projects/options').map(call => call.query)
    const edit = nav ? page.locator('.tree-node-actions .action-btn').nth(1) : page.getByRole('button', { name: '编辑', exact: true }).first()
    await edit.waitFor()
    assert.equal(queries().length, 0, resource + ' 未展开先取了项目')
    await edit.click()
    const drawer = page.locator('.el-drawer:visible')
    const field = drawer.locator('.el-form-item').filter({ hasText: /所属项目|选择项目|关联项目/ })
    await field.getByText(/测试项目420/).waitFor()
    if (nav || slide) {
      assert.equal(queries()[0][nav ? 'id' : 'slug'], nav ? '420' : 'p-420')
      assert.equal(queries()[0].per_page, '1')
    } else assert.equal(queries().length, 0, '编辑行已有项目名称')
    const input = field.getByRole('combobox')
    await field.locator('.el-select__wrapper').click()
    await page.locator('.el-select-dropdown:visible .el-pager').getByText('26', { exact: true }).click()
    await page.getByRole('option', { name: /^测试项目501/ }).click()
    await field.getByText(/测试项目501/).waitFor()
    if (nav) await drawer.getByText('/projects/p-501', { exact: true }).waitFor()
    await field.locator('.el-select__wrapper').click()
    await input.fill(nav ? 'p-322' : '项目322')
    await page.getByRole('option', { name: /^测试项目322/ }).waitFor()
    await input.press('Escape')
    await field.getByText(/测试项目501/).waitFor()
    const pages = queries().filter(q => q.per_page !== '1')
    assert.ok(pages.every(q => q.per_page === '20'))
    assert.ok(pages.some(q => q.page === '26'))
    assert.ok(pages.some(q => q.page === '1' && (q.name === '项目322' || q.keyword === 'p-322')))
    const saved = page.waitForRequest(req => req.method() === 'PUT' && req.url().endsWith(slide ? 'home-config' : resource + '/12'))
    await drawer.locator('.admin-drawer-footer .el-button--primary').click()
    const body = (await saved).postDataJSON()
    if (slide) assert.equal(body.hero_slides[0].project_slug, 'p-501')
    else assert.equal(body.project_id, 501)
    // 保存后页面还会刷新列表，等抽屉关闭再操作，避免提前销毁浏览器的接口模拟。
    await drawer.waitFor({ state: 'hidden' })
    if (resource === 'faqs') {
      const filter = page.locator('.admin-project-filter')
      await filter.locator('.el-select__wrapper').click()
      await filter.getByRole('combobox').fill('项目501')
      const filtered = page.waitForRequest(req => req.url().includes('/admin/faqs?') && req.url().includes('project_id=501'))
      await page.getByRole('option', { name: '测试项目501' }).click()
      await filtered
    }
    if (resource === 'faqs' || slide) {
      // 轮播直接使用刚保存的表单，FAQ 列表由模拟接口重新返回原关联。
      await edit.click()
      await field.getByText(slide ? '测试项目501' : '测试项目420').waitFor()
      await field.locator('.el-select__wrapper').hover()
      await field.locator('.el-select__clear').click()
      const cleared = page.waitForRequest(req => req.method() === 'PUT' && req.url().endsWith(slide ? 'home-config' : 'faqs/12'))
      await drawer.locator('.admin-drawer-footer .el-button--primary').click()
      const payload = (await cleared).postDataJSON()
      if (slide) assert.equal(payload.hero_slides[0].project_slug, '')
      else assert.equal(payload.project_id, null)
      await drawer.waitFor({ state: 'hidden' })
    }
    await page.close()
    console.log(resource, '项目单选的第 501 项、回显、搜索和保存通过')
  }
  // 只有 FAQ 编辑权限时，保留原编号和行内名称，不发起项目选项请求。
  const { page, button, calls } = await scenario(['faqs:read', 'faqs:write'], '/admin/faqs')
  await button('编辑').click()
  const drawer = page.locator('.el-drawer:visible')
  await drawer.getByText('测试项目420').waitFor()
  assert.equal(await drawer.getByRole('combobox').isDisabled(), true)
  const saved = page.waitForRequest(req => req.method() === 'PUT' && req.url().endsWith('faqs/12'))
  await drawer.locator('.admin-drawer-footer .el-button--primary').click()
  assert.equal((await saved).postDataJSON().project_id, 420)
  await drawer.waitFor({ state: 'hidden' })
  assert.equal(calls.some(call => call.api === 'projects/options'), false)
  await page.close()
  console.log('无项目读取权限保留 FAQ 关联、轮播与 FAQ 清空提交通过')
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
  await checkOperationLogs()
  await checkLogin()
  await checkProjectSelectors()
  await checkHomepage()
  await checkStatusActions()
  await checkNewsProjects()
  await checkNewsProjectRemoval()
  await checkUnpublish()
  await checkNoAccess()
  await checkReadOnly()
  await checkEditing()
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  server.kill()
}
