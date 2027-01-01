// 由 test-ai-admin.mjs 运行。只用浏览器模拟数据与虚拟时间，不调用真实模型和来源。
import assert from 'node:assert/strict'
import { policyFixture } from './test-ai-policies.mjs'

// 返回响应头后挂起正文，以验证整个请求共用同一个上限。仅检查当前页面的目标请求。
async function checkTimeout(view, endpoint, trigger, ready, message = '请求超时，未自动重试。') {
  const { page, button, visible } = view
  const now = Date.now()
  await page.clock.install({ time: now })
  await page.clock.pauseAt(now + 1000)
  await page.evaluate(path => {
    const original = window.fetch
    window.slowCalls = []
    window.fetch = (url, options) => {
      if (new URL(url, location.href).pathname !== path) return original(url, options)
      const { signal } = options
      window.slowCalls.push(signal)
      const stream = new ReadableStream({
        // 模拟浏览器中止尚未读完的响应体。
        start(controller) {
          signal.addEventListener('abort', () => controller.error(signal.reason), { once: true })
        },
      })
      return Promise.resolve(new Response(stream, {
        headers: { 'Content-Type': 'application/json' },
      }))
    }
  }, '/api/v1/admin/' + endpoint)
  await button(trigger).press('Enter')
  await page.waitForFunction(() => window.slowCalls.length > 0)
  await page.clock.fastForward(309999)
  assert.deepEqual(await page.evaluate(() => window.slowCalls.map(signal => signal.aborted)), [false], endpoint)
  await page.clock.fastForward(1)
  await page.clock.resume()
  await visible(message)
  assert.ok(await button(ready).isEnabled(), endpoint + ' 等待状态未解除')
  assert.deepEqual(await page.evaluate(() => window.slowCalls.map(signal => signal.reason?.name)), ['TimeoutError'], endpoint)
  console.log(endpoint, '在 309999 毫秒仍在等待，310000 毫秒中止，发送 1 次')
  await page.close()
}

// 通过五个实际操作入口核对超时、错误提示、按钮恢复和发送次数。
export async function testAIRequestTimeouts(scenario) {
  const settings = await scenario('ai-settings', ['ai:manage'])
  await settings.visible('原值不可查看')
  await checkTimeout(settings, 'ai-settings/test', '测试连接', '测试连接')

  const skill = await scenario('ai-skills', ['ai:skills'])
  await skill.manage('SEO 优化')
  await skill.page.getByLabel('Markdown 规则').fill('核对公开资料。')
  await skill.button('保存草稿').click()
  await skill.visible('草稿修订 4')
  await skill.tab('测试技能')
  await checkTimeout(skill, 'ai-writing/skills/writing-seo/test', '仅测草稿 · 3 次', '继续剩余 3 次')

  const writing = await scenario('pages', ['pages:read', 'pages:write', 'ai:seo'])
  await writing.page.route('**/api/v1/admin/ai-writing/tasks', route => route.fulfill({
    json: {
      code: 200,
      data: {
        task_id: 'slow',
        revision: '1',
        state: 'ready',
        stage: 'seo',
        calls: 0,
        budget: 1,
        expires_at: new Date(Date.now() + 1800000).toISOString(),
      },
    },
  }))
  await writing.button('新建页面').first().click()
  await writing.page.locator('.el-drawer .el-form-item').first().locator('input').first().fill('公开材料核对')
  await checkTimeout(writing, 'ai-writing/tasks/slow/step', '生成 SEO 文案', '重试 SEO', '调用超时，未自动重试。')

  const extract = await scenario('ai-policies', ['ai:policy'], { policy: policyFixture() })
  await extract.button('查看').first().click()
  await extract.button('从材料提取草稿').click()
  await extract.page.getByLabel('脱敏原文').fill('申请人须核对材料。')
  await checkTimeout(extract, 'ai-writing/policy-drafts/extract', '提取并预览（1 次）', '取消提取')

  const source = await scenario('ai-policies', ['ai:policy', 'ai:policy-publish', 'ai:manage'], { policy: policyFixture() })
  await source.page.route('**/api/v1/admin/ai-writing/sources?*', route => route.fulfill({
    json: {
      code: 200,
      data: {
        items: [{
          id: 15,
          title: '示例来源',
          url: 'https://example.org/',
          revision: 7,
          status: 'baseline',
          trusted: true,
        }],
        total: 1,
      },
    },
  }))
  await source.button('监测来源').click()
  await source.button('检查一次').click()
  await source.button('确定').waitFor()
  await checkTimeout(source, 'ai-writing/sources/15/check', '确定', '检查一次')
}
