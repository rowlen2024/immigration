import assert from 'node:assert/strict'
import test from 'node:test'
import {
  emptySearchFilters, parseSearchCsv, searchCsvMaxBytes, searchCsvTemplate, searchCtr,
  searchFilterIssue, searchOrigin, summarizeSearch,
} from '../frontend/utils/seo-search-data.ts'

const site = 'https://www.example.com'
const encode = text => new TextEncoder().encode(text).buffer
const parse = text => parseSearchCsv(encode(text), site)
const sample = (row = '') => searchCsvTemplate + row
const page = (path, key = 'news:3', indexable = true) => ({ key, kind: key.split(':')[0], path, subject: '新闻动态', indexable })
const stats = (data, rows = [page('/a')], filters = {}) =>
  summarizeSearch(data, site, rows, { ...emptySearchFilters(), ...filters })

test('中英文表头、BOM、换行、引号及精确站点', () => {
  const data = parse(sample('百度,2024-02-29,/a,100,4,"香港, ""签证"""\r\n谷歌,2024-03-01,/b,0,0,签证\r\n'))
  assert.equal(data.byQuery, true)
  assert.deepEqual(data.platforms, ['baidu','google'])
  assert.equal(data.rows[0].query, '香港, "签证"')
  assert.deepEqual([data.start, data.end, data.days], ['2024-02-29','2024-03-01',2])
  const en = parse('Clicks,Impressions,URL,Date,Platform\n1,102,https://WWW.example.com:443/%E6%96%B0%E9%97%BB/,2024-01-01,Bing')
  assert.equal(en.byQuery, false)
  assert.deepEqual(en.rows[0], { path: '/新闻', clicks: 1, impressions: 102, date: '2024-01-01', platform: 'bing', query: '' })
  assert.deepEqual(stats(en, [page('/新闻')]).keys, ['news:3'])
  assert.throws(() => summarizeSearch(en, 'https://other.example.com', [page('/新闻')], emptySearchFilters()), /重新导入/)
  assert.equal(searchOrigin('http://localhost:8080/'), 'http://localhost:8080')
  for (const invalid of ['', 'example.com', site+'/docs', 'https://user@example.com', 'https://example.com/?a=1', '//example.com']) {
    assert.equal(searchOrigin(invalid), '')
  }
})

test('相似主机、跨站、歧义路径不关联，不在错误中打印敏感参数', () => {
  for (const path of ['//www.example.com/a', '/a//b', 'http://www.example.com/a', '//other.example.com', site+':8443/a',
    site+'.invalid/a', 'https://example.com/a', site+'@other.test/a', 'https://user:pass@www.example.com/a', 'data:text/plain',
    'javascript:void(0)', 'page', '/a?token=private', '/a#b', '/a/%2e%2e/b', '/a/../b', '/%252fsite', '/a/%2f', '/a%5c', '/a\\b', '/a%0C', '/a%zz']) {
    assert.throws(() => parse(sample('google,2024-10-08,'+path+',90,2,')), e => /第 2 行页面/.test(e.message) && !e.message.includes('private'), path)
  }
})

test('整个文件拒绝非法编码、超限、空记录、异常列和损坏的 CSV', () => {
  assert.throws(() => parseSearchCsv(new Uint8Array([0xc3,0x28]).buffer, site), /UTF-8/)
  assert.throws(() => parseSearchCsv(new ArrayBuffer(searchCsvMaxBytes + 1), site), /4 MB/)
  assert.throws(() => parse(sample('a\n'.repeat(50001))), /50,000/)
  for (const text of ['', searchCsvTemplate, '日期,页面,曝光,点击\n2024-10-08,/a,1,1',
    '平台,日期,页面,曝光,点击,clicks\n百度,2024-10-08,/a,1,1,1',
    '平台,日期,页面,曝光,点击,备注\n百度,2024-10-08,/a,1,1,2',
    sample('Google,2024-01-01,/a,1,0'), sample('Google,2024-01-01,/a,1,0,,'),
    sample('Google,2024-01-01,/a,1,0,"abc'), sample('Google,2024-01-01,/a,1,0,ab"c"'),
    sample('Google,2024-01-01,/a,1,0,"abc"d'), sample('Google,2024-01-01,/a,1,0,坏\u0000词')]) {
    assert.throws(() => parse(text))
  }
})

