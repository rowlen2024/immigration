#!/usr/bin/env node
// 在 frontend/ 构建后，从仓库根目录运行 node scripts/test-ai-admin.mjs。
// 仅使用本地 Nitro 和浏览器模拟。AI_ADMIN_DEV_PORT 可指定已启动的本地 Nuxt 开发服务。
import assert from 'node:assert/strict'
import { testPolicies } from './test-ai-policies.mjs'
import { testAIRequestTimeouts } from './test-ai-timeout.mjs'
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
const devPort = Number(process.env.AI_ADMIN_DEV_PORT)
const base = 'http://' + host + ':' + (devPort || port)
const server = devPort ? null : spawn(process.execPath, ['.output/server/index.mjs'], {
  cwd: new URL('../frontend/', import.meta.url), windowsHide: true, stdio: 'inherit',
  env: { ...process.env, NITRO_HOST: host, NITRO_PORT: String(port), BACKEND_URL: 'http://127.0.0.1:1' },
})
let browser
const errors = []
const updated = { updated_by: 7, updated_at: '2026-01-01T00:00:00Z' }
// 后台模型配置、SEO 技能、政策纠错和政策知识库共用的权限目录。
const ai = ['ai:manage', 'ai:seo', 'ai:skills', 'ai:publish', 'ai:body', 'ai:policy', 'ai:policy-publish']
const catalog = ai.map(code => ({ module: 'ai', name: '权限 ' + code, code }))
// 网站分权后，角色和个人权限编辑器必须展示八项新权限并保留旧授权。
const siteCodes = ['settings', 'seo', 'integration', 'notification', 'canonical']
  .flatMap(module => [module + ':read', module + ':write'])
for (const code of siteCodes) catalog.push({
  module: code.split(':')[0],
  name: '权限 ' + code,
  code,
})
const role = { id: 1, name: '运营', code: 'ops', status: 1 }
const user = { id: 1, username: 'sample', display_name: '测试', role: 'ops', status: 1 }
const active = { markdown: '## 核对材料。\n\n> 避免重复。' }
const skillNames = {
  'writing-common': '通用文案规范',
  'writing-seo': 'SEO 优化',
  'policy-correction': '政策纠错',
}
const skillPath = 'ai-writing/skills'
// 按技能与页面场景构造一条 SEO 必测样例。
function sample(key, scene) {
  return {
    id: key + '-seo-' + scene,
    stage: 'seo',
    scene,
    name: '虚构样例 ' + scene,
    input: {
      subject: '公开页面', title: '指南', description: '说明', body: '核对材料。',
      ...(scene === 'seo-category' ? {} : { page_type: scene === 'seo-news' ? 'news' : 'default' }),
    },
  }
}
// 测试套件覆盖的三种页面场景。
const scenes = ['seo-page', 'seo-news', 'seo-category']
// SEO 优化技能的必测样例。
const seoSamples = scenes.map(scene => sample('writing-seo', scene))
function skill(key, name) {
  return {
    key, name, scope: '影响范围 ' + name, active_version: 2, draft_revision: 3, base_version: 2,
    suite_version: 5, dependencies: key === 'writing-common'
      ? { 'writing-seo': 2 } : { 'writing-common': 2 },
    initial: { markdown: '内置' + name }, has_draft: false, active, draft: null, can_test: true, tests: {}, ...updated,
    samples: scenes.map(scene => sample(key, scene)),
    ...(key === 'policy-correction' ? {
      suite_version: 0,
      dependencies: {},
      samples: [],
      has_draft: true,
      draft: { markdown: '旧草稿' },
    } : {}),
  }
}

