#!/usr/bin/env node
// node --test scripts/test-seo-writing-document.mjs。离线运行真实 Tiptap / ProseMirror，不启动 Nuxt 或后端。
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

const require = createRequire(new URL('../frontend/package.json', import.meta.url))
const { chromium } = require('playwright-core')
const { buildSync } = require('esbuild')
let browser, page

before(async () => {
  const bundle = buildSync({
    stdin: {
      resolveDir: fileURLToPath(new URL('../frontend/', import.meta.url)),
      contents: `
        import { Editor } from '@tiptap/core'
        import { Document } from '@tiptap/extension-document'
        import { Text } from '@tiptap/extension-text'
        import { Paragraph } from '@tiptap/extension-paragraph'
        import { Heading } from '@tiptap/extension-heading'
        import { Link } from '@tiptap/extension-link'
        import { Bold } from '@tiptap/extension-bold'
        import { TextStyle, Color } from '@tiptap/extension-text-style'
        import { Blockquote } from '@tiptap/extension-blockquote'
        import { HardBreak } from '@tiptap/extension-hard-break'
        import { Image } from '@tiptap/extension-image'
        import { Youtube } from '@tiptap/extension-youtube'
        import { BulletList } from '@tiptap/extension-bullet-list'
        import { ListItem } from '@tiptap/extension-list-item'
        import { Table, TableCell, TableRow, TableHeader } from '@tiptap/extension-table'
        import { UndoRedo } from '@tiptap/extensions'
        import { captureWritingDocument } from './utils/seo-writing-document'
        import { sensitive, unmaskedContact, redact } from './utils/seo-input'
        window.safety = { sensitive, unmaskedContact, redact }
        window.setup = html => {
          window.editor?.destroy()
          const editor = window.editor = new Editor({
            element: document.createElement('div'), content: html,
            extensions: [Document, Text, Paragraph, Heading, Link, Bold, TextStyle, Color, Blockquote, HardBreak, Image,
              Youtube, BulletList, ListItem, Table, TableCell, TableRow, TableHeader, UndoRedo],
          })
          const capture = (raw = editor.getHTML()) => captureWritingDocument(editor, raw)
          const snapshot = capture()
          const review = (edits = []) => snapshot.batches.map(({ blocks }, i) => ({
            covered: blocks.map(b => b.id), edits: edits[i] || [],
          }))
          return { editor, capture, snapshot, review, blocks: snapshot.batches.flatMap(b => b.blocks) }
        }
      `,
    },
    bundle: true, write: false, format: 'iife', platform: 'browser',
  })
  browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
  page = await browser.newPage()
  await page.route('**/*', route => route.abort())
  await page.addScriptTag({ content: bundle.outputFiles[0].text })
})
after(async () => { await browser?.close() })

test('整稿按块修改并合并相邻段落，保持富文本与嵌入结构，单次撤销完整恢复', async () => {
  const data = await page.evaluate(() => {
    const { editor, snapshot, review, blocks } = setup(
      '<h2>行前材料</h2><p>第一句。</p><p>第二句。</p><p><strong>同文</strong></p>' +
      '<img src="/secret-image.png" alt="不可外发的图片属性"><p>同文</p>' +
      '<p><a href="https://example.test/private">阅读附件</a></p><p>混排<strong>加粗</strong></p>' +
      '<p>Q：需要什么？</p><p>A：请查看清单。</p><blockquote><p>引文</p></blockquote>' +
      '<table><tr><th>计划</th><th>事项</th></tr><tr><td>甲</td><td>条件</td></tr></table>' +
      '<div data-youtube-video><iframe src="https://www.youtube.com/embed/abcdefghijk"></iframe></div>' +
      '<ul><li><p>项目</p></li></ul><p>首行<br>末行</p>')
    const original = editor.getJSON()
    const id = i => blocks[i].id
    const edits = [
      { ids: [id(0)], after: ['准备材料'] },
      { ids: [id(1), id(2)], after: ['合并段落。'] },
      { ids: [id(3)], after: ['保留粗体'] },
      { ids: [id(4)], after: ['拆分一。', '拆分二。'] },
      { ids: [blocks.at(-2).id], after: ['清单项目'] },
    ]
    const before = editor.getHTML()
    let count = 0
    editor.on('transaction', ({ transaction }) => { if (transaction.docChanged) count++ })
    const applied = snapshot.apply(review([edits]))
    const after = editor.getJSON()
    const expected = structuredClone(original)
    expected.content[0].content[0].text = '准备材料'
    expected.content[1].content[0].text = '合并段落。'
    expected.content.splice(2, 1)
    expected.content[2].content[0].text = '保留粗体'
    expected.content.splice(4, 1, ...['拆分一。', '拆分二。'].map(text => ({
      type: 'paragraph', content: [{ type: 'text', text }],
    })))
    expected.content.at(-2).content[0].content[0].content[0].text = '清单项目'
    const once = applied?.undo()
    return {
      count, after, expected, once, twice: applied?.undo(), restored: editor.getHTML() === before,
      sample: original.content.map(c => c.type), coverage: snapshot.coverage, serialized: JSON.stringify(snapshot),
    }
  })
  assert.ok(data.sample.includes('youtube') && data.sample.includes('image') && data.sample.includes('table'))
  assert.equal(data.coverage.complete, true)
  assert.ok(data.coverage.readOnly >= 8)
  assert.equal(data.coverage.preservedMedia, 2)
  assert.deepEqual(data.after, data.expected)
  assert.equal(data.count, 2)
  assert.ok(data.once && data.restored && !data.twice)
  assert.doesNotMatch(data.serialized, /secret-image|不可外发|example\.test|iframe|youtube|attrs|marks|<p>|nodeSize/)
})

