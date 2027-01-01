#!/usr/bin/env node
// node --test scripts/test-seo-audit.mjs。仅加载前端纯函数和内存中的分页样本。
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import test from 'node:test'

const ts = createRequire(new URL('../frontend/package.json', import.meta.url))('typescript')
function loadModule(name) {
  const source = readFileSync(new URL('../frontend/utils/' + name + '.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
  })
  const code = outputText.replace(/from '\.\/(richtext|seo-display|seo-indexing)'/g, (_, dep) => "from '" + loadModule(dep) + "'")
  return 'data:text/javascript;base64,' + Buffer.from(code).toString('base64')
}
const { scanSeoAudit, loadAuditSource, loadAuditSources, loadAuditPaths, loadEditorRecord } = await import(loadModule('seo-audit'))
const { compareCorrections, selectCorrections, officialLink, correctionSummary } = await import(loadModule('ai-corrections'))

/** 建议总数与核查状态独立，后续改稿不覆盖核查结果。 */
test('政策纠错分别展示修改建议与核查状态', () => {
  for (const [status, label] of [['completed', '核查完成'], ['partial', '核查受限']]) {
    for (const count of [0, 4]) {
      const result = correctionSummary({
        status,
        count,
      })
      assert.equal(result.label, label)
      assert.equal(result.suggestions, count ? '4 处修改建议' : status === 'partial' ? '暂无修改建议' : '无需修改')
    }
  }
  for (const status of ['queued', 'running', 'failed', 'cancelled', 'expired']) {
    assert.equal(correctionSummary({
      status,
      count: 0,
    }).suggestions, '')
  }
  const outdated = correctionSummary({
    status: 'partial',
    count: 4,
    stale: true,
  })
  assert.equal(outdated.label, '核查受限')
  assert.equal(outdated.suggestions, '4 处修改建议')
  for (const [handling, saved_count, label] of [
    ['handled', 6, '已处理 · 已采纳 6/6'], ['handled', 0, '已处理 · 已采纳 0/6'],
    ['pending', 0, '待处理 · 6 处修改建议'], ['unknown', 0, '保存情况未知 · 6 处修改建议'],
  ]) {
    const res = correctionSummary({ status: 'partial', stale: true, count: 6, handling, saved_count })
    assert.equal(res.label, '核查受限')
    assert.equal(res.suggestions, label)
  }
  assert.equal(correctionSummary({ status: 'expired', stale: false }).label, '任务已过期')
})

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
  const selected = selectCorrections(report, 'selected').ids
  assert.deepEqual(selected, [2])
  assert.deepEqual(render(compareCorrections(report, true, selected)), [' 𠀀 "改题" ', '📅 三年，十万元。'])
  assert.deepEqual(selectCorrections(report, 'all').ids, [2, 3])
  report.findings[0].decision = 'accepted'
  assert.deepEqual(render(compareCorrections(report, true, [1])), [' 𠀀 "标题" ', '📅 三年，六万元。'])
  assert.equal(compareCorrections({ ...report, after: report.lines }, true, [1]), undefined)
  assert.equal(officialLink(sources[0]), 'https://example.gov/item.pdf#page=4')
})

test('政策纠错可预览并全选超过 60 条的整篇建议', () => {
  const count = 72
  const findings = Array.from({ length: count }, (_, line) => ({
    id: line + 1, line, quote: '七天', fix: '十天', decision: 'pending', sources: [{ url: 'https://example.gov' }],
  }))
  const report = { count, lines: Array(count).fill('需七天。'), after: Array(count).fill('需十天。'), findings }
  const { ids } = selectCorrections(report, 'all')
  assert.deepEqual(ids, findings.map(f => f.id))
  assert.equal(compareCorrections(report, true, ids)?.length, count)
})

test('政策纠错拒绝歧义位置、重叠、证据缺失和变更的优化稿，旧报告保留核查结果', () => {
  const finding = { id: 1, line: 0, quote: '十万', fix: '六万', sources: [{ url: 'https://example.gov' }] }
  const report = { count: 1, lines: ['十万元'], after: ['六万元'], findings: [finding] }
  assert.equal(compareCorrections({ ...report, lines: ['十万十万元'] }), undefined)
  assert.equal(compareCorrections({ ...report, after: ['八万元'] }), undefined)
  assert.equal(compareCorrections({ ...report, findings: [{ ...finding, sources: [] }] }), undefined)
  assert.equal(compareCorrections({ ...report, count: 2, findings: [finding, { ...finding, id: 2, quote: '万元' }] }), undefined)
  const outdated = correctionSummary({
    status: 'completed',
    base_revision: 'A',
    count: 1,
  }, 'B')
  assert.equal(outdated.label, '核查完成')
  assert.equal(outdated.suggestions, '1 处修改建议')
  for (const url of ['javascript:alert(1)', 'https://name@example.gov/', 'https://example.gov:123/']) {
    assert.equal(officialLink({ url }), undefined)
  }
})