async function scenario(path, permissions, options = {}) {
  const page = await browser.newPage({ viewport: { width: 1360, height: 960 } })
  page.setDefaultTimeout(devPort ? 20000 : 8500)
  page.on('pageerror', err => errors.push(err.message))
  await page.addInitScript(() => localStorage.setItem('token', 'fixture.' + btoa(JSON.stringify({ user_id: 7 })) + '.local'))
  if (options.insecure) await page.addInitScript(() => Object.defineProperty(window, 'isSecureContext', { value: false }))
  const calls = []
  const skills = Object.entries(skillNames).map(([key, name]) => skill(key, name))
  const settings = {
    ...updated, provider: 'sub2api', protocol: 'chat_completions', use_proxy: false, enabled: !options.disabled, model: 'sample',
    base_url: 'https://example.org/v1', has_token: true, timeout_seconds: 10, max_concurrent: 1, per_minute: 5, per_day: 30,
  }
  let trials = 0
  await page.route('**/*', route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const api = pathname.replace('/api/v1/admin/', '')
    const body = req.postDataJSON()
    const method = req.method()
    const respond = (data, total) => route.fulfill({ json: {
      code: 200, data, ...(total ? { pagination: { page: 1, per_page: 20, total } } : {}),
    } })
    const fail = (status, message = '操作失败') => route.fulfill({ status, json: { code: status, message } })
    if (api === 'me/permissions') return respond({ permissions })
    if (path === 'pages' && method === 'GET' && api === 'pages') return respond([])
    calls.push({ api, method, body, query: Object.fromEntries(searchParams) })
    if (options.correction && (api.startsWith('ai-corrections/') || api === skillPath + '/policy-correction/test' ||
        api.startsWith(skillPath + '/policy-correction/articles'))) {
      return options.correction({ api, method, body, respond, fail, route })
    }
    if (options.policy && api.startsWith('ai-policies')) return options.policy({ api, method, body, respond, fail })
    if (options.site && (api === 'site-config' || api === 'ai-writing/knowledge/settings')) {
      return options.site({ api, method, body, respond, fail })
    }
    if (api === 'permissions') return respond(catalog)
    if (api === 'roles') return respond([role])
    if (api === 'users') return respond([user], 1)
    if (api === 'roles/1' || api === 'users/1') {
      if (options.incomplete) return respond({})
      return respond(api === 'roles/1' ? {
        ...role,
        permission_codes: [...ai, ...siteCodes],
      } : {
        user,
        permission_overrides: [catalog[0], catalog.at(-1)].map(permission => ({
          permission,
          effect: 'deny',
        })),
      })
    }
    if (api === 'ai-settings/test') {
      return respond({ test_ticket: 'ticket', latency_ms: 110, expires_at: new Date(Date.now() + 300000).toISOString() })
    }
    if (api === 'ai-settings') {
      if (method === 'PUT') {
        settings.enabled = body.action === 'apply'
        if (body.action === 'clear_token') settings.has_token = false
        if (settings.enabled) {
          settings.has_token = true
          settings.use_proxy = body.use_proxy ?? false
          for (const key of ['provider', 'base_url', 'model', 'reasoning_effort', 'timeout_seconds', 'max_concurrent', 'per_minute', 'per_day']) settings[key] = body[key]
        }
      }
      return respond({ ...settings, proxy_available: !!options.proxyAvailable, sub2api_internal_base_url: options.internalBase || '' })
    }
    if (api === skillPath) return respond(skills.map(({ key, name, scope, active_version, draft_revision, has_draft }) =>
      ({ key, name, scope, active_version, draft_revision, has_draft, ...updated })))
    const [key, action, id] = api.startsWith(skillPath + '/') ? api.slice(skillPath.length + 1).split('/') : []
    const item = skills.find(row => row.key === key)
    if (!item) {
      errors.push('意外请求 ' + api)
      return fail(404)
    }
    if (action === 'versions') {
      const rows = [2, 1].map(version => ({
        version, key, edited_by: 2, published_by: 3, published_at: updated.updated_at, note: '版本 ' + version,
        dependencies: { 'writing-common': 1 }, suite_version: 1, rollback_from: 0, tests: {},
      }))
      if (id) return respond({ ...rows.find(row => row.version === Number(id)), rules: { markdown: id === '1' ? '旧版规则。' : active.markdown } })
      return respond(rows, rows.length)
    }
    if (action === 'draft') {
      item.draft_revision++
      item.tests = {}
      item.base_version = item.active_version
      item.has_draft = body.action === 'save'
      item.draft = body.rules || null
      if (options.conflict) {
        item.draft = { markdown: '其他用户的草稿。' }
        options.conflict = false
        return fail(409)
      }
    }
    if (action === 'test') {
      const { active_version, draft_revision, suite_version, dependencies, target, scene, stage } = body
      const required = Boolean(body.sample_id)
      if (required === Boolean(body.sample) || !['active', 'draft'].includes(target)) return fail(400)
      if (!item.samples.some(s => s.stage === stage && s.scene === scene && (!required || s.id === body.sample_id))) return fail(400)
      if (++trials === options.throttleAt) return fail(429)
      // 必测样例中模拟生效版缺少依据、草稿通过 SEO 检查，临时材料不参与评分。
      const summary = {
        ...updated,
        test_id: 'trial-' + trials,
        passed: required && target === 'draft',
        message: !required ? '测试完成，仅供核对，不计入发布检查'
          : target === 'draft' ? '通过本场景样例检查' : '应生成有依据、可同时采用的标题和描述',
      }
      if (required && target === 'draft') item.tests[body.sample_id] = summary
      return respond({ ...summary, active_version, draft_revision, suite_version, dependencies, target, scene, stage,
        sample_kind: required ? 'required' : 'custom',
        tests: item.tests, latency_ms: 16, result: {
        status: summary.passed ? 'suggested' : 'needs_review', reason: '理由', warnings: ['须人工核对'],
        issues: required ? [] : [{ field: 'body', quote: body.sample.body, reason: '请核实材料来源' }],
        basis: [{ source: 'body', quote: '核对材料。' }], focus: '核对要求',
        suggestion: { title: summary.passed ? '优化结果' : '不可展示', description: '依据公开材料' },
        apply: { both: { allowed: true, reason: '' } },
      } })
    }
    if (action === 'publish' || action === 'rollback') {
      item.draft_revision++
      item.active_version++
      item.active = action === 'publish' ? item.draft : { markdown: '旧版规则。' }
      if (action === 'publish') {
        item.has_draft = false
        item.draft = null
      }
      item.tests = {}
    }
    item.can_test = !options.offline
    return respond(item)
  })
  const button = name => page.getByRole('button', { name, exact: true })
  const visible = text => page.getByText(text, { exact: false }).first().waitFor()
  const tab = name => page.getByRole('tab', { name, exact: true }).click()
  const manage = name => page.locator('.el-table__row').filter({ hasText: name }).getByRole('button', { name: '管理' }).click()
  await page.goto(base + '/admin/' + path)
  return { page, button, visible, tab, calls, manage }
}

