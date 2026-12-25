// 本机浏览器回归。模拟全部 API，不需要登录凭据、真实模型或业务库。
import assert from 'node:assert/strict'
import { articleFixture, reviewFixture } from './seo-workbench-fixture.mjs'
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

/** 待修订项目携带服务端给出的明确建议。 */
function revisionOf(article) {
  return {
    page_id: article.id,
    title: article.title,
    status: 'revise',
    reason: '依据已变化',
    suggestion: '按新公告更新文章中的材料清单',
  }
}

/** 尚无审核记录时没有任何可交给 AI 的修订要求。 */
function firstReviewOf(article) {
  return {
    page_id: article.id,
    title: article.title,
    status: 'untracked',
    reason: '尚无完整审核记录，需先补查，不能判定为无需修改。',
  }
}

// 六十个位置的重复原因已超过 2000 字，旧审核依据也超过 4000 字。两者均不占用编辑填写的额度。
const repeatedReason = '原句或所在段落与已核结论不一致，请对照完整结论核对数值、条件和例外。'
const longText = '按已保存的时间表准备。'.repeat(60)
function longReview(id) {
  return {
    checks: [
      { ref: 'H1', status: 'context', reason: '该标题不需要政策依据。' },
      ...Array.from({ length: 60 }, (_, i) => ({ ref: id + '.S' + (i + 1), status: 'unverified', reason: repeatedReason })),
    ],
    evidence: Array.from({ length: 8 }, (_, i) => ({
      id: 'P' + i, title: '上轮政策资料' + i, version: 1, conclusion: '具体适用条件和范围。'.repeat(55), sources: [],
    })),
  }
}

function assertSourceReview(input, taskId, revision, opinion = '') {
  assert.deepEqual(input.source_review, { task_id: taskId, revision })
  assert.equal(input.brief, opinion)
  assert.equal(input.references, '')
  assert.doesNotMatch(JSON.stringify(input), /请补充适用对象|与已核结论不一致|上轮政策资料|尚无完整审核记录/)
}

