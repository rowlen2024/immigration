// 由 test-ai-admin.mjs 复用本地 Nitro 和浏览器。合成记录，不访问官网、业务库或模型。
import assert from 'node:assert/strict'

function policyFixture() {
  const item = {
    id: 8, title: '核对材料示例', policy_key: 'test-check', state: 'draft', draft_revision: 1,
    base_version: 0, current_version: 0, owner_id: 7, events: [], conflicts: [],
    updated_at: '2026-01-02T00:00:00Z', jurisdiction: '测试区', program: '青岚计划', topic: '材料',
  }
  const draft = {
    title: item.title, jurisdiction: item.jurisdiction, program: item.program, topic: item.topic,
    subject_type: '申请人', event_type: '当前', valid_from: '2026-01-01', valid_until: '',
    checked_at: '2026-01-02', review_due_at: '2026-02-02', conditions: '申请时', exceptions: '无',
    conclusion: '申请人申请时须核对材料。', example: '准备申请', counterexample: '未申请',
    sources: [{ title: '材料说明', authority: '测试部门', language: '中文', section: '第一条',
      quote: '须核对材料。', url: 'https://www.immd.gov.hk/', issued_on: '2026-01-01' }],
  }
  item.draft = draft
  return ({ api, method, body, respond, fail }) => {
    const action = api.split('/')[2]
    if (api === 'ai-policies') return respond({ items: [item], total: 1 })
    if (action === 'impact') return respond({ items: [
      { page_id: 15, title: '申请材料实务', page_type: 'default', status: 'revise', reason: '材料要求已更新', version: 1 },
      { page_id: 16, title: '旧公告回顾', page_type: 'news', status: 'historical', reason: '按事件日保留历史表述', event_date: '2025-11-01', version: 1 },
    ], total: 2 })
    if (action === 'versions') return respond(api.endsWith('/1') ? item.current : { items: [item.current], total: 1 })
    if (method === 'GET') return respond(item)
    if (body.draft_revision !== item.draft_revision || body.base_version !== item.base_version) return fail(409)
    item.draft_revision++
    if (action === 'draft') item.draft = body.draft
    else if (action === 'review') item.state = body.action === 'submit' ? 'review' : 'draft'
    else if (action === 'publish') {
      item.state = 'published'
      item.current = { snapshot: item.draft, title: item.title, state: 'active', version: 1, reviewer_id: 7, published_at: item.updated_at }
      item.current_version = item.base_version = 1
      delete item.draft
    } else if (action === 'withdraw') {
      item.state = item.current.state = 'withdrawn'
    } else if (action === 'rollback') {
      item.draft = item.current.snapshot
      item.state = 'draft'
    } else return fail(400)
    return respond(item)
  }
}

export async function testPolicies(scenario) {
  for (const publish of [false, true]) {
    const permissions = publish ? ['ai:policy', 'ai:policy-publish', 'pages:read', 'ai:seo', 'ai:body'] : ['ai:policy']
    const { page, button, visible, tab, calls } = await scenario('ai-policies', permissions, { policy: policyFixture() })
    await button('已到复核日').click()
    await page.getByLabel('复核截止日').waitFor()
    await button('查看').first().click()
    assert.ok(calls.some(c => c.query.review_by && c.query.per_page === '20'))
    const name = page.getByPlaceholder('一条政策只描述一个事项')
    await name.fill('核对材料示例（修订）')
    const effective = page.locator('input[aria-label="官方生效日（可选）"]')
    assert.equal(await effective.inputValue(), '')
    await effective.fill('2026-01-02')
    await button('保存草稿').click()
    await visible('适用起日不能早于官方生效日')
    assert.equal(calls.filter(c => c.method === 'PUT').length, 0)
    await effective.fill('2025-12-31')
    await button('保存草稿').click()
    await visible('保存草稿成功')
    await button('提交审核').click()
    await visible('提交审核成功')
    assert.equal(calls.find(c => c.method === 'PUT').body.draft.title, '核对材料示例（修订）')
    assert.equal(calls.find(c => c.method === 'PUT').body.draft.effective_on, '2025-12-31')
    await visible('2025-12-31')
    if (!publish) {
      await visible('等待有政策发布权限')
      assert.equal(await button('发布版本').count(), 0)
      assert.equal(await button('退回').count(), 0)
    } else {
      const reason = page.getByLabel('审核说明', { exact: true })
      await reason.fill('请核对时间范围')
      assert.ok(await button('发布版本').isDisabled())
      await button('退回').click()
      await visible('退回成功')
      await button('提交审核').click()
      await reason.fill('已核对来源、适用范围及有效期')
      await page.getByText('已核验来源、适用条件、例外和时间范围').click()
      await button('发布版本').click()
      await button('确定').click()
      await visible('发布成功')
      await tab('文章影响')
      await visible('材料要求已更新')
      await visible('按事件日保留历史表述')
      assert.equal(await page.locator('a[href*="review_page_id=15"]').count(), 1)
      assert.equal(await page.locator('a[href*="review_page_id=16"]').count(), 0)
      await page.getByLabel('引用版本号').fill('1')
      await Promise.all([
        page.waitForResponse(res => res.url().includes('/impact?') && res.url().includes('version=1')),
        button('查询影响').click(),
      ])
      const publishCall = calls.find(c => c.api.endsWith('/publish'))
      assert.equal(publishCall.body.reviewed, true)
      assert.equal(publishCall.body.draft_revision, 5)
      await tab('核对与发布')
      await reason.fill('依据有变化，暂停引用')
      await button('撤回版本').click()
      await button('确定').click()
      await visible('撤回版本成功')
      await tab('版本历史')
      await button('看详情').click()
      await page.getByLabel('版本操作说明', { exact: true }).fill('据此版本重新核验')
      await button('恢复为草稿').click()
      await button('确定').click()
      await visible('恢复为草稿成功')
      await button('提交审核').waitFor()
      assert.equal(await effective.inputValue(), '2025-12-31')
      assert.equal(calls.filter(c => c.api.endsWith('/publish')).length, 1)
      for (const path of ['withdraw', 'rollback']) assert.equal(calls.find(c => c.api.endsWith('/' + path)).body.target_version, 1)
    }
    await page.close()
  }
  await testPolicySources(scenario)
  console.log('政策复核队列、共享草稿、提交、审核权限、退回、发布、撤回和恢复草稿通过')
}