async function access() {
  for (const [path, title] of [['ai-settings', '无权管理 AI 模型设置'], ['ai-skills', '无权管理 AI 技能'], ['ai-policies', '无权管理 AI 政策知识库']]) {
    const { page, visible, calls } = await scenario(path, ['ai:seo', 'ai:publish', 'settings:write'])
    await visible(title)
    assert.deepEqual(calls, [])
    assert.equal(await page.locator('a[href*="/admin/ai-"]').count(), 0)
    await page.close()
  }
  for (const path of ['users', 'roles']) {
    const flags = { incomplete: true }
    const { page, visible, button, calls } = await scenario(path, [path + ':read', path + ':write'], flags)
    await button('编辑').click()
    await visible('权限失败，请重试')
    assert.equal(await page.locator('.el-drawer:visible').count(), 0)
    flags.incomplete = false
    await button('编辑').click()
    await visible('AI 文案助手')
    for (const permission of [...ai, ...siteCodes]) await visible(permission)
    for (const label of ['网站基础信息', '网站 SEO', '第三方集成', '咨询通知', '规范域名']) await visible(label)
    await button('保存').click()
    await visible(path === 'roles' ? '角色已更新' : '用户已更新')
    const payload = calls.find(row => row.method === 'PUT').body
    if (path === 'roles') assert.deepEqual(payload.permission_codes, [...ai, ...siteCodes])
    else assert.deepEqual(payload.permission_overrides, ['ai:manage', 'canonical:write'].map(permission_code => ({
      permission_code,
      effect: 'deny',
    })))
    await page.close()
  }
  console.log('AI 管理路由权限、角色和用户权限回显与加载失败保护通过')
}

async function httpSettings() {
  const { page, visible, button, calls } = await scenario('ai-settings', ['ai:manage'], { insecure: true, disabled: true })
  await visible('后台正在使用 HTTP')
  const address = page.getByPlaceholder('https://gateway.example/v1')
  const token = page.getByPlaceholder('请输入新 Token')
  const test = button('测试连接')
  const enable = button('保存并启用')
  for (const invalid of [
    'ftp://example.org/v1', 'https://user:pass@example.org/v1', 'http://example.org:/v1',
    'http://example.org:0/v1', 'https://example.org:65536/v1', 'https://example.org:abc/v1',
    'http://example.org/v1?key=value', 'https://example.org/v1#fragment',
  ]) {
    await address.fill(invalid)
    await token.fill('fixture-invalid-url')
    assert(await test.isDisabled(), invalid)
    assert(await enable.isDisabled(), invalid)
  }
  assert.equal(calls.filter(row => row.method !== 'GET').length, 0)

  // 仅改变协议也不能复用已保存的 Token。
  await address.fill('http://example.org/v1')
  await visible('模型网关使用 HTTP')
  assert.equal(await token.inputValue(), '')
  assert(await test.isDisabled())
  await token.fill('fixture-http-only')
  await test.click()
  await visible('测试通过')
  assert.equal(calls.at(-1).body.token_action, 'replace')
  assert(await enable.isEnabled())

  // 修改端口后丢弃刚输入的 Token 和上一次测试凭证。
  await address.fill('http://example.org:65535/v1')
  await visible('请求地址 · http://example.org:65535/v1/chat/completions')
  assert.equal(await token.inputValue(), '')
  assert(await test.isDisabled())
  await token.fill('fixture-new-port')
  assert(await enable.isDisabled())
  await test.click()
  await visible('测试通过')
  await enable.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.base_url, 'http://example.org:65535/v1')
  assert.equal(calls.at(-1).body.token, 'fixture-new-port')
  assert.equal(calls.at(-1).body.enabled, true)
  assert.equal(calls.at(-1).body.test_ticket, 'ticket')
  await address.fill('https://example.org:1/v1')
  await visible('请求地址 · https://example.org:1/v1/chat/completions')
  assert.equal(await page.getByText('模型网关使用 HTTP', { exact: false }).count(), 0)
  assert.equal(await token.inputValue(), '')
  await token.fill('fixture-https-port')
  await test.click()
  await visible('测试通过')
  await button('保存并应用').click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.base_url, 'https://example.org:1/v1')
  await page.close()
  console.log('HTTP 后台及网关风险提示、测试启用、协议和端口变更、非法地址保护通过')
}

