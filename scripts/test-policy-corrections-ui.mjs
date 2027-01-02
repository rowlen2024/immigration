// 与工作台浏览器用例共享鉴权和页面夹具。所有政策名称、结论和网址均为合成数据。
import assert from 'node:assert/strict'

const perms = ['pages:read', 'pages:write', 'ai:seo', 'ai:body']
const guide = { title: '材料指南', url: 'https://example.gov/guide.pdf', excerpt: '列明所需材料。', page: 3 }
export function correctionFixture(test) {
  const rows = test.corrections = []
  const saves = test.correctionSaves = []
  function create(pageId) {
    const page = test.pages.find(row => row.id === pageId)
    const id = rows.length + 1
    const t = {
      id, page_id: pageId, page_status: page.status, base_revision: page.base_revision, title: page.title,
      ...(id > 1 ? { correction_skill_version: 3 } : {}),
      status: test.initialState || 'completed', count: 2, stage: '联网核对',
      get handling() {
        if (!['completed', 'partial'].includes(this.status)) return ''
        if (!this.count) return this.status === 'completed' ? 'unchanged' : 'unavailable'
        return this.saved_count + this.ignored_count === this.count ? 'handled' : 'pending'
      },
      saved_count: 0,
      get ignored_count() { return this.findings.filter(f => f.decision === 'ignored').length },
      calls: test.initialState === 'queued' ? 0 : 2,
      tokens: test.initialState === 'queued' ? 0 : 1000,
      created_at: new Date().toISOString(), updated_at: new Date().toISOString(), stale: false,
      lines: [page.title, '申请人可按家庭情况准备材料。', '联系 123 456 789'],
      after: [page.title + '说明', '申请人须按清单准备材料。', '联系 123 456 789'],
      limits: test.initialState === 'partial' ? (test.correctionLimits || ['未核实适用日期。']) : [],
      findings: [
        { id: id * 10 + 1, line: 0, quote: page.title, fix: page.title + '说明', priority: '补限定', decision: 'pending',
          basis: '标题须说明材料用途。', boundary: '原标题的适用范围未证实。', problem: '标题缺少适用范围', sources: [guide] },
        { id: id * 10 + 2, line: 1, quote: '可按家庭情况', fix: '须按清单', priority: '优先改', decision: 'pending',
          basis: '需要按清单准备。', problem: '材料准备方式有误', sources: [{ ...guide, url: 'javascript:alert(1)' }] },
      ],
    }
    rows.unshift(t)
    return t
  }
  function summary(t) {
    const { lines, after, findings, limits, page_status, ...fields } = t
    return fields
  }
  test.createTask = create
  const latestID = id => rows.find(t => t.page_id === id)?.id || 0
  const detail = task => ({ ...task, latest_id: latestID(task.page_id) })
  return (route, api, ok, query) => {
    if (!perms.every(p => test.permissions.includes(p))) {
      assert.ok(test.revokeCorrection)
      return route.fulfill({ status: 403 })
    }
    const path = api.slice('admin/ai-corrections/'.length)
    const request = route.request()
    const input = request.postData() ? request.postDataJSON() : null
    if (path === 'active') {
      assert.equal(request.method(), 'GET')
      assert.equal(query.size, 0)
      const items = test.pages.filter(page => page.status === 'published' && page.slug !== 'about')
        .map(page => rows.find(t => t.page_id === page.id))
        .filter(task => ['queued', 'running'].includes(task?.status))
        .map(({ id, page_id, status }) => ({ id, page_id, status }))
      return ok({ items })
    }
    if (path === 'statuses') {
      assert.deepEqual(Object.keys(input), ['page_ids'])
      const ids = input.page_ids
      assert.ok(ids.length > 0 && ids.length <= 20)
      return ok({ items: ids.map(id => rows.find(t => t.page_id === id)).filter(Boolean).map(summary), active: 0, today: 0 })
    }
    if (path === 'batches') {
      assert.match(input.client_request_id, /^[\da-f-]{36}$/i)
      assert.deepEqual(input.page_ids, test.expectedBatch || [1, 2])
      assert.deepEqual(input.expected_task_ids, input.page_ids.map(latestID))
      return ok({ items: input.page_ids.map(id => summary(create(id))) })
    }
    const [kind, key, action] = path.split('/')
    const id = Number(key)
    if (kind === 'pages') {
      if (action === 'report') {
        const task = rows.find(t => t.page_id === id)
        return ok({ task: task ? detail(task) : null })
      }
      if (action === 'history') {
        assert.equal(query.get('per_page'), '10')
        const items = rows.filter(t => t.page_id === id)
        return ok({ items: items.map(summary), latest_id: latestID(id), total: items.length })
      }
      assert.equal(request.method(), 'POST')
      assert.equal(input.expected_task_id, latestID(id))
      assert.equal(input.base_revision, test.pages.find(page => page.id === id).base_revision)
      assert.deepEqual(Object.keys(input).sort(), ['base_revision', 'client_request_id', 'expected_task_id'])
      assert.match(input.client_request_id, /^[\da-f-]{36}$/i)
      return ok(summary(create(id)))
    }
    if (kind === 'findings') {
      const task = rows.find(t => t.findings.some(f => f.id === id))
      task.findings.find(f => f.id === id).decision = input.decision
      return ok(detail(task))
    }
    assert.equal(kind, 'tasks')
    const task = rows.find(t => t.id === id)
    if (action === 'cancel') {
      task.status = 'cancelled'
      return ok(summary(task))
    }
    if (action === 'retry') return ok(summary(create(task.page_id)))
    if (action === 'save') {
      const page = test.pages.find(item => item.id === task.page_id)
      assert.equal(request.method(), 'POST')
      assert.deepEqual(Object.keys(input).sort(), ['base_revision', 'finding_ids'])
      assert.equal(input.base_revision, task.base_revision)
      assert.ok(input.finding_ids.length && input.finding_ids.every(id => task.findings.some(f => f.id === id && f.decision !== 'ignored')))
      if (test.saveConflict || page.base_revision !== input.base_revision) return route.fulfill({ status: 409 })
      saves.push(input.finding_ids)
      task.saved_count = input.finding_ids.length
      for (const item of task.findings) {
        if (input.finding_ids.includes(item.id)) item.decision = 'accepted'
        else if (item.decision === 'accepted') item.decision = 'pending'
      }
      const [title, text, contact] = task.lines.map((line, i) => task.findings[i]?.decision === 'accepted' ? task.after[i] : line)
      const saved = {
        title, content: '<p>' + text + '</p><p>' + contact + '</p>',
        base_revision: 'saved-' + task.id, updated_at: new Date().toISOString(),
      }
      Object.assign(page, saved)
      for (const row of rows) if (row.page_id === page.id) row.stale = true
      return ok({ page_id: task.page_id, ...saved })
    }
    assert.equal(action, undefined, '审核面板不再请求整稿和旧编辑器草稿')
    return ok(detail(task))
  }
}