test('重复、重叠、乱序、越过只读节点、不完整覆盖和非法输出均不写入', async () => {
  const data = await page.evaluate(() => {
    const { editor, snapshot, review, blocks, capture } = setup(
      '<p>甲</p><p>乙</p><p>丙</p><img src="/x.png"><p>丁</p><p><a href="/a">链接</a></p>' +
      '<p>问：证明？</p><p>答：原文。</p><p>混合<strong>样式</strong></p><p>带<br>换行</p>' +
      '<p></p><p>末尾</p><p></p><p>末尾二</p><h1>历史标题</h1>')
    const doc = editor.view.state.doc
    const change = (indices, after = ['改稿']) => ({ ids: indices.map(i => blocks[i].id), after })
    const good = change([0])
    const attempts = [
      [], null, [{}], review([[good, good]]), review([[good, change([0, 1])]]),
      review([[change([0, 2])]]), review([[change([2, 3])]]), review([[change([1, 0])]]),
      review([[change([9, 10])]]), review([[{ ids: ['B999'], after: ['其他'] }]]),
      ...[4, 5, 6, 7, 8, 11].map(i => review([[good, change([i])]])),
      ...['', ' ', '<i>代码</i>', 'x\ny', '13812345678', 'https://example.test', '太'.repeat(4001)]
        .map(text => review([[good, change([2], [text])]])),
      review([[change([1], [])]]), review([[null]]),
    ]
    const missing = review([[good]])
    missing[0].covered.pop()
    const duplicate = review([[good]])
    duplicate[0].covered[1] = duplicate[0].covered[0]
    const wrong = review([[good]])
    wrong[0].covered.reverse()
    attempts.push(missing, duplicate, wrong)
    const accepted = attempts.flatMap((candidate, i) => snapshot.apply(candidate) ? [i] : [])
    const stale = !!capture().apply(review([[good]]))
    return { accepted, stale, untouched: doc === editor.view.state.doc }
  })
  assert.deepEqual(data, { accepted: [], stale: false, untouched: true })
})

test('按完整句和章节分批，重复上下文不计入审校覆盖，整批回写使用全局位置', async () => {
  const data = await page.evaluate(() => {
    const a = '起'.repeat(2300) + '。'
    const b = '后'.repeat(2100) + '。'
    const { editor, snapshot, review, blocks } = setup('<h2>核对流程</h2><p>' + a + b + '</p>' + '<p>同文</p>'.repeat(50))
    const original = editor.getHTML()
    const partial = review([[{ ids: [blocks[1].id], after: ['短句。'] }]])
    partial.pop()
    const rejected = !snapshot.apply(partial) && editor.getHTML() === original
    const edits = review()
    const last = edits.at(-1)
    edits[0].edits = [{ ids: [blocks[1].id], after: ['新句。'] }]
    last.edits = [{ ids: [last.covered.at(-1)], after: ['结尾。'] }]
    const applied = snapshot.apply(edits)
    const newContent = editor.getText()
    return {
      count: snapshot.batches.length, unique: new Set(blocks.map(b => b.id)).size,
      coverage: snapshot.coverage, rejected,
      context: snapshot.batches.slice(1).every(t => t.context[0].readOnly && t.context[0].text === '核对流程'),
      limits: snapshot.batches.every(t => {
        const parts = [...t.context, ...t.blocks]
        return parts.length <= 24 && [...parts.map(b => b.text).join('\n')].length <= 4000
      }),
      updated: newContent.includes('新句。' + b) && newContent.endsWith('结尾。'),
      undo: applied?.undo() && editor.getHTML() === original,
    }
  })
  assert.ok(data.count >= 4 && data.limits && data.context)
  assert.equal(data.unique, 53)
  assert.equal(data.coverage.included, data.unique)
  assert.ok(data.coverage.complete && data.updated && data.rejected && data.undo)
})