test('日期、平台、整数、合计上限和点击量严格校验', () => {
  for (const date of ['0000-01-01', '2023-02-29', '2024/02/28', '2023-13-47', '9999-01-01', '']) {
    assert.throws(() => parse(sample('google,'+date+',/a,1,0,')), /日期/)
  }
  assert.throws(() => parse(sample('Yandex,2024-01-01,/a,2,1,')), /平台/)
  for (const values of ['1,2','0,1','-1,0','1.1,0',',0','1,','NaN,0','1e3,1','0x10,1','9007199254740992,0']) {
    assert.throws(() => parse(sample('bing,2024-01-01,/a,'+values+',')), /点击|曝光/)
  }
  assert.throws(() => parse(sample('bing,2024-01-01,/a,9007199254740991,1,\nbing,2024-01-02,/a,1,0,')), /合计超出/)
})

test('重复记录和页面、查询词混合维度不能累加', () => {
  const original = 'baidu,2024-01-01,/a,9,1,HK 签证\n'
  assert.throws(() => parse(sample(original+'百度,2024-01-01,'+site+'/a/,10,2,ｈｋ  签证')), /第 3 行与第 2 行统计范围重复/)
  assert.throws(() => parse(sample(original+'百度,2024-01-01,/a,100,7,')), /混用/)
  assert.throws(() => parse(sample('百度,2024-01-01,/a,90,1,\n'+original)), /混用/)
})

test('先按平台、日期、页面和词筛选，再按曝光合计及加权点击率筛选', () => {
  const data = parse(sample([
    '百度,2024-01-01,/a,10,4,香港',
    '百度,2024-01-02,/a,90,1,香港',
    'Google,2024-01-02,/a,900,5,签证',
    'Bing,2024-01-03,/b,0,0,签证',
  ].join('\n')))
  const { pages, totals, keys } = stats(data)
  assert.equal(searchCtr(totals), '1.00%')
  assert.equal(searchCtr(pages[0]), '1.00%')
  assert.equal(searchCtr(pages[0].terms.get('香港')), '5.00%')
  assert.equal(searchCtr(pages[1]), '—')
  assert.deepEqual(keys, ['news:3'])
  assert.equal(stats(data, undefined, { maxCtr: '100' }).pages.length, 1)
  assert.equal(stats(data, undefined, { platform: 'baidu', minImpressions:'100', maxCtr:'5' }).pages.length, 1)
  assert.equal(stats(data, undefined, { query:'香', maxCtr:'4.99' }).pages.length, 0)
  assert.equal(stats(data, undefined, { query:'香', minImpressions:'101' }).pages.length, 0)
  assert.equal(stats(data, undefined, { page:'新闻', start:'2024-01-02', end:'2024-01-02' }).totals.impressions, 990)
  assert.equal(stats(data, undefined, { page:'/b' }).totals.unmatched, 1)
  const tiny = parse(sample('Google,2024-03-01,/a,100000,1,'))
  assert.equal(stats(tiny, undefined, { maxCtr:'0' }).pages.length, 0)
  for (const invalid of [{ maxCtr: '100.01' }, { maxCtr: '1e1' }, { minImpressions: '-1' }, { start:'2024-01-01',end:'2023-12-01' }]) {
    assert.ok(searchFilterIssue({ ...emptySearchFilters(), ...invalid }))
    assert.throws(() => stats(data, undefined, invalid))
  }
})

test('未匹配路径、重名、空类目、未知收录状态、首页和项目仅供查看，切换可见性即重新关联', () => {
  const data = parse(sample(['/a','/b','/c','/d','/e','/f','/g','/h','/'].map(p => 'bing,2024-02-01,'+p+',1,0,').join('\n')))
  const rows = [page('/a','page:1'),page('/b','news:2'),page('/c','category:3'),page('/d','category:4',false),
    page('/e','category:5',null),page('/f','project:6'),page('/g','page:7'),page('/g/','page:8'),page('/','home:0')]
  const result = stats(data, rows)
  assert.deepEqual(result.keys.sort(), ['category:3','news:2','page:1'])
  assert.equal(result.totals.unmatched, 2)
  assert.equal(result.totals.impressions, 9)
  assert.ok(result.pages.filter(p => !p.key).every(p => p.reason))
  assert.equal(stats(data, []).keys.length, 0)
  assert.equal(stats(data, []).pages.some(p => p.subject), false)
})
