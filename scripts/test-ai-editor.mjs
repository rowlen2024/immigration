#!/usr/bin/env node
// 先在 frontend/ 构建，再在根目录运行 node scripts/test-ai-editor.mjs。
// 用浏览器内模拟验证两种编辑抽屉，不连接业务库或真实模型。
import assert from 'node:assert/strict'
import { articleFixture } from './seo-workbench-fixture.mjs'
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
let browser
const story = {
  id: 4, title: '青岚计划续签', slug: 'a/b', page_type: 'news', status: 'published', tags: ['新闻'], base_revision: 'base',
  cover_image: '', template: 'default', is_pinned: false, sort_order: 0, project_id: null,
  updated_at: '2026-12-18T18:09:21Z', content: '<h2>续签材料</h2><p>请预先整理文件。</p><p><strong>原文</strong>不可改。</p>',
  meta_title: '青岚计划说明', meta_description: '本页介绍申请条件。',
}
const longParagraphs = [...Array(72).fill('<p>请预先整理文件。</p>'), '<p>最后一批正文。</p>']
const longStory = { ...story, content: longParagraphs.join('') }
const category = {
  id: 5, name: '创业移民', slug: 'start', status: 'published', project_count: 1,
  intro: '说明经营要求和资金安排。', seo_title: '', seo_description: '',
  guide_questions: [{ title: '其他问题', answer: '不能传给模型的附加内容' }],
}
const allow = { allowed: true, reason: '' }
const seo = {
  status: 'suggested', reason: '介绍准备阶段。', basis: [], warnings: [],
  suggestion: { title: '申请材料准备', description: '梳理申请材料与准备顺序。' },
  apply: { title: { allowed: false, reason: '标题缺少条件' }, description: allow, both: allow },
}
const permissions = ['pages:read', 'pages:write', 'ai:seo', 'ai:body', 'projects:read', 'projects:write']

