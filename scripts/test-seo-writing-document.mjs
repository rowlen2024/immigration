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
        import { captureWritingDocument } from './utils/seo-writing-document'
        window.setup = html => {
          window.editor?.destroy()
          const editor = window.editor = new Editor({
            element: document.createElement('div'), content: html,
            extensions: [Document, Text, Paragraph, Heading, Link, Bold, TextStyle, Color, Blockquote, HardBreak, Image,
              Youtube, BulletList, ListItem, Table, TableCell, TableRow, TableHeader],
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