const drawer = p => p.getByRole('dialog', { name: 'AI 政策纠错', exact: true })
const click = (el, name) => el.getByRole('button', { name, exact: true }).click()
const confirm = (p, approved = true) => click(p.locator('.el-message-box'), approved ? '确定' : '取消')

/** 核查状态和建议数应分别显示，已有报告不因底稿更新改变结论。 */
async function checkSummary(container, state, suggestions) {
  const summary = container.locator('.correction-summary')
  await summary.getByText(state, { exact: true }).waitFor()
  if (suggestions) await summary.getByText(suggestions, { exact: true }).waitFor()
  else assert.equal(await summary.locator('.suggestions').count(), 0)
}

async function checkPartialReport(panel) {
  await checkSummary(panel, '核查受限', '待处理 · 2 处修改建议')
  await panel.getByText(/政策纠错 v3/).first().waitFor()
  const summary = panel.getByText('14 项未核实')
  await summary.waitFor()
  assert.equal(await panel.locator('.summary details').evaluate(el => el.open), false)
  await panel.getByText('AI 引用依据', { exact: true }).first().waitFor()
  const first = panel.getByText('标题缺少适用范围')
  await first.waitFor()
  const box = await first.boundingBox()
  const body = await panel.locator('.el-drawer__body').boundingBox()
  assert.ok(box.y >= body.y && box.y + box.height <= body.y + body.height, '首条建议应在抽屉首屏可见')
  await summary.click()
  await panel.getByText('原文未读 · 2', { exact: true }).waitFor()
  await panel.getByText('复核未完成 · 1', { exact: true }).waitFor()
  await panel.getByText('引用校验 · 1', { exact: true }).waitFor()
  await panel.getByText('官方资料冲突 · 1', { exact: true }).waitFor()
  await panel.getByText('未核实第 14 段的适用日期。').waitFor()
}