async function editor(options = {}) {
  const { mobile, row = story, scenario = '', permissions: allowed = permissions } = options
  const name = row === category ? 'project-categories' : 'pages'
  const page = await browser.newPage({
    viewport: mobile ? { width: 375, height: 780 } : { width: 1440, height: 940 },
    hasTouch: !!mobile, reducedMotion: 'reduce',
  })
  page.setDefaultTimeout(devPort ? 30000 : 15000)
  page.on('pageerror', err => errors.push(err.message))
  await page.addInitScript(() => { if (window === window.top) localStorage.setItem('token', 'local-fixture') })
  const calls = [], writes = [], queries = [], checks = [], statusReads = []
  let task, request, parts, steps, failed = false, proofs = 0
  await page.route('**/*', async route => {
    const req = route.request()
    const { origin, pathname, searchParams } = new URL(req.url())
    if (origin !== base) return route.abort()
    if (!pathname.startsWith('/api/')) return route.continue()
    const ok = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
    const fail = status => route.fulfill({ status, json: { code: status } })
    if (pathname === '/api/v1/site-config') return ok({ site_name: '演示官网', seo_description: '默认描述' })
    if (pathname === '/api/v1/projects/options') {
      queries.push(Object.fromEntries(searchParams))
      return ok([{ id: 14, name: '已发布项目' }], { page: 1, per_page: 20, total: 1 })
    }
    const api = pathname.replace('/api/v1/admin/', '')
    if (api === 'me/permissions') return ok({ permissions: allowed })
    if (api === name && req.method() === 'GET') return ok([row], { page: 1, per_page: Number(searchParams.get('per_page') || 10), total: 1 })
    if (api === 'seo-workbench/articles' && req.method() === 'GET') {
      return ok(articleFixture({ pages: [row], reviews: [], permissions: allowed }, searchParams))
    }
    // 工作台仅查询当前列表的政策纠错状态，交接写作稿不应启动纠错任务。
    if (scenario === 'handoff' && api === 'ai-corrections/statuses' && req.method() === 'POST') {
      assert.equal(req.headers().authorization, 'Bearer local-fixture')
      assert.equal(searchParams.size, 0)
      statusReads.push(req.postDataJSON())
      return ok({ items: [], total: 0, today: 0, active: 0 })
    }
    if (api === 'ai-writing/pages/4/revision') return ok({
      base_revision: scenario === 'new-version' ? 'newer' : 'base',
      updated_at: scenario === 'outdated' ? 'other' : row.updated_at,
    })
    if (api === 'project-categories/seo-context') {
      checks.push(req.postDataJSON())
      return ok({ context_revision: 'cat-v1', partial: true, items: [{ ref: 'P1', name: '预览项目' }] })
    }
    if ((api === name && req.method() === 'POST') || (api === name + '/' + row.id && req.method() === 'PUT')) {
      writes.push(req.postDataJSON())
      if (scenario === 'deleted') return fail(404)
      if (scenario === 'new-version' || (scenario === 'conflict' && writes.length === 1)) return fail(409)
      return ok(writes.at(-1))
    }
    if (!api.startsWith('ai-writing/tasks')) {
      errors.push(req.method() + ' ' + pathname)
      return route.abort()
    }
    assert.equal(req.headers().authorization, 'Bearer local-fixture')
    const input = req.postDataJSON()
    calls.push({ api, input })
    if (api === 'ai-writing/tasks') {
      request = input
      parts = [...(request.blocks || [])]
      steps = request.mode === 'seo' ? ['seo'] : ['plan', request.mode, 'review', 'revise', 'recheck', 'seo']
      task = {
        task_id: 'T1', revision: '1', calls: 0, budget: input.budget,
        part: 1, state: input.part_count > 1 ? 'uploading' : 'ready', stage: steps[0],
        expires_at: new Date(Date.now() + 30 * 60000).toISOString(), body_approved: false,
      }
      return ok(task)
    }
    if (api === 'ai-writing/tasks/T1') {
      assert.equal(req.method(), 'GET')
      if (options.snapshot === 'expired') return fail(404)
      if (options.snapshot === 'revoked') return fail(403)
      if (options.snapshot === 'changed') return ok({ ...task, revision: String(Number(task.revision) + 1) })
      if (options.snapshot === 'mismatch') return ok({ ...task, blocks: task.blocks.map((b, i) => i ? b : { ...b, text: '另一份文稿。' }) })
      return ok(task)
    }
    if (api === 'ai-writing/tasks/T1/cancel') return ok({ ...task, state: 'cancelled' })
    assert.equal(task.revision, input.revision)
    if (api === 'ai-writing/tasks/T1/verify') {
      if (scenario === 'revoked') return fail(403)
      proofs++
      if (proofs > 1 && options.renewalStatus) return fail(options.renewalStatus)
      if (proofs === 2 && options.slowRenewal) await sleep(600)
      return ok({ adoption_revision: (proofs === 1 ? 'proof-' : 'proof-' + proofs + '-') + input.fields.join('-') })
    }
    task.revision = String(Number(task.revision) + 1)
    if (api === 'ai-writing/tasks/T1/parts') {
      assert.equal(input.part, ++task.part)
      parts.push(...input.blocks)
      if (task.part === request.part_count) {
        task.state = 'ready'
        task.part = 1
      }
      return ok(task)
    }
    assert.equal(api, 'ai-writing/tasks/T1/step')
    if (scenario === 'delay') await sleep(600)
    if (scenario === 'network' && !failed) {
      failed = true
      task.revision = String(Number(task.revision) - 1)
      return fail(504)
    }
    if (scenario === 'quota' && !failed) {
      failed = true
      task.state = 'waiting'
      task.resume_at = new Date(Date.now() + 200).toISOString()
      return ok(task)
    }
    if (scenario === 'quota') delete task.resume_at
    task.calls++
    if (scenario === 'seo-failure' && task.stage === 'seo' && !failed) {
      failed = true
      task.state = 'failed'
      return ok(task)
    }
    if (scenario === 'batch-failure' && task.stage === 'optimize') {
      if (task.part === 3 && !failed) {
        failed = true
        task.state = 'failed'
        task.reason = '模型服务连接中断，请稍后重试。'
        if (options.shortPrefix) task.blocks.pop()
        return ok(task)
      }
      delete task.reason
      if (task.part < request.part_count) {
        task.state = 'ready'
        task.article_title = '申请材料怎么准备'
        task.issues = ['请核对政策适用日期。', '请补充申请人资格依据。']
        // 本例全是短段落，每批 24 段，只返回已经完成的部分。
        task.blocks = parts.slice(0, 24 * task.part).map((block, i) =>
          i === 1 || i === 47 ? { ...block, text: '提前整理材料。' } : block)
        task.part++
        return ok(task)
      }
      delete task.issues
      task.part = 1
    }
    if (scenario === 'review-failure' && task.stage === 'review') {
      task.state = 'failed'
      task.reason = '审校结果格式异常。'
      return ok(task)
    }
    if (['create', 'optimize'].includes(task.stage)) {
      task.article_title = '申请材料怎么准备'
      task.changes = ['精简准备建议']
      task.blocks = parts.length ? parts.map((block, i) => ({ ...block, text: i === 1 ? '提前整理材料。' : block.text })) : [
        { id: 'B1', kind: 'heading', text: '准备顺序' },
        { id: 'B2', kind: 'paragraph', text: '提前整理材料。' },
        { id: 'B3', kind: 'list_item', text: '保存原件。' },
      ]
    }
    if (task.stage === 'recheck') {
      task.body_approved = scenario !== 'blocked'
      task.coverage = { status: task.body_approved ? 'no_policy' : 'missing_evidence', total: 2, assessed: 2 }
      task.checks = [{ ref: task.blocks[1].id, status: task.coverage.status, reason: '请补齐资格依据。' }]
      if (!task.body_approved) {
        task.state = 'needs_review'
        task.issues = ['缺少官方依据']
        return ok(task)
      }
    }
    if (task.stage === 'seo') task.seo = seo
    steps.shift()
    task.stage = steps[0] || 'seo'
    task.state = steps.length ? 'ready' : 'done'
    return ok(task)
  })
  await page.goto(base + '/admin/' + (scenario === 'handoff' ? 'seo-workbench' : name))
  const btn = label => page.getByRole('button', { name: label, exact: true })
  const panel = page.locator('.writing')
  const button = label => panel.getByRole('button', { name: label, exact: true })
  const body = page.locator('.ProseMirror')
  const field = index => page.locator('.el-drawer .el-form-item').nth(index).locator('input').first()
  const edit = async () => {
    await btn(row === category ? '编辑 ' + row.name : '编辑').click()
    await page.locator('.seo-editor').waitFor()
  }
  const input = page.locator('.seo-editor input')
  return { page, body, btn, panel, button, edit, calls, writes, queries, checks, statusReads, input, field }
}

