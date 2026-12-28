#!/usr/bin/env node
// node --test scripts/test-seo-audit.mjs。仅加载前端纯函数和内存中的分页样本。
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import test from 'node:test'
import { displaySite, displayPage, displayNews, displayCategory, displayProject, displayRows } from './seo-display-fixture.mjs'

const ts = createRequire(new URL('../frontend/package.json', import.meta.url))('typescript')
function loadModule(name) {
  const source = readFileSync(new URL('../frontend/utils/' + name + '.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
  })
  const code = outputText.replace(/from '\.\/(richtext|seo-display|seo-indexing)'/g, (_, dep) => "from '" + loadModule(dep) + "'")
  return 'data:text/javascript;base64,' + Buffer.from(code).toString('base64')
}
const { scanArticles, scanSeoAudit, loadAuditSource, auditRevision } = await import(loadModule('seo-audit'))
const { compareCorrections, selectCorrections, officialLink, correctionLabel } = await import(loadModule('ai-corrections'))

test('政策纠错按底稿定位，保留空白、引号和非 BMP 字符，采用时排除忽略项', () => {
  const sources = [{ url: 'https://example.gov/item.pdf', page: 4 }]
  const report = {
    count: 3, lines: [' 𠀀 "标题" ', '📅 三年，十万元。'], after: [' 𠀀 "改题" ', '📅 五年，六万元。'],
    findings: [
      { id: 1, line: 1, quote: '十万元', fix: '六万元', decision: 'ignored', sources },
      { id: 2, line: 0, quote: '标题', fix: '改题', decision: 'accepted', sources },
      { id: 3, line: 1, quote: '三年', fix: '五年', decision: 'pending', sources },
    ],
  }
  const render = rows => rows.map(row => row.parts.map(part => part.after).join(''))
  assert.deepEqual(render(compareCorrections(report)), [' 𠀀 "改题" ', '📅 五年，十万元。'])
  assert.deepEqual(render(compareCorrections(report, false)), report.after)
  assert.deepEqual(selectCorrections(report, report.findings[2]).ids, [2, 3])
  assert.deepEqual(selectCorrections(report).ids, [2, 3])
  assert.equal(officialLink(sources[0]), 'https://example.gov/item.pdf#page=4')
})

test('政策纠错拒绝歧义位置、重叠、证据缺失和变更的优化稿，并提示旧版底稿', () => {
  const finding = { id: 1, line: 0, quote: '十万', fix: '六万', sources: [{ url: 'https://example.gov' }] }
  const report = { count: 1, lines: ['十万元'], after: ['六万元'], findings: [finding] }
  assert.equal(compareCorrections({ ...report, lines: ['十万十万元'] }), undefined)
  assert.equal(compareCorrections({ ...report, after: ['八万元'] }), undefined)
  assert.equal(compareCorrections({ ...report, findings: [{ ...finding, sources: [] }] }), undefined)
  assert.equal(compareCorrections({ ...report, count: 2, findings: [finding, { ...finding, id: 2, quote: '万元' }] }), undefined)
  assert.equal(correctionLabel({ status: 'completed', base_revision: 'A' }, 'B'), '底稿已更新')
  for (const url of ['javascript:alert(1)', 'https://name@example.gov/', 'https://example.gov:123/']) {
    assert.equal(officialLink({ url }), undefined)
  }
})

const pages = '/admin/pages'
const projects = '/admin/projects'
const categories = '/admin/project-categories'
const published = '/project-categories'
const site = '/site-config'
const current = { id: 1, slug: 'current', status: 'published', updated_at: '2026-12-20T00:00:00+08:00' }
const page = {
  ...current,
  ...displayPage,
  base_revision: 'base',
}
const category = {
  ...current,
  ...displayCategory,
  project_count: 3,
}
const project = {
  ...current,
  ...displayProject,
  status: 1,
}
const all = () => true
const permit = code => p => p === code
const signal = () => new AbortController().signal
function fixture() {
  const calls = []
  const data = {
    [pages]: [{ ...page }], [categories]: [{ ...category }], [projects]: [{ ...project }],
    [site]: { ...displaySite, canonical_base: displaySite.canonical_base + '/' },
    [published]: [{ id: 1, slug: 'current', project_count: 1 }],
    [published + '/current']: { id: 1, slug: 'current', projects: [{ id: 9 }] },
  }
  async function api(url, options) {
    const { signal, retry, query } = options
    assert.equal(options.method || 'GET', 'GET')
    assert.equal(retry, 0)
    assert.ok(signal instanceof AbortSignal)
    assert.equal(options.cache, 'no-store')
    assert.ok(Object.hasOwn(data, url))
    calls.push(url)
    if (url === published || url.startsWith(published + '/') || url === site) return data[url]
    assert.deepEqual(query, { page: query.page, per_page: 20, status: url === projects ? '1' : 'published' })
    const start = (query.page - 1) * 20
    return { items: data[url].slice(start, start + 20), total: data[url].length, page: query.page, perPage: 20 }
  }
  const scan = (can = all, stop = signal(), progress = () => {}) => scanSeoAudit(api, can, stop, progress)
  return { api, data, calls, scan }
}