const manyLimits = Array.from({ length: 14 }, (_, i) => '未核实第 ' + (i + 1) + ' 段的适用日期。')
manyLimits.splice(0, 5, '【原文未读】原表不可读。', '【引用校验】网址不在本轮记录。', '【原文未读】没有取得附件。', '【官方资料冲突】两版清单不一致。', '【复核未完成】已取得材料，但未能完成复核。')

async function reportWorkflow(open) {
  const t = await open(perms)
  const { p, button } = t
  await button('AI 政策纠错').first().click()
  const panel = drawer(p)
  await panel.getByText(/发送脱敏文字/).waitFor()
  assert.equal(t.corrections.length, 0)
  await click(panel, '开始核查')
  const changes = panel.locator('.finding')
  await changes.nth(1).waitFor()
  await checkSummary(panel, '核查完成', '待处理 · 2 处修改建议')
  await checkSummary(p.locator('.audit-row').first(), '核查完成', '待处理 · 2 处修改建议')
  assert.equal(await panel.locator('.summary details').count(), 0)
  assert.equal(t.corrections.length, 1)
  assert.equal(await changes.locator('a').count(), 1)
  assert.equal(await changes.locator('a').getAttribute('href'), 'https://example.gov/guide.pdf#page=3')
  await panel.locator('.filters .el-select').filter({ has: p.getByLabel('修改类型') }).click()
  await p.getByRole('option', { name: '优先改' }).click()
  assert.equal(await changes.count(), 1)
  await click(panel, '第 1 段 · 回到原文')
  await panel.locator('del').getByText('可按家庭情况').waitFor()
  assert.equal(await panel.locator('ins').count(), 2)
  await panel.getByText('只看改动').click()
  assert.equal(await panel.getByText('联系 123 456 789').count(), 0)
  await p.evaluate(() => Object.defineProperty(navigator, 'clipboard', { value: { writeText: value => { window.clip = value } } }))
  await click(panel, '复制优化稿')
  assert.equal(await p.evaluate(() => window.clip), t.corrections[0].after.join('\n\n'))
  await click(panel, '查看修改 1 的依据 ↗')
  await click(changes.first(), '忽略')
  await changes.first().getByText(/原标题的适用范围未证实/).waitFor()
  await click(panel, '全文对比')
  await panel.getByText(/原标题的适用范围未证实/).waitFor()
  assert.equal(await panel.locator('ins').count(), 1)
  await click(panel, '问题与依据 2')
  await click(changes.first(), '撤销忽略')
  await click(changes.first(), '选用')
  await click(panel, '保存已选（1）')
  await panel.getByText('本次将保存 1 处修改').waitFor()
  assert.equal(await panel.getByText(/原标题的适用范围未证实/).count(), 0)
  assert.equal(await panel.locator('ins').count(), 1)
  assert.equal(await panel.locator('ins').innerText(), t.corrections[0].after[0])
  await click(panel, '返回选择')
  await click(changes.nth(1), '选用')
  await click(panel, '保存已选（2）')
  assert.equal(await panel.locator('ins').count(), 2)
  await click(panel, '返回选择')
  await click(changes.first(), '取消选用')
  await click(changes.first(), '忽略')
  await changes.first().getByText('已忽略').waitFor()
  await click(panel, '保存已选（1）')
  await panel.getByText(/文章已发布，保存后将更新官网/).waitFor()
  await panel.getByText(/原标题的适用范围未证实/).waitFor()
  assert.equal(await panel.locator('ins').innerText(), '须按清单')
  assert.equal(t.correctionSaves.length, 0)
  t.saveConflict = true
  await click(panel, '保存并更新官网')
  await panel.getByText(/文章版本或任务状态已变化/).waitFor()
  assert.equal(t.correctionSaves.length, 0)
  assert.equal(await panel.locator('.finding').count(), 2)
  t.saveConflict = false
  await click(panel, '刷新结果')
  await click(panel, '保存已选（1）')
  await click(panel, '保存并更新官网')
  await panel.getByText('已保存 1 处修改。已更新官网。').waitFor()
  await panel.getByText(/原标题的适用范围未证实/).waitFor()
  assert.deepEqual(t.correctionSaves, [[12]])
  assert.equal(t.writes.length, 0)
  assert.equal(t.pageRequests.length, 0)
  assert.equal(t.pages[0].title, t.corrections[0].lines[0])
  assert.equal(t.pages[0].content, '<p>申请人须按清单准备材料。</p><p>联系 123 456 789</p>')
  assert.equal(await panel.locator('ins').innerText(), '须按清单')
  assert.equal(new URL(p.url()).pathname, '/admin/seo-workbench')
  assert.equal(await p.getByRole('dialog', { name: '编辑页面' }).count(), 0)
  await checkSummary(p.locator('.audit-row').first(), '核查完成', '已处理 · 已采纳 1/2')
  await click(panel, '查看报告')
  assert.equal(await button('保存并更新官网').count(), 0)
  assert.equal(await button('选用').count(), 0)
  await click(panel, '重新核查')
  await confirm(p)
  await click(panel, '全部采用')
  await panel.getByText('本次将保存 2 处修改').waitFor()
  assert.equal(t.corrections[0].base_revision, 'saved-1')
  await click(panel, '返回选择')
  await click(panel, '关闭')
  assert.equal(t.correctionSaves.length, 1)
  await p.close()
}