async function creation() {
  const { page, button, btn, panel, calls, writes, queries, body, input, field } = await editor()
  await btn('新建页面').click()
  await panel.waitFor()
  assert.equal(await button('生成文章').getAttribute('aria-pressed'), 'true')
  await panel.getByLabel('文章主题').fill('申请材料准备')
  await panel.locator('summary').first().click()
  await panel.getByLabel('公开参考资料').fill('联系人：张先生')
  assert.ok(await button('开始生成').isDisabled())
  await panel.getByLabel('公开参考资料').fill('公开流程说明')
  await panel.locator('.el-select').click()
  await page.getByRole('option', { name: '已发布项目' }).click()
  await page.keyboard.press('Escape')
  assert.equal(queries[0].per_page, '20')
  await button('开始生成').press('Enter')
  await button('采用整稿').waitFor()
  assert.equal(calls[0].input.mode, 'create')
  assert.equal(calls[0].input.page_id, undefined)
  assert.deepEqual(calls[0].input.project_ids, [14])
  assert.equal(calls.filter(c => c.api.endsWith('/step')).length, 6)
  assert.equal((await body.innerText()).trim(), '')
  assert.equal(await input.inputValue(), '')
  await button('采用整稿').press('Enter')
  await button('撤销采用').waitFor()
  assert.equal(await field(0).inputValue(), '申请材料怎么准备')
  assert.equal(await body.locator('li').innerText(), '保存原件。')
  assert.equal(await body.locator('h2').innerText(), '准备顺序')
  assert.equal(await input.inputValue(), seo.suggestion.title)
  assert.equal(writes.length, 0)
  await field(1).fill('guide')
  await btn('保存').click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes[0].status, 'draft')
  assert.equal(writes[0].slug, 'guide')
  assert.equal(writes[0].project_id, null)
  assert.deepEqual(writes[0].ai_adoption, { task_id: 'T1', adoption_revision: 'proof-body-title-description', base_revision: '', fields: ['body', 'title', 'description'] })
  assert.equal(writes[0].base_revision, undefined)
  await page.close()
  console.log('新稿、项目分页、敏感拦截、自动复审、结构化采用与手动创建通过')
}

async function optimize() {
  const row = {
    ...story,
    meta_description: '',
    content: story.content + '<p>普通段落。</p>'.repeat(25),
  }
  const { page, button, panel, edit, calls, writes, body, field } = await editor({ row })
  await edit()
  await button('开始优化').click()
  await button('采用整稿').waitFor()
  const start = calls[0].input
  assert.equal(start.mode, 'optimize')
  assert.equal(start.scene, 'seo-news')
  assert.equal(start.page_id, 4)
  assert.equal(start.base_revision, 'base')
  assert.equal(start.part_count, 2)
  assert.equal(start.budget, 10)
  assert.equal(start.blocks[2].read_only, true)
  assert.equal(calls[1].input.part, 2)
  assert.doesNotMatch(JSON.stringify(calls), /<strong>|<p>|cover_image|project_id|status|slug/)
  await button('原文').click()
  await panel.locator('.headline').filter({ hasText: '青岚计划说明 - 演示官网' }).waitFor()
  assert.match(await panel.locator('.headline + p').innerText(), /^续签材料 请预先整理文件。 原文 不可改。/)
  await button('修改对照').click()
  await panel.locator('del').filter({ hasText: '请预先整理文件。' }).waitFor()
  await button('采用整稿').click()
  await button('撤销采用').waitFor()
  assert.equal(await body.locator('strong').innerText(), '原文')
  assert.match(await body.innerText(), /提前整理材料/)
  await button('撤销采用').press('Enter')
  await button('开始优化').waitFor()
  assert.equal(await field(0).inputValue(), story.title)
  assert.equal(await body.innerHTML(), row.content)
  assert.equal(writes.length, 0)
  await page.close()
  console.log('新闻、长文自动分批、修改对照、格式保真与整批撤销通过')
}