test('旧稿普通段落和加粗段落的段首半角空格不影响修订，其他结构和文字仍严格比对', async () => {
  const result = await page.evaluate(() => {
    const raw = '<p> 申请条件</p><img src="/old.jpg"><p><strong> 办理流程</strong></p><p> <strong>申请材料</strong></p>'
    const { editor, capture } = setup(raw)
    const before = editor.getHTML()
    const snapshot = capture(raw)
    const blocks = snapshot.batches.flatMap(batch => batch.blocks)
    const untouched = before === editor.getHTML()
    const rejected = [
      raw.replace('申请条件', '申请 条件'),
      raw.replace(' 申请', '&nbsp;申请'),
      raw.replace(' 申请', '　申请'),
      raw.replace(' 办理流程', ' 办理流程 '),
      raw.replace('<strong>', '<strong hidden>'),
      raw.replace('<p>', '<p style="white-space:pre">'),
      raw.replace('/old.jpg', '/other.jpg'),
      raw.replace('申请条件', '<a href="/new">申请条件</a>'),
    ].every(html => !capture(html).coverage.complete)
    const applied = blocks.length === 3 && snapshot.apply([{
      covered: blocks.map(block => block.id), edits: [{ ids: [blocks[1].id], after: ['新流程'] }],
    }])
    const preserved = editor.getHTML().includes('<strong>新流程</strong>') && editor.getHTML().includes('/old.jpg')
    return { complete: snapshot.coverage.complete, untouched, rejected, preserved,
      restored: !!applied && applied.undo() && editor.getHTML() === before }
  })
  assert.deepEqual(result, { complete: true, untouched: true, rejected: true, preserved: true, restored: true })
})

test('彩色段落和图片旁的空白占位行保留原样，文字、颜色或可见性变化仍拦截', async () => {
  const result = await page.evaluate(() => {
    const color = 'color: rgb(29, 33, 41)'
    const space = '<p><span>&nbsp;</span></p>'
    const raw = '<p><span style="' + color + '"><strong>条件</strong></span></p>' +
      '<img src="/one.jpg" alt="" width="1620" height="1080">' +
      '<p><span style="' + color + '">&nbsp;</span></p>' +
      '<p><strong>标题</strong><span style="' + color + '">正文</span></p>' + space
    const { editor, capture } = setup(raw)
    const before = editor.getHTML()
    const snapshot = capture(raw)
    const blocks = snapshot.batches.flatMap(batch => batch.blocks)
    const rejected = [
      raw.replace('29, 33', '31, 33'),
      raw.replace(color, color + '; display: none'),
      raw.replace(color, color + '; font-size: 9px'),
      raw.replace('<span>', '<span class="legacy">'),
      raw.replace('<span>', '<span hidden>'),
      raw.replace(space, '<p></p>'),
      raw.replace(space, '<p><span>新增文字</span></p>'),
      raw.replace('1620', '1600'),
    ].every(html => !capture(html).coverage.complete)
    const applied = blocks.length === 2 && snapshot.apply([{
      covered: blocks.map(block => block.id), edits: [{ ids: [blocks[0].id], after: ['新条件'] }],
    }])
    return { coverage: snapshot.coverage, rejected, blocks: blocks.map(b => b.text),
      preserved: editor.getHTML() === before.replace('条件', '新条件'),
      restored: !!applied && applied.undo() && editor.getHTML() === before }
  })
  assert.deepEqual(result.coverage.reasons, [])
  assert.equal(result.coverage.preservedMedia, 1)
  assert.equal(result.coverage.readOnly, 1)
  assert.deepEqual(result.blocks, ['条件', '标题正文'])
  assert.ok(result.coverage.complete && result.rejected && result.preserved && result.restored)
})