async function reasoningSettings() {
  const { page, visible, button, calls } = await scenario('ai-settings', ['ai:manage'])
  await visible('原值不可查看')
  const select = async label => {
    await page.locator('.el-select').filter({ has: page.getByRole('combobox', { name: '推理强度' }) }).click()
    await page.getByRole('option', { name: label, exact: true }).click()
  }
  const apply = button('保存并应用')
  await select('中 (medium)')
  await visible('保存新档位后')
  assert(await apply.isDisabled())
  await button('测试连接').click()
  await visible('测试通过')
  assert.equal(calls.at(-1).body.reasoning_effort, 'medium')
  await select('高 (high)')
  assert(await apply.isDisabled())
  await button('测试连接').click()
  await visible('测试通过')
  await apply.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.reasoning_effort, 'high')
  assert.equal(calls.at(-1).body.token_action, 'keep')
  await page.reload()
  await page.locator('strong').filter({ hasText: '高 (high)' }).first().waitFor()
  await page.setViewportSize({ width: 390, height: 844 })
  await select('按任务使用默认值')
  await visible('政策纠错和纠错技能试跑使用极高（xhigh），SEO 等其他请求使用模型默认值。')
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
  await button('测试连接').click()
  await visible('测试通过')
  assert.equal(calls.at(-1).body.reasoning_effort, '')
  await apply.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.reasoning_effort, '')
  await page.close()
  console.log('推理强度试连、更换档位使旧凭证失效、保存回显及恢复任务默认值通过')
}

async function timeoutSettings() {
  const { page, visible, button, calls } = await scenario('ai-settings', ['ai:manage'], { disabled: true })
  await visible('请求超时可设为 1–480 秒')
  const timeout = page.getByRole('spinbutton', { name: '请求超时（秒）' })
  const enter = async seconds => {
    await timeout.fill(String(seconds))
    await timeout.press('Tab')
  }
  assert.equal(await timeout.inputValue(), '10')
  await enter(31)
  assert.equal(await timeout.inputValue(), '31')
  await enter(121)
  assert.equal(await timeout.inputValue(), '121')
  await enter(481)
  assert.equal(await timeout.inputValue(), '480')
  await button('测试连接').click()
  await visible('测试通过')
  assert.equal(calls.at(-1).body.timeout_seconds, 480)
  await button('保存并启用').click()
  await visible('立即停用')
  assert.equal(calls.at(-1).body.timeout_seconds, 480)
  await page.reload()
  await visible('立即停用')
  assert.equal(await timeout.inputValue(), '480')

  // 仅修改超时不改变已验证的连接，无需重新试连或提交测试凭证。
  await enter(0)
  assert.equal(await timeout.inputValue(), '1')
  await button('保存并应用').click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.timeout_seconds, 1)
  assert.equal(calls.at(-1).body.token_action, 'keep')
  assert(!Object.hasOwn(calls.at(-1).body, 'test_ticket'))
  assert.equal(calls.filter(row => row.api === 'ai-settings/test').length, 1)
  await page.close()
  console.log('模型超时 1–480 秒边界、480 秒试连与保存回显、仅改超时免试连通过')
}

async function settings() {
  const { page, visible, button, calls } = await scenario('ai-settings', ['ai:manage'])
  await visible('原值不可查看')
  await visible('后台正在使用 HTTP')
  assert.equal(await page.locator('input[type=password]').count(), 0)
  const test = button('测试连接')
  const apply = button('保存并应用')
  const address = page.getByPlaceholder('https://gateway.example/v1')
  const model = page.getByPlaceholder('请输入网关授权的模型 ID')
  await model.fill('candidate')
  assert(await apply.isDisabled())
  await test.click()
  await visible('测试通过')
  assert.equal(calls.at(-1).body.token_action, 'keep')
  assert(!Object.hasOwn(calls.at(-1).body, 'token'))
  await address.fill('https://new.example.org/v1')
  assert(await apply.isDisabled())
  assert(await test.isDisabled())
  const token = page.getByPlaceholder('请输入新 Token')
  await token.fill('fixture-only-token')
  await test.click()
  await visible('测试通过')
  assert.deepEqual(calls.at(-1).body, {
    provider: 'sub2api', protocol: 'chat_completions', base_url: 'https://new.example.org/v1',
    model: 'candidate', reasoning_effort: '', timeout_seconds: 10, token_action: 'replace', token: 'fixture-only-token',
  })
  await apply.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.test_ticket, 'ticket')
  assert.equal(await token.count(), 0)
  assert(!await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]).includes('fixture-only-token')))
  const quota = page.getByRole('spinbutton').last()
  await quota.fill('40')
  await quota.press('Tab')
  await apply.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.per_day, 40)
  assert(!Object.hasOwn(calls.at(-1).body, 'test_ticket'))
  assert.equal(await page.locator('.live-config').getByText(/版本/).count(), 0)
  assert(calls.every(row => !Object.hasOwn(row.body || {}, 'version')))
  await button('立即停用').click()
  await button('确定').click()
  await visible('已停用')
  assert.deepEqual(calls.at(-1).body, { action: 'disable' })
  await button('清除 Token').click()
  await button('确定').click()
  await visible('未配置')
  assert.deepEqual(calls.at(-1).body, { action: 'clear_token' })
  await page.close()
  console.log('模型设置凭据切换、测试凭证失效、额度、停用和清除通过')
}