test('按权限读取，首页、文章、项目、类目均按官网展示；原始编辑稿单条重取', async () => {
  const { api, data, scan, calls } = fixture()
  assert.deepEqual(await scan(() => false), { rows: [], siteUrl: '' })
  assert.deepEqual(calls, [])
  const onlyPages = await scan(permit('pages:read'))
  assert.deepEqual(calls, [site, pages])
  assert.deepEqual(onlyPages.rows.map(r => r.key), ['page:1'])
  assert.equal(onlyPages.rows[0].baseRevision, page.base_revision)
  calls.length = 0
  assert.deepEqual((await scan(permit('settings:read'))).rows.map(r => r.key), ['home:0'])
  assert.deepEqual(calls, [site])
  const { rows, siteUrl } = await scan()
  assert.equal(siteUrl, 'https://site.test')
  assert.deepEqual(rows.map(r => [r.path, r.title, r.description]), displayRows.filter(([path]) => path !== '/pages/bulletin'))
  for (const row of rows) {
    assert.deepEqual(row.issues, ['page', 'category'].includes(row.kind) ? ['内容回退'] : [])
    assert.equal(row.indexable, true)
    assert.ok(!Object.hasOwn(row, 'content'))
  }
  assert.deepEqual(await loadAuditSource(api, rows[1], signal()), {
    kind: 'page', subject: page.title, pageType: 'default', title: '', description: '', content: page.content,
  })
  assert.deepEqual(await loadAuditSource(api, rows[2], signal()), {
    kind: 'category', subject: category.name, title: '', description: '', content: category.intro,
  })
  for (const i of [0, 3]) await assert.rejects(loadAuditSource(api, rows[i], signal()), /不适用/)
  data[site].canonical_base = 'https://bad@site.test'
  data[projects][0].name = '超过二十个字符的项目名称不应在后面再附加标语'
  assert.equal((await scan()).siteUrl, '')
  assert.ok(!(await scan()).rows.at(-1).title.includes(project.tagline))
})

test('工作台按筛选结果分页，复验时使用原始位置，跨页问题由后端确定', async () => {
  const { api, data, calls } = fixture()
  data[pages] = Array.from({ length: 21 }, (_, i) => ({ ...page, ...displayNews, slug: 'item-' + i, id: i + 1 }))
  const source = { ...data[pages][20], position: 21 }
  const review = { page_id: 21, status: 'approved', reason: '已审查通过' }
  const related = [{ title: '新闻速递', description: '另一篇', path: '/pages/item-0' }]
  const item = { source, review, related, issues: ['标题重复'] }
  const summary = { all: 21, pending: 20, approved: 1, issues: { 标题重复: 2 } }
  const result = { page: 1, items: [item], summary, total: 1 }
  const filters = { keyword: '21', kind: 'news', state: 'approved', indexable: 'true', reasons: [], issues: ['标题重复', '标题相似'] }
  const request = async (url, opts) => {
    if (url === site) return api(url, opts)
    assert.equal(url, '/admin/seo-workbench/articles')
    assert.deepEqual(opts.query, {
      page: 2, per_page: 20, q: '21', kind: 'news', state: 'approved', issues: '标题重复,标题相似',
      reasons: undefined, indexable: 'true', focus_id: undefined, refresh: true,
    })
    assert.equal(opts.retry, 0)
    assert.equal(opts.cache, 'no-store')
    return result
  }
  const scan = () => scanArticles(request, signal(), 2, filters, true)
  const output = await scan()
  assert.equal(output.page, 1)
  assert.equal(output.total, 1)
  assert.deepEqual(output.summary, summary)
  assert.deepEqual(output.reviews, [review])
  assert.deepEqual(output.related.get(21), related)
  assert.deepEqual(output.rows[0].issues, ['标题重复'])
  assert.equal(output.rows[0].page, 2)
  assert.deepEqual(calls, [site])
  assert.equal((await loadAuditSource(api, output.rows[0], signal())).content, source.content)
  review.page_id = 20
  await assert.rejects(scan(), /变更/)
  review.page_id = 21
  source.position = 0
  await assert.rejects(scan(), /变更/)
  source.position = 21
  result.items = []
  await assert.rejects(scan(), /变更/)
})