test('编辑器回读后 25 块全覆盖时，空白文字不阻断提交，其他未识别节点仍拦截', async () => {
  const data = await page.evaluate(() => {
    // 直接使用编辑器序列化后的 HTML，隔离结构比对和未识别节点两种检查。
    const { snapshot } = setup('<p>标题<strong>正文</strong></p>'.repeat(14) +
      '<p><span style="color: rgb(29, 33, 41)">&nbsp;</span></p><img src="/first.jpg">' +
      '<p>普通段落</p>'.repeat(11) + '<img src="/last.jpg"><p>&nbsp;</p><p><span>&nbsp;</span></p>')
    const coverage = snapshot.coverage
    const unknown = setup('<p>正文</p><p>&nbsp;<br>&nbsp;</p>').snapshot.coverage
    return { coverage, batches: snapshot.batches.map(batch => batch.blocks.length), unknown }
  })
  assert.deepEqual(data.coverage, {
    total: 25, included: 25, readOnly: 14, preservedMedia: 2, omitted: [], reasons: [], complete: true,
  })
  assert.deepEqual(data.batches, [24, 1])
  assert.equal(data.unknown.complete, false)
  assert.ok(data.unknown.reasons.some(reason => reason.includes('未识别')))
})

test('超长单句、隐藏文字、联系方式与不兼容的旧结构不可作为完整稿', async () => {
  const result = await page.evaluate(() => {
    return [
      '<p>正常</p><p>' + '长'.repeat(4001) + '</p>',
      '<p>正常</p><p hidden>不可见信息</p>',
      '<p>正常</p><p>13812</p><p>345678</p>',
      '<p>正常</p><p class="legacy">原样式</p>',
      '<p>正常</p><p>客户编号：私密信息</p>',
    ].map(raw => {
      const { editor, capture } = setup(raw)
      const snapshot = capture(raw)
      const doc = editor.view.state.doc
      const candidate = snapshot.batches.map(({ blocks }) => ({
        covered: blocks.map(b => b.id), edits: [{ ids: [blocks[0].id], after: ['修改'] }],
      }))
      const applied = snapshot.apply(candidate)
      return { complete: snapshot.coverage.complete, reason: !!snapshot.coverage.reasons.length,
        batches: JSON.stringify(snapshot.batches), untouched: !applied && editor.view.state.doc === doc }
    })
  })
  for (const item of result) {
    assert.ok(!item.complete && item.reason && item.untouched)
    assert.doesNotMatch(item.batches, /不可见信息|13812|345678|私密信息/)
  }
})

test('无属性文字容器、空文本和未定宽表格只在比较副本对齐，真实布局和可见性差异仍阻断', async () => {
  const result = await page.evaluate(() => {
    const link = setup('<p><a href="/guide">指南</a></p>').editor.getHTML()
    return [2, 4, 6, 12].map(columns => {
      const raw = '<p> </p><p><span>说明</span> <span>示例</span></p><p><span><strong>要求</strong></span></p>' +
        '<img src="/report.png" alt="图" width="520" height="190">' + link +
        '<table><tbody><tr>' + '<th><p><span>栏目</span></p></th>'.repeat(columns) + '</tr>' +
        '<tr>' + '<td style="text-align: right"><p>数据</p></td>'.repeat(columns) + '</tr></tbody></table>'
      const { editor, capture } = setup(raw)
      const before = editor.getHTML()
      const source = capture(raw)
      const valid = source.coverage.complete && source.coverage.preservedMedia === 1
        && source.coverage.layoutNotes?.[0].includes(columns * 25 + 'px')
        && !capture().coverage.layoutNotes && editor.getHTML() === before
      const variants = [
        raw.replace('>示例', '>新示例'), raw.replace('> <span>', '><span>'),
        raw.replace('<span>', '<span hidden>'), raw.replace('<span>', '<span class="tag">'),
        raw.replace('<span>', '<span style="visibility: hidden">'),
        raw.replace('/guide', '/other'), raw.replace('/report.png', '/other.png'), raw.replace('520', '530'),
        raw.replace('<table>', '<table width="620">'), raw.replace('right', 'center'),
        raw.replace('<th>', '<th colspan="2">'), raw.replace('<td ', '<td rowspan="2" '),
        raw.replace('<th>', '<th colwidth="180">'), raw.replace('<th>', '<td>').replace('</th>', '</td>'),
        before.replace('min-width: 25px', 'min-width: 35px'),
      ]
      const accepted = variants.flatMap((v, i) => {
        const sample = capture(v)
        return sample.coverage.complete || sample.batches.length || sample.headerFixes.length ? [i] : []
      })
      const blocks = source.batches.flatMap(b => b.blocks)
      const change = blocks.length && source.apply([{
        covered: blocks.map(b => b.id), edits: [{ ids: [blocks[1].id], after: ['申请要求'] }],
      }])
      const preserved = editor.getHTML() === before.replace('要求', '申请要求')
      return { columns, valid, accepted, preserved, restored: !!change && change.undo() && editor.getHTML() === before }
    })
  })
  for (const row of result) assert.deepEqual(row, {
    columns: row.columns, valid: true, accepted: [], preserved: true, restored: true,
  })
})

