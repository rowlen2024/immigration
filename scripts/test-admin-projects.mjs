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

async function scenario(permissions) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 940 } })
  page.setDefaultTimeout(10000)
  page.on('pageerror', e => errors.push(e.message))
  await page.addInitScript(() => localStorage.setItem('token', 'local-fixture'))
  const calls = []
  const release = Promise.withResolvers()
  let failOnce = true
  await page.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const api = pathname.replace('/api/v1/admin/', '')
    calls.push({ api, query: Object.fromEntries(searchParams) })
    const respond = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    const paginate = items => {
      const page = Number(searchParams.get('page'))
      const per_page = Number(searchParams.get('per_page'))
      return respond(items.slice((page - 1) * per_page, page * per_page), { page, per_page, total: items.length })
    }
    if (api === 'me/permissions') return respond({ permissions })
    if (api === 'projects') return paginate(options.slice(0, 2))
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
    if (api === 'projects/2/news') return respond([{ id: 8, title: '测试资讯' }])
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
  await page.goto(base + path)
  const tab = name => page.getByRole('tab', { name, exact: true })
  const button = name => page.getByRole('button', { name, exact: true })
  const visible = text => page.getByText(text, { exact: true }).first().waitFor()
  return { page, calls, release, tab, button, visible }
}

async function checkNoAccess() {
  const { page, calls, visible } = await scenario(['pages:read'])
  await visible('无权查看项目')
  assert.deepEqual(calls.map(call => call.api), ['me/permissions'])
  await page.close()
  console.log('无项目读取权限时不请求项目列表')
}

async function checkReadOnly() {
  const { page, calls, tab, button, visible } = await scenario(['projects:read'])
  const table = page.locator('.el-table__inner-wrapper').first()
  await table.waitFor()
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
  await checkNoAccess()
  await checkReadOnly()
  await checkEditing()
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  server.kill()
}
