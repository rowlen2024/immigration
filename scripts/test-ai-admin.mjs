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
const active = { steps: '核对材料。', requirements: '避免重复。', positive_example: '', negative_example: '' }
const skillNames = {
  'writing-common': '通用写作规范', 'writing-create': '文章创作', 'writing-optimize': '全文优化',
  'writing-review': '事实审核', 'writing-revise': '自动修订', 'writing-seo': 'SEO 优化',
}
const skillPath = 'ai-writing/skills'
function sample(stage, scene) {
  return {
    id: stage + '-' + scene + '-demo', stage, scene, name: '虚构样例 ' + scene, input: {
      subject: '公开页面', title: '指南', description: '说明', excerpt: '核对材料。',
      ...(scene === 'seo-category' ? {} : { page_type: scene === 'seo-news' ? 'news' : 'default' }),
    },
  }
}
const seoSamples = ['seo-page', 'seo-news', 'seo-category'].map(scene => sample('seo', scene))
const articles = stage => [sample(stage, 'seo-page'), sample(stage, 'seo-news')]
function skill(key, name) {
  const samples = {
    'writing-common': [sample('create', 'seo-page'), sample('optimize', 'seo-news'), ...seoSamples],
    'writing-create': [...articles('plan'), ...articles('create')],
    'writing-optimize': [...articles('plan'), ...articles('optimize')],
    'writing-review': [...articles('review'), ...articles('recheck')],
    'writing-revise': articles('revise'),
    'writing-seo': seoSamples,
  }
  return {
    key, name, scope: '影响范围 ' + name, active_version: 2, draft_revision: 3, base_version: 2,
    model_settings_version: 4, suite_version: 1, dependencies: key === 'writing-common'
      ? Object.fromEntries(Object.keys(skillNames).slice(1).map(k => [k, 2])) : { 'writing-common': 2 },
    initial: { ...active, steps: '初版' + name }, has_draft: false, active, draft: null, can_test: true, tests: {}, ...updated,
    samples: samples[key],
  }
}

async function scenario(path, permissions, options = {}) {
  const page = await browser.newPage({ viewport: { width: 1360, height: 960 } })
  page.setDefaultTimeout(devPort ? 20000 : 8500)
  page.on('pageerror', err => errors.push(err.message))
  await page.addInitScript(() => localStorage.setItem('token', 'local-fixture'))
  if (options.insecure) await page.addInitScript(() => Object.defineProperty(window, 'isSecureContext', { value: false }))
  const calls = []
  const skills = Object.entries(skillNames).map(([key, name]) => skill(key, name))
  const settings = {
    ...updated, version: 1, provider: 'sub2api', protocol: 'chat_completions', use_proxy: false, enabled: !options.disabled, model: 'sample',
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
      if (options.conflict) return fail(409)
      return respond({ test_ticket: 'ticket', latency_ms: 110, expires_at: new Date(Date.now() + 300000).toISOString() })
    }
    if (api === 'ai-settings') {
      if (method === 'PUT') {
        settings.version++
        settings.enabled = body.action === 'apply'
        if (body.action === 'clear_token') settings.has_token = false
        if (settings.enabled) {
          settings.has_token = true
          settings.use_proxy = body.use_proxy ?? false
          for (const key of ['provider', 'base_url', 'model', 'timeout_seconds', 'max_concurrent', 'per_minute', 'per_day']) settings[key] = body[key]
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
        dependencies: { 'writing-common': 1 }, model_settings_version: 3, suite_version: 1, rollback_from: 0, tests: {},
      }))
      if (id) return respond({ ...rows.find(row => row.version === Number(id)), rules: { ...active, steps: id === '1' ? '旧版规则。' : active.steps } })
      return respond(rows, rows.length)
    }
    if (action === 'draft') {
      item.draft_revision++
      item.tests = {}
      item.base_version = item.active_version
      item.has_draft = body.action === 'save'
      item.draft = body.rules || null
      if (options.conflict) {
        item.draft = { ...active, steps: '其他用户的草稿。' }
        options.conflict = false
        return fail(409)
      }
    }
    if (action === 'test') {
      const { active_version, draft_revision, model_settings_version, suite_version, dependencies, target, scene, stage } = body
      const required = Boolean(body.sample_id)
      if (required === Boolean(body.sample) || !['active', 'draft'].includes(target)) return fail(400)
      if (!item.samples.some(s => s.stage === stage && s.scene === scene && (!required || s.id === body.sample_id))) return fail(400)
      if (++trials === options.throttleAt) return fail(429)
      const summary = { ...updated, test_id: 'trial-' + trials, passed: required && target === 'draft',
        message: required ? '已核对事实' : '试跑完成，仅供核对，不计入发布检查' }
      if (required && target === 'draft') item.tests[body.sample_id] = summary
      return respond({ ...summary, active_version, draft_revision, model_settings_version, suite_version, dependencies, target, scene, stage,
        preview: stage === 'seo' ? undefined : '本次阶段预览 ' + stage,
        sample_kind: required ? 'required' : 'custom',
        tests: item.tests, latency_ms: 16, result: {
        status: summary.passed ? 'suggested' : 'needs_review', reason: '理由', warnings: ['须人工核对'],
        issues: required ? [] : [{ field: 'excerpt', quote: body.sample.excerpt, reason: '请核实材料来源' }],
        basis: [{ source: 'excerpt', quote: '核对材料。' }], focus: '核对要求',
        suggestion: { title: summary.passed ? '优化结果' : '不可展示', description: '依据公开材料' },
        apply: { both: { allowed: true, reason: '' } },
      } })
    }
    if (action === 'publish' || action === 'rollback') {
      item.draft_revision++
      item.active_version++
      item.active = action === 'publish' ? item.draft : { ...active, steps: '旧版规则。' }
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
  await visible('版本 2')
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
  await visible('版本 3')
  assert.equal(calls.at(-1).body.base_url, 'https://example.org:1/v1')
  await page.close()
  console.log('HTTP 后台及网关风险提示、测试启用、协议和端口变更、非法地址保护通过')
}