test('旧稿可折叠块间缩进和标题内无属性包裹，保留标题文字、行内间距和独立表头分区边界', async () => {
  const result = await page.evaluate(() => {
    const raw = '<h2><span><strong>步骤</strong></span></h2>\n  <p>办 理</p>\n<img src="/a.png">' +
      '<img src="/b.png">\n\t<h3><span>材料</span></h3>'
    const { capture } = setup(raw)
    const valid = capture(raw).coverage.complete
    const blocked = [
      raw.replace('步', '走'), raw.replace('<span>', '<span aria-hidden="true">'),
      raw.replace('办 理', '办理'), raw.replace('\n  ', '&nbsp;'), raw.replace('><img', '> <img'),
    ].every(v => !capture(v).coverage.complete)
    const header = '<table><thead><tr><th><p>类别</p></th><th><p>材料</p></th></tr></thead>' +
      '<tbody><tr><td><p>一</p></td><td><p>材料甲</p></td></tr></tbody></table>'
    const table = setup(header).capture(header)
    return { valid, blocked, section: !table.coverage.complete && table.coverage.reasons.some(x => x.includes('独立表头')) }
  })
  assert.deepEqual(result, { valid: true, blocked: true, section: true })
})

test('仅可显式转换无歧义的普通首行，保留其他表格、样式及媒体，继续拦截联系方式，支持撤销', async () => {
  const result = await page.evaluate(() => {
    const row = '<tr><td><p>甲</p></td><td><p>乙</p></td></tr>'
    const head = '<tr><td><p><strong>计划</strong></p></td><td style="text-align: right"><p>条件</p></td></tr>'
    const table = '<table>' + head + row + '</table>'
    const valid = '<table>' + row.replaceAll('td', 'th') + row + '</table>'
    const html = valid + '<img src="/one.png">' + table + '<p>13812345678</p>'
    const { editor, capture } = setup(html)
    const before = editor.getHTML()
    const sample = capture(html)
    const fix = sample.headerFixes[0]
    const identified = !sample.coverage.complete && sample.coverage.reasons.some(t => t.includes('第 2 张表首行'))
      && sample.coverage.reasons.some(t => t.includes('联系方式')) && fix?.preview === '计划 / 条件'
    let n = 0
    const expected = before.replace(/<tr>.*?<\/tr>/g, s => ++n === 3 ? s.replace(/<(\/?)td/g, '<$1th') : s)
    const changed = fix?.apply() && !fix.apply() && editor.getHTML() === expected
    const revised = capture()
    const blocked = !revised.coverage.complete && !revised.headerFixes.length && !revised.batches.length
    const restored = editor.commands.undo() && editor.getHTML() === before
    const plain = setup(table)
    const ready = plain.capture(table).headerFixes[0].apply() && plain.capture().coverage.complete
    const newer = setup(table)
    const staleFix = newer.capture(table).headerFixes[0]
    newer.editor.commands.insertContent('其他修改')
    const stale = !staleFix.apply()
    const rejected = [
      table.replace('<td>', '<td hidden>'),
      table.replace('计划', '13812345678'), table.replace('条件', ''), table.replace('<td>', '<td class="old">'),
      table.replace('<td>', '<th>').replace('</td>', '</th>'),
      valid.replace('甲</p></td>', '甲</p></th>').replace('<td>', '<th>'),
      table.replace(row, '<tr><td colspan="2"><p>合并</p></td></tr>'),
    ].every(raw => {
      const candidate = setup(raw).capture(raw)
      return !candidate.coverage.complete && !candidate.headerFixes.length
    })
    return { identified, changed, blocked, restored, ready, stale, rejected }
  })
  assert.deepEqual(result, {
    identified: true, changed: true, blocked: true, restored: true, ready: true, stale: true, rejected: true,
  })
})