test('项目来源跨页检查，不读取其他来源', async () => {
  const { api, data, calls } = fixture()
  data[projects] = Array.from({ length: 21 }, (_, i) => ({ ...project, slug: 'project-' + i, id: i + 1 }))
  const { rows, total } = await scanSeoAudit(api, all, signal(), () => {}, { resource: 'project' })
  assert.deepEqual(calls, [site, projects, projects])
  assert.equal(total, 21)
  assert.equal(rows[20].page, 2)
  assert.ok(rows[0].similar.includes('project:21'))
})

test('五类页面与官网同一组展示样例，项目标题在 20 字符处停止追加标语', async () => {
  const { data, scan } = fixture()
  data[pages].push({
    ...page,
    ...displayNews,
    id: 2,
    slug: 'bulletin',
  })
  assert.deepEqual((await scan()).rows.map(r => [r.path, r.title, r.description]), displayRows)
  for (const length of [19, 20]) {
    const name = '项'.repeat(length)
    data[projects][0] = {
      ...project,
      name,
      investment_amount: '',
      processing_period: '',
      overview_text: '<p>' + project.tagline + '</p>',
    }
    const last = (await scan()).rows.at(-1)
    assert.equal(last.title, name + (length === 19 ? '｜经营企业！' : '') + ' - 青岚官网')
    assert.equal(last.description, '经营企业。适合人群 企业家')
  }
})

test('跨页归一、保留数字和地名、近似标题与描述冲突、按原页重取', async () => {
  const { api, data, scan } = fixture()
  data[pages] = Array.from({ length: 21 }, (_, i) => ({
    ...page, id: i + 1, slug: 'info/' + i, meta_title: '公告第' + i + '条', meta_description: '事项' + i,
  }))
  const a = data[pages]
  a[0].meta_title = '香港高才通 ２０２６ 年度申请条件详解｜青岚'
  a[20].meta_title = '{site_name} - 香港高才通2026年度申请条件详解'
  a[20].page_type = 'news'
  a[1].meta_title = '香港高才通2026年度申请条件详解版'
  a[2].meta_title = '香港高才通2027年度申请条件详解'
  a[3].meta_title = '新加坡高才通2026年度申请条件详解'
  a[4].meta_description = '事项 ０。'
  a[5].content = '仅原文中保留的文字'
  const progress = []
  const { rows } = await scan(permit('pages:read'), signal(), n => progress.push(n))
  assert.deepEqual(progress, [20, 21])
  assert.equal(rows[20].kind, 'news')
  assert.equal(rows[20].page, 2)
  assert.equal(rows[20].path, '/pages/info/20')
  assert.equal(rows[20].revision, auditRevision('news', { ...a[20], id: '21' }))
  assert.ok(!JSON.stringify(rows).includes(a[5].content))
  assert.ok(rows[0].issues.includes('标题重复'))
  assert.ok(rows[20].similar.includes('page:1'))
  assert.ok(rows[0].similar.includes('news:21'))
  assert.ok(rows[1].issues.includes('标题相似') && rows[1].similar.includes('page:1'))
  assert.ok(rows[0].issues.includes('描述重复') && rows[4].similar.includes('page:1'))
  for (const i of [1, 2, 3]) assert.ok(!rows[i].issues.includes('标题重复'))
  assert.equal((await loadAuditSource(api, rows[20], signal())).pageType, 'news')
  a[20].content += '变动'
  await assert.rejects(loadAuditSource(api, rows[20], signal()), /变更/)
  a.pop()
  await assert.rejects(loadAuditSource(api, rows[20], signal()), /变更/)
})