async function modelRoutes() {
  const openAI = 'https://api.openai.com/v1'
  const flags = { proxyAvailable: true, internalBase: 'http://172.18.0.1:18080/v1' }
  const { page, visible, button, calls } = await scenario('ai-settings', ['ai:manage'], flags)
  const select = name => page.locator('.el-radio-group').getByText(name, { exact: true }).click()
  const address = page.getByPlaceholder('https://gateway.example/v1')
  const token = page.getByPlaceholder('请输入新 Token')
  const key = page.getByPlaceholder('请输入新 API Key')
  const test = button('测试连接')
  const apply = button('保存并应用')
  const live = page.locator('.live-config')

  // 渠道改变时，即使地址相同，也不能沿用未保存的 Token。
  await address.fill(openAI)
  await token.fill('fixture-gateway')
  await select('OpenAI（GPT）')
  await visible('单独申请的 OpenAI API Key')
  assert.equal(await page.getByRole('textbox', { name: 'API 基址' }).inputValue(), openAI)
  assert.equal(await key.inputValue(), '')
  assert(await test.isDisabled())
  await page.getByPlaceholder('请输入 OpenAI 模型 ID').fill('gpt-sample')
  await key.fill('fixture-api-key')
  await test.click()
  await visible('测试通过')
  const direct = {
    provider: 'openai', protocol: 'chat_completions', base_url: openAI, use_proxy: false,
    model: 'gpt-sample', reasoning_effort: '', timeout_seconds: 10, token_action: 'replace', token: 'fixture-api-key',
  }
  assert.deepEqual(calls.at(-1).body, direct)
  await select('服务器代理')
  assert(await apply.isDisabled())
  assert.equal(await key.inputValue(), direct.token)
  await test.click()
  await visible('测试通过')
  assert.deepEqual(calls.at(-1).body, { ...direct, use_proxy: true })
  await apply.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.use_proxy, true)
  assert.equal(calls.at(-1).body.test_ticket, 'ticket')
  await live.getByText('OpenAI · gpt-sample').waitFor()
  await live.getByText('服务器代理', { exact: true }).waitFor()
  assert.equal(await key.count(), 0)

  // 服务器撤销代理后禁止静默回退。手动切回直连要重测，无需重填已保存的 Key。
  flags.proxyAvailable = false
  await button('重新加载').click()
  await visible('已选代理不可用')
  await visible('AI_OPENAI_PROXY_URL')
  const proxy = page.getByRole('radio', { name: '服务器代理' })
  assert(await proxy.isChecked())
  assert(await proxy.isDisabled())
  assert(await test.isDisabled())
  assert(await apply.isDisabled())
  await select('直连')
  assert(await apply.isDisabled())
  assert.equal(await key.count(), 0)
  await test.click()
  await visible('测试通过')
  assert.deepEqual(calls.at(-1).body, {
    provider: 'openai', protocol: 'chat_completions', base_url: openAI, use_proxy: false,
    model: 'gpt-sample', reasoning_effort: '', timeout_seconds: 10, token_action: 'keep',
  })
  await apply.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  assert.equal(calls.at(-1).body.use_proxy, false)
  assert.equal(calls.at(-1).body.token_action, 'keep')
  assert.equal(calls.at(-1).body.test_ticket, 'ticket')

  await select('Sub2API')
  await address.fill('https://example.org/v1')
  await token.fill('fixture-public')
  await button('使用内网基址').click()
  assert.equal(await address.inputValue(), flags.internalBase)
  assert.equal(await token.inputValue(), '')
  await visible('模型网关使用 HTTP')
  assert(await test.isDisabled())
  await token.fill('fixture-internal')
  await test.click()
  await visible('测试通过')
  assert.deepEqual(calls.at(-1).body, {
    provider: 'sub2api', protocol: 'chat_completions', base_url: flags.internalBase,
    model: 'gpt-sample', reasoning_effort: '', timeout_seconds: 10, token_action: 'replace', token: 'fixture-internal',
  })
  await apply.click()
  await page.getByText('有未保存修改').waitFor({ state: 'hidden' })
  await live.getByText('内网直连').waitFor()
  assert(!Object.hasOwn(calls.at(-1).body, 'use_proxy'))
  assert.equal(calls.at(-1).body.base_url, flags.internalBase)
  flags.internalBase = ''
  await button('重新加载').click()
  await visible('AI_SUB2API_INTERNAL_BASE_URL')
  assert.equal(await button('使用内网基址').count(), 0)
  await live.getByText('内网预设不可用').waitFor()
  assert(await test.isDisabled())
  assert(await apply.isDisabled())
  await address.fill('https://example.org/v1')
  await token.fill('fixture-public')
  assert(await test.isEnabled())
  await page.close()
  console.log('OpenAI 固定基址、代理切换与失效保护、跨渠道凭据隔离、Sub2API 内网预设通过')
}

async function confirmRelease(page, action) {
  const dialog = page.getByRole('dialog', { name: action })
  await dialog.waitFor()
  const button = dialog.getByRole('button', { name: action, exact: true })
  assert(await button.isDisabled())
  await dialog.locator('textarea').fill('已核对差异与受影响范围')
  await dialog.locator('.el-checkbox').click()
  await button.click()
}

