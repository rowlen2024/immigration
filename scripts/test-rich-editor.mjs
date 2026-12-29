#!/usr/bin/env node
// 在 frontend/ 构建后执行 node scripts/test-rich-editor.mjs。所有业务请求均使用本地模拟数据。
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
const base = 'http://' + host + ':' + port
const server = spawn(process.execPath, ['.output/server/index.mjs'], {
  cwd: new URL('../frontend/', import.meta.url),
  windowsHide: true,
  stdio: 'inherit',
  env: { ...process.env, NITRO_HOST: host, NITRO_PORT: String(port), BACKEND_URL: 'http://127.0.0.1:1' },
})

const legacy = '<h1 id="legacy">旧标题</h1><p class="legacy">旧正文</p>'
const article = { id: '1', title: '测试文章', slug: 'test', content: legacy, status: 'published', tags: [], base_revision: 'v1' }
const submittedVersions = []
const example = {
  id: '2',
  name: '测试案例',
  project_id: 7,
  country_from: '中国',
  content: '<p>站内链接</p>',
}
const errors = []
const writes = []
let uploads = 0
const sample = '<svg xmlns="http://www.w3.org/2000/svg" width="200" height="300"></svg>'
let browser

async function mockApi(route) {
  const req = route.request()
  const { origin, pathname } = new URL(req.url())
  if (origin !== base) return route.abort()
  if (pathname.startsWith('/uploads/test-')) return route.fulfill({ contentType: 'image/svg+xml', body: sample })
  if (!pathname.startsWith('/api/')) return route.continue()
  const api = pathname.replace('/api/v1/admin/', '')
  const respond = (data, pagination) => route.fulfill({ json: { code: 200, data, pagination } })
  const list = row => respond([row], { page: 1, per_page: 10, total: 1 })
  if (api === 'me/permissions') {
    return respond({ permissions: ['pages:read', 'pages:write', 'cases:read', 'cases:write', 'projects:read', 'projects:write', 'media:write'] })
  }
  if (api === 'media/upload' && req.method() === 'POST') {
    assert.equal(req.headers().authorization, 'Bearer local-fixture')
    return respond({ url: '/uploads/test-' + ++uploads + '.png', width: 200, height: 300 })
  }
  if (api === 'pages') return list(article)
  if (api === 'cases') return list(example)
  if (api === 'projects/options' || api === 'projects') return list({
    id: 7,
    name: '测试项目',
    slug: 'p-7',
    status: 1,
  })
  if (api === 'projects/regions') return respond([])
  if (api === 'project-categories/options') return list({ id: 1, name: '测试分类' })
  if (api === 'projects/7/cases') {
    if (req.method() === 'GET') return respond([example])
    if (req.method() === 'POST') {
      writes.push(req.postDataJSON().content)
      return respond(req.postDataJSON())
    }
  }
  if (req.method() === 'PUT' && (api === 'pages/1' || api === 'cases/2')) {
    const body = req.postDataJSON()
    if (api === 'pages/1') {
      submittedVersions.push(body.base_revision)
      if (body.base_revision !== article.base_revision) return route.fulfill({ status: 409, json: { code: 409 } })
      body.base_revision = 'v' + (submittedVersions.length + 1)
    }
    writes.push(body.content)
    return respond(Object.assign(api === 'pages/1' ? article : example, body))
  }
  errors.push(req.method() + ' ' + api)
  return route.abort()
}

async function openPage() {
  const page = await browser.newPage({ viewport: { width: 1440, height: 940 } })
  page.setDefaultTimeout(10000)
  page.on('pageerror', e => errors.push(e.message))
  await page.addInitScript(() => localStorage.setItem('token', 'local-fixture'))
  await page.route('**/*', mockApi)
  await page.goto(base + '/admin/pages')
  return page
}