test('生成期间手改拒绝应用，采用后手改拒绝撤销', async () => {
  const state = await page.evaluate(() => {
    const { editor, snapshot, review, blocks } = setup('<p>源稿</p>')
    const candidate = review([[{ ids: [blocks[0].id], after: ['候选'] }]])
    editor.commands.insertContent('手改')
    const stale = !snapshot.current() && !snapshot.apply(candidate)
    const draft = setup('<p>源稿</p>')
    const applied = draft.snapshot.apply(draft.review([[{ ids: [draft.blocks[0].id], after: ['候选'] }]]))
    draft.editor.commands.insertContent('新输入')
    const beforeUndo = draft.editor.getHTML()
    return { stale, handEdited: beforeUndo.includes('新输入'), rejected: applied?.undo() === false, preserved: draft.editor.getHTML() === beforeUndo }
  })
  assert.ok(state.stale && state.handEdited && state.rejected && state.preserved)
})

test('跨批表格保留同一表头，合并单元格标记未覆盖，FAQ 小节整体只读', async () => {
  const result = await page.evaluate(() => {
    const head = '<tr><th>方案</th><th>条件</th></tr>'
    const { snapshot, blocks } = setup('<h2>计划</h2><table>' + head + '<tr><td>甲</td><td>乙</td></tr>'.repeat(30)
      + '</table><h2>常见问题</h2><h3>如何准备？</h3><p>查阅材料。</p><h2>下一步</h2><p>安排咨询。</p>')
    const table = blocks.filter(b => b.kind === 'table_row')
    const merged = setup('<p>开头。</p><table>' + head + '<tr><td colspan="2">合并条件</td></tr></table>')
    const edit = merged.review([[{ ids: [merged.blocks[0].id], after: ['替换开头。'] }]])
    return {
      complete: snapshot.coverage.complete, batches: snapshot.batches.length,
      header: table.length === 31 && table.every(r => r.readOnly && r.tableHeader === table[0].id)
        && snapshot.batches[1].context.some(r => r.id === table[0].id),
      faq: blocks.slice(-5).map(b => b.readOnly),
      protected: !merged.snapshot.coverage.complete && !merged.snapshot.apply(edit),
    }
  })
  assert.deepEqual(result, { complete: true, batches: 2, header: true, faq: [true, true, true, false, false], protected: true })
})

test('十位电话、表格跨列和跨批风险阻断，带出处的公开文号和区间原样保留', async () => {
  const result = await page.evaluate(() => {
    const { sensitive, unmaskedContact, redact } = window.safety
    const safe = 'ABC政策警示AB-2024-17。某地管理局公告R-2023-109。'
    const date = 'XYZ于2024年2月29日公布的XY-2024-05中指出，应核实学位总数。'
    const amount = '学位约 12500–13500 个。'
    const texts = [safe, date, amount]
    const doc = setup(texts.map(text => '<p>' + text + '</p>').join(''))
    const retained = doc.snapshot.coverage.complete && doc.blocks.every((block, i) => block.text === texts[i])
    const phones = ['555-012-3456', '（５５５）０１２－３４５６', '555 / 012 / 3456', '555.012.3456', '555‑012\n3456']
    const privateCases = ['AB-2024-17', 'ABC AB-2024-17', 'ABC政策警示AB202417', '证件号 ABC公告AB-2024-17',
      'XYZ于2024年2月30日公布的XY-2024-05中明确', 'XYZ于2023年1月1日发布的XY-2024-01中明确']
    const split = setup('<p>段落</p>'.repeat(23) + '<p>555-012</p><p>3456</p>')
    return {
      retained, masked: redact('咨询 555-012-3456') === '咨询',
      stopped: phones.every(unmaskedContact) && privateCases.every(sensitive)
        && !split.snapshot.coverage.complete && !setup('<p>咨询 555-012-3456</p>').snapshot.coverage.complete,
    }
  })
  assert.deepEqual(result, { retained: true, masked: true, stopped: true })
})
