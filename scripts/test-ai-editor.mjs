#!/usr/bin/env node
// 先在 frontend/ 构建，再在根目录运行 node scripts/test-ai-editor.mjs。
// 用浏览器内模拟验证两种编辑抽屉，不连接业务库或真实模型。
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
const devPort = Number(process.env.AI_EDITOR_DEV_PORT)
const base = 'http://' + host + ':' + (devPort || port)
const server = devPort ? null : spawn(process.execPath, ['.output/server/index.mjs'], {
  cwd: new URL('../frontend/', import.meta.url),
  windowsHide: true,
  stdio: 'inherit',
  env: { ...process.env, NITRO_HOST: host, NITRO_PORT: String(port), BACKEND_URL: 'http://127.0.0.1:1' },
})

const errors = []
const story = {
  id: 4, title: '青岚计划续签', slug: 'a/b', page_type: 'news', status: 'published', tags: ['新闻'],
  cover_image: '', template: 'default', is_pinned: false, sort_order: 0, project_id: null,
  content: '<p>费用请参阅另一篇文章。</p><h2>办理时间</h2><p>预计 6 周完成初审。</p><p>仅限材料齐全的申请。</p>' +
    '<p><a href="https://example.org/">提交文件</a>，咨询电话 13812345678，联系 test@example.org</p>' +
    '<p hidden>不可见材料</p><p>' + '不截取一半。'.repeat(210) + '</p>',
  meta_title: '青岚计划说明', meta_description: '本页介绍申请条件。',
}
const category = {
  id: 5, name: '创业移民', slug: 'start', status: 'published', project_count: 1,
  intro: '说明经营要求和资金安排。', seo_title: '', seo_description: '',
  guide_questions: [{ title: '其他问题', answer: '不能传给模型的附加内容' }],
}
const suggested = { title: '青岚计划续签初审时间', description: '材料齐全的申请，预计 6 周完成初审。' }
const allow = { allowed: true, reason: '' }
const response = {
  request_id: 'local', status: 'suggested', focus: '哪些申请可以预估初审时间？', reason: '明确业务阶段。',
  warnings: ['请核对最新办理要求'], basis: [{ source: 'excerpt', quote: '预计 6 周完成初审。' }],
  suggestion: suggested,
  apply: { title: { allowed: false, reason: '单换标题会缺少限定条件' }, description: allow, both: allow },
}
let browser

async function editor({ mobile = false, resource = 'pages', permissions = ['pages:read', 'pages:write', 'ai:seo'], row = story } = {}) {
  const page = await browser.newPage({
    viewport: mobile ? { width: 375, height: 780 } : { width: 1440, height: 940 },
    hasTouch: mobile, reducedMotion: 'reduce',
  })
  page.setDefaultTimeout(15000)
  page.on('pageerror', err => errors.push(err.message))
  await page.addInitScript(() => localStorage.setItem('token', 'local-fixture'))
  const calls = []
  const writes = []
  let perms = permissions
  let respond = async () => ({ data: response })
  await page.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const ok = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    if (pathname === '/api/v1/site-config') return ok({ site_name: '演示官网', seo_description: '默认描述' })
    const api = pathname.replace('/api/v1/admin/', '')
    if (api === 'me/permissions') return ok({ permissions: perms })
    if (api === resource && req.method() === 'GET') return ok([row], { page: 1, per_page: 10, total: 1 })
    if (api === resource + '/seo-suggestions' && req.method() === 'POST') {
      calls.push(req.postDataJSON())
      assert.equal(req.headers().authorization, 'Bearer local-fixture')
      const { status = 200, data, message } = await respond()
      return route.fulfill({ status, json: { code: status, data, message } })
    }
    if ((api === resource && req.method() === 'POST') || (api === resource + '/' + row.id && req.method() === 'PUT')) {
      writes.push(req.postDataJSON())
      return ok(writes.at(-1))
    }
    errors.push(req.method() + ' ' + pathname)
    return route.abort()
  })
  await page.goto(base + '/admin/' + resource)
  const button = name => page.getByRole('button', { name, exact: true })
  const panel = page.locator('.seo-editor')
  const edit = async () => {
    await button(resource === 'pages' ? '编辑' : '编辑 ' + row.name).click()
    await panel.waitFor()
  }
  const title = panel.locator('input[type=text]')
  const desc = panel.locator('textarea')
  return {
    page, button, panel, edit, title, desc, calls, writes,
    setResult: fn => { respond = fn },
    revoke: () => { perms = permissions.filter(key => key !== 'ai:seo') },
  }
}

