// 每个用例在临时目录运行真实 CLI。站点地图与百度回执均由本机模拟。
import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { once } from 'node:events'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const cli = fileURLToPath(new URL('baidu-push.mjs', import.meta.url))
const execute = promisify(execFile)
const token = 'mock-secret-token'
const initial = '2025-03-01T00:00:00.123456Z'

async function fixture(t) {
  const dir = mkdtempSync(join(tmpdir(), 'mygo-baidu-'))
  const state = join(dir, 'state.json')
  const mock = {
    entries: [{ loc: '/' }, { loc: '/pages/指南', lastmod: initial }, { loc: '/case/demo', lastmod: initial }],
    buildTime: '2025-04-01T00:00:00Z',
    batches: [],
    replies: [],
  }
  const server = createServer(async (req, res) => {
    res.setHeader('Connection', 'close')
    const url = new URL(req.url, site)
    if (url.pathname === '/sitemap.xml') {
      const items = (mock.xml ?? mock.entries).map(({ loc, lastmod }) => {
        const date = lastmod ? new Date(lastmod).toISOString().slice(0, 19) + 'Z' : mock.buildTime
        return `<url><loc>${new URL(loc, site).href}</loc><lastmod>${date}</lastmod></url>`
      })
      res.setHeader('Content-Type', 'application/xml')
      return res.end(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${items.join('')}${mock.extraXML ?? ''}</urlset>`)
    }
    res.setHeader('Content-Type', 'application/json')
    if (url.pathname === '/sitemap-urls') return res.end(JSON.stringify(mock.entries))
    if (req.method === 'GET') {
      const page = mock.pages?.[url.pathname] ?? {}
      res.setHeader('Content-Type', 'text/html')
      if (page.robots) res.setHeader('X-Robots-Tag', page.robots)
      const link = page.link ?? '<link href="' + url.href + '" rel="canonical">'
      const noise = '<!--<meta name="robots" content="noindex">--><script>"<link rel=canonical>"</script>'
      return res.writeHead(page.status ?? 200).end('<html><head>' + noise + link + (page.meta ?? '') + '</head></html>')
    }
    if (!['/push', '/other'].includes(url.pathname) || req.method !== 'POST') return res.writeHead(404).end()
    let body = ''
    for await (const chunk of req) body += chunk
    const urls = body.split('\n')
    mock.batches.push(urls)
    if (url.searchParams.get('token') !== token) return res.writeHead(401).end()
    const reply = mock.replies.shift() ?? { success: urls.length, remain: 100 }
    res.writeHead(reply.status ?? 200).end(JSON.stringify(reply))
  })
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  const site = 'http://127.0.0.1:' + server.address().port
  t.after(async () => {
    await server[Symbol.asyncDispose]()
    rmSync(dir, { recursive: true, force: true })
  })

  async function run(args = [], { code = 0, envToken = true, endpoint = '/push?token=' } = {}) {
    const env = { ...process.env, BAIDU_TOKEN: token }
    if (!envToken) delete env.BAIDU_TOKEN
    const params = [cli, ...args, '--site', site, '--api', site + endpoint, '--state', state]
    const result = await execute(process.execPath, params, {
      cwd: dir, env, windowsHide: true, timeout: 15000,
    }).catch(error => error)
    const output = result.stdout + result.stderr
    assert(!output.includes(token), '控制台泄漏令牌')
    if (existsSync(state)) assert(!readFileSync(state, 'utf8').includes(token), '状态文件泄漏令牌')
    assert.equal(result instanceof Error ? result.code : 0, code, output)
    return output
  }
  return { mock, site, state, run }
}

test('预演无需令牌，不提交也不写状态。限额在规范化、去重和排除成功版本后计算', async t => {
  const { mock, site, state, run } = await fixture(t)
  const guide = new URL('/pages/指南', site).href
  mock.entries.push({ loc: encodeURI('/pages/指南/'), lastmod: initial })
  const preview = await run(['--dry-run'], { envToken: false })
  assert(preview.includes(guide))
  assert(!existsSync(state))
  assert.deepEqual(mock.batches, [])
  await run(['--limit', '2'])
  await run(['--limit', '2'])
  assert.deepEqual(mock.batches.map(batch => batch.length), [2, 1])
  assert.deepEqual(mock.batches.flat().sort(), [site + '/', guide, site + '/case/demo'].sort())

  mock.buildTime = '2025-05-01T00:00:00Z'
  mock.entries.pop()
  await run()
  assert.equal(mock.batches.length, 2, '静态页不能按 XML 自动生成时间重推')
  mock.entries[1].lastmod = '2025-03-01T00:00:00.123789Z'
  await run()
  assert.deepEqual(mock.batches.slice(2), [[guide]], '使用源数据的精确更新时间')
})

test('单条与全站共用状态，拒绝站外地址、已撤下页面和不一致的站点地图', async t => {
  const { mock, site, run } = await fixture(t)
  await run([token, '--url', site + '/case/demo/'], { envToken: false })
  await run(['--url', '/case/demo'])
  await run(['--url', 'https://example.com/'], { code: 1 })
  await run(['--url', '/projects/gone'], { code: 1 })
  mock.xml = mock.entries.slice(0, 2)
  mock.extraXML = `<!-- <url><loc>${site}/case/demo</loc></url> -->`
  await run([], { code: 1 })
  mock.extraXML = '<url><loc>/case/demo</loc></url>'
  await run([], { code: 1 })
  assert.deepEqual(mock.batches, [[site + '/case/demo']])
})

test('两张地图同时含重定向时阻止提交，修复后沿用旧回执并保留嵌套页面', async t => {
  const { mock, run, state, site } = await fixture(t)
  mock.entries.push({ loc: '/pages/about' })
  assert.match(await run([], { code: 1 }), /重定向/)
  assert.deepEqual(mock.batches, [])
  assert(!existsSync(state))
  mock.entries.pop()
  await run()
  const saved = JSON.parse(readFileSync(state, 'utf8'))
  saved.sent[site + '/pages/about'] = initial
  writeFileSync(state, JSON.stringify(saved))
  mock.entries.push({ loc: '/about' }, { loc: '/pages/nested/about' })
  await run()
  assert.deepEqual(mock.batches[1], [site + '/about', site + '/pages/nested/about'])
  assert.equal(JSON.parse(readFileSync(state, 'utf8')).sent[site + '/pages/about'], initial)
})

test('状态文件不能跨接口复用，损坏或被锁定时不允许重推', async t => {
  const { mock, run, state } = await fixture(t)
  await run(['--limit', '1'], { endpoint: '/push' })
  await run([], { endpoint: '/other', code: 1 })
  writeFileSync(state, '损坏')
  await run([], { code: 1 })
  rmSync(state)
  writeFileSync(state + '.lock', '另一进程')
  await run([], { code: 1 })
  assert.equal(readFileSync(state + '.lock', 'utf8'), '另一进程')
  assert.equal(mock.batches.length, 1)
})

test('跨日不套用旧配额，等价时间和临时丢失的日期不算内容变更', async t => {
  const { mock, run, state, site } = await fixture(t)
  mock.replies.push({ success: 3, remain: 0 })
  await run()
  const saved = JSON.parse(readFileSync(state, 'utf8'))
  saved.quota.day = '2000-01-01'
  writeFileSync(state, JSON.stringify(saved))
  mock.entries[1].lastmod = '2025-03-01T08:00:00.1234560+08:00'
  delete mock.entries[2].lastmod
  mock.entries.push({ loc: '/pages/added', lastmod: initial })
  await run()
  assert.deepEqual(mock.batches.slice(1), [[site + '/pages/added']])
})

test('按回执缩小下一批，配额耗尽后当天重跑也不提交', async t => {
  const { mock, run } = await fixture(t)
  mock.entries.push({ loc: '/projects/demo', lastmod: initial })
  mock.replies.push({ success: 2, remain: 1 }, { success: 1, remain: 0 })
  await run(['--batch-size', '2'])
  await run()
  assert.deepEqual(mock.batches.map(batch => batch.length), [2, 1])
  assert.equal(new Set(mock.batches.flat()).size, 3)
})

test('部分拒绝只记录可确认的成功项，下一次仅补交被拒地址', async t => {
  const { mock, site, run } = await fixture(t)
  const rejected = [site + '/case/demo', site + '/']
  mock.replies.push({ success: 1, remain: 50, not_valid: [rejected[0]], not_same_site: [rejected[1]] })
  await run([], { code: 1 })
  await run()
  assert.deepEqual(mock.batches[1].sort(), rejected.sort())
})

test('临时失败重试同一批，认证失败立即停止，已完成批次不重推', async t => {
  const { mock, run } = await fixture(t)
  mock.replies.push({ status: 500 }, { success: 2, remain: 50 }, { status: 401, message: token })
  await run(['--batch-size', '2', '--retries', '1'], { code: 1 })
  assert.equal(mock.batches.length, 3)
  assert.deepEqual(mock.batches[0], mock.batches[1])
  await run()
  assert.equal(mock.batches[2].length, 1)
  assert.deepEqual(mock.batches[3], mock.batches[2])
})

test('业务报错或缺少拒绝明细时不推断成功版本', async t => {
  const { mock, run } = await fixture(t)
  mock.replies.push({ error_code: 401, error_msg: token }, { success: 2, remain: 50 })
  await run([], { code: 1 })
  await run([], { code: 1 })
  await run()
  assert.deepEqual(mock.batches.map(batch => batch.length), [3, 3, 3])
})

test('没有逐条回执也遵守剩余配额，无法确认的地址保留待提交', async t => {
  const { mock, run, state } = await fixture(t)
  mock.replies.push({ success: 1, remain: 0 })
  await run([], { code: 1 })
  await run()
  assert.equal(mock.batches.length, 1)
  assert.deepEqual(JSON.parse(readFileSync(state, 'utf8')).sent, {})
})

test('缺少凭据、非法参数、无效日期或空站点地图均中止', async t => {
  const { mock, run, state } = await fixture(t)
  await run([], { code: 1, envToken: false })
  await run(['--limit', '0'], { code: 1 })
  await run(['--batch-size', '2001'], { code: 1 })
  mock.entries[1].lastmod = '2025-02-30T00:00:00Z'
  await run([], { code: 1 })
  mock.entries = []
  await run([], { code: 1 })
  assert.deepEqual(mock.batches, [])
  assert(!existsSync(state))
})

test('仅显式指定百度官方 HTTP 接口时使用明文，HTTPS 证书错误不降级', async t => {
  const { site, state, mock } = await fixture(t)
  // 在子进程启动 CLI 之前拦截所有非本机请求，不访问百度。
  const stub = `
    const local = globalThis.fetch
    globalThis.fetch = async (input, options) => {
      const url = new URL(input)
      if (url.origin === '${site}' && !options.method) return local(input, options)
      console.log('mock-post', url.origin, url.pathname)
      if (url.protocol === 'https:') throw new TypeError('mock TLS', {cause: {code: 'ERR_TLS_CERT_ALTNAME_INVALID'}})
      if (url.search !== '?site=${site}&token=${token}' || options.body !== '${site}/' || options.redirect !== 'manual') {
        throw new Error('unexpected request')
      }
      return Response.json({success: 1, remain: 9})
    }
  `
  const args = ['--import', 'data:text/javascript,' + encodeURIComponent(stub), cli,
    '--site', site, '--state', state, '--url', '/', '--retries', '1']
  const opts = { env: { ...process.env, BAIDU_TOKEN: token }, windowsHide: true, timeout: 15000 }
  const failed = await execute(process.execPath, args, opts).catch(error => error)
  assert.equal(failed.code, 1)
  assert.equal(failed.stdout.match(/mock-post .+/g)?.join(), 'mock-post https://data.zz.baidu.com /urls')
  assert.match(failed.stderr, /证书/)
  assert(!existsSync(state))
  const result = await execute(process.execPath, [...args, '--api', 'http://data.zz.baidu.com/urls'], opts)
  assert.match(result.stderr, /明文传输/)
  assert(!result.stderr.includes(token))
  assert.match(result.stdout, /mock-post http:\/\/data\.zz\.baidu\.com \/urls/)
  assert.deepEqual(JSON.parse(readFileSync(state, 'utf8')).sent, { [site + '/']: null })
  assert.equal(mock.batches.length, 0)
})

test('手工 CLI 默认 HTTPS，拒绝 HTTP 回执，核对迁移后只补发变化的页面', async t => {
  const { site, state, mock } = await fixture(t)
  const sent = Object.fromEntries(mock.entries.map(entry => [new URL(entry.loc, site).href, entry.lastmod ?? null]))
  const old = { site, target: 'http://data.zz.baidu.com/urls', sent, quota: { day: '2025-03-01', remain: 8 } }
  writeFileSync(state, JSON.stringify(old))
  const stub = `
    const local = globalThis.fetch
    globalThis.fetch = async (input, options) => {
      const url = new URL(input)
      if (url.origin === '${site}' && !options.method) return local(input, options)
      if (url.origin + url.pathname !== 'https://data.zz.baidu.com/urls' ||
          url.searchParams.get('site') !== '${site}' || url.searchParams.get('token') !== '${token}' ||
          options.redirect !== 'manual' || options.method !== 'POST') throw new Error('unexpected request')
      console.log('mock-https', options.body)
      return Response.json({success: 1, remain: 7})
    }
  `
  const args = ['--import', 'data:text/javascript,' + encodeURIComponent(stub), cli,
    '--site', site, '--state', state, '--retries', '0']
  const opts = { env: { ...process.env, BAIDU_TOKEN: token }, windowsHide: true, timeout: 15000 }
  for (const extra of [[], ['--dry-run']]) {
    const blocked = await execute(process.execPath, [...args, ...extra], opts).catch(error => error)
    assert.equal(blocked.code, 1)
    assert.match(blocked.stderr, /推送接口不匹配/)
    assert.doesNotMatch(blocked.stdout, /mock-https/)
    assert.deepEqual(JSON.parse(readFileSync(state, 'utf8')), old)
  }
  // 模拟负责人核对了同一站点和全部历史成功版本，迁移操作本身不在定时器中执行。
  const migrated = { ...old, target: 'https://data.zz.baidu.com/urls' }
  writeFileSync(state, JSON.stringify(migrated))
  mock.entries[2].lastmod = '2025-04-01T00:00:00Z'
  const preview = await execute(process.execPath, [...args, '--dry-run'], opts)
  assert.doesNotMatch(preview.stdout, /mock-https/)
  assert.deepEqual(JSON.parse(readFileSync(state, 'utf8')), migrated)
  const result = await execute(process.execPath, args, opts)
  assert.deepEqual(result.stdout.match(/mock-https .+/g), ['mock-https ' + site + '/case/demo'])
  assert.doesNotMatch((await execute(process.execPath, args, opts)).stdout, /mock-https/)
})

// 模拟两份地图都还保留刚刚失去最后一个公开项目的类目。
test('推送和预演逐页检查收录条件，异常候选不能生成任何回执', async t => {
  const { mock, run, state } = await fixture(t)
  const path = '/projects/category/hot'
  mock.entries.push({ loc: path })
  for (const [page, reason] of [
    [{ meta: '<meta content="noindex,follow" name="robots">' }, /noindex/],
    [{ meta: '<META NAME=Baiduspider CONTENT=none>' }, /noindex/],
    [{ robots: 'noindex' }, /noindex/],
    [{ link: '<link rel="canonical" href="https://other.example/">' }, /canonical/],
    [{ link: '' }, /canonical/],
    [{ meta: '<link rel=canonical href="/about">' }, /canonical/],
    [{ status: 302 }, /HTTP 302/],
    [{ status: 503 }, /HTTP 503/],
  ]) {
    mock.pages = { [path]: page }
    assert.match(await run(['--batch-size', '1'], { code: 1 }), reason)
    assert.match(await run(['--dry-run', '--url', path], { code: 1 }), reason)
    assert.deepEqual(mock.batches, [])
    assert(!existsSync(state))
  }
  mock.pages = {}
  await run(['--url', path])
  assert.equal(mock.batches.length, 1)
})