async function open(permissions = perms, width = 1370, articles = pages, reviews = []) {
  const p = await browser.newPage({ viewport: { width, height: 900 }, reducedMotion: 'reduce' })
  p.setDefaultTimeout(20000)
  p.on('pageerror', e => errors.push(e.message))
  await p.addInitScript(() => localStorage.setItem('token', 'fixture'))
  const test = { p, permissions, pages: structuredClone(articles), category: { ...cat }, requests: [], calls: [], delay: 0, status: 200 }
  // 区分工作台查询和预览前的原稿读取，避免浏览器遍历全站。
  test.articleRequests = []
  test.metrics = []
  test.pageRequests = []
  // 打开首屏前注入清单，防止模拟数据和自动检查相互争抢。
  test.reviews = structuredClone(reviews)
  test.reviewRequests = []
  // 只记录页面和类目编辑器实际发出的更新请求。
  test.writes = []
  // 人工复核通过单独的交接版本提交，不应写入编辑表单。
  test.confirmations = []
  // 数据库原文预览、实际调用及审核记录分别计数，避免把预览当成模型授权。
  test.previews = []
  test.recordings = []
  test.originalSteps = []
  await p.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (pathname === '/old.jpg') return route.fulfill({ status: 204 })
    if (!pathname.startsWith('/api/')) return route.continue()
    const api = pathname.replace('/api/v1/', '')
    test.requests.push(api)
    const ok = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    if (req.method() === 'GET') {
      if (api === 'admin/seo-workbench/articles') {
        test.articleRequests.push(Object.fromEntries(searchParams))
        return ok(articleFixture(test, searchParams))
      }
      if (api === 'admin/seo-workbench/articles/1/history') {
        assert.equal(searchParams.get('per_page'), '10')
        assert.equal(searchParams.get('page'), '1')
        if (test.historyFailed) return route.fulfill({ status: 500 })
        const item = { total: 10, assessed: 10, action: 'original', current: true }
        return ok({
          total: 3,
          items: [
            { ...item, id: 3, created_at: '2026-12-25T10:00:00+08:00', result: 'approved', missing: 0 },
            { ...item, id: 2, created_at: '2026-12-25T09:00:00+08:00', result: 'evidence', missing: 2 },
            { ...item, id: 1, created_at: '2026-12-24T09:00:00+08:00', action: 'candidate', result: 'revise', missing: 0, current: false },
          ],
        })
      }
      if (api === 'admin/seo-workbench/articles/2/history') return ok({ total: 0, items: [] })
      if (api === 'admin/seo-workbench/metrics') {
        const { from, to } = Object.fromEntries(searchParams)
        assert.match(from, /^\d{4}-\d{2}-\d{2}$/)
        assert.match(to, /^\d{4}-\d{2}-\d{2}$/)
        assert.ok(from <= to)
        test.metrics.push({ from, to })
        if (from === to) {
          const total = { attempts: 0, articles: 0, approved: 0, evidence: 0, revise: 0, seo: 0 }
          return ok({ total, days: [] })
        }
        const total = { attempts: 2, articles: 1, approved: 1, evidence: 1, revise: 0, seo: 0 }
        return ok({ total, days: [{ date: to, ...total }] })
      }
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
      if (api === 'admin/seo-workbench/reviews') {
        assert.deepEqual([...searchParams.keys()], ['ids'])
        assert.ok(['pages:read', 'ai:seo', 'ai:body'].every(code => test.permissions.includes(code)))
        const ids = searchParams.get('ids').split(',').map(Number)
        assert.ok(ids.length > 0 && ids.length <= 20 && ids.every(id => Number.isSafeInteger(id) && id > 0))
        assert.equal(new Set(ids).size, ids.length)
        test.reviewRequests.push(ids)
        const items = ids.map(id => reviewFixture(test.pages.find(row => row.id === id), test.reviews))
        return ok({ items, total: items.length })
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
        const page = Number(searchParams.get('page'))
        const size = Number(searchParams.get('per_page'))
        if (api === 'admin/pages') test.pageRequests.push(page)
        // 暂停文章响应，便于在检查中途核对进度并主动停止。
        if (api === 'admin/pages' && test.pausePages) await test.pausePages.promise
        // 工作台出发前也会重读同一接口，只在编辑器首批列表返回时模拟交接超时。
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
    const original = /^admin\/ai-writing\/pages\/(\d+)\/original-review$/.exec(api)
    if (original && req.method() === 'POST') {
      const page = test.pages.find(item => item.id === Number(original[1]))
      const body = req.postDataJSON()
      assert.ok(Object.keys(body).every(key => ['base_revision', 'reader', 'references', 'project_ids', 'client_request_id'].includes(key)))
      assert.match(body.client_request_id, /^[\da-f-]{36}$/i)
      assert.equal(body.base_revision, page.base_revision)
      test.previews.push({ id: page.id, ...body })
      if (test.stalePreview) return route.fulfill({ status: 409 })
      if (test.hiddenPreview) return route.fulfill({ status: 422, json: { code: 422, message: '原文含隐藏内容或无法完整读取的结构，请先核对正文' } })
      test.original = {
        task: { task_id: 'original-' + test.previews.length, state: 'ready', stage: 'plan', revision: '1',
          calls: 0, part: 1, budget: 3, expires_at: new Date(Date.now() + 60000).toISOString(), body_approved: false },
        base_revision: page.base_revision, subject: page.title, part_count: 1,
        blocks: [{ id: 'B1', kind: 'paragraph', text: test.longReview ? longText : '按已保存的时间表准备。', read_only: true }],
        seo: { title: page.meta_title, description: page.meta_description },
      }
      return ok(test.original)
    }
    if (api.startsWith('admin/ai-writing/tasks/original-')) {
      const { task, subject, blocks } = test.original
      if (api.endsWith('/cancel')) return ok({ ...task, state: 'cancelled' })
      assert.ok(api.startsWith('admin/ai-writing/tasks/' + task.task_id))
      if (req.method() === 'GET') return ok(task)
      assert.equal(req.method(), 'POST')
      if (api.endsWith('/record-review')) {
        assert.ok(task.body_approved)
        assert.deepEqual(req.postDataJSON(), { revision: task.revision })
        test.recordings.push(req.postDataJSON())
        if (test.denyRecord) {
          test.permissions = ['pages:read']
          return route.fulfill({ status: 403 })
        }
        if (test.recordConflict) return route.fulfill({ status: 409 })
        test.reviews = test.reviews.filter(r => r.page_id !== test.previews.at(-1).id)
        return ok({ recorded: true })
      }
      assert.ok(api.endsWith('/step'))
      if (task.state === 'failed') {
        assert.deepEqual(req.postDataJSON(), { revision: task.revision, action: 'retry', extra_budget: 1 })
        task.budget++
      } else assert.deepEqual(req.postDataJSON(), { revision: task.revision, action: 'continue' })
      test.originalSteps.push(task.stage)
      task.calls++
      task.revision = String(Number(task.revision) + 2)
      if (task.stage === 'plan') Object.assign(task, { stage: 'review', article_title: subject, blocks })
      else if (task.stage === 'review' && test.unapproved) Object.assign(task, {
        state: 'needs_review', issues: ['请补充适用对象'],
        ...(test.longReview && longReview(blocks[0].id)),
      })
      else if (task.stage === 'review') Object.assign(task, {
        stage: 'seo', body_approved: true, coverage: { status: 'no_policy', total: 2, assessed: 2 },
      })
      else if (test.failOriginalSEO) task.state = 'failed'
      else Object.assign(task, { state: 'done', seo: result })
      return ok(task)
    }
    if (api === 'admin/ai-writing/tasks') {
      const input = req.postDataJSON()
      test.calls.push(input)
      if (input.source_review && test.sourceStatus) return route.fulfill({ status: test.sourceStatus })
      test.task = { task_id: 'task-' + test.calls.length, state: 'ready', stage: input.mode === 'seo' ? 'seo' : 'plan', revision: '1',
        calls: 0, part: 1, budget: input.budget, expires_at: new Date(Date.now() + 60000).toISOString(), body_approved: false }
      if (input.part_count > 1) test.task.state = 'uploading'
      return ok(test.task)
    }
    if (req.method() === 'GET' && api === 'admin/ai-writing/tasks/' + test.task?.task_id) return ok(test.task)
    if (api.endsWith('/parts')) {
      const { part, blocks } = req.postDataJSON()
      assert.equal(part, 2)
      assert.equal(blocks[0].text, '尚未优化的末段。')
      Object.assign(test.task, { state: 'ready', revision: '2' })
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
        blocks: test.longReview ? input.blocks : input.blocks.map(b => ({ ...b, text: '按家庭情况整理材料。' })),
        coverage: { status: 'no_policy', total: 2, assessed: 2 },
      })
      if (test.unapproved) Object.assign(task, {
        state: 'needs_review',
        stage: 'review',
        body_approved: false,
        issues: ['请补充适用对象'],
        seo: undefined,
        ...(test.longReview && longReview(task.blocks[0].id)),
        ...(test.expiredReview && { expires_at: new Date(Date.now() - 1000).toISOString() }),
      })
      if (test.failSecondPart) Object.assign(task, {
        state: 'failed', stage: 'optimize', part: 2, calls: 3, body_approved: false,
        reason: '第二批模型响应超时。', coverage: undefined, seo: undefined,
      })
      test.task = task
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

/** 卡片兼作筛选按钮，数字始终对应当前来源的全部文章。 */
function card(p, name) {
  return p.locator('.stats button').filter({ hasText: name })
}

async function expectTotals(p, all, pending) {
  for (const [name, total] of [['全部已发布', all], ['待复查', pending], ['已审查通过', all - pending]]) {
    const value = card(p, name).filter({ hasText: new RegExp(name + '\\s*' + total + '$') })
    await value.waitFor()
  }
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
  await matches(p, 45)
  assert.equal(await rows.count(), 20)
  assert.deepEqual(t.articleRequests.map(q => q.page), ['1'])
  assert.deepEqual(t.requests.filter(path => path !== 'admin/me/permissions').sort(), ['admin/seo-workbench/articles', 'site-config'])
  assert.equal(await card(p, '待复查').count() + await card(p, '已审查通过').count(), 0)
  assert.equal(await rows.filter({ hasText: '标题重复' }).count(), 1)
  const comparison = rows.first().locator('details')
  await comparison.locator('summary').click()
  assert.match(await comparison.locator('.source').innerText(), /\/pages\/case-43/)
  await rows.first().locator('.el-checkbox').click()
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('3', { exact: true }).click()
  await matches(p, 45, 3)
  assert.equal(await rows.count(), 5)
  assert.deepEqual(t.articleRequests.map(q => q.page), ['1', '3'])
  assert.deepEqual(t.pageRequests, [])
  await rows.first().locator('.el-checkbox').click()
  await p.getByText('已选 2 / 20').waitFor()
  await button('预览发送材料').click()
  await button('确认生成 2 条').waitFor()
  assert.deepEqual(t.pageRequests, [1, 3])
  assert.equal(t.calls.length, 0)
  await t.tab('站内检查')
  await button('项目类目').click()
  await rows.filter({ hasText: '创业移民' }).waitFor()
  assert.deepEqual(t.pageRequests, [1, 3])
  await button('全站检查').click()
  await p.getByText(/正在查看全站结果/).waitFor()
  await option(p, 'SEO 检查结果', '标题重复')
  assert.equal(await rows.count(), 2)
  assert.deepEqual(t.pageRequests.slice(2), [1, 2, 3])
  await p.close()
  console.log('工作台全局查重、跨页对照与勾选、跨来源全站检查通过')
}

async function pendingFilter() {
  const articles = articleList()
  const reviews = [revisionOf(articles[0]), ...articles.slice(21, 43).map(firstReviewOf)]
  const t = await open([...perms, 'ai:body'], 1370, articles, reviews)
  const { p, button } = t
  const rows = p.locator('.audit-row')
  await button('按建议修订').waitFor()
  await expectTotals(p, 45, 23)
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('3', { exact: true }).click()
  await matches(p, 45, 3)
  await expectTotals(p, 45, 23)
  assert.equal(await button('审核原文').count(), 3)
  await card(p, '待复查').click()
  await matches(p, 23)
  assert.equal(await rows.count(), 20)
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('2', { exact: true }).click()
  await matches(p, 23, 2)
  assert.equal(await rows.count(), 3)
  await option(p, '复查原因', '未审查')
  await matches(p, 22)
  assert.equal(await rows.count(), 20)
  assert.equal(await button('按建议修订').count(), 0)
  await expectTotals(p, 45, 23)
  assert.deepEqual(t.articleRequests.map(q => [q.page, q.state, q.reasons]), [
    ['1', undefined, undefined], ['3', undefined, undefined],
    ['1', 'pending', undefined], ['2', 'pending', undefined], ['1', 'pending', 'untracked'],
  ])
  assert.deepEqual(t.pageRequests, [])
  assert.deepEqual(t.reviewRequests, [])
  assert.equal(t.calls.length + t.writes.length, 0)
  await p.close()
  console.log('复查卡片、全局数字、复查原因与远程分页通过')
}

/** 唯一已通过的新闻位于末页，同时与首页一篇待复查文章同名。 */
async function approvedFilter() {
  const articles = articleList()
  const target = articles[42]
  target.id = 96
  target.page_type = 'news'
  articles[20].meta_title = ''
  const reviews = articles.filter(row => row !== target).map(firstReviewOf)
  const t = await open([...perms, 'ai:body'], 1370, articles, reviews)
  const { p, button } = t
  const rows = p.locator('.audit-row')
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('3', { exact: true }).click()
  await matches(p, 45, 3)
  await card(p, '已审查通过').click()
  await matches(p, 1)
  await rows.getByText('已审查通过', { exact: true }).waitFor()
  assert.equal(t.articleRequests.at(-1).state, 'approved')
  assert.match(await rows.locator('.meta').innerText(), /\/pages\/case-43/)
  await option(p, 'SEO 检查结果', '标题重复')
  await option(p, '页面类型', '新闻')
  await rows.first().waitFor()
  assert.equal(t.articleRequests.at(-1).kind, 'news')
  assert.equal(t.articleRequests.at(-1).issues, '标题重复')
  assert.equal(t.articleRequests.at(-1).state, 'approved')
  await expectTotals(p, 45, 44)
  const search = p.getByRole('textbox', { name: '站内搜索' })
  await search.fill('不存在的文章')
  await search.press('Enter')
  await matches(p, 0)
  assert.equal(await rows.count(), 0)
  await expectTotals(p, 45, 44)
  await button('清除其他筛选').click()
  await matches(p, 1)
  await rows.getByText('已审查通过', { exact: true }).waitFor()
  assert.equal(t.articleRequests.at(-1).state, 'approved')
  assert.equal(t.articleRequests.at(-1).q, undefined)
  await button('重置').click()
  await matches(p, 45)
  await option(p, 'SEO 检查结果', '标题重复')
  await matches(p, 2)
  await option(p, 'SEO 检查结果', '内容回退')
  await matches(p, 3)
  assert.deepEqual(t.articleRequests.at(-1).issues.split(',').sort(), ['内容回退', '标题重复'])
  await search.fill('96')
  await button('搜索').click()
  await matches(p, 1)
  assert.equal(t.articleRequests.at(-1).q, '96')
  await rows.getByText('已审查通过', { exact: true }).waitFor()
  await button('回到编辑').click()
  await p.getByRole('dialog', { name: '编辑页面' }).waitFor()
  await p.goBack()
  await matches(p, 1)
  assert.equal(await search.inputValue(), '96')
  assert.equal(await rows.count(), 1)
  await Promise.all([p.waitForResponse('**/api/v1/admin/seo-workbench/articles?*'), button('重新检查 SEO').click()])
  await rows.getByText('已审查通过', { exact: true }).waitFor()
  assert.equal(t.articleRequests.at(-1).refresh, 'true')
  assert.equal(t.calls.length + t.writes.length, 0)
  await p.close()
  console.log('末页找已通过、复查与 SEO 组合、全局 ID 搜索、清空条件和编辑返回通过')
}

/** 历史只按需读取，按日统计不受当前文章列表筛选影响。 */
async function historyAndMetrics() {
  const t = await open([...perms, 'ai:body'], 390)
  const { p, button, tab } = t
  assert.ok(!t.requests.some(path => /\/(history|metrics)$/.test(path)))
  t.historyFailed = true
  await button('审查历史').first().click()
  const dialog = p.getByRole('dialog', { name: '审查历史' })
  await dialog.getByText(/读取失败/).waitFor()
  t.historyFailed = false
  await dialog.getByRole('button', { name: '重试' }).click()
  for (const status of ['已通过', '待补证', '待修订']) {
    await dialog.getByText(status, { exact: true }).waitFor()
  }
  await dialog.getByText(/2 处缺少依据/).waitFor()
  await dialog.getByText(/底稿已变化.*候选稿结论/).waitFor()
  assert.equal(t.metrics.length, 0)
  await p.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  await button('审查历史').nth(1).click()
  await dialog.getByText(/暂无审查历史/).waitFor()
  assert.equal(await dialog.getByText('已通过', { exact: true }).count(), 0)
  await p.keyboard.press('Escape')
  await dialog.waitFor({ state: 'hidden' })
  await tab('审查统计')
  const metrics = p.getByRole('region', { name: '审查统计', exact: true })
  const totals = metrics.locator('.totals')
  for (const [label, value] of [['审查次数', '2'], ['涉及文章', '1'], ['通过率', '50%']]) {
    assert.equal(await totals.locator('div').filter({ hasText: label }).locator('strong').innerText(), value)
  }
  assert.equal(t.metrics.length, 1)
  const days = range => (Date.parse(range.to) - Date.parse(range.from)) / 86400000 + 1
  assert.equal(days(t.metrics[0]), 7)
  await metrics.getByRole('rowheader', { name: t.metrics[0].to }).waitFor()
  await metrics.getByLabel('开始日期').fill('2024-01-02')
  await metrics.getByLabel('结束日期').fill('2024-01-01')
  await button('查询').click()
  await metrics.getByRole('alert').waitFor()
  assert.equal(t.metrics.length, 1)
  await metrics.getByLabel('开始日期').fill('2024-01-01')
  await Promise.all([p.waitForResponse('**/api/v1/admin/seo-workbench/metrics?*'), button('查询').click()])
  await metrics.getByText(/暂无审查记录/).waitFor()
  assert.deepEqual(t.metrics[1], { from: '2024-01-01', to: '2024-01-01' })
  assert.equal(await totals.locator('div').filter({ hasText: '通过率' }).locator('strong').innerText(), '—')
  await button('近 30 天').click()
  await metrics.getByRole('rowheader').waitFor()
  assert.equal(days(t.metrics[2]), 30)
  assert.equal(t.calls.length + t.writes.length, 0)
  assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
  await p.close()
  console.log('窄屏审查历史、按日去重统计和通过率按需查询通过')
}

/** 首次审核只传版本，使用服务端预览。只有选择修订才进入编辑器。 */
async function auditOriginal(needsRevision) {
  const articles = articleList()
  // 窄屏从首屏行内直接操作，桌面先用待复查筛选定位最后一页的文章。
  const target = articles[needsRevision ? 1 : 42]
  // 旧稿的段首空格、颜色样式和图片旁的占位段落在转入修订时会被编辑器重新序列化。
  target.content = needsRevision
    ? '<p> <strong>' + longText + '</strong></p><img src="/old.jpg"><p><span style="color: rgb(29, 33, 41)">&nbsp;</span></p><p><span>&nbsp;</span></p>'
    : '<p class="legacy"><strong> 旧格式原稿</strong></p><img src="/old.jpg">'
  const t = await open([...perms, 'ai:body'], needsRevision ? 390 : 1370, articles, [firstReviewOf(target)])
  const { p, button } = t
  t.longReview = needsRevision
  if (!needsRevision) await card(p, '待复查').click()
  await p.getByText(/先审核原文，无需填写修订意见/).waitFor()
  assert.deepEqual(t.articleRequests.map(q => q.state), needsRevision ? [undefined] : [undefined, 'pending'])
  assert.deepEqual(t.pageRequests, [])
  await p.locator('.audit-row').filter({ hasText: '/pages/' + target.slug })
    .getByRole('button', { name: '审核原文', exact: true }).click()
  const start = button('开始全文审核')
  await start.waitFor()
  assert.deepEqual(t.pageRequests, [])
  assert.equal(p.url(), base + '/admin/seo-workbench')
  assert.equal(await p.locator('.ProseMirror').count(), 0)
  assert.equal(t.previews.length, 1)
  assert.equal(t.previews[0].id, target.id)
  const panel = p.locator('.original-review')
  await panel.getByText('查看发送内容').click()
  await panel.getByText('按已保存的时间表准备。').waitFor()
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth))
  assert.equal(t.originalSteps.length + t.recordings.length, 0)
  assert.equal(await p.getByLabel('修订意见').count(), 0)
  assert.equal(t.calls.length + t.writes.length, 0)
  t.unapproved = needsRevision
  await start.click()
  await p.getByText(needsRevision ? '全文审核未通过' : '全文审核通过', { exact: true }).waitFor()
  assert.equal(t.calls.length, 0)
  assert.deepEqual(t.originalSteps, needsRevision ? ['plan', 'review'] : ['plan', 'review', 'seo'])
  assert.equal(p.url(), base + '/admin/seo-workbench')
  assert.equal(await p.locator('.ProseMirror').count(), 0)
  assert.equal(t.writes.length, 0)
  if (needsRevision) {
    assert.equal(t.recordings.length, 0)
    await panel.getByText('请补充适用对象').waitFor()
    assert.equal(await button('核验明细').getAttribute('aria-pressed'), 'true')
    assert.equal(await button('仅采用正文').count(), 0)
    await button('让 AI 按意见修订').click()
    const issues = p.getByRole('region', { name: '审核问题', exact: true })
    const group = issues.locator('summary').filter({ hasText: repeatedReason })
    await group.waitFor()
    assert.match(await group.innerText(), /60\s*处/)
    assert.doesNotMatch(await issues.innerText(), /该标题不需要政策依据/)
    const positions = issues.getByText(/B1\.S60/)
    assert.ok(await positions.isHidden())
    await group.press('Enter')
    await positions.waitFor()
    assert.ok(await issues.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    await p.locator('.writing').getByText('查看发送内容').click()
    await p.locator('.writing .material').getByText(/上轮审核问题.*61\s*项/).waitFor()
    assert.equal(await p.locator('.ProseMirror img[src="/old.jpg"]').count(), 1)
    assert.ok(await button('确认让 AI 修订').isEnabled())
    assert.equal(await p.getByLabel('修订意见').inputValue(), '')
    assert.equal(t.calls.length, 0)
    await button('确认让 AI 修订').click()
    await button('让 AI 按意见修订').waitFor()
    assert.equal(t.calls[0].mode, 'optimize')
    assertSourceReview(t.calls[0], 'original-1', '5')

    // 再修订时引用最近一次审核，保留完整的人工意见，不沿用首次任务。
    await button('让 AI 按意见修订').click()
    const opinion = '请核对适用条件。'.repeat(250)
    await p.getByLabel('修订意见').fill(opinion + '补')
    await p.locator('.writing').getByRole('alert').filter({ hasText: /修订意见超过 2000 字/ }).waitFor()
    assert.ok(await button('确认让 AI 修订').isDisabled())
    await p.getByLabel('修订意见').fill(opinion)
    await p.locator('.writing').getByText(/2000\s*\/\s*2000/).waitFor()
    await button('确认让 AI 修订').click()
    await button('手动修订').click()
    assertSourceReview(t.calls[1], 'task-1', '3', opinion)
    assert.equal(await p.getByLabel('修订意见').inputValue(), opinion)
    t.unapproved = false
    await button('提交复审').click()
    await button('采用整稿').waitFor()
    assert.equal(t.calls[2].mode, 'review')
    assertSourceReview(t.calls[2], 'task-2', '3', opinion)
    assert.equal(t.writes.length, 0)
  } else {
    await panel.getByText(/已记录审核结果/).waitFor()
    assert.equal(t.recordings.length, 1)
    assert.equal(await button('仅采用正文').count(), 0)
    assert.equal(t.requests.some(api => api.endsWith('/verify')), false)
    await button('返回列表').click()
    await p.locator('.audit-row').waitFor({ state: 'detached' })
    await expectTotals(p, 45, 0)
    assert.deepEqual(t.pages, articles)
  }
  await p.close()
  console.log(needsRevision ? '原文审核超长问题分组、空意见、2000 字意见、再次修订和手动复审通过' : '跨页审核旧格式原稿、只登记结果并刷新待复查清单通过')
}

/** 单篇面板进入原文预览，参考资料更改需重新确认，记录中断不得重复调用模型。 */
async function auditFromPanel() {
  const t = await open([...perms, 'ai:body'], 1370, pages, [revisionOf(pages[0])])
  const { p, button } = t
  await button('按建议修订').click()
  await button('去审核原文').click()
  const panel = p.locator('.original-review')
  await button('开始全文审核').waitFor()
  await panel.getByText(/读者、参考资料和关联项目/).click()
  await panel.getByLabel('公开参考资料').fill('阅读公开说明')
  await button('更新预览').click()
  await button('开始全文审核').waitFor()
  assert.equal(t.previews.length, 2)
  assert.equal(t.previews[1].references, '阅读公开说明')
  assert.doesNotMatch(JSON.stringify(t.previews), /按新公告更新文章/)
  assert.equal(t.originalSteps.length, 0)
  t.recordConflict = true
  await button('开始全文审核').click()
  await button('重试记录').waitFor()
  assert.equal(t.recordings.length, 1)
  assert.equal(await panel.getByText(/已记录审核结果/).count(), 0)
  t.recordConflict = false
  await button('重试记录').click()
  await panel.getByText(/已记录审核结果/).waitFor()
  assert.equal(t.recordings.length, 2)
  assert.deepEqual(t.originalSteps, ['plan', 'review', 'seo'])
  assert.equal(t.calls.length + t.writes.length, 0)
  assert.equal(p.url(), base + '/admin/seo-workbench')
  await button('返回列表').click()
  await button('审核全文').first().click()
  await p.locator('.review-panel').waitFor()
  assert.equal(await p.getByLabel('修订意见').inputValue(), '')
  assert.equal(await p.locator('.review-panel').getByText('依据已变化').count(), 0)
  await p.close()
  console.log('单篇面板原文审核、变更资料重新预览、单独重试记录通过')
}

/** 预览取消、旧版本和隐藏内容不能启动模型。仅 SEO 失败可在记录后单独重试。 */
async function originalGuards() {
  const t = await open([...perms, 'ai:body'], 390, pages, [firstReviewOf(pages[0])])
  const { p, button } = t
  const panel = p.locator('.original-review')
  const audit = button('审核原文').first()
  await audit.click()
  await button('开始全文审核').waitFor()
  const cancelled = p.waitForRequest(req => req.url().endsWith('/original-1/cancel'))
  await p.keyboard.press('Escape')
  await cancelled
  await panel.waitFor({ state: 'detached' })
  t.stalePreview = true
  await audit.click()
  await panel.getByText(/任务、材料或依据已变化/).waitFor()
  assert.equal(await button('开始全文审核').count(), 0)
  t.stalePreview = false
  t.hiddenPreview = true
  await button('更新预览').click()
  await panel.getByText(/原文含隐藏内容/).waitFor()
  assert.equal(t.originalSteps.length + t.recordings.length, 0)
  t.hiddenPreview = false
  t.failOriginalSEO = true
  await button('更新预览').click()
  await button('开始全文审核').click()
  await panel.getByText(/已记录审核结果/).waitFor()
  assert.equal(t.recordings.length, 1)
  t.failOriginalSEO = false
  await button('只重试 SEO').click()
  await button('SEO 建议').waitFor()
  assert.equal(t.recordings.length, 1)
  assert.deepEqual(t.originalSteps, ['plan', 'review', 'seo', 'seo'])
  assert.equal(t.calls.length + t.writes.length, 0)
  await p.close()
  console.log('取消预览、旧版本和隐藏内容拦截、只重试 SEO 且不重复登记通过')
}

async function originalPermissionChange() {
  const t = await open([...perms, 'ai:body'], 1370, pages, [firstReviewOf(pages[0])])
  const { p, button } = t
  await button('审核原文').click()
  t.denyRecord = true
  await button('开始全文审核').click()
  await p.getByText(/权限或会话变化/).waitFor()
  assert.equal(t.recordings.length, 1)
  assert.equal(await p.locator('.original-review').count(), 0)
  assert.equal(await button('重试记录').count(), 0)
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log('原文审核登记时撤权，清空原文预览和操作入口通过')
}

// 站内检查同时显示当前文章的复查状态，停止后仍可重新检查。
async function automaticAudit() {
  const extra = { ...pages[0], id: 9, slug: 'a/9', title: '补证文章' }
  const evidence = { ...firstReviewOf(extra), status: 'evidence', reason: '需要补充政策依据。' }
  const t = await open(['settings:read', 'pages:read', 'pages:write', 'ai:seo', 'ai:body'], 1370,
    [pages[0], extra, pages[1]], [revisionOf(pages[0]), evidence])
  const { p, button } = t
  await p.getByText('依据已变化').waitFor()
  assert.ok(await p.locator('.audit-row input[type=checkbox]').first().isEnabled())
  assert.equal(await button('检查可优化的文章').count(), 0)
  assert.deepEqual(t.requests.filter(path => path !== 'admin/me/permissions').sort(), ['admin/seo-workbench/articles', 'site-config'])

  // 主动查重后才跨来源读取，暂缓文章请求以验证停止和恢复。
  t.pausePages = Promise.withResolvers()
  await Promise.all([
    p.waitForRequest('**/api/v1/admin/pages?*'),
    button('全站检查').click(),
  ])
  await p.getByText(/已读取 1 条/).waitFor()
  assert.ok(await button('页面与新闻').isDisabled())
  assert.equal(await button('检查可优化的文章').count(), 0)
  await button('停止').click()
  t.pausePages.resolve()
  await p.getByText(/站内检查已停止/).waitFor()
  t.pages[0].meta_title = '重新检查后显示的新标题'
  await button('重新全站检查').click()
  await p.locator('.audit-row h3').filter({ hasText: t.pages[0].meta_title }).waitFor()
  await button('按建议修订').waitFor()
  // 全站结果含首页，仅按文章的实际顺序取状态。已通过和待补证都不能退回未审查。
  assert.deepEqual(t.reviewRequests, [[1, 9, 2]])
  const row = path => p.locator('.audit-row').filter({ has: p.locator('.meta').filter({ hasText: path }) })
  await row('/pages/a/2').getByText('已审查通过', { exact: true }).waitFor()
  await row('/pages/a/9').getByText('待复查 · 待补证', { exact: true }).waitFor()
  assert.equal(await p.locator('.audit-row').filter({ hasText: '待复查 · 未审查' }).count(), 0)
  assert.equal(t.requests.filter(path => path === 'admin/pages').length, 2)

  // 政策影响清单直达时仅定位所需文章，切回站内检查才读第一页。
  t.requests.length = 0
  t.reviewRequests.length = 0
  t.articleRequests.length = 0
  await p.goto(base + '/admin/seo-workbench?review_page_id=1')
  await button('按建议修订').waitFor()
  assert.equal(await p.locator('.audit-row').count(), 1)
  assert.deepEqual(t.articleRequests.map(q => q.focus_id), ['1'])
  assert.deepEqual(t.reviewRequests, [])
  assert.equal(t.requests.includes('admin/pages'), false)
  await button('页面与新闻').click()
  await p.locator('.audit-row').nth(1).waitFor()
  assert.deepEqual(t.articleRequests.map(q => q.focus_id), ['1', undefined])
  assert.equal(t.calls.length + t.writes.length, 0)
  await p.close()
  console.log('工作台自动检查、行内复查、政策直达、检查进度、停止与手动重试通过')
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
  await button('全站检查').click()
  await p.getByText(/正在查看全站结果/).waitFor()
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
    const reviews = [{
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
    const t = await open(['pages:read', 'ai:seo', 'ai:body', ...(writable ? ['pages:write'] : [])], 1370, pages, reviews)
    const { p, button, tab } = t
    await p.getByText('SEO 标题：人工核对标题').waitFor()
    // 即使工作台仍保留待生成批次，人工复核也应可以独立完成。
    if (writable) {
      await p.locator('.audit-row').first().locator('.el-checkbox').click()
      await button('预览发送材料').click()
      await button('确认生成 1 条').waitFor()
      await tab('站内检查')
    }
    await card(p, '待复查').click()
    await matches(p, 1)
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
  await option(p, 'SEO 检查结果', '标题重复')
  await matches(p, 2)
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

// 需要补充材料和全文未通过时，检查列表是否直接给出可操作的下一步。
async function batchReviewEntry(full) {
  const t = await open([...perms, 'ai:body'])
  const { p, button } = t
  await p.locator('.audit-row .el-checkbox').first().click()
  if (!full) {
    const preview = button('预览发送材料')
    await checkButtonContrast(preview)
    await checkButtonContrast(button('预览全文优化'))
    await preview.hover()
    await checkButtonContrast(preview)
    await button('审核 SEO').first().hover()
    await checkButtonContrast(button('审核 SEO').first())
  }
  await button(full ? '预览全文优化' : '预览发送材料').click()
  if (full) t.unapproved = true
  else t.needsInput = 'needs_input'
  await button('确认生成 1 条').click()
  if (!full) await checkButtonContrast(button('补充依据'))
  await button(full ? '人工审核' : '补充依据').click()
  if (full) {
    await p.locator('.review-panel').getByText('请补充适用对象').waitFor()
    assert.ok(await button('让 AI 按审核问题修订').isEnabled())
    assert.ok(await button('去审核原文').isEnabled())
    await p.getByLabel('修订意见').fill('明确限定为首次申请')
    await button('提交并让 AI 修订').click()
    await button('确认让 AI 修订').waitFor()
    await p.getByRole('region', { name: '审核问题' }).getByText('请补充适用对象').waitFor()
    assert.equal(await p.getByLabel('修订意见').inputValue(), '明确限定为首次申请')
    assert.equal(t.calls.length, 1)
    t.unapproved = false
    await button('确认让 AI 修订').click()
    await button('采用整稿').waitFor()
    assertSourceReview(t.calls[1], 'task-1', '3', '明确限定为首次申请')
  } else {
    await p.locator('.review-panel').getByText('待补证').waitFor()
    assert.ok(await button('根据补充依据重新生成').isDisabled())
    await checkButtonContrast(button('根据补充依据重新生成'))
    await p.keyboard.press('Escape')
    await p.locator('.review-panel').waitFor({ state: 'detached' })
    await button('补充依据').waitFor()
  }
  assert.equal(t.calls.length, full ? 2 : 1)
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log(full ? '批量待核全文携带问题和意见进入编辑器通过' : '批量缺材料直达补证面板和键盘返回通过')
}

// 本地已过期、服务端提前失效或版本不匹配时，不能自动丢弃问题后发起付费请求。
async function expiredReview(status) {
  const t = await open([...perms, 'ai:body'])
  const { p, button } = t
  t.expiredReview = !status
  t.unapproved = true
  await p.locator('.audit-row .el-checkbox').first().click()
  await button('预览全文优化').click()
  await button('确认生成 1 条').click()
  await button('人工审核').click()
  await button('让 AI 按审核问题修订').click()
  await button('确认让 AI 修订').waitFor()
  const opinion = status ? '请保留手写意见' : ''
  if (status) {
    t.sourceStatus = status
    await p.getByLabel('修订意见').fill(opinion)
    await button('确认让 AI 修订').click()
  }
  await p.locator('.writing').getByRole('alert').filter({ hasText: status === 409 ? /不匹配/ : /已过期/ }).waitFor()
  assert.ok(await button('确认让 AI 修订').isDisabled())
  await button('重新审核当前稿').click()
  await button('提交复审').waitFor()
  assert.equal(t.calls.length, status ? 2 : 1)
  if (status) assertSourceReview(t.calls[1], 'task-1', '3', opinion)
  assert.equal(await p.getByLabel('修订意见').inputValue(), opinion)
  t.unapproved = false
  await button('提交复审').click()
  await button('采用整稿').waitFor()
  assert.equal(t.calls.length, status ? 3 : 2)
  assert.equal(t.calls.at(-1).mode, 'review')
  assert.equal(t.calls.at(-1).source_review, undefined)
  assert.equal(t.calls.at(-1).brief, opinion)
  assert.equal(t.writes.length, 0)
  await p.close()
  console.log('审核任务失效（' + (status || '本地过期') + '）提示、保留人工意见、重新确认当前稿并独立审核通过')
}

// 模拟已发布政策撤回，恢复后仅发已预览的文字，不带网址和草稿。
async function policyReview() {
  const t = await open([...perms, 'ai:policy'], 390)
  const { p, button } = t
  await button('审核 SEO').first().click()
  await button('退回补证').click()
  await p.getByText('从政策知识库选择', { exact: true }).click()
  await p.locator('.evidence .el-select').click()
  await p.getByRole('option', { name: /青岚准备资料说明/ }).click()
  const add = button('加入这条政策依据')
  await checkButtonContrast(add)
  await add.click()
  assert.ok(await add.isDisabled())
  await checkButtonContrast(add)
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

// 人工和 AI 两种分支均须在编辑器内再次授权，未通过的候选不能作为已审核整稿采用。
async function revisionReview(manual) {
  const t = await open([...perms, 'ai:body'], 1370, pages, [revisionOf(pages[0])])
  const { p, button } = t
  await button('按建议修订').click()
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
    // 等待编辑器获得焦点后再全选替换，避免切换焦点时把内容插入原段首。
    const editor = p.locator('.ProseMirror')
    await editor.click()
    await editor.press('ControlOrMeta+a')
    await p.keyboard.insertText('手动补充受理对象和申请时间。')
    assert.equal(await editor.innerText(), '手动补充受理对象和申请时间。')
    await button('返回助手核对并复审').click()
    assert.ok(await start.evaluate(el => el === document.activeElement))
  } else t.unapproved = true
  await start.click()
  if (!manual) {
    await button('让 AI 按意见修订').waitFor()
    assert.equal(await button('采用整稿').count(), 0)
    assert.equal(t.calls[0].mode, 'optimize')
    await button('让 AI 按意见修订').click()
    await p.getByRole('region', { name: '审核问题' }).getByText('请补充适用对象').waitFor()
    t.unapproved = false
    await start.click()
  }
  await button('采用整稿').waitFor()
  assert.equal(t.calls[0].source_review, undefined)
  assert.match(t.calls[0].brief, /依据已变化.*补充受理对象和申请时间/)
  if (!manual) assertSourceReview(t.calls[1], 'task-1', '3', '补充受理对象和申请时间')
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
  const t = await open([...perms, 'ai:body'], 1370, pages, [revisionOf(pages[0])])
  const { p, button } = t
  await card(p, '待复查').click()
  await matches(p, 1)
  await p.getByText('依据已变化').waitFor()
  assert.equal(await button('确认 SEO 已复核').count(), 0)
  await p.getByText('按新公告更新文章中的材料清单').waitFor()
  await p.locator('.audit-row .el-checkbox').first().click()
  await button('预览全文优化').click()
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

// 未审核通过的结果只能在编辑器中人工确认，失败的前序批次不得覆盖未生成的末段。
async function manualBatchAdoption(partial) {
  const articles = structuredClone(pages)
  if (partial) articles[0].content = '<p>原文中的准备材料。</p>'.repeat(24) + '<p>尚未优化的末段。</p>'
  const t = await open([...perms, 'ai:body'], 1370, articles)
  const { p, button } = t
  t.failSecondPart = partial
  t.unapproved = !partial
  if (partial) await p.getByText('选择本页可生成项').click()
  else await p.locator('.audit-row .el-checkbox').first().click()
  await button('预览全文优化').click()
  await button(partial ? '确认生成 2 条' : '确认生成 1 条').click()
  await button('到编辑器核对').waitFor()
  assert.equal(await p.getByText('正文通过审核').count(), 0)
  if (partial) {
    await p.getByText(/已优化前 1 批，其余保留原文/).waitFor()
    assert.equal(t.calls[0].part_count, 2)
    assert.equal(t.calls.length, 1)
    await button('忽略此条').first().click()
    await button('撤销忽略').click()
    await button('重新排队').waitFor()
  }
  await button('到编辑器核对').click()
  await button(partial ? '采用已优化部分' : '采用候选稿').click()
  await p.locator('.el-message-box').getByRole('button', { name: '确定' }).click()
  const paragraphs = p.locator('.ProseMirror p')
  await paragraphs.filter({ hasText: '按家庭情况整理材料。' }).first().waitFor()
  if (partial) {
    assert.equal(await paragraphs.count(), 25)
    assert.equal(await paragraphs.last().textContent(), '尚未优化的末段。')
  }
  assert.equal(t.calls.length, 1)
  assert.equal(t.writes.length, 0)
  assert.ok(!t.requests.some(path => path.endsWith('/verify')))
  await p.close()
  console.log(partial ? '失败后停止队列，交接已优化批次并保留其余原稿通过' : '待核完整候选稿交接与人工确认通过')
}

async function staleRevision() {
  const t = await open([...perms, 'ai:body'], 1370, pages, [revisionOf(pages[0])])
  const { p, button } = t
  await card(p, '待复查').click()
  await matches(p, 1)
  await p.locator('.audit-row .el-checkbox').first().click()
  t.revision = 'newer'
  await button('预览全文优化').click()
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
  assert.equal(await read.button('审查历史').count(), 0)
  assert.equal(await read.p.getByRole('tab', { name: '审查统计' }).count(), 0)
  assert.equal(await read.button('预览发送材料').count(), 0)
  assert.ok(await read.p.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
  await read.p.close()
  const t = await open()
  const { p, button } = t
  await button('全站检查').click()
  await p.getByText(/正在查看全站结果/).waitFor()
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
  await paging()
  await pendingFilter()
  await approvedFilter()
  await auditOriginal(false)
  await auditOriginal(true)
  await auditFromPanel()
  await originalGuards()
  await originalPermissionChange()
  await batchReviewEntry(false)
  await batchReviewEntry(true)
  for (const status of [0, 404, 409]) await expiredReview(status)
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
  await manualBatchAdoption(true)
  await manualBatchAdoption(false)
  await staleRevision()
  await testWritingOpportunities(open)
  await guards()
  await historyAndMetrics()
  assert.deepEqual(errors, [])
} catch (err) {
  console.error(errors)
  throw err
} finally {
  await browser?.close()
  server.kill()
}