async function checkLoading(button) {
  const run = button('生成中…')
  await run.waitFor()
  assert.ok(await run.isDisabled())
  assert.equal(await run.getAttribute('aria-busy'), 'true')
  assert.ok(await run.locator('.el-icon.is-loading').isVisible(), '生成按钮应显示加载图标')
  assert.ok(await button('取消生成').isEnabled())
}

async function checkReady(button, label) {
  const run = button(label)
  await run.waitFor()
  assert.ok(await run.isEnabled())
  assert.equal(await run.getAttribute('aria-busy'), 'false')
  assert.equal(await button('取消生成').count(), 0)
}

async function checkArticle() {
  const { page, button, panel, edit, title, desc, calls, writes, setResult } = await editor()
  await edit()
  await button('收起发送内容').waitFor()
  const outgoing = panel.locator('.seo-input')
  await outgoing.getByText('青岚计划续签', { exact: true }).waitFor()
  assert.doesNotMatch(await outgoing.innerText(), /example|13812345678|不可见材料|费用请参阅|不截取一半/)
  assert.match(await panel.innerText(), /仅参考部分正文/)
  assert.equal(calls.length, 0)
  assert.ok(await button('AI 优化').evaluate(el => {
    const style = getComputedStyle(el)
    return style.color !== style.backgroundColor
  }), '主按钮文字与背景同色')
  await button('AI 优化').press('Enter')
  await panel.getByText('青岚计划续签初审时间 - 演示官网').waitFor()
  assert.equal(calls.length, 1)
  assert.deepEqual(Object.keys(calls[0]).sort(), ['description', 'excerpt', 'page_type', 'subject', 'title'])
  assert.equal(calls[0].page_type, 'news')
  assert.match(calls[0].excerpt, /办理时间.*预计 6 周完成初审。 仅限材料齐全的申请。/)
  assert.doesNotMatch(calls[0].excerpt, /example|13812345678|不可见材料|费用请参阅|不截取一半/)
  assert.equal(await title.inputValue(), story.meta_title)
  assert.equal(await desc.inputValue(), story.meta_description)
  await panel.getByText('查看依据').click()
  await panel.getByText('正文摘录 · 预计 6 周完成初审。').waitFor()
  assert.ok(await button('采用标题').isDisabled())
  await panel.getByText('单换标题会缺少限定条件').waitFor()
  await button('采用描述').click()
  assert.equal(await desc.inputValue(), suggested.description)
  assert.equal(await title.inputValue(), story.meta_title)
  await button('采用标题').click()
  assert.equal(await title.inputValue(), suggested.title)
  assert.ok(await button('全部采用').isDisabled())
  await button('撤销采用').click()
  assert.equal(await title.inputValue(), story.meta_title)
  await button('撤销采用').click()
  assert.equal(await desc.inputValue(), story.meta_description)
  const retry = Promise.withResolvers()
  setResult(() => retry.promise)
  await button('换一版').click()
  await checkLoading(button)
  retry.resolve({ status: 503, message: '上游凭据错误' })
  await panel.getByRole('alert').waitFor()
  await checkReady(button, '换一版')
  assert.equal(calls.length, 2)
  assert.equal(await page.evaluate(() => localStorage.getItem('token')), 'local-fixture')
  await button('全部采用').click()
  await title.fill('手工新标题')
  await button('撤销采用').click()
  assert.equal(await title.inputValue(), '手工新标题')
  assert.equal(await desc.inputValue(), story.meta_description)
  assert.equal(await button('采用标题').count(), 0)
  assert.equal(writes.length, 0)
  setResult(async () => ({ data: response }))
  await button('AI 优化').click()
  await button('全部采用').click()
  await button('保存').click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes.length, 1)
  assert.equal(writes[0].meta_title, suggested.title)
  assert.equal(writes[0].meta_description, suggested.description)
  for (const key of ['content', 'title', 'slug', 'tags', 'status', 'page_type']) assert.deepEqual(writes[0][key], story[key])
  assert.ok(!('excerpt' in writes[0]))
  await page.close()
  console.log('新闻脱敏、预览、组合采用、撤销与手动保存通过')
}