async function partialDraft() {
  const { page, button, panel, edit, calls, writes, body } = await editor({ row: longStory, scenario: 'batch-failure', mobile: true })
  await edit()
  await button('开始优化').click()
  await panel.getByText('优化正文 · 第 3 / 4 批未完成').waitFor()
  await panel.getByRole('alert').filter({ hasText: '模型服务连接中断' }).waitFor()
  await panel.getByText(/重试可能产生费用/).waitFor()
  assert.equal(await button('继续任务').count(), 1)
  assert.equal(await button('采用整稿').count(), 0)
  assert.equal(await button('采用候选稿').count(), 0)
  assert.ok(await button('采用已优化部分').isEnabled())
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  const prior = panel.getByText('请核对政策适用日期。')
  const summary = panel.getByText('前序待核提示（2 条）')
  assert.ok(await prior.isHidden())
  await summary.press('Enter')
  await prior.waitFor()
  await summary.press('Enter')
  assert.doesNotMatch(await panel.locator('article').innerText(), /申请材料怎么准备/)
  assert.equal(await panel.locator('article').getByText('请预先整理文件。').count(), 46)
  assert.equal(await panel.locator('article').getByText('提前整理材料。').count(), 2)
  await button('原文').click()
  await panel.locator('article').getByText('最后一批正文。').waitFor()
  await button('修改对照').click()
  assert.deepEqual(await panel.locator('del').allTextContents(), ['请预先整理文件。', '请预先整理文件。'])
  assert.equal(calls.filter(c => c.api.endsWith('/step')).length, 4)
  const before = calls.length
  await button('继续任务').press('Enter')
  await button('采用整稿').waitFor()
  assert.equal(calls[before].api, 'ai-writing/tasks/T1')
  assert.equal(calls[before + 1].api, 'ai-writing/tasks/T1/step')
  assert.deepEqual(calls[before + 1].input, { revision: '8', action: 'retry' })
  assert.equal(calls.filter(c => c.input?.action === 'retry').length, 1)
  assert.equal(calls.filter(c => c.api === 'ai-writing/tasks').length, 1)
  assert.equal(calls.filter(c => c.api.endsWith('/parts')).length, 3)
  assert.equal(await summary.count(), 0)
  assert.equal(await body.innerHTML(), longStory.content)
  assert.equal(writes.length, 0)
  await page.close()
  console.log('长文失败定位、前序提示折叠、部分稿对照与原任务手动重试通过')
}

// 未完成的前缀和已生成的整篇候选均只能填入手工稿，不能取得已审核凭证。
async function manualDrafts() {
  for (const scenario of ['batch-failure', 'blocked', 'review-failure']) {
    const partial = scenario === 'batch-failure'
    const row = partial ? longStory : story
    const { page, button, btn, panel, edit, calls, writes, body, field, input } = await editor({ row, scenario })
    const use = button(partial ? '采用已优化部分' : '采用候选稿')
    const box = page.locator('.el-message-box')
    await edit()
    await button('开始优化').click()
    await use.waitFor()
    assert.equal(await button('采用整稿').count(), 0)
    assert.equal(await button('仅采用正文').count(), 0)
    const before = calls.length
    if (partial) {
      // 先点抽屉的保存时，提示应明确指向正确的采用入口。
      await btn('保存').click()
      await box.getByText(/候选内容尚未填入.*采用已优化部分.*保存后将更新官网/).waitFor()
      await box.getByText('取消', { exact: true }).click()
      await box.waitFor({ state: 'hidden' })
      assert.equal(writes.length, 0)
      await use.click()
      await box.getByText('取消', { exact: true }).click()
      await box.waitFor({ state: 'hidden' })
      assert.equal(calls.length, before)
      assert.equal(await body.innerHTML(), row.content)
    }
    await use.click()
    await box.getByText('确定', { exact: true }).click()
    await button('撤销采用').waitFor()
    assert.deepEqual(calls.slice(before).map(c => c.api), ['ai-writing/tasks/T1'])
    assert.equal(writes.length, 0)
    const expected = partial
      ? longParagraphs.map((text, i) => i === 1 || i === 47 ? '<p>提前整理材料。</p>' : text).join('')
      : row.content.replace('请预先整理文件。', '提前整理材料。')
    const title = partial ? row.title : '申请材料怎么准备'
    assert.equal(await field(0).inputValue(), title)
    assert.equal(await body.innerHTML(), expected)
    assert.equal(await input.inputValue(), row.meta_title)
    assert.equal(await page.locator('.seo-editor textarea').inputValue(), row.meta_description)
    if (scenario === 'review-failure') {
      await button('撤销采用').click()
      await button('开始优化').waitFor()
      assert.equal(await field(0).inputValue(), row.title)
      assert.equal(await body.innerHTML(), row.content)
      assert.equal(writes.length, 0)
    } else {
      await btn('保存').click()
      await box.getByText(/按手工稿保存/).waitFor()
      assert.equal(writes.length, 0)
      await box.getByText('确定', { exact: true }).click()
      await panel.waitFor({ state: 'detached' })
      assert.equal(writes.length, 1)
      assert.equal(writes[0].title, title)
      assert.equal(writes[0].content, expected)
      assert.equal(writes[0].meta_title, row.meta_title)
      assert.equal(writes[0].meta_description, row.meta_description)
      assert.equal(writes[0].base_revision, row.base_revision)
      assert.equal(writes[0].ai_adoption, undefined)
    }
    assert.equal(calls.filter(c => c.api.endsWith('/verify')).length, 0)
    await page.close()
  }
  console.log('部分稿和完整待核稿确认、撤销、保留 SEO 与手工保存通过')
}

