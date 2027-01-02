// 由 test-ai-admin.mjs 复用本地 Nitro 和浏览器。合成记录，不访问官网、业务库或模型。
import assert from 'node:assert/strict'

// 创建本轮浏览器回归独立使用的政策及草稿数据。
export function policyFixture(published = false) {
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
  if (published) {
    item.current_version = item.base_version = 1
    item.state = 'published'
    item.blocked = true
    item.current = { version: 1, state: 'active', snapshot: draft, title: draft.title, reviewer_id: 0, published_at: item.updated_at }
    item.events = ['auto_verify', 'auto_update', 'auto_create', 'auto_block'].map(action => ({
      action, actor_id: 0, version: 1, draft_revision: 1, event_at: item.updated_at, reason: '合成系统操作',
    }))
  } else item.draft = draft
  return ({ api, method, body, respond, fail }) => {
    const action = api.split('/')[2]
    if (api === 'ai-policies') return respond({ items: [item], total: 1 })
    if (action === 'impact') return respond({ items: [
      { page_id: 15, title: '申请材料实务', page_type: 'default', status: 'revise', reason: '材料要求已更新', suggestion: '请同步更新正文中的材料说明', version: 1 },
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
      await visible('请同步更新正文中的材料说明')
      await visible('按事件日保留历史表述')
      // 待处理文章仍可按编号定位，历史版本不提供跳转。
      const article = page.getByRole('link', { name: '在工作台查找已发布文章' })
      assert.equal(await article.getAttribute('href'), '/admin/seo-workbench?review_page_id=15')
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
      assert.equal(await button('引用诊断').count(), 0)
      await tab('版本历史')
      await button('看详情').click()
      await page.getByLabel('版本操作说明', { exact: true }).fill('据此版本重新核验')
      await button('恢复为草稿').click()
      await button('确定').click()
      await visible('恢复为草稿成功')
      await button('提交审核').waitFor()
      assert.equal(await button('引用诊断').count(), 0)
      assert.equal(await effective.inputValue(), '2025-12-31')
      assert.equal(calls.filter(c => c.api.endsWith('/publish')).length, 1)
      for (const path of ['withdraw', 'rollback']) assert.equal(calls.find(c => c.api.endsWith('/' + path)).body.target_version, 1)
    }
    await page.close()
  }
  await testPolicySources(scenario)
  await testPolicyDiagnosis(scenario)
  await testPolicySettings(scenario)
  await testWebsiteSettings(scenario)
  await testKnowledge(scenario)
  await testChangedPolicy(scenario)
  console.log('政策复核队列、共享草稿、提交、审核权限、退回、发布、撤回和恢复草稿通过')
}

// 验证监测入口只依赖三项 AI 权限，读取、提交、重载和离开都独立于网站表单。
async function testPolicySettings(scenario) {
  const apiPath = 'ai-writing/knowledge/settings'
  const rights = ['ai:policy', 'ai:policy-publish', 'ai:manage']
  const root = 'https://www.immd.gov.hk/'
  const prefix = root + 'hks/news/'
  const url = prefix + 'item.html'
  const initial = {
    revision: 0,
    source_urls: [url],
    source_prefixes: [],
    monitor_enabled: false,
    auto_review: true,
    model_daily_limit: 10,
  }
  // 每次只去掉一项监测权限，网站读写不能代替它。
  for (const missing of rights) {
    const restricted = await scenario('ai-policy-settings', [...rights.filter(code => code !== missing), 'settings:read', 'settings:write'])
    await restricted.visible('无权管理 AI 政策监测')
    assert.equal(await restricted.page.locator('a[href="/admin/ai-policy-settings"]').count(), 0)
    assert.deepEqual(restricted.calls, [])
    await restricted.page.close()
  }

  // 无网站权限的账号从知识库进入，未保存时取消离开，服务端撤权后收起表单和菜单。
  const active = [...rights]
  let fromMenu = initial
  const aiOnly = await scenario('ai-policies', active, {
    policy: policyFixture(),
    site: ({ method, body, respond, fail }) => {
      if (method === 'GET') return respond(fromMenu)
      if (active.length !== rights.length) return fail(403)
      fromMenu = {
        ...body,
        revision: 1,
      }
      return respond(fromMenu)
    },
  })
  await aiOnly.button('监测设置').click()
  await aiOnly.visible('当前沿用环境变量')
  await aiOnly.page.locator('a[href="/admin/ai-policy-settings"]').waitFor()
  assert.equal(await aiOnly.page.locator('a[href="/admin/settings"]').count(), 0)
  const budget = aiOnly.page.getByLabel('每日自动模型请求上限', { exact: true })
  await budget.fill('800')
  await aiOnly.button('返回政策知识库').click()
  await aiOnly.visible('还有未保存的修改')
  await aiOnly.button('取消').click()
  assert.equal(await budget.inputValue(), '800')
  await aiOnly.button('保存监测设置').click()
  await aiOnly.visible('当前使用后台保存的配置')
  await aiOnly.button('返回政策知识库').click()
  await aiOnly.button('监测设置').waitFor()
  await aiOnly.page.locator('a[href="/admin/ai-policy-settings"]').click()
  await aiOnly.visible('当前使用后台保存的配置')
  assert.equal(await budget.inputValue(), '800')
  active.pop()
  await budget.fill('4')
  await aiOnly.button('保存监测设置').click()
  await aiOnly.visible('无权管理 AI 政策监测')
  assert.equal(await budget.count(), 0)
  assert.equal(await aiOnly.page.locator('a[href="/admin/ai-policy-settings"]').count(), 0)
  assert.deepEqual(aiOnly.calls.filter(c => !c.api.startsWith('ai-policies')).map(c => c.api), [apiPath, apiPath, apiPath, apiPath])
  await aiOnly.page.close()

  let settings = initial
  let failLoad = true
  const writes = []
  const { page, button, visible, calls } = await scenario('ai-policy-settings', [...rights, 'settings:read', 'settings:write'], {
    site: ({ method, body, respond, fail }) => {
      if (method === 'GET') return failLoad ? fail(500, '监测读取失败') : respond(settings)
      writes.push(body)
      if (writes.length === 1) return fail(422, '来源不在许可范围内')
      if (writes.length === 3) {
        settings = { ...settings, revision: settings.revision + 1, model_daily_limit: 50 }
        return fail(409, '配置已变化')
      }
      settings = { ...body, revision: body.revision + 1 }
      return respond(settings)
    },
  })
  const card = page.getByRole('region', { name: 'AI 政策监测' })
  const fits = async () => assert.ok(await card.evaluate(el => el.scrollWidth <= el.clientWidth + 1 && el.getBoundingClientRect().right <= innerWidth + 1))
  const urls = card.getByLabel('完整网址', { exact: true })
  const prefixes = card.getByLabel('栏目目录', { exact: true })
  const limit = card.getByLabel('每日自动模型请求上限', { exact: true })
  const monitor = card.getByRole('switch', { name: '定时监测' })
  const review = card.getByRole('switch', { name: '自动维护' })
  const save = button('保存监测设置')
  const written = () => calls.filter(c => c.method === 'PUT').map(c => c.api)
  await visible('监测读取失败')
  assert.equal(await button('保存设置').count(), 0)
  assert.ok(await save.isDisabled())
  failLoad = false
  await button('重新加载监测配置').click()
  await visible('当前沿用环境变量')
  await fits()
  assert.equal(await urls.inputValue(), url)
  assert.equal(await monitor.getAttribute('aria-checked'), 'false')
  assert.equal(await review.getAttribute('aria-checked'), 'true')
  assert.equal(await limit.inputValue(), '10')
  await urls.fill(url + '\n  ')
  assert.ok(await save.isDisabled())
  await monitor.press('Enter')
  await visible('自动调用模型可能产生费用')
  await urls.fill(url + '\n   ' + prefix + 'notice.pdf')
  await prefixes.fill(root)
  await visible('以 / 结尾的 HTTPS 子目录')
  assert.ok(await save.isDisabled())
  await prefixes.fill(prefix)
  await limit.fill('-1')
  assert.ok(await save.isDisabled())
  await limit.fill('0')
  await save.click()
  await visible('来源不在许可范围内')
  assert.equal(await limit.inputValue(), '0')
  await urls.fill(url + ' ' + prefix + 'new.pdf')
  await save.click()
  await visible('当前使用后台保存的配置')
  assert.deepEqual(written(), [apiPath, apiPath])
  assert.deepEqual(writes[1], {
    revision: 0,
    source_urls: [url, prefix + 'new.pdf'],
    source_prefixes: [prefix],
    monitor_enabled: true,
    auto_review: true,
    model_daily_limit: 0,
  })

  await page.setViewportSize({ width: 390, height: 844 })
  await page.reload()
  await visible('当前使用后台保存的配置')
  await fits()
  assert.equal(await urls.inputValue(), url + '\n' + prefix + 'new.pdf')
  assert.equal(await limit.inputValue(), '0')
  assert.ok(await save.isDisabled())
  await limit.fill('111')
  await save.click()
  await visible('配置已被其他人修改')
  assert.equal(await limit.inputValue(), '111')
  assert.ok(await save.isDisabled())
  assert.equal(written().at(-1), apiPath)
  await button('重新加载监测配置').click()
  await button('确定').click()
  await card.getByText('配置已被其他人修改', { exact: false }).waitFor({ state: 'hidden' })
  assert.equal(await limit.inputValue(), '50')
  await review.press('Enter')
  await monitor.press('Enter')
  await urls.fill('')
  await prefixes.fill('')
  await visible('所有来源都无法采集')
  await save.click()
  await visible('监测设置已保存')
  assert.deepEqual(writes[3], {
    revision: 2,
    source_urls: [],
    source_prefixes: [],
    monitor_enabled: false,
    auto_review: false,
    model_daily_limit: 50,
  })
  assert.ok(calls.every(c => c.api === apiPath))
  await page.close()
  console.log('监测设置独立入口、政策三权、离开保护、撤权、手机端、显式清空和冲突重载通过')
}

// 检查网站分组投影、局部提交、失权、独立重试和多窗口冲突。
async function testWebsiteSettings(scenario) {
  const siteRights = ['settings:read', 'settings:write']
  const legacy = await scenario('settings', siteRights, {
    site: ({ respond }) => respond({ site_name: '没有版本的旧接口' }),
  })
  await legacy.visible('网站信息读取失败')
  assert.ok(await legacy.button('保存设置').isDisabled())
  await legacy.page.close()

  // 写权限不隐含读取权限，政策三权也不能访问网站设置。
  const denied = await scenario('settings', ['settings:write', 'seo:write', 'notification:write', 'ai:policy', 'ai:manage', 'ai:policy-publish'])
  await denied.visible('无权查看网站设置')
  assert.equal(await denied.page.locator('a[href="/admin/settings"]').count(), 0)
  assert.deepEqual(denied.calls, [])
  await denied.page.close()

  // 每次只有一个分组可用。保存必须精确命中改动键，不能补写隐藏字段。
  const examples = [
    ['settings', 'site_name', '北极星移民', '只改网站'],
    ['seo', 'seo_title', '{site_name} - 业务描述', '只改 SEO'],
    ['integration', 'ga_tracking_id', 'G-XXXXXXXX', 'G-ABC123'],
    ['notification', 'notification_email', 'operations@example.com', ''],
    ['canonical', 'canonical_base', 'https://www.example.com', 'https://site.example.org'],
  ]
  for (const [domain, key, placeholder, value] of examples) {
    const rights = [domain + ':read', domain + ':write', 'ai:policy', 'ai:policy-publish', 'ai:manage']
    const t = await scenario('settings', rights, {
      site: ({ method, respond, fail, body }) => {
        if (method === 'GET') return respond({
          revision: 7,
          [key]: key === 'notification_email' ? 'owner@example.com' : '',
        })
        if (body.ga_tracking_id === 'bad') return fail(400, '统计标识不合法')
        return respond({ revision: 8 })
      },
    })
    const input = t.page.getByPlaceholder(placeholder, { exact: true })
    await input.waitFor()
    await t.page.locator('a[href="/admin/settings"]').waitFor()
    assert.equal(await t.page.getByRole('region', { name: 'AI 政策监测' }).count(), 0)
    for (const [other, , hidden] of examples) {
      if (domain !== other) assert.equal(await t.page.getByPlaceholder(hidden, { exact: true }).count(), 0)
    }
    if (domain === 'integration') {
      await input.fill('bad')
      await t.button('保存设置').click()
      await t.visible('统计标识不合法')
      assert.equal(await input.inputValue(), 'bad')
    }
    await input.fill(value)
    await t.button('保存设置').click()
    await t.visible('设置已保存')
    assert.deepEqual(t.calls.at(-1).body, {
      revision: 7,
      [key]: value,
    })
    assert.ok(t.calls.every(c => c.api === 'site-config'))
    await t.page.close()
  }

  // 一个分组只读，另一个可编辑。服务端撤掉可编辑组后，按钮和对应字段一起消失。
  const mixed = ['settings:read', 'seo:read', 'seo:write']
  const revoked = await scenario('settings', mixed, {
    site: ({ method, respond, fail }) => method === 'GET' ? respond({
      revision: 2,
      site_name: '原站名',
      seo_title: '原标题',
    }) : fail(403),
  })
  await revoked.page.getByPlaceholder('{site_name} - 业务描述').fill('新标题')
  assert.ok(await revoked.page.getByPlaceholder('北极星移民').isDisabled())
  mixed.splice(1)
  await revoked.button('保存设置').click()
  await revoked.visible('网站设置权限已变化')
  assert.equal(await revoked.page.getByPlaceholder('{site_name} - 业务描述').count(), 0)
  assert.equal(await revoked.button('保存设置').count(), 0)
  await revoked.page.close()

  // 只撤通知维护权时，未落库的邮箱不能继续冒充当前值，也不能随站名重试。
  const retained = [...siteRights, 'notification:read', 'notification:write']
  const partial = await scenario('settings', retained, {
    site: ({ method, body, respond, fail }) => {
      if (method === 'GET') return respond({
        revision: 3,
        site_name: '原始站点',
        notification_email: 'saved@example.org',
      })
      if (Object.hasOwn(body, 'notification_email')) return fail(403)
      return respond({ revision: 4 })
    },
  })
  const siteName = partial.page.getByPlaceholder('北极星移民')
  const recipient = partial.page.getByPlaceholder('operations@example.com')
  await siteName.fill('保留的站名草稿')
  await recipient.fill('draft@example.org')
  retained.pop()
  await partial.button('保存设置').click()
  await partial.visible('网站设置权限已变化')
  assert.ok(await recipient.isDisabled())
  assert.equal(await recipient.inputValue(), 'saved@example.org')
  assert.equal(await siteName.inputValue(), '保留的站名草稿')
  await partial.button('保存设置').click()
  await partial.visible('设置已保存')
  assert.deepEqual(partial.calls.at(-1).body, {
    revision: 3,
    site_name: '保留的站名草稿',
  })
  assert.ok(await partial.button('保存设置').isDisabled())
  assert.equal(await recipient.inputValue(), 'saved@example.org')
  await partial.page.close()

  // 发生冲突后管理员撤销通知读写。核对仍可成功，但不能再显示或提交原收件地址。
  const narrowed = [...siteRights, 'notification:read', 'notification:write']
  const conflict = await scenario('settings', narrowed, {
    site: ({ method, respond, fail, body }) => {
      if (method === 'GET') return respond({
        site_name: '旧站名',
        revision: narrowed.length === 2 ? 5 : 4,
        ...(narrowed.length === 2 ? {} : { notification_email: 'first@example.org' }),
      })
      if (body.revision === 4) return fail(409)
      return respond({ revision: 6 })
    },
  })
  await conflict.page.getByPlaceholder('北极星移民').fill('局部合并')
  await conflict.page.getByPlaceholder('operations@example.com').fill('other@example.org')
  await conflict.button('保存设置').click()
  await conflict.visible('网站设置已被其他人修改')
  narrowed.splice(2)
  await conflict.button('核对最新设置').click()
  await conflict.visible('网站设置权限已变化')
  await conflict.visible('当前可见字段无需选择')
  assert.equal(await conflict.page.getByPlaceholder('operations@example.com').count(), 0)
  await conflict.button('合并到表单').click()
  await conflict.button('保存设置').click()
  await conflict.visible('设置已保存')
  assert.deepEqual(conflict.calls.at(-1).body, {
    revision: 5,
    site_name: '局部合并',
  })
  await conflict.page.close()

  const info = {
    revision: 0,
    site_name: '测试站点',
    contact_email: '',
    seo_title: '原标题',
    notification_email: 'owner@example.org',
    same_as: ['https://example.org'],
  }
  const permissions = [...siteRights, 'seo:read', 'seo:write', 'notification:read']
  let failSite = true
  // 两个窗口同时打开同一版本。冲突不能丢掉任何一侧未冲突的修改。
  let current = info
  const store = ({ method, body, fail, respond }) => {
    if (method === 'GET') return respond(current)
    if (body.revision !== current.revision) return fail(409)
    if (failSite) return fail(500, '网站信息写入失败')
    current = {
      ...current,
      ...body,
      revision: body.revision + 1,
    }
    return respond({ revision: current.revision })
  }
  const a = await scenario('settings', permissions, { site: store })
  const b = await scenario('settings', permissions, { site: store })
  await b.page.setViewportSize({ width: 390, height: 844 })
  const name = b.page.getByPlaceholder('北极星移民')
  await name.fill('乙方站名')
  await b.page.getByPlaceholder('info@example.com').fill('editor@example.org')
  await a.page.getByPlaceholder('北极星移民').fill('甲方站名')
  await a.page.getByPlaceholder('{site_name} - 业务描述').fill('甲方优化后的标题')
  await a.button('保存设置').click()
  await a.visible('网站信息写入失败')
  assert.equal(await a.page.getByPlaceholder('北极星移民').inputValue(), '甲方站名')
  failSite = false
  await a.button('保存设置').click()
  await a.visible('设置已保存')
  await b.button('保存设置').click()
  await b.visible('网站设置已被其他人修改')
  assert.ok(await b.button('保存设置').isDisabled())
  assert.equal(await name.inputValue(), '乙方站名')
  assert.equal(current.site_name, '甲方站名')
  await b.button('核对最新设置').click()
  const dialog = b.page.getByRole('dialog', { name: '核对网站设置' })
  await dialog.getByText('甲方优化后的标题').waitFor()
  assert.ok(await b.button('合并到表单').isDisabled())
  await dialog.getByText('保留我的修改').click()
  await b.button('合并到表单').click()
  assert.equal(current.revision, 1)
  await b.button('保存设置').click()
  await b.visible('设置已保存')
  assert.equal(current.revision, 2)
  assert.equal(current.site_name, '乙方站名')
  assert.equal(current.seo_title, '甲方优化后的标题')
  assert.equal(current.contact_email, 'editor@example.org')
  assert.equal(current.notification_email, info.notification_email)
  assert.deepEqual(b.calls.at(-1).body, {
    revision: 1,
    site_name: '乙方站名',
    contact_email: 'editor@example.org',
  })
  await a.page.close()
  await b.page.close()
  console.log('网站分组投影、字段级更新、旧接口拒绝、失权、失败重试和冲突合并通过')
}

async function testKnowledge(scenario) {
  for (const extra of [[], ['ai:policy-publish'], ['ai:policy-publish', 'ai:manage']]) {
    const manage = extra.includes('ai:manage')
    const publish = extra.includes('ai:policy-publish')
    const { page, button, visible } = await scenario('ai-policies', ['ai:policy', ...extra], { policy: policyFixture() })
    if (!publish || manage) await page.setViewportSize({ width: 390, height: 844 })
    const drawer = page.getByRole('dialog', { name: '知识库监控' })
    const fits = async () => assert.ok(await drawer.locator('.el-drawer__body').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    const url = 'https://www.immd.gov.hk/hks/news/item.html'
    const mutations = []
    const queries = []
    const entry = { policy_id: 1, version: 4, revision: 9, title: '合成核验项', conclusion: '适用对象与例外',
      checked_on: '2026-12-10', last_update_at: '2026-12-10T08:00:00Z', review_due_at: '2027-01-04', paused: false,
      evidence: [{ url, section: '合成条款', detail: '依据完整', excerpt: '合成原文片段' }],
      status: 'normal', reason: '原文依据一致', eligible: true, can_automate: true }
    const rows = [entry, ...['waiting', 'attention', 'retrying', 'future', 'historical'].map((status, i) => ({
      ...entry, status, title: '合成条目 ' + i, policy_id: i + 2, reason: '合成状态 ' + i,
      last_update_at: null,
      ...(status === 'retrying' ? { attempts: 2, next_attempt_at: '2026-12-22T08:01:02Z' } : {}),
    }))]
    await page.route('**/api/v1/admin/ai-writing/**', async route => {
      const req = route.request()
      const { pathname: path, searchParams } = new URL(req.url())
      const respond = data => route.fulfill({ json: { code: 200, data } })
      if (req.method() === 'POST') {
        mutations.push([path.split('/knowledge/')[1], req.postDataJSON()])
        if (path.endsWith('/maintenance')) {
          if (mutations.length === 1) {
            entry.revision++
            return route.fulfill({ status: 409, json: { code: 409, message: '政策已变化，请刷新列表' } })
          }
          entry.paused = req.postDataJSON().paused
          entry.status = entry.paused ? 'paused' : 'normal'
          entry.revision++
        }
        return respond({ id: 1 })
      }
      queries.push(Object.fromEntries(searchParams))
      if (path.endsWith('/links')) return respond({ total: 1, items: [{ id: 4, url, trusted: true, title: '合成公告目录', found_at: '2026-12-15T00:00:00Z',
        state: 'attention', reason: '新文件暂时无法识别', attempts: 3, next_attempt_at: '2026-12-22T02:00:00Z' }] })
      if (path.endsWith('/research')) {
        // 关闭待补项后，下一次查询应返回空列表，供界面刷新数量。
        if (mutations.some(([action]) => action === 'research/7/resolve')) return respond({ total: 0, items: [] })
        return respond({ total: 1, items: [{
          id: 7,
          question: '公开提取关键词',
          occurrences: 3,
          updated_at: '2026-12-15T00:00:00Z',
        }] })
      }
      const status = searchParams.get('status')
      const items = rows.filter(row => !status || row.status === status || (status === 'updated' && row.last_update_at))
      return respond({ published: 6, normal: entry.paused ? 0 : 1, updated: 1, attention: 1, retrying: 1, paused: Number(entry.paused), future: 1, historical: 1,
        auto_enabled: publish, model_daily_limit: 12, failed: 0, changed: 1, sources: 2, healthy: 1, missing: 1, discovered: 1, total: items.length, items })
    })
    await button('知识库监控').waitFor()
    assert.equal(await button('监测配置').count(), 0)
    await button('知识库监控').click()
    await visible('合成核验项')
    await visible(publish ? '模型请求上限 12 次/天' : '自动维护已关闭')
    await fits()
    assert.equal(await drawer.getByRole('checkbox').count(), 0)
    assert.equal(await button('暂停自动维护').count(), manage ? 6 : 0)
    for (const [label, status] of [['待处理异常', 'attention'], ['近期更新', 'updated'], ['等待处理', 'waiting'], ['待生效', 'future'], ['历史', 'historical'], ['重试中', 'retrying'], ['正常维护', 'normal']]) {
      // 状态名后只允许出现统计数字，避免“历史”同时匹配“历史待补资料”。
      await drawer.getByRole('button', { name: new RegExp('^' + label + '(?:\\s*\\d+)?$') }).click()
      await drawer.locator('article').waitFor()
      assert.equal(queries.at(-1).status, status)
      assert.equal(queries.at(-1).per_page, '20')
      if (status === 'updated') await visible('近 30 天内更新过内容的政策')
      if (status === 'retrying') {
        await visible('已尝试 2 次')
        await visible('下次尝试')
      }
    }
    await page.locator('summary').filter({ hasText: '合成条款' }).click()
    await visible('合成原文片段')
    await visible('最近核验 2026-12-10')
    if (manage) {
      await button('暂停自动维护').click()
      await button('取消').click()
      assert.equal(mutations.length, 0)
      await button('暂停自动维护').click()
      await button('确定').click()
      await visible('政策已变化，请刷新列表')
      await button('刷新列表').click()
      await button('暂停自动维护').click()
      await button('确定').click()
      await visible('此项暂无记录')
      await button('已暂停 1').click()
      await button('恢复自动维护').click()
      await button('确定').click()
      await visible('此项暂无记录')
      assert.deepEqual(mutations, [
        ['1/maintenance', { version: 4, revision: 9, paused: true }],
        ['1/maintenance', { version: 4, revision: 10, paused: true }],
        ['1/maintenance', { version: 4, revision: 11, paused: false }],
      ])
    }
    await button('栏目动态 1').click()
    await visible('合成公告目录')
    await visible('新文件暂时无法识别')
    await visible('已尝试 3 次')
    await fits()
    assert.equal(await button('加入监测').count(), manage ? 1 : 0)
    if (manage) {
      await page.getByPlaceholder('主管部门及新公告名称').fill('样例文件')
      await button('加入监测').click()
      await button('确定').click()
    }
    await button('历史待补资料 1').click()
    await visible('公开提取关键词')
    assert.equal(await button('标为已处理').count(), publish ? 1 : 0)
    if (publish) {
      await button('标为已处理').click()
      await button('确定').click()
      // 等待确认框退场和列表刷新完成后再关闭抽屉。
      await page.getByRole('dialog', { name: '提示', exact: true }).waitFor({ state: 'hidden' })
      await drawer.getByText('此项暂无记录').waitFor()
    }
    await button('关闭监控').click()
    assert.deepEqual(mutations.slice(manage ? 3 : 0), [
      ...(manage ? [['links/4', { action: 'monitor', title: '样例文件' }]] : []),
      ...(publish ? [['research/7/resolve', { occurrences: 3 }]] : []),
    ])
    await page.close()
  }
  console.log('桌面和移动端知识库状态、证据、重试、暂停恢复、版本冲突、栏目发现及历史待补资料分权通过')
}

async function testChangedPolicy(scenario) {
  const { page, button, visible, calls, tab } = await scenario('ai-policies', ['ai:policy'], { policy: policyFixture(true) })
  const evidence = {
    url: 'https://www.immd.gov.hk/', section: '第一条', detail: '需要复核', source_title: '更新后的公开材料',
    source_id: 13, source_revision: 21, difference: '材料递交条件有变',
  }
  let draftCalls = 0
  await page.route('**/api/v1/admin/ai-writing/**', async route => {
    const req = route.request()
    const respond = data => route.fulfill({ json: { code: 200, data } })
    if (req.method() === 'GET') {
      return respond({ published: 1, normal: 0, updated: 0, attention: 1, retrying: 0, paused: 0, future: 0, historical: 0, failed: 0, changed: 1, sources: 1, healthy: 0,
        missing: 0, discovered: 0, total: 1, items: [{ policy_id: 8, version: 1, revision: 1, title: '材料变化示例',
          evidence: [evidence], status: 'attention', reason: '原文有变化', paused: false }] })
    }
    draftCalls++
    const body = req.postDataJSON()
    assert.equal(body.source_id, 13)
    assert.equal(body.source_revision, 21)
    assert.equal(body.scope.program, '青岚计划')
    return respond({ calls: 1, gaps: ['请确认新增条件'], draft: {
      ...body.scope, title: '已更新材料范围', conditions: '提交时', exceptions: '无', conclusion: '提交时核对原件。',
      sources: [{ url: evidence.url, title: evidence.source_title, language: '中文', section: '第二条',
        authority: '测试部门', quote: '提交时核对原件。' }],
    } })
  })
  await visible('暂停引用')
  await button('知识库监控').click()
  await page.locator('summary').filter({ hasText: '需要复核' }).click()
  await button('按新原文生成修改建议').click()
  await visible('更新后的公开材料 · 修订 21')
  assert.equal(draftCalls, 0)
  await button('提取并预览（1 次）').click()
  await visible('请确认新增条件')
  await button('填入本地草稿').click()
  await button('确定').click()
  await visible('已填入本地草稿')
  assert.equal(draftCalls, 1)
  assert.equal(await page.locator('.fields.source').count(), 1)
  assert.equal(await page.getByPlaceholder('一条政策只描述一个事项').inputValue(), '已更新材料范围')
  await tab('版本历史')
  await page.locator('.el-drawer .el-table__row').getByText('系统', { exact: true }).waitFor()
  await tab('操作记录')
  for (const action of ['自动核验', '自动更新', '自动建档', '暂停引用']) await visible(action + ' · 系统')
  assert.ok(calls.every(c => c.method === 'GET'))
  await page.close()
  console.log('从原文差异带入现行范围、确认后预览与定向替换引文通过')
}

// 同一条政策的触发原因和后续失败独立展示，人工恢复需要本轮凭证和说明。
async function testPolicyDiagnosis(scenario) {
  for (const extra of [[], ['ai:policy-publish'], ['ai:policy-publish', 'ai:manage', 'pages:read']]) {
    const manage = extra.includes('ai:manage')
    const publish = extra.includes('ai:policy-publish')
    const state = {
      policy_id: 8, version: 1, revision: 1, title: '核对材料示例',
      blocked: true, block_reason: '检测到官方条款变化', blocked_at: '2026-12-24T09:13:00Z',
      status: 'retrying', reason: '未能确认适用范围', attempts: 2, next_attempt_at: '2026-12-27T12:00:00Z',
      can_retry: true, can_confirm: true, token: 'initial', paused: false,
      evidence: [{ url: 'https://www.immd.gov.hk/', source_title: '主管部门原文',
        section: '递交条件', status: 'changed', detail: '需核对资料', difference: '现文：需提供原件', excerpt: '材料原文节选' }],
    }
    const fixture = policyFixture(true)
    const policy = args => fixture({ ...args, respond: data => {
      const item = data.items?.[0] ?? data
      if (args.api.endsWith('/diagnosis')) return args.respond({ ...state, snapshot: item.current.snapshot })
      item.blocked = state.blocked
      if (state.blocked) item.block_reason = '本轮未完成'
      return args.respond(data)
    } })
    const { page, button, visible, calls } = await scenario('ai-policies', ['ai:policy', ...extra], { policy })
    if (!publish || manage) await page.setViewportSize({ width: 390, height: 844 })
    const writes = []
    await page.route('**/api/v1/admin/ai-writing/knowledge/8/*', async route => {
      const req = route.request()
      const action = new URL(req.url()).pathname.split('/').at(-1)
      const body = req.postDataJSON()
      writes.push([action, body])
      if (action === 'retry') {
        Object.assign(state, { status: 'waiting', reason: '已重新排队', can_retry: false, retry_hint: '请等待系统核验' })
      } else if (body.reason === '无效材料') {
        return route.fulfill({ status: 422, json: { code: 422, message: '核对说明格式有误' } })
      } else if (body.token === 'initial') {
        state.token = 'renewed'
        return route.fulfill({ status: 409, json: { code: 409, message: '版本冲突' } })
      } else {
        Object.assign(state, { status: 'normal', blocked: false, reason: '本次人工核验已完成', can_confirm: false })
      }
      return route.fulfill({ json: { code: 200, data: { id: 8, [action==='retry'?'queued':'confirmed']: true } } })
    })
    await visible('本轮未完成')
    await button('暂停引用 · 查看原因').press('Enter')
    await visible('检测到官方条款变化')
    await visible('未能确认适用范围')
    await visible('材料原文节选')
    await visible('现文：需提供原件')
    await visible('已尝试 2 次')
    await visible('下次尝试')
    const panel = page.getByRole('dialog', { name: '引用诊断' })
    assert.ok(await panel.locator('.el-drawer__body').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    assert.equal(await button('查看文章影响').count(), manage ? 1 : 0)
    assert.equal(await button('重新核验').count(), manage ? 1 : 0)
    assert.equal(await button('确认并恢复引用').count(), publish ? 1 : 0)
    if (publish) {
      await button('前往人工核对').press('Enter')
      assert.ok(await panel.getByRole('heading', { name: '人工核对并恢复引用' }).evaluate(el => el === document.activeElement))
    }
    if (manage) {
      await button('重新核验').click()
      await button('取消').click()
      assert.equal(writes.length, 0)
      await button('重新核验').click()
      await button('确定').click()
      await visible('请等待系统核验')
      assert.ok(await button('重新核验').isDisabled())
      assert.deepEqual(writes, [['retry', { version: 1, revision: 1 }]])
      state.can_confirm = false
      state.confirm_hint = '未定位全部引文'
      await button('刷新诊断').click()
      await visible('未定位全部引文')
      assert.equal(await button('确认并恢复引用').count(), 0)
      await button('查看文章影响').click()
      await visible('请同步更新正文中的材料说明')
    } else if (publish) {
      const confirm = button('确认并恢复引用')
      for (const token of ['initial', 'renewed']) {
        assert.ok(await confirm.isDisabled())
        const reason = page.getByLabel('恢复引用说明')
        await reason.fill('无效材料')
        assert.ok(await confirm.isDisabled())
        await page.getByText('已核对全部原文，确认原结论仍然成立').click()
        if (token === 'initial') {
          await confirm.click()
          await button('确定').click()
          await visible('核对说明格式有误')
          assert.equal(await reason.inputValue(), '无效材料')
          assert.ok(await reason.isEditable())
        }
        await reason.fill('  仅更新材料说明，原结论仍成立  ')
        await confirm.click()
        await button('确定').click()
        if (token === 'initial') {
          await visible('政策或依据已变化')
          assert.ok(await confirm.isDisabled())
          await button('刷新诊断').click()
          await page.getByText('政策或依据已变化', { exact: false }).waitFor({ state: 'hidden' })
        } else {
          await visible('本次人工核验已完成')
        }
        assert.deepEqual(writes.at(-1), ['confirm', {version: 1, revision: 1, token, reviewed: true, reason: '仅更新材料说明，原结论仍成立'}])
      }
      await button('关闭诊断').click()
      await button('暂停引用 · 查看原因').waitFor({ state: 'hidden' })
      assert.equal(writes.length, 3)
    } else {
      await visible('需要政策发布权限')
      await button('修订原政策').click()
      const title = page.getByPlaceholder('一条政策只描述一个事项')
      await title.fill('未保存的修订稿')
      await button('查看原因并处理').click()
      await visible('请先处理草稿')
      await button('关闭诊断').click()
      assert.equal(await title.inputValue(), '未保存的修订稿')
      assert.equal(writes.length, 0)
    }
    assert.ok(calls.some(c => c.api === 'ai-policies/8/diagnosis'))
    assert.ok(calls.every(c => c.method === 'GET'))
    await page.close()
  }
  // 打开诊断后丢失管理和发布权限。服务端拒绝时刷新权限并移除写入入口。
  const rights = ['ai:policy', 'ai:policy-publish', 'ai:manage']
  const fixture = policyFixture(true)
  const policy = args => fixture({ ...args, respond: data => args.api.endsWith('/diagnosis')
    ? args.respond({ policy_id: 8, version: 1, revision: 1, title: data.title, snapshot: data.current.snapshot,
      blocked: true, status: 'attention', can_retry: true, can_confirm: true, token: 'one', evidence: [] })
    : args.respond(data) })
  const revoked = await scenario('ai-policies', rights, { policy })
  let retries = 0
  await revoked.page.route('**/api/v1/admin/ai-writing/knowledge/8/retry', route => {
    retries++
    rights.splice(1)
    return route.fulfill({ status: 403, json: { code: 403, message: '无权重试' } })
  })
  await revoked.button('暂停引用 · 查看原因').click()
  await revoked.button('重新核验').click()
  await revoked.button('确定').click()
  await revoked.visible('当前账号无权执行此操作')
  await revoked.visible('需要政策发布权限')
  assert.equal(await revoked.button('重新核验').count(), 0)
  assert.equal(await revoked.button('确认并恢复引用').count(), 0)
  assert.equal(retries, 1)
  await revoked.page.close()
  console.log('政策引用诊断、提交冲突、双权确认、三权排队、来源及手机端交互通过')
}

async function testPolicySources(scenario) {
  for (const manage of [false, true]) {
    const permissions = ['ai:policy', 'ai:policy-publish', ...(manage ? ['ai:manage'] : [])]
    const { page, button, visible, calls } = await scenario('ai-policies', permissions, { policy: policyFixture() })
    if (!manage) await page.setViewportSize({ width: 390, height: 844 })
    const source = {
      id: 15, title: '官方材料样例', url: 'https://www.immd.gov.hk/hks/', revision: 7, status: 'baseline',
      trusted: true, interval_hours: 24, checked_at: '2026-12-20T02:03:00Z', difference: '', monitoring: false,
      enabled: true, intake: true, intake_state: manage ? 'published' : 'attention',
      linked_count: 4, can_reanalyze: false, reanalyze_hint: '自动维护未开启',
      ...(!manage ? { intake_reason: '自动入库的依据不完整', attempts: 3, next_attempt_at: '2026-12-25T02:03:00Z' } : {}),
    }
    const requests = []
    await page.route('**/api/v1/admin/ai-writing/**', async route => {
      const req = route.request()
      const body = req.postDataJSON()
      const { pathname, searchParams } = new URL(req.url())
      requests.push({ pathname, method: req.method(), body, query: Object.fromEntries(searchParams) })
      const respond = data => route.fulfill({ json: { code: 200, data } })
      if (pathname.endsWith('/sources') && req.method() === 'GET') return respond({ items: [source], total: 1 })
      if (pathname.endsWith('/sources') && req.method() === 'POST') return respond({ ...body, id: 16, revision: 1 })
      if (pathname.endsWith('/sources/15/check')) {
        Object.assign(source, { pending: true, monitoring: true, can_reanalyze: true, reanalyze_hint: '',
          status: 'changed', changed_at: source.checked_at, difference: '原文：甲\n现文：乙', revision: 9 })
        return respond(source)
      }
      if (pathname.endsWith('/sources/15/reanalyze')) {
        Object.assign(source, { can_reanalyze: false, reanalyze_hint: '该来源已排队', intake_state: 'waiting', revision: 10 })
        return respond({ id: 15, queued: true })
      }
      if (pathname.endsWith('/sources/15/confirm')) {
        Object.assign(source, { status: 'baseline', pending: false, confirmed: true, difference: '', revision: 12 })
        return respond(source)
      }
      if (pathname.endsWith('/sources/15') && req.method() === 'PUT') {
        Object.assign(source, body, { revision: 11 })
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
    await visible(manage ? '请在「AI 管理 → AI 政策监测」中核准' : '如需调整采集范围或自动维护设置，请联系管理员')
    assert.equal(await button('监测设置').count(), manage ? 1 : 0)
    await visible('此来源已启用，全局定时监测已关闭')
    assert.equal(requests[0].query.per_page, '20')
    assert.equal(await button('登记来源').count(), manage ? 1 : 0)
    assert.equal(await button('检查一次').count(), manage ? 1 : 0)
    await visible('已关联 4 条政策')
    assert.equal(await button('手动补充政策').count(), 0)
    assert.equal(await button('提取为新政策').count(), 0)
    await button('更多操作').press('Enter')
    await button('手动补充政策').waitFor()
    if (manage) {
      await visible('自动维护未开启')
      assert.ok(await button('重新分析原文').isDisabled())
    } else {
      assert.equal(await button('重新分析原文').count(), 0)
      assert.equal(await button('编辑来源').count(), 0)
      assert.ok(await page.locator('.el-drawer__body').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    }
    await button('查看关联政策').click()
    await visible('关联来源 · 官方材料样例')
    await button('查看').first().waitFor()
    assert.equal(calls.at(-1).query.source_id, '15')
    assert.equal(calls.at(-1).query.per_page, '20')
    await page.getByPlaceholder('搜索编号或标题').fill('核对')
    await Promise.all([
      page.waitForResponse(res => res.url().includes('ai-policies?') && res.url().includes('keyword=')),
      button('查询').click(),
    ])
    assert.equal(calls.at(-1).query.keyword, '核对')
    assert.equal(calls.at(-1).query.source_id, '15')
    await button('返回监测来源').click()
    if (!manage) {
      await visible('自动入库 · 待处理异常')
      await visible('自动入库的依据不完整')
      await visible('已尝试 3 次')
      await visible('下次尝试')
    }
    if (manage) {
      await visible('自动入库 · 已发布')
      await button('登记来源').click()
      await visible('默认每周检查一次')
      assert.equal(await page.getByRole('spinbutton').inputValue(), '168')
      assert.equal(await page.getByRole('spinbutton').getAttribute('aria-valuemin'), '24')
      assert.ok(await page.getByRole('radio', { name: '自动处理独立文件' }).isChecked())
      assert.ok(await page.getByRole('checkbox', { name: '允许定期检查此来源' }).isChecked())
      await page.getByText('维护关联政策').click()
      await visible('正文实质变化时维护原政策并识别新增事项')
      await page.getByPlaceholder('主管机构与文件名').fill('独立新文件')
      await page.getByPlaceholder('https://', { exact: true }).fill('https://www.immd.gov.hk/hks/file.pdf')
      await page.getByText('跟踪栏目新文件').click()
      await visible('首次采集记录已有链接')
      await page.getByText('自动处理独立文件').click()
      await button('保存来源').click()
      await visible('来源已保存')
      assert.deepEqual(requests.find(r => r.method === 'POST').body, {
        title: '独立新文件', url: 'https://www.immd.gov.hk/hks/file.pdf', enabled: true, interval_hours: 168, intake: true, directory: false,
      })
      await button('检查一次').click()
      await button('确定').click()
      await visible('现文：乙')
      assert.deepEqual(requests.find(r => r.pathname.endsWith('/check')).body, { revision: 7 })
      await button('更多操作').click()
      await button('重新分析原文').click()
      await button('取消').click()
      assert.equal(requests.filter(r => r.pathname.endsWith('/reanalyze')).length, 0)
      await button('重新分析原文').click()
      await button('确定').click()
      await visible('该来源已排队')
      assert.deepEqual(requests.find(r => r.pathname.endsWith('/reanalyze')).body, { revision: 9 })
      assert.ok(await button('重新分析原文').isDisabled())
      await button('编辑来源').click()
      assert.ok(await page.getByRole('radio', { name: '自动处理独立文件' }).isChecked())
      await page.getByText('跟踪栏目新文件').click()
      await page.getByPlaceholder('主管机构与文件名').fill('已更新来源')
      await button('保存来源').click()
      await visible('已更新来源')
      assert.equal(requests.find(r => r.method === 'PUT').body.revision, 10)
      assert.equal(requests.find(r => r.method === 'PUT').body.directory, true)
      assert.equal(requests.find(r => r.method === 'PUT').body.intake, false)
      await button('确认原文基线').click()
      await button('确定').click()
      await visible('已确认来源基线')
      assert.deepEqual(requests.find(r => r.pathname.endsWith('/confirm')).body, { revision: 11 })
    }
    await button('关闭来源').click()
    await Promise.all([
      page.waitForResponse(res => res.url().includes('ai-policies?') && !res.url().includes('source_id=')),
      button('移除来源筛选').click(),
    ])
    assert.equal(calls.at(-1).query.source_id, undefined)
    await button('查看').first().click()
    await button('从材料提取草稿').click()
    await button('选择已检查来源').click()
    await button('选用材料').waitFor()
    assert.equal(await button('更多操作').count(), 0)
    assert.equal(await button('查看关联政策').count(), 0)
    await button('选用材料').click()
    await page.getByLabel('原文定位词').fill('须提供证明')
    await button('提取并预览（1 次）').click()
    await visible('尚需补充例外')
    const extracts = requests.filter(r => r.pathname.endsWith('/extract'))
    assert.equal(extracts.length, 1)
    assert.equal(extracts[0].body.budget, 1)
    assert.equal(extracts[0].body.source_revision, source.revision)
    assert.equal(extracts[0].body.source_id, 15)
    assert.equal(extracts[0].body.anchor, '须提供证明')
    assert.equal(extracts[0].body.scope.program, '青岚计划')
    assert.equal(extracts[0].body.material, undefined)
    const title = page.getByPlaceholder('一条政策只描述一个事项')
    assert.equal(await title.inputValue(), '核对材料示例')
    await button('填入本地草稿').click()
    await button('确定').click()
    await visible('已填入本地草稿')
    assert.equal(await title.inputValue(), '政策建议标题')
    assert.equal(await page.locator('.fields.source').count(), 2)
    assert.ok(calls.every(c => c.method === 'GET'))
    await page.close()
  }
  console.log('政策文章影响、来源权限、手动检查、修订号和草稿预览采用通过')
}