async function testPolicySources(scenario) {
  for (const manage of [false, true]) {
    const permissions = ['ai:policy', 'ai:policy-publish', ...(manage ? ['ai:manage'] : [])]
    const { page, button, visible, calls } = await scenario('ai-policies', permissions, { policy: policyFixture() })
    if (!manage) await page.setViewportSize({ width: 390, height: 844 })
    const source = {
      id: 15, title: '官方材料样例', url: 'https://www.immd.gov.hk/hks/', revision: 7, status: 'baseline', enabled: false,
      trusted: true, interval_hours: 24, checked_at: '2026-12-20T02:03:00Z', difference: '', monitoring: false,
    }
    const requests = []
    await page.route('**/api/v1/admin/ai-writing/**', async route => {
      const req = route.request()
      const body = req.postDataJSON()
      const { pathname, searchParams } = new URL(req.url())
      requests.push({ pathname, method: req.method(), body, query: Object.fromEntries(searchParams) })
      const respond = data => route.fulfill({ json: { code: 200, data } })
      if (pathname.endsWith('/sources') && req.method() === 'GET') return respond({ items: [source], total: 1 })
      if (pathname.endsWith('/sources/15/check')) {
        Object.assign(source, { status: 'changed', changed_at: source.checked_at, difference: '原文：甲\n现文：乙', revision: 9 })
        return respond(source)
      }
      if (pathname.endsWith('/sources/15') && req.method() === 'PUT') {
        Object.assign(source, body, { revision: 10 })
        return respond(source)
      }
      if (pathname.endsWith('/policy-drafts/extract')) {
        const draft = {
          ...body.scope, title: '政策建议标题', conditions: '申请时', exceptions: '', conclusion: '请提供相关证明。',
          valid_from: '', valid_until: '', checked_at: '', review_due_at: '', example: '', counterexample: '',
          sources: [{ title: source.title, authority: '测试部门', language: '中文', section: '第一条',
            quote: '请提供相关证明。', url: source.url, issued_on: '' }],
        }
        return respond({ draft, calls: 1, gaps: ['尚需补充例外'] })
      }
      return route.abort()
    })
    await button('监测来源').click()
    await visible('官方材料样例')
    assert.equal(requests[0].query.per_page, '20')
    assert.equal(await button('登记来源').count(), manage ? 1 : 0)
    assert.equal(await button('检查一次').count(), manage ? 1 : 0)
    if (manage) {
      await button('检查一次').click()
      await button('确定').click()
      await visible('现文：乙')
      assert.deepEqual(requests.at(-1).body, { revision: 7 })
      await button('编辑来源').click()
      await page.getByPlaceholder('主管机构与文件名').fill('已更新来源')
      await button('保存来源').click()
      await visible('已更新来源')
      assert.equal(requests.find(r => r.method === 'PUT').body.revision, 9)
    }
    await button('关闭来源').click()
    await button('查看').first().click()
    await button('从材料提取草稿').click()
    await button('选择已检查来源').click()
    await button('选用材料').click()
    await button('提取并预览（1 次）').click()
    await visible('尚需补充例外')
    const extracts = requests.filter(r => r.pathname.endsWith('/extract'))
    assert.equal(extracts.length, 1)
    assert.equal(extracts[0].body.budget, 1)
    assert.equal(extracts[0].body.source_revision, source.revision)
    assert.equal(extracts[0].body.source_id, 15)
    assert.equal(extracts[0].body.scope.program, '青岚计划')
    assert.equal(extracts[0].body.material, undefined)
    const title = page.getByPlaceholder('一条政策只描述一个事项')
    assert.equal(await title.inputValue(), '核对材料示例')
    await button('填入本地草稿').click()
    await button('确定').click()
    await visible('已填入本地草稿')
    assert.equal(await title.inputValue(), '政策建议标题')
    assert.ok(calls.every(c => c.method === 'GET'))
    await page.close()
  }
  console.log('政策文章影响、来源权限、手动检查、修订号和草稿预览采用通过')
}