async function manualDraftGuards() {
  const errors = { expired: /任务已失效/, changed: /依据已变化/, mismatch: /依据已变化/, revoked: /无权执行/ }
  for (const options of [{ shortPrefix: true }, ...Object.keys(errors).map(snapshot => ({ snapshot }))]) {
    const { page, button, panel, edit, calls, writes, body, field } = await editor({
      row: longStory, scenario: 'batch-failure', ...options,
    })
    await edit()
    await button('开始优化').click()
    await button('继续任务').waitFor()
    if (options.shortPrefix) {
      assert.equal(await button('采用已优化部分').count(), 0)
    } else {
      await button('采用已优化部分').click()
      await page.locator('.el-message-box').getByText('确定', { exact: true }).click()
      await panel.getByText(errors[options.snapshot]).waitFor()
      assert.equal(calls.at(-1).api, 'ai-writing/tasks/T1')
    }
    assert.equal(await button('采用候选稿').count(), 0)
    assert.equal(await button('撤销采用').count(), 0)
    assert.equal(await field(0).inputValue(), longStory.title)
    assert.equal(await body.innerHTML(), longStory.content)
    assert.equal(writes.length, 0)
    await page.close()
  }
  console.log('部分稿缺块、任务过期、撤权、版本或正文变化拦截通过')
}

async function manualCreation() {
  const { page, button, btn, panel, calls, writes, body, field } = await editor({ scenario: 'blocked' })
  await btn('新建页面').click()
  await panel.getByLabel('文章主题').fill('申请材料准备')
  await button('开始生成').click()
  await button('采用候选稿').press('Enter')
  const box = page.locator('.el-message-box')
  await box.getByText('确定', { exact: true }).click()
  await button('撤销采用').waitFor()
  assert.equal(await body.locator('h2').innerText(), '准备顺序')
  assert.equal(await body.locator('li').innerText(), '保存原件。')
  await field(0).fill('手动补充的标题')
  await button('撤销采用').waitFor({ state: 'detached' })
  await button('手动修订与复审').click()
  assert.ok(await button('提交复审').isEnabled())
  assert.equal(calls.filter(c => c.api === 'ai-writing/tasks').length, 1)
  await field(1).fill('manual-draft')
  await btn('保存').click()
  await box.getByText(/按手工稿保存/).waitFor()
  await box.getByText('确定', { exact: true }).click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes.length, 1)
  assert.equal(writes[0].title, '手动补充的标题')
  assert.equal(writes[0].status, 'draft')
  assert.equal(writes[0].ai_adoption, undefined)
  assert.ok(!calls.some(c => c.api.endsWith('/verify')))
  await page.close()
  console.log('新稿人工采用、手改、复审入口与无凭证草稿保存通过')
}