async function checkCategory() {
  const { page, button, panel, edit, calls, writes, setResult } = await editor({
    mobile: true, resource: 'project-categories', permissions: ['projects:read', 'projects:write', 'ai:seo'], row: category,
  })
  const suggestion = { title: '创业移民项目对比', description: '如何比较项目的经营要求和资金安排？' }
  const pending = Promise.withResolvers()
  setResult(() => pending.promise)
  await edit()
  await button('生成 SEO 文案').click()
  await checkLoading(button)
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1), '手机生成中按钮溢出')
  pending.resolve({ data: { ...response, suggestion, apply: { title: allow, description: allow, both: allow } } })
  await button('全部采用').waitFor()
  await checkReady(button, '换一版')
  assert.deepEqual(calls, [{ subject: category.name, title: '', description: '', excerpt: category.intro }])
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1 && el.getBoundingClientRect().left >= 0))
  await button('全部采用').click()
  await button('保存').click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes[0].seo_title, suggestion.title)
  assert.equal(writes[0].seo_description, suggestion.description)
  for (const key of ['name', 'slug', 'intro', 'guide_questions', 'status']) assert.deepEqual(writes[0][key], category[key])
  await page.close()
  console.log('手机类目生成加载、发送字段、兼容原保存与排版通过')
}

async function checkStale() {
  const { page, button, panel, title, desc, calls, writes, setResult, edit } = await editor({ row: { ...story, page_type: 'page' } })
  await edit()
  await page.locator('.rich-editor button[title=源码]').click()
  await page.getByLabel('正文源码').fill('<p>未应用</p>')
  setResult(async () => ({ data: { status: 'keep', reason: '描述已准确。', basis: [], warnings: [] } }))
  await button('AI 优化').click()
  await panel.getByText('建议保留原文').waitFor()
  assert.equal(calls[0].page_type, 'default')
  assert.equal(calls[0].excerpt, '')
  assert.equal(await button('全部采用').count(), 0)
  await button('取消修改').click()
  await button('查看发送内容').click()
  await panel.getByText('附带正文摘录', { exact: true }).click()
  await title.fill('护照号：AB1234567')
  await button('AI 优化').click()
  await panel.getByText(/发现可能的个人信息/).waitFor()
  assert.equal(calls.length, 1)
  await title.fill('材料清单')
  const queue = []
  setResult(async () => {
    const req = Promise.withResolvers()
    queue.push(req)
    await req.promise
    return { data: response }
  })
  const send = async () => {
    const start = page.waitForRequest('**/pages/seo-suggestions')
    await button('AI 优化').click()
    await start
    await checkLoading(button)
  }
  await send()
  await button('取消生成').click()
  await checkReady(button, 'AI 优化')
  await send()
  await desc.fill('新的手工描述')
  await checkReady(button, 'AI 优化')
  await send()
  await button('取消').click()
  await panel.waitFor({ state: 'detached' })
  await button('新建页面').click()
  await panel.waitFor()
  await title.fill('新记录')
  for (const req of queue) req.resolve()
  await sleep(150)
  assert.equal(queue.length, 3)
  assert.equal(calls[1].excerpt, '')
  assert.equal(await title.inputValue(), '新记录')
  assert.equal(await button('全部采用').count(), 0)
  setResult(async () => ({ data: { status: 'needs_input', reason: '请描述一项实际内容。', basis: [], warnings: [] } }))
  await button('AI 优化').click()
  await panel.getByText('请描述一项实际内容。').waitFor()
  assert.deepEqual(calls.at(-1), { page_type: 'default', subject: '', title: '新记录', description: '', excerpt: '' })
  assert.equal(writes.length, 0)
  await page.close()
  console.log('未应用源码、关闭摘录、敏感资料、取消与切换记录通过')
}