async function timeoutSettings() {
  const { page, visible, button, calls } = await scenario('ai-settings', ['ai:manage'], { disabled: true })
  await visible('请求超时可设为 1–120 秒')
  const timeout = page.getByRole('spinbutton', { name: '请求超时（秒）' })
  const enter = async seconds => {
    await timeout.fill(String(seconds))
    await timeout.press('Tab')
  }
  assert.equal(await timeout.inputValue(), '10')
  await enter(31)
  assert.equal(await timeout.inputValue(), '31')
  await enter(121)
  assert.equal(await timeout.inputValue(), '120')
  await button('测试连接').click()
  await visible('测试通过')
  assert.equal(calls.at(-1).body.timeout_seconds, 120)
  await button('保存并启用').click()
  await visible('版本 2')
  assert.equal(calls.at(-1).body.timeout_seconds, 120)
  await page.reload()
  await visible('版本 2')
  assert.equal(await timeout.inputValue(), '120')

  // 仅修改超时不改变已验证的连接，无需重新试连或提交测试凭证。
  await enter(0)
  assert.equal(await timeout.inputValue(), '1')
  await button('保存并应用').click()
  await visible('版本 3')
  assert.equal(calls.at(-1).body.timeout_seconds, 1)
  assert.equal(calls.at(-1).body.token_action, 'keep')
  assert(!Object.hasOwn(calls.at(-1).body, 'test_ticket'))
  assert.equal(calls.filter(row => row.api === 'ai-settings/test').length, 1)
  await page.close()
  console.log('模型超时 1–120 秒边界、120 秒试连与保存回显、仅改超时免试连通过')
}

async function settings() {
  const flags = {}
  const { page, visible, button, calls } = await scenario('ai-settings', ['ai:manage'], flags)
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
    version: 1, provider: 'sub2api', protocol: 'chat_completions', base_url: 'https://new.example.org/v1',
    model: 'candidate', timeout_seconds: 10, token_action: 'replace', token: 'fixture-only-token',
  })
  await apply.click()
  await visible('版本 2')
  assert.equal(calls.at(-1).body.test_ticket, 'ticket')
  assert.equal(await token.count(), 0)
  assert(!await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]).includes('fixture-only-token')))
  const quota = page.getByRole('spinbutton').last()
  await quota.fill('40')
  await quota.press('Tab')
  await apply.click()
  await visible('版本 3')
  assert.equal(calls.at(-1).body.per_day, 40)
  assert(!Object.hasOwn(calls.at(-1).body, 'test_ticket'))
  flags.conflict = true
  await model.fill('outdated')
  await test.click()
  await visible('设置已被其他人更新')
  assert(await apply.isDisabled())
  await button('立即停用').click()
  await button('确定').click()
  await visible('已停用')
  assert.deepEqual(calls.at(-1).body, { action: 'disable', version: 3 })
  await button('清除 Token').click()
  await button('确定').click()
  await visible('未配置')
  assert.deepEqual(calls.at(-1).body, { action: 'clear_token', version: 4 })
  await page.close()
  console.log('模型设置凭据切换、测试凭证失效、额度、冲突、停用和清除通过')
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
  assert.equal(await page.locator('input[readonly]').inputValue(), openAI)
  assert.equal(await key.inputValue(), '')
  assert(await test.isDisabled())
  await page.getByPlaceholder('请输入 OpenAI 模型 ID').fill('gpt-sample')
  await key.fill('fixture-api-key')
  await test.click()
  await visible('测试通过')
  const direct = {
    version: 1, provider: 'openai', protocol: 'chat_completions', base_url: openAI, use_proxy: false,
    model: 'gpt-sample', timeout_seconds: 10, token_action: 'replace', token: 'fixture-api-key',
  }
  assert.deepEqual(calls.at(-1).body, direct)
  await select('服务器代理')
  assert(await apply.isDisabled())
  assert.equal(await key.inputValue(), direct.token)
  await test.click()
  await visible('测试通过')
  assert.deepEqual(calls.at(-1).body, { ...direct, use_proxy: true })
  await apply.click()
  await visible('版本 2')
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
    version: 2, provider: 'openai', protocol: 'chat_completions', base_url: openAI, use_proxy: false,
    model: 'gpt-sample', timeout_seconds: 10, token_action: 'keep',
  })
  await apply.click()
  await visible('版本 3')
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
    version: 3, provider: 'sub2api', protocol: 'chat_completions', base_url: flags.internalBase,
    model: 'gpt-sample', timeout_seconds: 10, token_action: 'replace', token: 'fixture-internal',
  })
  await apply.click()
  await visible('版本 4')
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