async function independentSeo() {
  const { page, button, btn, edit, calls, writes, panel, input, checks } = await editor({ mobile: true, row: category })
  await edit()
  await panel.getByText('附带已发布项目资料').click()
  await panel.getByText('P1 · 预览项目').waitFor()
  await button('生成 SEO 文案').click()
  await button('全部采用').waitFor()
  assert.deepEqual(checks, [{ category_id: 5 }])
  assert.equal(calls[0].input.context_revision, 'cat-v1')
  assert.equal(calls[0].input.budget, 1)
  assert.equal(calls[0].input.scene, 'seo-category')
  assert.doesNotMatch(JSON.stringify(calls), /不能传给模型|预览项目|guide_questions/)
  assert.ok(await button('采用标题').isDisabled())
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  await button('采用描述').click()
  await button('再采用标题').waitFor()
  assert.equal(await input.inputValue(), '')
  await button('再采用标题').click()
  await button('撤销采用').waitFor()
  assert.equal(await input.inputValue(), seo.suggestion.title)
  assert.deepEqual(calls.filter(c => c.api.endsWith('/verify')).map(c => c.input.fields), [
    ['description'], ['title', 'description'],
  ])
  await btn('保存').click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes[0].ai_adoption, undefined)
  assert.deepEqual(writes[0].guide_questions, category.guide_questions)
  await page.close()
  console.log('窄屏类目、项目资料预览、字段组合限制和原保存契约通过')
}

async function handoff() {
  const { page, button, btn, calls, panel, writes, statusReads } = await editor({
    scenario: 'handoff', permissions: ['pages:read', 'pages:write', 'ai:body', 'ai:seo'],
  })
  await page.locator('.audit-row .el-checkbox').first().click()
  await btn('预览全文优化').click()
  await btn('确认生成 1 条').click()
  await btn('到编辑器核对').click()
  await button('采用整稿').waitFor()
  assert.equal(new URL(page.url()).pathname, '/admin/pages')
  assert.equal(new URL(page.url()).search, '')
  assert.deepEqual(statusReads, [{ page_ids: [story.id] }])
  assert.equal(calls.filter(item => item.api === 'ai-writing/tasks').length, 1)
  await button('采用整稿').click()
  await panel.getByText(/已填入表单/).waitFor()
  assert.equal(writes.length, 0)
  await page.close()
  console.log('工作台跨路由交接、原稿定位和采用前复核通过')
}

async function guards() {
  for (const row of [
    { ...story, content: '<p>联系人：张先生</p>' },
    { ...story, content: '<p hidden>隐私内容</p><p>可见材料</p>' },
    { ...story, content: '<p>' + '长'.repeat(4001) + '</p>' },
  ]) {
    const { edit, page, button, calls, panel } = await editor({ row })
    await edit()
    await panel.getByRole('alert').filter({ hasText: /隐|保留|资料|无法/ }).first().waitFor()
    assert.ok(await button('开始优化').isDisabled())
    assert.equal(calls.length, 0)
    await page.close()
  }
  for (const options of [
    { permissions: ['pages:read', 'pages:write'] },
    { permissions: ['pages:read', 'ai:seo'] },
    { row: { ...story, slug: '/about/' } },
  ]) {
    const { page, panel, edit, calls, input } = await editor(options)
    await edit()
    assert.equal(await panel.count(), 0)
    assert.ok(await input.isEditable())
    assert.equal(calls.length, 0)
    await page.close()
  }
  for (const scenario of ['outdated', 'new-version']) {
    const { page, button, panel, edit, calls, field, btn, writes } = await editor({ scenario })
    await edit()
    await panel.getByText(/列表记录与服务器版本不一致/).waitFor()
    assert.ok(await button('开始优化').isDisabled())
    assert.equal(calls.length, 0)
    if (scenario === 'new-version') {
      await field(0).fill('保留手工修改')
      await btn('保存').click()
      await page.getByText(/表单已保留/).waitFor()
      assert.equal(await field(0).inputValue(), '保留手工修改')
      assert.equal(writes[0].base_revision, story.base_revision)
      assert.equal(writes[0].ai_adoption, undefined)
    }
    await page.close()
  }
  for (const scenario of ['deleted', 'missing-version']) {
    const row = scenario === 'deleted' ? story : { ...story, base_revision: '' }
    const { page, edit, field, btn, writes } = await editor({ scenario, row })
    await edit()
    await field(0).fill('本地手工稿')
    await btn('保存').click()
    await page.getByText(scenario === 'deleted' ? /页面或核验任务已失效/ : /缺少页面版本/).waitFor()
    assert.equal(await field(0).inputValue(), '本地手工稿')
    assert.equal(writes.length, scenario === 'deleted' ? 1 : 0)
    await page.close()
  }
  console.log('敏感内容、隐藏段落、超长单句、权限、重定向、初始版本冲突和稿件缺失保护通过')
}