async function checkSlowGeneration() {
  const { page, button, panel, edit, calls, title, setResult } = await editor()
  await edit()
  await page.clock.install()
  const slow = Promise.withResolvers()
  setResult(() => slow.promise)
  await Promise.all([page.waitForRequest('**/pages/seo-suggestions'), button('AI 优化').click()])
  await page.clock.fastForward(30000)
  await checkLoading(button)
  slow.resolve({ data: response })
  await button('全部采用').waitFor()
  await checkReady(button, '换一版')

  const stalled = Promise.withResolvers()
  setResult(() => stalled.promise)
  await Promise.all([page.waitForRequest('**/pages/seo-suggestions'), button('换一版').click()])
  await page.clock.fastForward(41000)
  await panel.getByText('生成超时，请稍后重试。').waitFor()
  await checkReady(button, '换一版')
  stalled.resolve({ data: response })
  assert.equal(calls.length, 2)
  assert.equal(await title.inputValue(), story.meta_title)
  await page.close()
  console.log('模拟等待 30 秒仍可接收建议、网络超时恢复按钮且不重试通过')
}

async function checkPermissions() {
  for (const permissions of [['pages:read', 'ai:seo'], ['pages:read', 'pages:write']]) {
    const { page, panel, edit, calls } = await editor({ permissions })
    await edit()
    assert.equal(await panel.locator('.seo-assistant').count(), 0)
    assert.equal(calls.length, 0)
    await page.close()
  }
  const { page, panel, edit, revoke, button, setResult, title, calls } = await editor()
  await edit()
  await title.fill('保留这条草稿')
  revoke()
  setResult(async () => ({ status: 403 }))
  await button('AI 优化').click()
  await panel.locator('.seo-assistant').waitFor({ state: 'detached' })
  assert.equal(await title.inputValue(), '保留这条草稿')
  assert.equal(calls.length, 1)
  await page.close()
  const about = await editor({ row: { ...story, slug: 'about' } })
  await about.edit()
  await about.panel.getByText(/重定向到独立/).waitFor()
  assert.equal(await about.panel.locator('.seo-assistant').count(), 0)
  await about.page.close()
  console.log('权限组合、撤权刷新、重定向例外通过')
}

async function checkOutcomes() {
  const { page, button, panel, edit, title, calls, writes, setResult } = await editor({
    row: { ...story, meta_title: '{site_name} - 申请说明', content: '<p>申请材料核对方法。</p>' },
  })
  await edit()
  for (const [status, reason] of [['needs_input', '请补充办理阶段。'], ['needs_review', '请核实两处日期。']]) {
    setResult(async () => ({ data: { status, reason, warnings: [], basis: [] } }))
    await panel.locator('.seo-run').click()
    await panel.getByText(reason).waitFor()
    assert.equal(await button('全部采用').count(), 0)
  }
  setResult(async () => ({ data: { ...response, apply: undefined } }))
  await button('换一版').click()
  await panel.getByRole('alert').waitFor()
  assert.equal(await button('全部采用').count(), 0)
  setResult(async () => ({ data: response }))
  await button('换一版').click()
  await button('全部采用').waitFor()
  assert.ok(await button('全部采用').isDisabled(), '禁止覆盖已有品牌模板')
  assert.ok(await button('采用描述').isEnabled())
  const template = '{site_name} - 续签材料'
  setResult(async () => ({ data: { ...response, suggestion: { ...suggested, title: template } } }))
  await button('换一版').click()
  await panel.getByText('演示官网 - 续签材料', { exact: true }).waitFor()
  await button('全部采用').click()
  assert.equal(await title.inputValue(), template)
  const pending = Promise.withResolvers()
  setResult(() => pending.promise)
  await Promise.all([page.waitForRequest('**/pages/seo-suggestions'), button('换一版').click()])
  await button('取消生成').waitFor()
  await button('保存').click()
  await panel.waitFor({ state: 'detached' })
  pending.resolve({ data: response })
  assert.equal(calls.length, 6)
  assert.equal(writes.length, 1)
  assert.equal(writes[0].meta_title, template)
  await page.close()
  console.log('补充材料、人工核实、无效结果、品牌模板与生成中保存通过')
}

try {
  for (let i = 0; i < 100; i++) {
    if (server && server.exitCode !== null) throw new Error('Nuxt 启动失败，请先在 frontend/ 构建')
    if (await fetch(base + '/admin/pages', { signal: AbortSignal.timeout(2000) }).then(r => r.ok, () => false)) break
    if (i === 99) throw new Error('等待 Nuxt 就绪超时')
    await sleep(100)
  }
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  await checkArticle()
  await checkCategory()
  await checkStale()
  await checkSlowGeneration()
  await checkPermissions()
  await checkOutcomes()
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  server?.kill()
}
