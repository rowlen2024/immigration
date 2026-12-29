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
        import { insertWritingDocument } from './utils/seo-writing-document'
        import { prepareSeoInput, sensitive, unmaskedContact, redact } from './utils/seo-input'
        window.safety = { sensitive, unmaskedContact, redact }
        // 直接调用工作台、编辑器与技能试跑共用的材料入口。
        window.seo = (content, kind = 'page') => prepareSeoInput({
          kind,
          subject: '申请指引',
          title: '申请材料',
          description: '了解申请材料',
          content,
        })
        // 使用真实编辑器验证空白页创作与撤销。
        window.setup = html => {
          window.editor?.destroy()
          const editor = window.editor = new Editor({
            element: document.createElement('div'), content: html,
            extensions: [Document, Text, Paragraph, Heading, Link, Bold, TextStyle, Color, Blockquote, HardBreak, Image,
              Youtube, BulletList, ListItem, Table, TableCell, TableRow, TableHeader, UndoRedo],
          })
          return { editor, insert: insertWritingDocument }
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

test('长段、重复段、文末限制和营销原话均以原文顺序发送，类目简介同样不截断', async () => {
  const lines = ['正文'.repeat(2400), '适用人群', '立即咨询。', '立即咨询。', '本次只延长登记期限，申请期限不变。']
  const result = await page.evaluate(lines => {
    const html = lines.map(line => '<p>' + line + '</p>').join('')
    return [seo(html), seo(lines.join('\n'), 'category')]
  }, lines)
  for (const item of result) {
    assert.equal(item.error, '')
    assert.equal(item.payload.body, lines.join('\n'))
    assert.equal(Object.hasOwn(item.payload, 'excerpt'), false)
    assert.deepEqual(Object.keys(item).sort(), ['error', 'payload'])
  }
})

test('完整发送可见标题、列表与表格，保留行列和换行，排除隐藏信息、脚本与媒体属性', async () => {
  const row = await page.evaluate(() => seo(
    '<h2>行前准备</h2><p>第一句<br>第二句</p><p hidden>隐藏内容</p><p style="display:none">隐藏段</p>' +
    '<img src="/private.jpg" alt="图片说明"><script>隐藏脚本</script><iframe src="/private">隐藏内容</iframe>' +
    '<ul><li>项目甲</li><li><p>项目乙</p></li></ul><a href="https://example.test">见附录</a>' +
    '<table><caption>收费说明</caption><tr><th>项目</th><th>费用</th></tr>' +
    '<tr><td><p>甲</p></td><td>50 元</td></tr><tr><td colspan="2">仅限本期</td></tr></table>' +
    '<footer>详情请咨询 13812345678。</footer>'))
  assert.equal(row.error, '')
  assert.equal(row.payload.body, [
    '行前准备', '第一句', '第二句', '项目甲', '项目乙', '见附录',
    '收费说明', '项目 / 费用', '甲 / 50 元', '仅限本期', '详情请咨询 。',
  ].join('\n'))
})

test('新稿只能写入空白文档，手动编辑后不能撤销覆盖新内容', async () => {
  const result = await page.evaluate(() => {
    const blocks = [
      {
        id: 'B1',
        kind: 'heading',
        text: '行前准备',
      },
      {
        id: 'B2',
        kind: 'paragraph',
        text: '先核对文件。',
      },
      {
        id: 'B3',
        kind: 'list_item',
        text: '备好原件。',
      },
    ]
    const { editor, insert } = setup('')
    const before = editor.getHTML()
    const unsafe = insert(editor, '<iframe src="/private"></iframe>', blocks)
    const first = insert(editor, before, blocks)
    const filled = editor.getHTML()
    const second = insert(editor, filled, blocks)
    const restored = first.undo() && editor.getHTML() === before
    const third = insert(editor, before, blocks)
    editor.commands.insertContent('人工说明')
    const edited = editor.getHTML()
    return {
      filled,
      restored,
      protected: !unsafe && !second && !third.undo() && editor.getHTML() === edited,
    }
  })
  assert.equal(result.filled, '<h2>行前准备</h2><p>先核对文件。</p><ul><li><p>备好原件。</p></li></ul>')
  assert.ok(result.restored)
  assert.ok(result.protected)
})

test('十位电话、表格跨列和跨段风险阻断，带出处的公开文号和区间原样保留', async () => {
  const result = await page.evaluate(() => {
    const { sensitive, unmaskedContact, redact } = window.safety
    const safe = 'ABC政策警示AB-2024-17。某地管理局公告R-2023-109。'
    const date = 'XYZ于2024年2月29日公布的XY-2024-05中指出，应核实学位总数。'
    const amount = '学位约 12500–13500 个。'
    const texts = [safe, date, amount]
    const doc = seo(texts.map(text => '<p>' + text + '</p>').join(''))
    const retained = !doc.error && doc.payload.body === texts.join('\n')
    const phones = ['555-012-3456', '（５５５）０１２－３４５６', '555 / 012 / 3456', '555.012.3456', '555‑012\n3456']
    const privateCases = ['AB-2024-17', 'ABC AB-2024-17', 'ABC政策警示AB202417', '证件号 ABC公告AB-2024-17',
      'XYZ于2024年2月30日公布的XY-2024-05中明确', 'XYZ于2023年1月1日发布的XY-2024-01中明确']
    const split = seo('<p>段落</p>'.repeat(23) + '<p>555-012</p><p>3456</p>')
    return {
      retained, masked: redact('咨询 555-012-3456') === '咨询',
      stopped: phones.every(unmaskedContact) && privateCases.every(sensitive)
        && !!split.error && !!seo('<p>护照号：AB1234567</p>').error,
    }
  })
  assert.deepEqual(result, { retained: true, masked: true, stopped: true })
})