// policyTrials 在模拟接口中检查历史原稿、当前稿、页面临时结果与独立发布。
async function policyTrials() {
  const path = skillPath + '/policy-correction'
  const article = {
    id: 1077,
    title: '政策条件示例',
    status: 'draft',
    page_type: 'news',
  }
  const task = {
    id: 60,
    title: '历史标题',
    page_id: 1077,
    status: 'partial',
    count: 1,
    created_at: '2026-11-09T20:00:00Z',
    stale: true,
  }
  const finding = {
    quote: '包括 A',
    fix: '包括 A 与 B',
    line: 1,
    problem: '历史报告补充了条件',
    basis: '当时引用的依据',
    priority: '补限定',
    sources: [{
      title: '主管机关原文',
      url: 'https://example.gov/rule',
      excerpt: '示例条件摘录',
    }],
    id: 171,
    decision: 'ignored',
  }
  const side = {
    status: 'completed',
    calls: 2,
    charged: 2,
    tokens: 123,
    result: {
      findings: [],
      limits: [],
      reviews: [{
        ...finding,
        action: 'discard',
        reason: '原文没有声称充分条件',
      }],
    },
  }
  let latest = null
  let attempts = 0
  let release
  // correction 用分帧进度模拟正常完成、重启断流和手动停止。
  async function correction({ api, body, respond, route }) {
    if (api === path + '/articles') return respond([article], 1)
    if (api === path + '/articles/1077/revision') return respond({ base_revision: 'saved-revision' })
    if (api === 'ai-corrections/pages/1077/history') return respond({
      items: [task],
      total: 1,
    })
    if (api === 'ai-corrections/tasks/60') return respond({
      ...task,
      lines: ['历史标题', '条件包括 A'],
      after: ['历史标题', '条件包括 A 与 B'],
      limits: ['旧报告的链接限制'],
      findings: [finding],
    })
    if (api === path + '/test') {
      attempts++
      latest = body
      const header = {
        ...body,
        page_id: 1077,
        check_date: '2026-11-10',
        status: 'running',
        model: '模拟模型',
        draft: { status: 'queued' },
      }
      const frames = [{
        ...header,
        lines: ['标题', '条件包括 A'],
        ...(body.mode === 'both' ? { active: { status: 'running' } } : {}),
      }]
      if (body.mode === 'both') frames.push({
        ...header,
        active: side,
      })
      if (attempts === 5) await new Promise(resolve => { release = resolve })
      if (attempts !== 4) frames.push({
        ...header,
        status: 'completed',
        draft: attempts === 1 ? side : { ...side, calls: 1, charged: 1, result: { proposed: 2, findings: [], limits: [] } },
      })
      return route.fulfill({
        contentType: 'text/event-stream',
        body: ': heartbeat\n\n' + frames.map(frame => 'data: ' + JSON.stringify(frame) + '\n\n').join(''),
      })
    }
    throw Error(api)
  }
  const { page, button, tab, visible, manage, calls } = await scenario('ai-skills',
    ['ai:skills', 'ai:publish', 'pages:read', 'pages:write', 'ai:seo', 'ai:body'], { correction })
  await manage('政策纠错')
  await visible('人工确认发布')
  assert.equal(await page.getByText('查看全文核查模板', { exact: true }).count(), 0)
  await page.getByText('查看初始规则', { exact: true }).click()
  await button('载入初始规则').click()
  assert.equal(await page.getByLabel('Markdown 规则').inputValue(), '内置政策纠错')
  await button('放弃本地修改').click()
  assert.equal(await page.getByLabel('Markdown 规则').inputValue(), '旧草稿')
  assert.equal(await page.locator('.editor textarea').count(), 1)
  assert.equal(await button('发布草稿').isEnabled(), true)
  await tab('测试技能')
  await page.getByRole('combobox', { name: '选择纠错文章' }).fill('1077')
  await page.getByRole('option', { name: /政策条件示例/ }).click()
  await button('#60 原稿').waitFor()
  assert.equal(calls.some(row => row.api.endsWith('/revision') || row.api.endsWith('/tasks/60')), false)
  assert(calls.some(row => row.api === path + '/articles' && row.query.per_page === '20' && row.query.id === '1077'))
  await button('#60 原稿').click()
  await visible('使用 #60 当时的原稿')
  assert.equal(attempts, 0)
  await button('测试草稿 · 1 次审核').click()
  await visible('历史报告补充了条件')
  await visible('已忽略')
  await visible('接入前固定规则')
  await visible('无最终修改建议')
  await page.getByText('进入终审的候选（1）').click()
  await visible('原文没有声称充分条件')
  assert.equal(attempts, 1)
  assert.equal(latest.task_id, 60)
  const first = calls.find(row => row.api === path + '/test').body
  assert.deepEqual(Object.keys(first).sort(), ['active_version', 'client_request_id', 'draft_revision', 'mode', 'task_id'])
  assert.equal(await page.evaluate(() => sessionStorage.getItem('policy-trial:pending:7')), null)
  await tab('编辑技能')
  await page.getByLabel('Markdown 规则').fill('无标题新草稿')
  await button('保存草稿').click()
  await visible('草稿修订 4')
  await tab('测试技能')
  await visible('使用 #60 当时的原稿')
  await visible('与当前版本不同')
  await button('对比生效版与草稿 · 2 次审核').click()
  await page.getByText('原报告 #60 的范围与写回限制（1）').click()
  await visible('旧报告的链接限制')
  await visible('模型提出 2 条 · 最终可用 0 条')
  assert.equal(latest.task_id, 60)
  assert.equal(latest.mode, 'both')
  assert.equal(await page.getByText('核查范围与限制（0）').count(), 2)
  await button('当前已保存稿').click()
  await visible('使用当前已保存稿')
  await button('对比生效版与草稿 · 2 次审核').click()
  await visible('测试结果 · 文章 1077 · 当前已保存稿')
  await visible('2 次新审核')
  assert.equal(latest.base_revision, 'saved-revision')
  assert.equal(latest.draft_revision, 4)
  assert.equal(latest.mode, 'both')
  assert.equal(attempts, 3)
  await button('测试草稿 · 1 次审核').click()
  await visible('测试连接中断，请重新测试')
  assert.equal(attempts, 4)
  const sent = page.waitForRequest(req => req.url().endsWith('/policy-correction/test'))
  await button('测试草稿 · 1 次审核').click()
  await sent
  await button('停止测试').waitFor()
  assert.equal(attempts, 5)
  assert(await button('测试草稿 · 1 次审核').isDisabled())
  await button('停止测试').click()
  release()
  await button('测试草稿 · 1 次审核').click()
  await visible('测试结果 · 文章 1077 · 当前已保存稿')
  await visible('无最终修改建议')
  assert.equal(attempts, 6)
  // 刷新只恢复已保存的技能与团队草稿，不重发测试，不取回上一次内容。
  await page.reload()
  await manage('政策纠错')
  await tab('测试技能')
  await page.getByRole('combobox', { name: '选择纠错文章' }).waitFor()
  assert.equal(await page.locator('.policy-trials .result').count(), 0)
  assert.equal(await page.getByText('最近一次测试').count(), 0)
  assert.equal(attempts, 6)
  assert(!calls.some(row => row.api.includes('/trials')))
  await button('发布草稿').click()
  await confirmRelease(page, '确认发布')
  await visible('生效版 v3')
  const published = calls.find(row => row.api === path + '/publish')
  assert.deepEqual(Object.keys(published.body).sort(), ['active_version', 'draft_revision', 'note', 'reviewed'])
  await page.close()
  console.log('纠错原稿按需加载、临时技能测试、断流与取消、候选与限制、版本隔离和人工发布通过')
}