test('区分空类目、未核实、默认回退、真实缺失和重定向', async () => {
  const { api, data, scan } = fixture()
  const initial = (await scan()).rows[2]
  // 汇总早于项目下架，当前详情已不再可收录。
  data[published + '/current'].projects = []
  assert.equal((await scan()).rows[2].indexable, false)
  await assert.rejects(loadAuditSource(api, initial, signal()), /变更/)
  data[published + '/current'] = undefined
  assert.equal((await scan()).rows[2].indexable, null)
  data[published] = []
  data[pages][0].content = '<script>skip</script>'
  data[pages].push({ ...page, id: 2, slug: 'about', meta_title: '首页' })
  Object.assign(data[projects][0], { overview_text: '', tagline: '', processing_period: '', investment_amount: '', target_crowd: '' })
  const { rows } = await scan()
  assert.ok(rows[1].issues.includes('全站回退') && !rows[1].issues.includes('描述重复'))
  assert.equal(rows[1].description, '默认描述')
  for (const i of [2, 3]) {
    assert.equal(rows[i].indexable, false)
    assert.deepEqual(rows[i].issues, ['不收录'])
    await assert.rejects(loadAuditSource(api, rows[i], signal()), /不适用/)
  }
  assert.deepEqual(rows[4].issues, ['描述缺失'])
  await assert.rejects(loadAuditSource(api, initial, signal()), /变更/)
  data[published] = [{ id: 1, slug: 'other', project_count: 1 }]
  assert.equal((await scan()).rows[3].indexable, null)
  data[published] = null
  assert.deepEqual((await scan()).rows[3].issues, ['待核实'])
  await assert.rejects(loadAuditSource(api, initial, signal()), /无法核实/)
  const failed = async (path, opts) => {
    if (path === published) throw new Error('gateway')
    return api(path, opts)
  }
  assert.equal((await scanSeoAudit(failed, all, signal(), () => {})).rows[3].indexable, null)
  const denied = async (path, opts) => {
    if (path === published) throw Object.assign(new Error('无权限'), { status: 403 })
    return api(path, opts)
  }
  await assert.rejects(scanSeoAudit(denied, all, signal(), () => {}), /无权限/)
  data[site] = { site_name: '', seo_title: '', seo_description: '' }
  assert.deepEqual((await scan(permit('settings:read'))).rows[0].issues, ['标题缺失', '描述缺失'])
})

test('拒绝过期、重复、越权、下架、分页不完整和取消结果', async () => {
  const { api, data, scan } = fixture()
  const [row] = (await scan(permit('pages:read'))).rows
  for (const change of [{ status: 'draft' }, { updated_at: 'updated' }, { base_revision: 'other' }, { base_revision: '' },
    { page_type: 'news' }, { slug: 'another' }, { content: null }, { meta_title: '新标题' }]) {
    data[pages] = [{ ...page, ...change }]
    await assert.rejects(loadAuditSource(api, row, signal()), /变更/)
  }
  data[pages] = [page, page]
  await assert.rejects(scan(), /变更/)
  data[pages] = [page]
  const partial = async (path, opts) => path === pages ? { items: [], total: 1 } : api(path, opts)
  await assert.rejects(scanSeoAudit(partial, all, signal(), () => {}), /变更/)
  const ctl = new AbortController()
  await assert.rejects(scan(all, ctl.signal, () => ctl.abort()), { name: 'AbortError' })
  await assert.rejects(loadAuditSource(api, row, ctl.signal), { name: 'AbortError' })
  let allowed = true
  await assert.rejects(scan(() => allowed, signal(), () => { allowed = false }), /权限已变化/)
})

test('扫描期间总量变更、跨页重复、失败或取消时不返回部分诊断', async () => {
  const { api, data, scan } = fixture()
  data[pages] = Array.from({ length: 21 }, (_, i) => ({ ...page, id: i + 1, slug: String(i) }))
  const read = permit('pages:read')
  const progress = n => {
    if (n === 20) data[pages].push({ ...page, id: 22, slug: 'last' })
  }
  await assert.rejects(scan(read, signal(), progress), /变更/)
  data[pages][20] = data[pages][0]
  await assert.rejects(scan(read), /变更/)
  const unusable = async (path, opts) => {
    if (opts.query?.page === 2) throw new Error('无法加载第二页')
    return api(path, opts)
  }
  await assert.rejects(scanSeoAudit(unusable, read, signal(), () => {}), /无法加载第二页/)
  const ctl = new AbortController()
  const stop = async (path, opts) => {
    const value = await api(path, opts)
    if (path === published) ctl.abort()
    return value
  }
  await assert.rejects(scanSeoAudit(stop, permit('projects:read'), ctl.signal, () => {}), { name: 'AbortError' })
})