/** 站内检查只传筛选参数，以服务端的实际页码和跨来源结果为准。 */
test('工作台自动检查、组合筛选和强制复查不请求后台列表', async () => {
  const signal = new AbortController().signal
  const filters = {
    kind: 'page,news',
    keyword: '标题',
    issues: ['标题重复', '无异常'],
    focusId: 7,
    indexable: 'true',
  }
  const summary = {
    all: 73,
    issues: { 标题重复: 2 },
  }
  const related = [{
    kind: 'category',
    id: 7,
    path: '/projects/category/test',
    title: '标题',
    description: '类目说明',
  }]
  let calls = 0
  const page = await scanSeoAudit(async (url, options) => {
    calls++
    assert.equal(url, '/admin/seo-workbench/check')
    assert.equal(options.method, 'GET')
    assert.equal(options.signal, signal)
    assert.equal(options.body, undefined)
    assert.deepEqual(options.query, {
      page: 3,
      per_page: 20,
      kind: 'page,news',
      q: '标题',
      issues: '标题重复,无异常',
      indexable: 'true',
      focus_id: 7,
      correction: undefined,
      handling: undefined,
      refresh: true,
    })
    return {
      page: 1,
      total: 1,
      summary,
      items: [{
        kind: 'news',
        id: 7,
        title_source: '页面标题',
        description_source: '正文摘要',
        revision: 'v7',
        related,
      }],
    }
  }, signal, 3, filters, true)
  assert.equal(calls, 1)
  assert.equal(page.page, 1)
  assert.equal(page.total, 1)
  assert.deepEqual(page.summary, summary)
  assert.equal(page.rows[0].key, 'news:7')
  assert.deepEqual(page.rows[0].related, related)
  assert.equal(page.rows[0].titleSource, '页面标题')
  assert.equal(page.rows[0].descriptionSource, '正文摘要')
})

/** 搜索表现不把目录或本机文件的其他字段发回后台。 */
test('搜索路径按需读取，回跳仅发送复合标识', async () => {
  const signal = new AbortController().signal
  const paths = await loadAuditPaths(async (url, options) => {
    assert.equal(url, '/admin/seo-workbench/paths')
    assert.equal(options.signal, signal)
    return {
      canonical_base: 'https://example.org',
      items: ['page', 'category'].map(kind => ({
        kind,
        id: 5,
        subject: '只在本地显示',
        path: '/' + kind,
        indexable: true,
      })),
    }
  }, signal)
  assert.deepEqual(paths.rows.map(row => row.key), ['page:5', 'category:5'])
  await scanSeoAudit(async (url, options) => {
    assert.equal(url, '/admin/seo-workbench/check')
    assert.equal(options.method, 'POST')
    assert.deepEqual(options.body, { keys: [
      {
        kind: 'page',
        id: 5,
      },
      {
        kind: 'category',
        id: 5,
      },
    ] })
    return { items: [] }
  }, signal, 1, { issues: [] }, false, paths.rows)
})

/** 校验跨页顺序、相同编号和完整底稿版本的传输。 */
test('二十条预览一次读取，已变化的条目不能回填，编辑器无须页码', async () => {
  const signal = new AbortController().signal
  const rows = Array.from({ length: 20 }, (_, i) => {
    const id = Math.floor(i / 2) + 1
    const kind = i % 2 ? 'category' : 'news'
    return {
      kind,
      id,
      revision: 'rev-' + i,
      key: kind + ':' + id,
      subject: '本地标题',
    }
  })
  let calls = 0
  const drafts = await loadAuditSources(async (url, options) => {
    calls++
    assert.equal(url, '/admin/seo-workbench/drafts')
    assert.equal(options.body.items.length, 20)
    assert.equal(options.signal, signal)
    return options.body.items.slice(0, 19).reverse().map(({ kind, id, revision }) => ({
      kind,
      id,
      base_revision: 'base-' + revision,
      content: kind + id,
    }))
  }, rows, signal)
  assert.equal(calls, 1)
  assert.equal(drafts.get('news:1').pageType, 'news')
  assert.equal(drafts.get('category:1').content, 'category1')
  assert.equal(drafts.has('category:10'), false)
  const ref = {
    kind: 'news',
    id: 1,
    revision: 'rev-0',
    base_revision: 'base-rev-0',
  }
  await assert.rejects(loadAuditSource(async (_, options) => {
    assert.deepEqual(options.body.items, [ref])
    return []
  }, rows[0], signal, ref.base_revision), /记录已变更/)
  await loadEditorRecord(async (url, options) => {
    assert.equal(url, '/admin/seo-workbench/editor')
    assert.deepEqual(options.body, ref)
  }, rows[0], signal, ref.base_revision)
})