async function longSkillDraft() {
  const { page, button, visible, manage, calls } = await scenario('ai-skills', ['ai:skills'])
  await manage('SEO 优化')
  const editor = page.getByLabel('Markdown 规则')
  const markdown = '## 检查方法\n' + '根据本页内容核对表述。'.repeat(2300) + '\n完整保留最后一条要求。'
  await editor.fill('   ')
  assert(await button('保存草稿').isDisabled())
  await editor.fill(markdown)
  await visible(markdown.length + ' 字符')
  await button('保存草稿').click()
  await visible('草稿修订 4')
  assert.equal(calls.at(-1).body.rules.markdown, markdown)
  assert.equal(await editor.inputValue(), markdown)
  await page.close()
  console.log('长 Markdown 技能完整保存、回显与空白保护通过')
}

async function publishing() {
  const flags = { conflict: true }
  const { page, button, visible, tab, manage, calls } = await scenario('ai-skills', ['ai:skills', 'ai:publish'], flags)
  await manage('SEO 优化')
  const steps = page.getByLabel('Markdown 规则')
  await page.getByText('查看初始规则', { exact: true }).click()
  await button('载入初始规则').click()
  assert.match(await steps.inputValue(), /内置SEO 优化/)
  assert.equal(calls.filter(row => row.method !== 'GET').length, 0)
  await button('放弃本地修改').click()
  assert.equal(await steps.inputValue(), active.markdown)
  await steps.fill('本地修改。')
  await button('保存草稿').click()
  await visible('其他用户的草稿。')
  assert.equal(await steps.inputValue(), '本地修改。')
  await button('保留本地文本，按最新版本继续编辑').click()
  await button('保存草稿').click()
  await visible('草稿修订 5')
  assert.deepEqual(calls.at(-1).body, { action: 'save', active_version: 2, draft_revision: 4, rules: { markdown: '本地修改。' } })
  await tab('测试技能')
  assert(await button('发布草稿').isDisabled())
  await button('对比生效版与草稿 · 6 次').click()
  await visible('必测进度 · 3 / 3')
  await visible('标题 · 优化结果')
  assert.equal(await page.getByText('不可展示', { exact: false }).count(), 0)
  const versions = { active_version: 2, draft_revision: 5, dependencies: { 'writing-common': 2 }, suite_version: 5 }
  assert.deepEqual(calls.filter(row => row.api.endsWith('/test')).map(row => row.body),
    seoSamples.flatMap(({ scene, id }) => ['active', 'draft'].map(target => ({ ...versions, target, stage: 'seo', scene, sample_id: id }))))
  await page.getByRole('combobox', { name: '选择材料' }).press('Enter')
  const custom = page.getByRole('option', { name: '临时材料' })
  await custom.waitFor()
  assert.equal(await page.getByRole('option').count(), seoSamples.length + 2)
  await custom.click()
  await page.getByRole('combobox', { name: '测试场景' }).press('Enter')
  await page.getByRole('option', { name: 'SEO · 新闻资讯', exact: true }).click()
  // 临时测试必须与文章优化使用相同正文，不得选段或按旧上限截取。
  const sample = {
    subject: '',
    title: '',
    description: '',
    body: '材料。'.repeat(1400) + '仅限本期。',
    page_type: 'news',
  }
  await page.getByLabel('正文或类目介绍').fill(sample.body)
  await button('对比生效版与草稿 · 2 次').click()
  await page.getByText('已完成 · 不参与必测', { exact: false }).nth(1).waitFor()
  await visible('请核实材料来源')
  await visible('必测进度 · 3 / 3')
  assert.deepEqual(calls.filter(row => row.api.endsWith('/test')).slice(6).map(row => row.body),
    ['active', 'draft'].map(target => ({ ...versions, target, stage: 'seo', scene: 'seo-news', sample })))
  await button('发布草稿').click()
  await confirmRelease(page, '确认发布')
  await visible('生效版 v3')
  assert.deepEqual(calls.at(-1).body, { ...versions, note: '已核对差异与受影响范围', reviewed: true, test_ids: ['trial-2', 'trial-4', 'trial-6'] })
  await page.close()
  console.log('初始规则本地导入、并发冲突保留、双版本对比、临时测试保留必测凭证与审核发布通过')
}