async function seoOnly() {
  const { edit, page, button, btn, panel, calls, writes, input } = await editor({
    row: { ...story, meta_title: '续签 - {site_name}' }, permissions: permissions.filter(p => p !== 'ai:body'),
  })
  await edit()
  assert.equal(await button('优化全文').count(), 0)
  await page.getByTitle('源码', { exact: true }).click()
  await panel.getByText(/源码尚未应用/).waitFor()
  await btn('取消修改').click()
  await button('生成 SEO 文案').click()
  await button('采用描述').waitFor()
  assert.ok(await button('全部采用').isDisabled())
  assert.match(calls[0].input.seo.excerpt, /请预先整理文件/)
  await button('采用描述').click()
  await button('撤销采用').waitFor()
  assert.equal(await input.inputValue(), '续签 - {site_name}')
  await btn('保存').click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes[0].meta_description, seo.suggestion.description)
  assert.deepEqual(writes[0].ai_adoption.fields, ['description'])
  assert.equal(writes[0].content, story.content)
  await page.close()
  console.log('独立 SEO、未应用源码、占位符和单字段采用通过')
}

async function blocked() {
  const { page, button, btn, edit, panel, writes, body } = await editor({ scenario: 'blocked', mobile: true })
  await edit()
  await button('开始优化').click()
  await button('采用候选稿').waitFor()
  assert.equal(await button('采用整稿').count(), 0)
  await button('核验明细').click()
  await panel.getByText('请补齐资格依据。').waitFor()
  assert.match(await body.innerText(), /请预先整理文件/)
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  await btn('取消').click()
  await page.locator('.el-message-box').getByText('确定', { exact: true }).click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes.length, 0)
  await page.close()
  console.log('待核稿保留、窄屏核验、手动离开提示通过')
}

async function cancellation() {
  for (const editDuring of [true, false]) {
    const { page, button, panel, edit, calls, field } = await editor({ scenario: 'delay' })
    await edit()
    await Promise.all([page.waitForRequest(r => r.url().endsWith('/step')), button('开始优化').click()])
    if (editDuring) await field(0).fill('正在手动编辑')
    else await button('停止后续步骤').press('Enter')
    await panel.getByText(/已停止后续步骤/).waitFor()
    await sleep(700)
    assert.equal(calls.filter(c => c.api.endsWith('/step')).length, 1)
    assert.equal(calls.filter(c => c.api.endsWith('/cancel')).length, 1)
    assert.equal(await button('采用整稿').count(), 0)
    await page.close()
  }
  console.log('停止、手改原稿、迟到结果丢弃与取消请求通过')
}

async function retryAndSave() {
  for (const scenario of ['network', 'seo-failure', 'quota', 'revoked', 'conflict']) {
    const { page, button, edit, calls, writes, panel, btn, field } = await editor({ scenario })
    await edit()
    await button('开始优化').click()
    if (scenario === 'network') {
      await panel.getByText(/调用超时/).waitFor()
      assert.equal(calls.length, 2)
      await button('继续任务').click()
    }
    if (scenario === 'seo-failure') {
      await button('仅采用正文').waitFor()
      await button('只重试 SEO').click()
      await button('采用整稿').waitFor()
      assert.deepEqual(calls.at(-1).input, { revision: '7', action: 'retry', extra_budget: 1 })
      assert.equal(calls.filter(c => c.api.endsWith('/step')).length, 7)
    }
    await button('采用整稿').click()
    if (scenario === 'revoked') {
      await panel.getByText(/账号已无权/).waitFor()
      assert.equal(await field(0).inputValue(), story.title)
      assert.equal(writes.length, 0)
    } else {
      await button('撤销采用').waitFor()
      if (scenario === 'conflict') {
        await btn('保存').click()
        await page.locator('.el-message--error').waitFor()
        assert.equal(writes[0].ai_adoption.base_revision, 'base')
        assert.equal(writes[0].base_revision, undefined)
        assert.equal(await field(0).inputValue(), '申请材料怎么准备')
        await field(0).fill('人工改写')
        await panel.getByText(/旧撤销已失效/).waitFor()
        assert.equal(await button('撤销采用').count(), 0)
        await btn('保存').click()
        await page.locator('.el-message-box').getByText('确定', { exact: true }).click()
        await panel.waitFor({ state: 'detached' })
        assert.equal(writes[1].title, '人工改写')
        assert.equal(writes[1].base_revision, story.base_revision)
        assert.equal(writes[1].ai_adoption, undefined)
      }
    }
    await page.close()
  }
  console.log('超时不重发、仅重试 SEO、分钟额度自动恢复、越权采用、保存冲突与手工改写通过')
}

async function adopted(options = {}) {
  const view = await editor(options)
  const { page, edit, button } = view
  const now = Date.now()
  await page.clock.setFixedTime(now)
  await edit()
  await button('开始优化').click()
  await button(options.scenario === 'seo-failure' ? '仅采用正文' : '采用整稿').click()
  await button('撤销采用').waitFor()
  return { ...view, advance: minutes => page.clock.setFixedTime(now + minutes * 60000) }
}