async function editorSave(open) {
  const t = await open(perms)
  const { p, button } = t
  t.pages[0].status = 'draft'
  await p.goto(new URL('/admin/pages', p.url()).href)
  await button('编辑').first().click()
  const editor = p.getByRole('dialog', { name: '编辑页面', exact: true })
  const title = editor.locator('.el-form-item').first().locator('input')
  const panel = drawer(p)
  const original = t.pages[0].title
  await title.fill('手写标题')
  await click(editor, 'AI 政策纠错')
  await click(panel, '开始核查')
  await click(panel, '全部采用')
  await panel.getByText(/编辑器中有未保存的标题或正文/).waitFor()
  assert.ok(await button('保存草稿').isDisabled())
  await click(panel, '返回选择')
  await click(panel, '关闭')
  assert.equal(await title.inputValue(), '手写标题')
  assert.equal(t.correctionSaves.length, 0)
  await title.fill(original)
  await editor.locator('.seo-editor input').fill('未保存的 SEO')
  await click(editor, 'AI 政策纠错')
  await click(panel, '全部采用')
  await panel.getByText('本次将保存 2 处修改').waitFor()
  assert.equal(await button('保存并更新官网').count(), 0)
  await click(panel, '保存草稿')
  await panel.getByText('已保存 2 处修改。文章仍为草稿。').waitFor()
  assert.deepEqual(t.correctionSaves, [[11, 12]])
  assert.equal(t.pages[0].meta_title, '青岚申请说明')
  assert.equal(t.writes.length, 0)
  await click(panel, '关闭')
  assert.equal(await title.inputValue(), original + '说明')
  await editor.locator('.ProseMirror').getByText('申请人须按清单准备材料。').waitFor()
  assert.equal(await editor.locator('.seo-editor input').inputValue(), '未保存的 SEO')
  await click(editor, '生成 SEO 文案')
  await editor.getByText('搜索展示示意', { exact: true }).waitFor()
  assert.equal(t.calls[0].base_revision, 'saved-1')
  assert.match(t.calls[0].seo.body, /申请人须按清单准备材料/)
  await click(editor, '返回输入')
  await confirm(p)
  await click(editor, '保存')
  await editor.waitFor({ state: 'hidden' })
  assert.equal(t.writes.length, 1)
  assert.equal(t.writes[0].body.base_revision, 'saved-1')
  assert.equal(t.writes[0].body.title, t.pages[0].title)
  assert.equal(t.writes[0].body.content, t.pages[0].content)
  assert.equal(t.writes[0].body.meta_title, '未保存的 SEO')
  await p.close()
}

