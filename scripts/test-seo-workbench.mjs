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
  // 只记录页面和类目编辑器实际发出的更新请求。
  test.writes = []
  // 人工复核通过单独的交接版本提交，不应写入编辑表单。
  test.confirmations = []
  await p.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const api = pathname.replace('/api/v1/', '')
    test.requests.push(api)
    const ok = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    if (req.method() === 'GET') {
      if (api === 'admin/ai-policies') {
        assert.equal(searchParams.get('state'), 'published')
        assert.equal(searchParams.get('per_page'), '20')
        return ok([{
          id: 5,
          title: '青岚准备资料说明',
          current_version: 1,
        }], { total: 1 })
      }
      if (api === 'admin/ai-policies/5') return ok({
        id: 5,
        current: {
          state: test.policyState || 'active',
          version: 1,
          snapshot: {
            title: '青岚准备资料说明',
            conclusion: '按家庭情况准备材料。',
            conditions: '适用本次申请',
            exceptions: '不含续签',
            valid_from: '2026-01-01',
            sources: [{
              authority: '青岚办公室',
              title: '申请公告',
              quote: '申请资料按家庭情况确定。',
              url: 'https://example.org/private-link',
            }],
          },
        },
        draft: { title: '不得外发的内部草稿' },
      })
      if (api === 'admin/ai-writing/reviews') {
        // 仅在人工复核场景替换默认的政策修订记录。
        const items = test.reviews ?? [{
          page_id: 1,
          title: pages[0].title,
          status: 'revise',
          reason: '依据已变化',
          suggestion: '按新公告更新文章中的材料清单',
        }]
        return ok({
          items,
          total: items.length,
        })
      }
      if (/^admin\/ai-writing\/pages\/\d+\/revision$/.test(api)) return ok({ base_revision: test.revision ?? 'base', updated_at: pages[0].updated_at })
      if (api === 'admin/me/permissions') return ok({ permissions: test.permissions })
      if (api === 'site-config') return ok({ site_name: '演示站点', seo_description: '站点描述', canonical_base: 'https://example.org' })
      if (api === 'admin/site-config') return ok({
        revision: 1,
        site_name: '演示站点',
        seo_title: '网站标题',
      })
      if (api === 'project-categories') return ok([{ id: 5, slug: 'start', project_count: 1 }])
      if (api === 'project-categories/start') return ok({
        id: 5,
        slug: 'start',
        projects: [{ id: 1 }],
      })
      if (api === 'admin/projects/regions') return ok([])
      if (['admin/projects', 'admin/pages', 'admin/project-categories'].includes(api)) {
        // 暂停文章响应，便于在检查中途核对进度并主动停止。
        if (api === 'admin/pages' && test.pausePages) await test.pausePages.promise
        // 工作台出发前也会重读同一接口，只在编辑器首批列表返回时模拟交接超时。
        if (test.arrivalTime && api === 'admin/pages' && p.url() === base + '/admin/pages') {
          await p.clock.setFixedTime(test.arrivalTime)
        }
        const list = api.endsWith('/pages') ? test.pages : api.endsWith('/projects') ? [] : [test.category]
        return ok(list, { total: list.length, page: 1, per_page: Number(searchParams.get('per_page') || 20) })
      }
    }
    if (req.method() === 'PUT' && api === 'admin/pages/1/seo') {
      // 只更新两项搜索字段，重读列表时用新版本重算重复项。
      const body = req.postDataJSON()
      if (test.conflict) return route.fulfill({ status: 409 })
      test.writes.push({
        api,
        body,
      })
      Object.assign(test.pages[0], body, { base_revision: 'new-revision' })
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
    if (req.method() === 'POST' && api === 'admin/ai-writing/reviews/1/confirm-seo') {
      test.confirmations.push(req.postDataJSON())
      if (test.status === 409) {
        test.reviews[0].seo_review.base_revision = 'revision-2'
        test.reviews[0].seo_review.title = '最新 SEO 标题'
        return route.fulfill({
          status: 409,
          json: {
            code: 409,
            message: '版本已变更，请重新加载并核对修改',
          },
        })
      }
      test.reviews = []
      return ok(null)
    }
    if (api === 'admin/ai-writing/tasks') {
      const input = req.postDataJSON()
      test.calls.push(input)
      test.task = { task_id: 'task-' + test.calls.length, state: 'ready', stage: input.mode === 'seo' ? 'seo' : 'plan', revision: '1',
        calls: 0, part: 1, budget: input.budget, expires_at: new Date(Date.now() + 60000).toISOString(), body_approved: false }
      return ok(test.task)
    }
    if (api.endsWith('/verify')) return ok({ adoption_revision: 'manual-review-proof' })
    if (api.endsWith('/cancel')) return ok({ ...test.task, state: 'cancelled' })
    if (api.endsWith('/step')) {
      if (test.delay) await sleep(test.delay)
      const input = test.calls.at(-1)
      const task = { ...test.task, revision: '3', calls: 1, state: 'done', seo: result }
      if (test.needsInput) task.seo = {
        status: test.needsInput,
        basis: [],
        reason: '缺少可用于标题的正文依据',
        warnings: [],
      }
      if (input.mode === 'review') Object.assign(task, {
        article_title: input.subject,
        calls: 3,
        body_approved: true,
        blocks: input.blocks,
        coverage: {
          status: 'no_policy',
          total: 2,
          assessed: 2,
        },
      })
      if (input.mode === 'optimize') Object.assign(task, {
        article_title: '材料整理与准备', calls: 4, body_approved: true,
        blocks: input.blocks.map(b => ({ ...b, text: '按家庭情况整理材料。' })),
        coverage: { status: 'no_policy', total: 2, assessed: 2 },
      })
      if (test.unapproved) Object.assign(task, {
        state: 'needs_review',
        body_approved: false,
        issues: ['请补充适用对象'],
        seo: undefined,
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
  await p.locator('.workbench .audit-row').first().waitFor()
  return test
}

// 从菜单进入只检查一次，切换待复查页签直接复用结果，停止后仍可重新检查。
async function automaticAudit() {
  const t = await open(['settings:read', 'pages:read', 'pages:write', 'ai:seo', 'ai:body'])
  const { p, button, tab } = t
  await tab('待复查文章')
  await p.getByText('依据已变化').waitFor()
  assert.ok(await p.locator('.reviews article input[type=checkbox]').isEnabled())
  assert.equal(await button('检查可优化的文章').count(), 0)
  await tab('站内检查')
  assert.deepEqual(t.requests.filter(path => path !== 'admin/me/permissions'), [
    'site-config', 'admin/pages', 'admin/ai-writing/reviews',
  ])

  // 已读首页后暂缓文章请求，避免按固定时长等待进度提示。
  t.pausePages = Promise.withResolvers()
  await Promise.all([
    p.waitForRequest('**/api/v1/admin/pages?*'),
    button('重新检查').click(),
  ])
  await p.getByText(/已读取 1 条/).waitFor()
  await tab('待复查文章')
  assert.ok(await p.locator('.reviews article input[type=checkbox]').isDisabled())
  assert.equal(await button('检查可优化的文章').count(), 0)
  await button('停止').click()
  t.pausePages.resolve()
  await p.getByText(/站内检查已停止/).waitFor()
  await tab('站内检查')
  t.pages[0].meta_title = '重新检查后显示的新标题'
  await button('重新检查').click()
  await p.locator('.audit-row h3').filter({ hasText: t.pages[0].meta_title }).waitFor()
  assert.equal(t.requests.filter(path => path === 'admin/pages').length, 3)

  // 从政策影响清单直达时自动定位，切回站内检查也应沿用同一份结果。
  t.requests.length = 0
  await p.goto(base + '/admin/seo-workbench?review_page_id=1')
  await button('预览这篇文章').waitFor()
  await tab('站内检查')
  await p.locator('.audit-row h3').filter({ hasText: t.pages[0].meta_title }).waitFor()
  assert.equal(t.requests.filter(path => path === 'admin/pages').length, 1)
  assert.equal(t.calls.length + t.writes.length, 0)
  await p.close()
  console.log('工作台自动检查、复查页签复用、检查进度、停止与手动重试通过')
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
  await p.getByText(/仅提供 SEO 建议，未审核正文/).waitFor()
  await button('到编辑器核对').click()
  await p.getByText(/仅填入 SEO 标题和描述，按手工编辑保存/).waitFor()
  await button('填入建议').click()
  await button('撤销填入').waitFor()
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
    await button('预览发送材料').click()
    await button('确认生成 1 条').click()
    await p.getByText(/仅提供 SEO 建议，未审核正文/).waitFor()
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
      await p.getByText(/记录、分页或权限已变化/).waitFor()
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
  await button('预览发送材料').click()
  await button('确认生成 1 条').click()
  await p.getByText(/仅提供 SEO 建议，未审核正文/).waitFor()
  await button('到编辑器核对').click()
  await p.getByText(/仅填入 SEO 标题和描述，按手工编辑保存/).waitFor()
  await button('填入建议').waitFor()
  assert.equal(t.calls[0].scene, 'seo-category')
  assert.deepEqual(Object.keys(t.calls[0].seo).sort(), ['description', 'excerpt', 'partial', 'title'])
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

// 人工复核只允许页面写入人显式发起，冲突后必须重新确认服务端返回的最新底稿。
async function manualSEOReview() {
  for (const writable of [false, true]) {
    // 阅读和 AI 复核权限始终有效，单独改变页面写权限。
    const t = await open(['pages:read', 'ai:seo', 'ai:body', ...(writable ? ['pages:write'] : [])])
    const { p, button, tab } = t
    t.reviews = [{
      page_id: 1,
      title: pages[0].title,
      status: 'review',
      reason: '仅 SEO 待核。',
      seo_review: {
        base_revision: 'revision-1',
        title: '人工核对标题',
        description: '人工核对描述',
      },
    }]
    // 即使工作台仍保留待生成批次，人工复核也应可以独立完成。
    if (writable) {
      await p.locator('.audit-row').first().locator('.el-checkbox').click()
      await button('预览发送材料').click()
      await button('确认生成 1 条').waitFor()
    }
    await tab('待复查文章')
    await p.getByText('SEO 标题：人工核对标题').waitFor()
    await p.getByText('SEO 描述：人工核对描述').waitFor()
    if (writable) {
      await button('确认 SEO 已复核').click()
      await p.locator('.el-message-box').getByRole('button', { name: '取消' }).click()
      assert.equal(t.confirmations.length, 0)
      t.status = 409
      await button('确认 SEO 已复核').click()
      await p.locator('.el-message-box').getByRole('button', { name: '确定' }).click()
      await p.getByText(/版本已变更，请重新加载并核对修改/).waitFor()
      await p.getByText('SEO 标题：最新 SEO 标题').waitFor()
      assert.deepEqual(t.confirmations, [{ base_revision: 'revision-1' }])
      t.status = 200
      await button('确认 SEO 已复核').click()
      await p.locator('.el-message-box').getByRole('button', { name: '确定' }).click()
      await p.getByText('已记录 SEO 人工复核结果。').waitFor()
      await p.getByText('本次筛选没有待复查记录。').waitFor()
      assert.deepEqual(t.confirmations, [{ base_revision: 'revision-1' }, { base_revision: 'revision-2' }])
    } else {
      assert.equal(await button('确认 SEO 已复核').count(), 0)
    }
    assert.equal(t.writes.length + t.calls.length, 0)
    await p.close()
  }
  console.log('仅 SEO 人工复核权限、取消、冲突后重新确认且不改稿不调用模型通过')
}

// 从待人工审核结果开始，覆盖补证、重新生成、并发冲突、只保存 SEO 与重算重复项。
async function evidenceReview() {
  const t = await open()
  const { p, button } = t
  await button(/标题重复或相似/).click()
  assert.equal(await p.locator('.audit-row').count(), 2)
  await p.locator('.audit-row .el-checkbox').first().click()
  await button('预览发送材料').click()
  t.needsInput = 'needs_review'
  await button('确认生成 1 条').click()
  await button('人工审核').click()
  await button('退回补证').click()
  await p.getByLabel('补证原因').fill('仅供内部核对')
  await button('返回列表').click()
  await button('补充依据').click()
  assert.equal(await p.getByLabel('补证原因').inputValue(), '仅供内部核对')
  assert.ok(await button('根据补充依据重新生成').isDisabled())
  await p.getByText('从正文选取依据', { exact: true }).click()
  await p.locator('.passages input').first().check()
  await p.getByLabel('去掉无依据的表述').fill('申请说明')
  assert.equal(t.calls.length, 1)
  t.needsInput = ''
  await button('根据补充依据重新生成').click()
  await button('填入建议').click()
  assert.equal(t.calls[1].seo.title, '青岚')
  assert.equal(t.calls[1].seo.excerpt, '申请人可按家庭情况准备材料。')
  assert.doesNotMatch(JSON.stringify(t.calls[1]), /内部核对/)
  assert.ok(!t.requests.some(path => path.startsWith('admin/ai-policies')))
  assert.equal(t.writes.length, 0)
  t.conflict = true
  await button('保存并复查').click()
  await button('确定').click()
  await p.locator('.review-panel').getByText(/页面已被修改/).waitFor()
  assert.equal(await p.getByLabel('审核 SEO 标题').inputValue(), suggestion.title)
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
  console.log('人工审核、正文补证、剔除无据说法、冲突保稿和保存复查通过')
}

// 需要补充材料和全文未通过时，检查列表是否直接给出可操作的下一步。
async function batchReviewEntry(full) {
  const t = await open([...perms, 'ai:body'])
  const { p, button } = t
  await p.locator('.audit-row .el-checkbox').first().click()
  await button(full ? '预览全文优化' : '预览发送材料').click()
  if (full) t.unapproved = true
  else t.needsInput = 'needs_input'
  await button('确认生成 1 条').click()
  await button(full ? '人工审核' : '补充依据').click()
  if (full) {
    await p.locator('.review-panel').getByText('请补充适用对象').waitFor()
    await p.getByLabel('修订意见').fill('明确限定为首次申请')
    await button('提交并让 AI 修订').click()
    await button('确认让 AI 修订').waitFor()
    assert.equal(await p.getByLabel('审核问题').inputValue(), '请补充适用对象')
    assert.equal(await p.getByLabel('修订意见').inputValue(), '明确限定为首次申请')
  } else {
    await p.locator('.review-panel').getByText('待补证').waitFor()
    assert.ok(await button('根据补充依据重新生成').isDisabled())
    await p.keyboard.press('Escape')
    await p.locator('.review-panel').waitFor({ state: 'detached' })
    await button('补充依据').waitFor()
  }
  assert.equal(t.calls.length, 1)
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log(full ? '批量待核全文携带问题和意见进入编辑器通过' : '批量缺材料直达补证面板和键盘返回通过')
}

// 模拟已发布政策撤回，恢复后仅发已预览的文字，不带网址和草稿。
async function policyReview() {
  const t = await open([...perms, 'ai:policy'], 390)
  const { p, button } = t
  await button('人工审核').first().click()
  await button('退回补证').click()
  await p.getByText('从政策知识库选择', { exact: true }).click()
  await p.locator('.evidence .el-select').click()
  await p.getByRole('option', { name: /青岚准备资料说明/ }).click()
  await button('加入这条政策依据').click()
  t.policyState = 'withdrawn'
  await button('根据补充依据重新生成').click()
  await p.locator('.review-panel').getByText(/所选政策版本/).waitFor()
  assert.equal(t.calls.length, 0)
  t.policyState = 'active'
  await button('根据补充依据重新生成').click()
  await button('填入建议').waitFor()
  assert.match(t.calls[0].seo.excerpt, /不含续签/)
  assert.doesNotMatch(JSON.stringify(t.calls[0]), /private-link|内部草稿/)
  assert.ok(await p.getByRole('dialog', { name: '标题与描述' }).evaluate(el => el.scrollWidth <= el.clientWidth))
  await button('保留原文').click()
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log('窄屏政策补证、撤回复验与保留原文通过')
}

// 人工和 AI 两种分支均须在编辑器内再次授权，未通过的候选不能采用。
async function revisionReview(manual) {
  const t = await open([...perms, 'ai:body'])
  const { p, button, tab } = t
  await tab('待复查文章')
  await button('审核全文').click()
  assert.equal(await p.getByLabel('修订意见').inputValue(), '按新公告更新文章中的材料清单')
  await p.getByLabel('修订意见').fill('补充受理对象和申请时间')
  await button('提交修订意见').click()
  await button('返回列表').click()
  await button('继续修订').click()
  await button(manual ? '手动修订' : '让 AI 按意见修订').click()
  const start = button(manual ? '提交复审' : '确认让 AI 修订')
  await start.waitFor()
  assert.equal(t.calls.length, 0)
  if (manual) {
    await button('去编辑正文').click()
    await p.locator('.ProseMirror').fill('手动补充受理对象和申请时间。')
    await button('返回助手核对并复审').click()
    assert.ok(await start.evaluate(el => el === document.activeElement))
  } else t.unapproved = true
  await start.click()
  if (!manual) {
    await button('让 AI 按意见修订').waitFor()
    assert.equal(await button('采用整稿').count(), 0)
    assert.equal(t.calls[0].mode, 'optimize')
    await button('让 AI 按意见修订').click()
    assert.match(await p.getByLabel('审核问题').inputValue(), /补充适用对象/)
    t.unapproved = false
    await start.click()
  }
  await button('采用整稿').waitFor()
  assert.match(t.calls[0].brief, /依据已变化.*补充受理对象和申请时间/)
  if (manual) {
    assert.equal(t.calls[0].mode, 'review')
    assert.equal(t.calls[0].budget, 3)
    assert.equal(t.calls[0].blocks[0].text, '手动补充受理对象和申请时间。')
  }
  await button('修改对照').click()
  await p.locator('.candidate del').filter({ hasText: '申请人可按家庭情况准备材料。' }).waitFor()
  await button('采用整稿').click()
  await button('撤销采用').waitFor()
  assert.equal(t.writes.length, 0)
  await button('保存').click()
  await p.getByText('更新成功').waitFor()
  assert.equal(t.writes[0].body.ai_adoption.adoption_revision, 'manual-review-proof')
  if (manual) assert.match(t.writes[0].body.content, /手动补充受理对象/)
  await p.close()
  console.log(manual ? '手动修订和原稿复审通过' : '意见交接、未通过后重新修订及凭证保存通过')
}

async function writingBatch() {
  const t = await open([...perms, 'ai:body'])
  const {p, tab, button} = t
  await tab('待复查文章')
  await p.getByText('依据已变化').waitFor()
  assert.equal(await button('确认 SEO 已复核').count(), 0)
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
  await batchReviewEntry(false)
  await batchReviewEntry(true)
  await evidenceReview()
  await policyReview()
  await revisionReview(false)
  await revisionReview(true)
  await homePermissions()
  await automaticAudit()
  await workflow()
  await pageHandoff()
  await categoryHandoff('原文变化')
  await categoryHandoff('撤权')
  await categoryHandoff('正常保存')
  await manualSEOReview()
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