async function adoptionExpiry() {
  for (const minutes of [14, 15, 16]) {
    const { page, advance, calls, writes, btn, panel, body } = await adopted()
    const before = await body.innerHTML()
    await advance(minutes)
    await btn('保存').click()
    await panel.waitFor({ state: 'detached' })
    const checks = calls.filter(c => c.api.endsWith('/verify'))
    assert.equal(checks.length, minutes < 15 ? 1 : 2, '采用后 ' + minutes + ' 分钟的凭证校验次数')
    assert.deepEqual(checks.at(-1).input, checks[0].input)
    assert.equal(calls.filter(c => c.api.endsWith('/step')).length, 6)
    assert.equal(writes.length, 1)
    assert.equal(writes[0].content, before)
    assert.equal(writes[0].ai_adoption.adoption_revision, (minutes < 15 ? 'proof-' : 'proof-2-') + 'body-title-description')
    await page.close()
  }
  for (const [minutes, renewalStatus, feedback] of [
    [16, 403, /账号已无权/], [16, 409, /依据已变化/], [31, 404, /任务已失效/], [120, 404, /任务已失效/],
  ]) {
    const { page, advance, calls, writes, btn, panel, body, button } = await adopted({ renewalStatus })
    const before = await body.innerHTML()
    await advance(minutes)
    await btn('保存').click()
    await panel.getByText(feedback).waitFor()
    await page.locator('.el-message--error').getByText(/表单已保留/).waitFor()
    assert.equal(writes.length, 0)
    assert.equal(await body.innerHTML(), before)
    assert.equal(calls.at(-1).api, 'ai-writing/tasks/T1/verify')
    if (minutes === 31) {
      await button('放弃核验证明').click()
      await page.locator('.el-message-box').getByText('确定', { exact: true }).click()
      await panel.getByText(/后续将按手工稿保存/).waitFor()
      assert.equal(await page.evaluate(() => window.dispatchEvent(new Event('beforeunload', { cancelable: true }))), false)
      await btn('保存').click()
      await panel.waitFor({ state: 'detached' })
      assert.equal(writes.length, 1)
      assert.equal(writes[0].content, before)
      assert.equal(writes[0].ai_adoption, undefined)
      assert.equal(writes[0].base_revision, story.base_revision)
    }
    await page.close()
  }
  console.log('凭证到期、无模型复验、任务失效、权限和版本冲突保留稿件通过')
}

async function adoptionGuards() {
  const { page, advance, calls, btn, button, writes, panel, field } = await adopted({ scenario: 'seo-failure', slowRenewal: true })
  const box = page.locator('.el-message-box')
  await btn('取消').click()
  await box.getByText(/尚未保存/).waitFor()
  await box.getByText('取消', { exact: true }).click()
  await box.waitFor({ state: 'hidden' })
  await Promise.all([
    page.waitForEvent('dialog').then(async dialog => {
      await dialog.dismiss()
      assert.equal(dialog.type(), 'beforeunload')
    }),
    page.evaluate(() => window.location.reload()),
  ])
  assert.equal(await field(0).inputValue(), '申请材料怎么准备')
  await advance(16)
  await Promise.all([page.waitForRequest(r => r.url().endsWith('/verify')), btn('保存').click()])
  await button('停止后续步骤').click()
  await sleep(700)
  assert.equal(writes.length, 0)
  assert.equal(calls.filter(c => c.api.endsWith('/cancel')).length, 0)
  await btn('保存').click()
  await panel.waitFor({ state: 'detached' })
  assert.equal(writes.length, 1)
  assert.equal(writes[0].ai_adoption.adoption_revision, 'proof-3-body')
  assert.equal(calls.filter(c => c.api.endsWith('/step')).length, 6)
  await page.close()
  console.log('已采用稿关闭、刷新保护，取消核验和手动重试通过')
}

try {
  for (let i = 0; i < 100; i++) {
    if (server && server.exitCode !== null) throw new Error('Nuxt 启动失败，请先在 frontend/ 构建')
    if (await fetch(base + '/admin/pages', { signal: AbortSignal.timeout(2000) }).then(r => r.ok, () => false)) break
    if (i === 99) throw new Error('等待 Nuxt 就绪超时')
    await sleep(100)
  }
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  await adoptionExpiry()
  await adoptionGuards()
  await handoff()
  await creation()
  await optimize()
  await partialDraft()
  await manualDrafts()
  await manualDraftGuards()
  await manualCreation()
  await independentSeo()
  await guards()
  await seoOnly()
  await blocked()
  await cancellation()
  await retryAndSave()
  assert.deepEqual(errors, [])
} catch (err) {
  console.error('浏览器异常', errors)
  for (const ctx of browser?.contexts() || []) for (const page of ctx.pages()) {
    console.error((await page.locator('body').innerText().catch(() => '')).slice(-1200))
  }
  throw err
} finally {
  await browser?.close()
  server?.kill()
}