async function batchWorkflow(open) {
  const t = await open(perms, 375)
  const { p, button } = t
  t.initialState = 'queued'
  await p.getByText('选择本页可生成项').click()
  await button('批量政策纠错').click()
  await confirm(p)
  assert.equal(await p.getByRole('tab', { name: '政策纠错' }).count(), 0)
  const region = p.locator('.audit-row').first()
  await button('检查中 2 篇').waitFor()
  assert.ok(await p.locator('.workbench-filters').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  await checkSummary(region, '排队中')
  await click(region, '查看进度')
  const panel = drawer(p)
  await click(panel, '取消任务')
  await confirm(p)
  t.initialState = 'partial'
  t.correctionLimits = manyLimits
  await click(panel, '重试任务')
  await confirm(p)
  await checkPartialReport(panel)
  await checkSummary(region, '核查受限', '待处理 · 2 处修改建议')
  await panel.getByText(/任务预算已用 2 次/).waitFor()
  assert.equal(await panel.locator('.finding').count(), 2)
  assert.equal(t.corrections.length, 3)
  await click(panel, '历史记录')
  await panel.locator('.record').nth(1).waitFor()
  await checkSummary(panel.locator('.record').first(), '核查受限', '待处理 · 2 处修改建议')
  await checkSummary(panel.locator('.record').nth(1), '已取消')
  await panel.locator('.record').first().getByText(/任务预算已用 2 次/).waitFor()
  await panel.locator('.record').nth(1).getByText(/任务预算已用 0 次/).waitFor()
  await panel.locator('.record').nth(1).getByText(/接入前固定规则/).waitFor()
  assert.doesNotMatch(await panel.innerText(), /已调用/)
  await panel.locator('.record').nth(1).getByText('已有后续任务 #3').waitFor()
  await click(panel.locator('.record').nth(1), '查看记录')
  await panel.getByText(/这是历史记录/).waitFor()
  assert.equal(await panel.getByRole('button', { name: /重试任务|重新核查/ }).count(), 0)
  await click(panel, '查看最新任务')
  await checkPartialReport(panel)
  await click(panel, '历史记录')
  t.corrections[0].stale = true
  await panel.getByRole('button', { name: '查看记录' }).first().click()
  await panel.getByText(/本次报告仅供对照/).waitFor()
  await checkSummary(panel, '核查受限', '待处理 · 2 处修改建议')
  await panel.getByText('14 项未核实').waitFor()
  assert.equal(await panel.locator('.summary details').evaluate(el => el.open), false)
  assert.equal(await panel.getByRole('button', { name: '选用', exact: true }).count(), 0)
  t.initialState = 'completed'
  await click(panel, '重新核查')
  await confirm(p)
  await panel.getByRole('button', { name: '全部采用' }).waitFor()
  await checkSummary(panel, '核查完成', '待处理 · 2 处修改建议')
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  assert.ok(await panel.locator('.el-drawer__body').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  const completed = t.corrections[0]
  Object.assign(completed, {
    count: 0,
    findings: [],
    after: [...completed.lines],
  })
  await click(panel, '刷新')
  await checkSummary(panel, '核查完成', '无需修改')
  assert.doesNotMatch(await panel.innerText(), /未核实|未能核实|核查范围与限制/)
  assert.equal(t.writes.length + t.correctionSaves.length, 0)
  await click(panel, '重新核查')
  await confirm(p)
  await click(panel.locator('.finding').first(), '忽略')
  await panel.getByText('已忽略', { exact: true }).waitFor()
  await click(panel, '全部采用')
  await panel.getByText('本次将保存 1 处修改').waitFor()
  assert.equal(await panel.locator('ins').innerText(), '须按清单')
  assert.ok(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
  await click(panel, '保存并更新官网')
  await panel.getByText('已保存 1 处修改。已更新官网。').waitFor()
  assert.deepEqual(t.correctionSaves, [[t.corrections[0].findings[1].id]])
  await checkSummary(region, '核查完成', '已处理 · 已采纳 1/2')
  assert.equal(new URL(p.url()).pathname, '/admin/seo-workbench')
  await p.close()
}

/** 用同篇过期和后续受限报告复现旧列表重复引导重查的问题。 */
async function latestArticleWorkflow(open) {
  const t = await open(perms)
  const { p, button } = t
  t.initialState = 'expired'
  t.createTask(1).error = '文章或模型设置已更新，请重新发起纠错。'
  t.createTask(2)
  t.initialState = 'partial'
  t.createTask(1)
  await button('刷新进度').click()
  await button('核查未完成 1 篇').waitFor()
  await p.locator('.audit-row').first().getByText(/1 项未核实/).waitFor()
  await checkSummary(p.locator('.audit-row').first(), '核查受限', '待处理 · 2 处修改建议')
  await button('查看报告').click()
  const panel = drawer(p)
  await click(panel, '历史记录')
  const old = panel.locator('.record').nth(1)
  await checkSummary(old, '任务已过期')
  await click(old, '查看记录')
  await panel.getByText(/最新任务为 #3/).waitFor()
  assert.doesNotMatch(await panel.innerText(), /请重新发起纠错|底稿已更新/)
  assert.equal(await panel.getByRole('button', { name: /重试任务|重新核查/ }).count(), 0)
  await click(panel, '查看最新任务')
  await panel.getByText('任务 #3 · 政策纠错 v3', { exact: true }).waitFor()
  await click(panel, '关闭')
  await button('核查未完成 1 篇').click()
  await p.getByText('共匹配 1 条 · 第 1 页').waitFor()
  await p.locator('.audit-row').getByText(/普通页面 #2/).waitFor()
  await button('重新检查').waitFor()
  assert.equal(t.checkRequests.at(-1).correction, 'recheck')
  await button('重置').click()
  await p.getByText('共匹配 2 条 · 第 1 页').waitFor()
  t.expectedBatch = [2]
  t.initialState = 'queued'
  await p.getByText('选择本页可生成项').click()
  await button('批量政策纠错').click()
  await p.locator('.el-message-box').getByText(/本次核查 1 篇文章。已跳过 1 篇/).waitFor()
  await confirm(p)
  await p.getByText(/已提交 1 篇文章/).waitFor()
  await button('检查中 1 篇').click()
  await p.getByText('共匹配 1 条 · 第 1 页').waitFor()
  assert.equal(t.corrections.length, 4)
  Object.assign(t.corrections[0], { status: 'completed' })
  await p.getByText('没有符合条件的记录').waitFor()
  await button('检查中 0 篇').waitFor()
  assert.equal(t.checkRequests.at(-1).correction, 'active')
  await button('核查受限 1 篇').click()
  await p.locator('.audit-row').getByText(/新闻 #1/).waitFor()
  await p.locator('.el-select').filter({ has: p.getByRole('combobox', { name: '建议处理状态' }) }).click()
  await p.getByRole('option', { name: /待处理/ }).click()
  await p.getByText('建议 · 待处理').waitFor()
  await p.getByText('选择本页可生成项').click()
  t.expectedBatch = [1]
  await button('重查所选受限文章').click()
  await p.locator('.el-message-box').getByText(/本次重新检查 1 篇文章/).waitFor()
  await confirm(p, false)
  assert.equal(t.corrections.length, 4)
  await button('重查所选受限文章').click()
  await confirm(p)
  await p.getByText('没有符合条件的记录').waitFor()
  assert.equal(t.corrections.length, 5)
  assert.equal(t.corrections[0].page_id, 1)
  assert.equal(t.checkRequests.at(-1).handling, 'pending')
  await p.close()
}

async function correctionPaging(open, articles) {
  const t = await open(perms, 1370, articles)
  const { p, button } = t
  t.failProgress = true
  await button('全站检查').click()
  await p.getByText(/纠错进度读取失败/).waitFor()
  assert.equal(await button('优化 SEO').count(), 20)
  assert.equal(await button('AI 政策纠错').count(), 0)
  t.failProgress = false
  await button('重新查询').click()
  await p.locator('.el-select').filter({ has: p.getByRole('combobox', { name: '政策核查结果' }) }).click()
  await p.getByRole('option', { name: '未检查' }).click()
  await p.getByText('纠错 · 未检查', { exact: true }).waitFor()
  const rows = p.locator('.audit-row')
  await rows.first().locator('.el-checkbox').click()
  await p.locator('.admin-pagination-wrap .el-pager li').getByText('2', { exact: true }).click()
  await p.getByText('共匹配 45 条 · 第 2 页').waitFor()
  await rows.first().locator('.el-checkbox').click()
  // 另一窗口已完成第一页勾选的文章，提交前必须跳过。
  t.createTask(1)
  t.expectedBatch = [21]
  t.initialState = 'queued'
  await button('批量政策纠错').click()
  await p.locator('.el-message-box').getByText(/本次核查 1 篇文章。已跳过 1 篇/).waitFor()
  await confirm(p)
  await p.getByText('共匹配 43 条 · 第 2 页').waitFor()
  await button('检查中 1 篇').waitFor()
  assert.equal(t.checkRequests.at(-1).correction, 'unchecked')
  assert.equal(t.corrections.length, 2)
  assert.equal(await button('批量政策纠错').count(), 0)
  await p.close()
}

/** 活动集合未变时不能反复请求全站检查，任务等量替换也不能漏掉。 */
async function activeProgress(open) {
  const t = await open(perms)
  const { p, button } = t
  t.initialState = 'queued'
  const first = t.createTask(1)
  await button('全站检查').click()
  const rows = p.locator('.audit-row')
  await rows.first().getByText('排队中').waitFor()
  const checks = t.checkRequests.length
  await p.waitForResponse(r => r.url().endsWith('/ai-corrections/active'))
  first.status = 'running'
  await rows.first().getByText('核查中').waitFor()
  assert.equal(t.checkRequests.length, checks)
  first.status = 'completed'
  const second = t.createTask(2)
  await rows.nth(1).getByText('排队中').waitFor()
  assert.equal(t.checkRequests.length, checks + 1)
  second.status = 'failed'
  await rows.nth(1).getByText('未完成', { exact: true }).waitFor()
  assert.equal(t.checkRequests.length, checks + 2)
  assert.equal(t.draftRequests.length, 0)
  await p.close()
  console.log('纠错轻量轮询、状态更新、等量替换和失败后重查通过')
}

async function pollingAndGuards(open) {
  const t = await open(perms)
  const { p, button } = t
  t.initialState = 'running'
  const panel = drawer(p)
  await button('AI 政策纠错').first().press('Enter')
  await click(panel, '开始核查')
  await panel.getByText(/任务在后台执行/).waitFor()
  const task = t.corrections[0]
  Object.assign(task, { status: 'failed', error: '调用过于频繁或已达今日上限，请稍后手动重试', calls: 1, tokens: 0 })
  await panel.getByText(/已达今日上限/).waitFor()
  await panel.getByText(/任务预算已用 1 次/).waitFor()
  assert.doesNotMatch(await panel.innerText(), /已调用|已记录 .* tokens/)
  assert.equal(t.corrections.length, 1)
  t.initialState = 'partial'
  t.correctionLimits = manyLimits
  await click(panel, '重试任务')
  await confirm(p)
  await checkPartialReport(panel)
  await checkSummary(p.locator('.audit-row').first(), '核查受限', '待处理 · 2 处修改建议')
  await panel.locator('.summary summary').click()
  // 服务器改后整篇与局部替换不符时，仍可查看建议但不允许采用。
  const next = t.corrections[0]
  next.after[0] = '重算异常'
  await click(panel, '刷新')
  await panel.getByText(/段落与修改位置无法完整对应/).waitFor()
  assert.equal(await button('全部采用').count(), 0)
  assert.equal(await button('选用').count(), 0)
  // 空结果不能显示审核通过，也不可生成空改稿。
  Object.assign(next, { count: 0, findings: [], after: [...next.lines] })
  await click(panel, '刷新')
  await panel.getByText(/本次没有可采用/).waitFor()
  await checkSummary(panel, '核查受限', '暂无修改建议')
  await panel.getByText('未核实第 14 段的适用日期。').waitFor()
  assert.equal(await button('全部采用').count(), 0)
  // 在可查看建议和无建议的历史任务之间切换，不沿用上一份报告的手动展开或收起状态。
  await panel.locator('.summary summary').click()
  await click(panel, '重新核查')
  await confirm(p)
  await checkPartialReport(panel)
  await click(panel, '历史记录')
  await panel.getByRole('button', { name: '查看记录' }).nth(1).click()
  await panel.getByText(/本次没有可采用/).waitFor()
  await panel.getByText('未核实第 14 段的适用日期。').waitFor()
  await click(panel, '历史记录')
  await panel.getByRole('button', { name: '查看记录' }).first().click()
  await checkPartialReport(panel)
  t.revokeCorrection = true
  t.permissions = ['pages:read']
  await click(panel, '刷新')
  await panel.waitFor({ state: 'hidden' })
  assert.equal(await button('AI 政策纠错').count(), 0)
  assert.equal(t.correctionSaves.length + t.writes.length, 0)
  await p.close()
}

export async function testCorrectionWorkflow(open, articles) {
  await reportWorkflow(open)
  await editorSave(open)
  await batchWorkflow(open)
  await latestArticleWorkflow(open)
  await correctionPaging(open, articles)
  await activeProgress(open)
  await pollingAndGuards(open)
  const t = await open(['pages:read', 'ai:seo', 'ai:body'])
  assert.equal(await t.button('AI 政策纠错').count(), 0)
  assert.equal(t.requests.filter(item => item.includes('ai-corrections')).length, 0)
  await t.p.close()
  console.log('政策纠错、批量与历史、来源及定位、忽略、选择预览、审核页保存与冲突保稿通过')
}