async function publishing() {
  const flags = { conflict: true }
  const { page, button, visible, tab, manage, calls } = await scenario('ai-skills', ['ai:skills', 'ai:publish'], flags)
  await manage('SEO 优化')
  const steps = page.getByLabel('内容判断步骤')
  await page.getByText('查看 v1 初版规则', { exact: true }).click()
  await button('载入初版规则').click()
  assert.match(await steps.inputValue(), /初版SEO 优化/)
  assert.equal(calls.filter(row => row.method !== 'GET').length, 0)
  await button('放弃本地修改').click()
  assert.equal(await steps.inputValue(), active.steps)
  await steps.fill('本地修改。')
  await button('保存草稿').click()
  await visible('其他用户的草稿。')
  assert.equal(await steps.inputValue(), '本地修改。')
  await button('保留本地文本，按最新版本继续编辑').click()
  await button('保存草稿').click()
  await visible('草稿修订 5')
  assert.deepEqual(calls.at(-1).body, { action: 'save', active_version: 2, draft_revision: 4, rules: { ...active, steps: '本地修改。' } })
  await tab('测试对比')
  assert(await button('发布草稿').isDisabled())
  await button('对比生效版与草稿 · 6 次').click()
  await visible('必测进度 · 3 / 3')
  await visible('标题 · 优化结果')
  assert.equal(await page.getByText('不可展示', { exact: false }).count(), 0)
  const versions = { active_version: 2, draft_revision: 5, dependencies: { 'writing-common': 2 }, model_settings_version: 4, suite_version: 1 }
  assert.deepEqual(calls.filter(row => row.api.endsWith('/test')).map(row => row.body),
    seoSamples.flatMap(({ scene, id }) => ['active', 'draft'].map(target => ({ ...versions, target, stage: 'seo', scene, sample_id: id }))))
  await page.getByRole('combobox', { name: '选择材料' }).press('Enter')
  const custom = page.getByRole('option', { name: '临时材料' })
  await custom.waitFor()
  assert.equal(await page.getByRole('option').count(), seoSamples.length + 2)
  await custom.click()
  await page.getByRole('combobox', { name: '试跑阶段和场景' }).press('Enter')
  await page.getByRole('option', { name: 'SEO · 新闻资讯', exact: true }).click()
  const sample = { subject: '', title: '', description: '', excerpt: '核对材料。', page_type: 'news' }
  await page.getByLabel('正文或类目介绍').fill(sample.excerpt)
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
  console.log('初版规则本地导入、并发冲突保留、双版本对比、临时试跑保留必测凭证与审核发布通过')
}

async function rollback() {
  const { page, button, visible, tab, manage, calls } = await scenario('ai-skills', ['ai:skills', 'ai:publish'], { offline: true })
  await manage('SEO 优化')
  await page.getByLabel('内容判断步骤').fill('回滚前草稿。')
  await button('保存草稿').click()
  await visible('草稿修订 4')
  await tab('测试对比')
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
  assert.equal(await page.getByLabel('内容判断步骤').inputValue(), '回滚前草稿。')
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
  const { page, button, visible, tab, manage, calls } = await scenario('ai-skills', ['ai:skills'], { throttleAt: 10 })
  for (const name of Object.values(skillNames)) await visible(name)
  await manage('通用写作规范')
  await page.getByLabel('写作要求').fill('核对事实。')
  await button('保存草稿').click()
  await visible('草稿修订 4')
  await tab('测试对比')
  await button('对比生效版与草稿 · 10 次').click()
  await visible('本次阶段预览 create')
  await visible('继续剩余 1 次')
  const trials = () => calls.filter(row => row.api.endsWith('/test'))
  assert.equal(trials().length, 10)
  await visible('必测进度 · 4 / 5')
  await button('继续剩余 1 次').click()
  await visible('必测进度 · 5 / 5')
  assert.equal(trials().length, 11)
  assert.equal(await button('发布草稿').count(), 0)
  await page.getByRole('combobox', { name: '选择材料' }).press('Enter')
  await page.getByRole('option', { name: '临时材料' }).click()
  await page.getByRole('combobox', { name: '试跑阶段和场景' }).press('Enter')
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
  assert(!temp.sample.excerpt.includes('13812345678'))
  await tab('版本历史')
  await visible('版本 1')
  assert.equal(await button('回滚').count(), 0)
  await page.close()
  console.log('共用规范分场景试跑、限流后手动继续、临时材料脱敏及发布权限通过')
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
  await timeoutSettings()
  await settings()
  await modelRoutes()
  await publishing()
  await rollback()
  await common()
  assert.deepEqual(errors, [])
} finally {
  await browser?.close()
  server?.kill()
}