async function rollback() {
  const { page, button, visible, tab, manage, calls } = await scenario('ai-skills', ['ai:skills', 'ai:publish'], { offline: true })
  await manage('SEO 优化')
  await page.getByLabel('Markdown 规则').fill('回滚前草稿。')
  await button('保存草稿').click()
  await visible('草稿修订 4')
  await tab('测试技能')
  assert(await button('仅测草稿 · 3 次').isDisabled())
  await tab('版本历史')
  await button('回滚').click({ trial: true })
  assert.deepEqual(calls.at(-1).query, { page: '1', per_page: '20' })
  await button('查看规则差异').click()
  await visible('旧版规则。')
  await button('回滚').click()
  await visible('搭配版本已变化')
  await confirmRelease(page, '确认回滚')
  await visible('草稿基于旧版')
  assert.equal(calls.at(-1).body.target_version, 1)
  assert.equal(await page.getByLabel('Markdown 规则').inputValue(), '回滚前草稿。')
  await button('保存草稿').click()
  await button('确定').click()
  await visible('草稿修订 6')
  await button('丢弃共享草稿').click()
  await button('确定').click()
  await visible('无共享草稿')
  assert.deepEqual(calls.at(-1).body, { action: 'discard', active_version: 3, draft_revision: 6 })
  assert.equal(calls.filter(row => row.api.endsWith('/test')).length, 0)
  await page.close()
  console.log('技能历史版本比较、模型停用时回滚、保留和丢弃团队草稿通过')
}

async function common() {
  const { page, button, visible, tab, manage, calls } = await scenario('ai-skills', ['ai:skills'], { throttleAt: 6 })
  for (const name of Object.values(skillNames)) await visible(name)
  await manage('通用文案规范')
  await page.getByLabel('Markdown 规则').fill('核对事实。')
  await button('保存草稿').click()
  await visible('草稿修订 4')
  await tab('测试技能')
  await button('对比生效版与草稿 · 6 次').click()
  await visible('继续剩余 1 次')
  const trials = () => calls.filter(row => row.api.endsWith('/test'))
  assert.equal(trials().length, 6)
  await visible('必测进度 · 2 / 3')
  await button('继续剩余 1 次').click()
  await visible('必测进度 · 3 / 3')
  assert.equal(trials().length, 7)
  assert.equal(await button('发布草稿').count(), 0)
  await page.getByRole('combobox', { name: '选择材料' }).press('Enter')
  await page.getByRole('option', { name: '临时材料' }).click()
  await page.getByRole('combobox', { name: '测试场景' }).press('Enter')
  await page.getByRole('option', { name: 'SEO · 普通页面', exact: true }).click()
  await page.getByLabel('正文或类目介绍').fill('仅用公开信息。请联系 13812345678。')
  await button('仅测草稿 · 1 次').click()
  await visible('已完成 · 不参与必测')
  await visible('需核实 · 理由')
  assert.equal(await page.getByText('标题 · 优化结果').count(), 0)
  const temp = trials().at(-1).body
  assert.equal(temp.scene, 'seo-page')
  assert.equal(temp.stage, 'seo')
  assert(!Object.hasOwn(temp, 'sample_id'))
  assert.equal(temp.sample.page_type, 'default')
  assert(!temp.sample.body.includes('13812345678'))
  await tab('版本历史')
  await visible('版本 1')
  assert.equal(await button('回滚').count(), 0)
  await page.close()
  console.log('共用规范分场景测试、限流后手动继续、临时材料脱敏及发布权限通过')
}

try {
  for (let i = 0; i < 100; i++) {
    if (server && server.exitCode !== null) throw new Error('Nuxt 启动失败，请先在 frontend/ 构建')
    if (await fetch(base + '/admin/ai-skills', { redirect: 'manual', signal: AbortSignal.timeout(3000) }).then(r => r.ok, () => false)) break
    if (i === 99) throw new Error('等待 Nuxt 就绪超时')
    await sleep(100)
  }
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  await access()
  await testAIRequestTimeouts(scenario)
  await testPolicies(scenario)
  await httpSettings()
  await reasoningSettings()
  await timeoutSettings()
  await settings()
  await modelRoutes()
  await longSkillDraft()
  await publishing()
  await policyTrials()
  await rollback()
  await common()
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  server?.kill()
}