try {
  for (let i = 0; i < 100; i++) {
    if (server.exitCode !== null) throw new Error('Nuxt 启动失败，请先在 frontend/ 构建')
    if (await fetch(base + '/admin/pages', { signal: AbortSignal.timeout(2000) }).then(r => r.ok, () => false)) break
    if (i === 99) throw new Error('等待 Nuxt 就绪超时')
    await sleep(100)
  }
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  const page = await openPage()
  const button = (name, scope = page) => scope.getByRole('button', { name, exact: true })
  const toolbar = title => page.locator('.rich-editor button[title="' + title + '"]')
  const editor = page.locator('.rich-editor .ProseMirror')
  const input = page.getByLabel('正文源码')
  const confirm = page.locator('.el-message-box')
  const closed = () => editor.waitFor({ state: 'detached' })

  await button('编辑').click()
  await editor.locator('h1#legacy').waitFor()
  assert.equal(await toolbar('标题1').count(), 0)
  await button('保存').click()
  await button('取消', confirm).click()
  await toolbar('源码').click()
  await input.fill('<p>暂不保存</p>')
  await button('保存').click()
  await page.getByText('请先应用或取消源码修改').waitFor()
  assert.deepEqual(writes, [])
  await button('取消修改').click()
  await editor.locator('h1#legacy').waitFor()
  await toolbar('源码').click()
  await button('应用源码').click()
  await button('保存').click()
  await button('确定', confirm).click()
  await closed()
  assert.deepEqual(writes, [legacy])
  console.log('旧正文 H1 提示与保留、源码待应用时禁止保存、取消后保留原文通过')

  const stale = await openPage()
  await button('编辑', stale).click()
  const localTitle = stale.locator('.el-drawer .el-form-item').first().locator('input')
  await localTitle.fill('另一窗口保留的手改标题')
  await stale.locator('.rich-editor button[title="源码"]').click()
  await stale.getByLabel('正文源码').fill('<p>未保存的手改正文</p>')
  await button('应用源码', stale).click()

  await button('编辑').click()
  await toolbar('源码').click()
  await input.fill([
    '<h2 id="part">新标题</h2>',
    '<p><a href="/projects/a">路径</a> <a href="#part">锚点</a>',
    ' <a href="https://northstarvisa.com/pages/a">主域</a>',
    ' <a href="https://www.northstarvisa.com/a" rel="ugc nofollow" target="_self">作者指定</a>',
    ' <a href="//www.northstarvisa.com.example.org/" rel="ugc">外链</a></p>',
  ].join(''))
  await button('应用源码').click()
  await editor.locator('h2#part').waitFor()
  await editor.press('Control+End')
  const imageDialog = page.getByRole('dialog', { name: '图片说明' })
  const selectImage = async () => {
    const chooser = page.waitForEvent('filechooser')
    await toolbar('图片').click()
    await (await chooser).setFiles({ name: 'test.png', mimeType: 'image/png', buffer: Buffer.from('test') })
    await imageDialog.waitFor()
  }
  const alt = imageDialog.getByLabel('图片替代文本')
  const insert = button('插入图片', imageDialog)
  await selectImage()
  assert(await insert.isDisabled())
  await button('取消', imageDialog).click()
  await imageDialog.waitFor({ state: 'hidden' })
  assert.equal(uploads, 0, '取消插图不应上传文件')
  await selectImage()
  await alt.fill('获批通知')
  await insert.click()
  await imageDialog.waitFor({ state: 'hidden' })
  await editor.locator('img[alt="获批通知"]').click()
  await button('编辑图片说明').click()
  await alt.fill('获批通知与日期')
  await button('应用说明', imageDialog).click()
  await imageDialog.waitFor({ state: 'hidden' })
  await editor.press('Control+End')
  await selectImage()
  await imageDialog.getByText('装饰图，使用空替代文本').click()
  await insert.click()
  await imageDialog.waitFor({ state: 'hidden' })
  assert.equal(uploads, 2)
  await button('保存').click()
  await closed()
  assert.match(writes[1], /<h2 id="part">新标题<\/h2>/)
  const images = await page.evaluate(html => {
    const doc = new DOMParser().parseFromString(html, 'text/html')
    return Object.fromEntries(Array.from(doc.images, img => [
      img.getAttribute('src'), ['alt', 'width', 'height'].map(key => img.getAttribute(key)),
    ]))
  }, writes[1])
  assert.deepEqual(images, {
    '/uploads/test-1.png': ['获批通知与日期', '200', '300'],
    '/uploads/test-2.png': ['', '200', '300'],
  })
  console.log('正文图上传取消、替代文本编辑、装饰图和原图宽高通过')
  const links = await page.evaluate(html => {
    const doc = new DOMParser().parseFromString(html, 'text/html')
    return Array.from(doc.links, a => [a.getAttribute('href'), a.rel, a.target])
  }, writes[1])
  assert.deepEqual(links, [
    ['/projects/a', '', ''],
    ['#part', '', ''],
    ['https://northstarvisa.com/pages/a', '', ''],
    ['https://www.northstarvisa.com/a', 'ugc nofollow', '_self'],
    ['//www.northstarvisa.com.example.org/', 'ugc noopener nofollow', '_blank'],
  ])
  console.log('源码应用后的实际提交内容、相对链接、站内域名、显式属性与外链保护通过')

  for (let attempt = 0; attempt < 2; attempt++) {
    const refreshed = stale.waitForResponse(r => r.url().includes('/admin/pages?') && r.request().method() === 'GET')
    await button('保存', stale).click()
    await stale.getByText(/表单已保留/).waitFor()
    await refreshed
    assert.equal(await localTitle.inputValue(), '另一窗口保留的手改标题')
    assert.equal(await stale.locator('.ProseMirror').innerText(), '未保存的手改正文')
    assert.equal(article.content, writes[1])
    assert.equal(writes.length, 2)
  }
  assert.deepEqual(submittedVersions, ['v1', 'v2', 'v2', 'v2'])
  await stale.close()
  console.log('双窗口整稿保存冲突后保留本地标题与正文，重复保存不套用新版本通过')

  await page.goto(base + '/admin/cases')
  await button('编辑').click()
  await toolbar('源码').click()
  await input.fill('<h1>不能新增</h1>')
  await button('应用源码').click()
  await page.getByText('正文不能新增 H1，请改用 H2 或 H3').waitFor()
  await button('取消修改').click()
  await editor.press('Control+Alt+1')
  assert.equal(await editor.locator('h1').count(), 0)
  await editor.press('Control+a')
  page.once('dialog', prompt => prompt.accept('/projects/b'))
  await toolbar('链接').click()
  await editor.locator('a[href="/projects/b"]').waitFor()
  // 链接对话框关闭后等 Tiptap 恢复焦点，再等浏览器把选区变化同步给编辑器。
  await page.waitForFunction(() => document.activeElement?.classList.contains('ProseMirror'))
  await editor.press('Control+End')
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  await editor.press('Enter')
  await editor.locator('p:last-child > br').waitFor({ state: 'attached' })
  await editor.evaluate(el => {
    const clipboardData = new DataTransfer()
    clipboardData.setData('text/html', '<h1 id="paste">粘贴标题</h1><p><a href="https://www.northstarvisa.com/b">粘贴链接</a></p>')
    el.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData }))
  })
  await editor.locator('h2#paste').waitFor()
  await editor.press('End')
  await editor.press('Enter')
  await page.keyboard.insertText('https://www.northstarvisa.com/pages/c')
  await editor.press('Space')
  await editor.locator('a[href="https://www.northstarvisa.com/pages/c"]').waitFor()
  await button('保存').click()
  await closed()
  assert.equal(writes.length, 3)
  assert.doesNotMatch(writes[2], /<h1|nofollow|target="_blank"/i)
  assert.match(writes[2], /<a href="\/projects\/b">站内链接<\/a>/)
  assert.match(writes[2], /<a href="https:\/\/www.northstarvisa.com\/b">粘贴链接<\/a>/)
  console.log('案例正文 H1 快捷键、源码校验、粘贴降级、工具栏与自动识别站内链接通过')

  await page.goto(base + '/admin/projects')
  await button('编辑').click()
  await page.getByRole('tab', { name: '成功案例' }).click()
  await button('添加案例').click()
  const dialog = page.getByRole('dialog', { name: '新增成功案例' })
  await dialog.waitFor()
  assert.notEqual(await dialog.locator('.el-dialog').evaluate(el => getComputedStyle(el).boxShadow),
    'none', '新增案例弹窗缺少组件样式')
  await dialog.getByLabel('名称').fill('嵌套案例')
  await toolbar('源码').click()
  await input.fill('<h2>嵌套案例正文</h2>')
  await button('保存', dialog).click()
  await page.getByText('请先应用或取消源码修改').waitFor()
  assert.equal(writes.length, 3)
  await button('应用源码').click()
  await button('保存', dialog).click()
  await closed()
  assert.equal(writes[3], '<h2>嵌套案例正文</h2>')
  assert.deepEqual(errors, [])
  console.log('项目内新增案例的源码保存保护与实际提交通过')
} finally {
  await browser?.close()
  server.kill()
}
