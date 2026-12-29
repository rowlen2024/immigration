import test from 'node:test'
import assert from 'node:assert/strict'
import { parseSearchCsv, searchCsvTemplate } from '../frontend/utils/seo-search-data.ts'
import { compareSeoPeriods, parseSeoInquiries, seoWindows } from '../frontend/utils/seo-comparison.ts'

const siteUrl = 'https://demo.example'
const pages = [{ key: 'news:1', subject: '香港签证准备', path: '/a', indexable: true, kind: 'news' },
  { key: 'page:2', subject: '材料准备', path: '/b', indexable: true, kind: 'page' }]
const source = lines => ({
  data: parseSearchCsv(new TextEncoder().encode(searchCsvTemplate + lines.join('\n')).buffer, siteUrl),
  siteUrl, pages, authorized: true,
})
const scope = { platform: 'baidu', key: 'news:1', before: { start: '2024-02-28', end: '2024-02-29' },
  after: { start: '2024-03-01', end: '2024-03-02' } }
const pageRows = ['百度,2024-02-28,/a,10,5,', '百度,2024-02-29,/a,90,5,',
  '百度,2024-03-01,/a,200,30,', '百度,2024-03-02,/a,0,0,']
const logs = source(pageRows)

test('排除采用当日，日期跨月闰年正确，咨询输入只收日期和数量', () => {
  assert.deepEqual(seoWindows('2024-02-29', 2), {
    before: { start: '2024-02-27', end: '2024-02-28' }, after: { start: '2024-03-01', end: '2024-03-02' },
  })
  for (const n of [0, 1.5, 366]) assert.throws(() => seoWindows('2024-02-29', n), /天数/)
  assert.throws(() => seoWindows('2024-02-30', 2), /日期/)
  assert.deepEqual(parseSeoInquiries('2024-02-28,1\n2024-02-29，0'), [
    { date: '2024-02-28', count: 1 }, { date: '2024-02-29', count: 0 },
  ])
  assert.throws(() => parseSeoInquiries('2024-02-28,1,姓名'), /第 1 行/)
})

test('闰日、零曝光、点击加权、同词精确范围和缺失日期', () => {
  assert.throws(() => compareSeoPeriods({ ...logs, authorized: false }, scope), /有权/)
  assert.throws(() => compareSeoPeriods({ ...logs, siteUrl: 'https://other.example' }, scope), /域名/)
  const r = compareSeoPeriods(logs, scope)
  assert.deepEqual([r.before.ctr,r.after.ctr,r.delta.ctr,r.delta.clicks,r.delta.impressions], [10,15,5,20,100])
  assert.equal(r.delta.conversion, null)
  const partial = compareSeoPeriods(source(pageRows.slice(0,-1)), scope)
  assert.equal(partial.delta, null)
  const terms = source([...pageRows.map(s => s+'签证'), '百度,2024-02-28,/a,1000,500,签证办理'])
  assert.throws(() => compareSeoPeriods(terms, scope), /查询词/)
  assert.equal(compareSeoPeriods(terms, { ...scope, query:'签证' }).delta.ctr, 5)
  const zero = compareSeoPeriods(source([...pageRows.slice(0,2),
    '百度,2024-03-01,/a,0,0,',pageRows[3]]), scope)
  assert.equal(zero.delta.ctr, null)
  assert.throws(() => compareSeoPeriods(logs, { ...scope, after:scope.before }), /等长/)
  assert.throws(() => compareSeoPeriods(logs, { ...scope, after:{ ...scope.after,end:'2024-03-03' } }), /等长/)
  assert.throws(() => compareSeoPeriods({ ...logs, pages:[...pages, pages[0]] }, scope), /唯一/)
})

test('只根据授权且同范围的每日咨询量计算变化，部分日期不推算', () => {
  const daily = pageRows.map((s, i) => ({ date:s.split(',')[1], count:[1,0,6,0][i] }))
  const input = { authorized:true, origin:siteUrl, path:'/a', platform:'baidu', daily }
  assert.equal(compareSeoPeriods(logs,scope,input).delta.conversion,10)
  assert.equal(compareSeoPeriods(logs,scope,{ ...input,daily:daily.slice(1) }).delta.conversion,null)
  for (const bad of [{ authorized:false },{ path:'/b' },{ daily:[...daily,daily[0]] },{ daily:[{ ...daily[0],count:8 }] }]) {
    assert.throws(() => compareSeoPeriods(logs,scope,{ ...input,...bad }),/咨询/)
  }
})
