import assert from 'node:assert/strict'

// 复用工作台的浏览器和请求模拟，检查筛选、授权撤销和本机隔离。
export async function testSeoComparison(open, articles) {
  for (const width of [1370, 390]) {
    const t = await open(undefined, width, articles)
    const { p, tab, button } = t
    try {
      assert.equal(t.requests.includes('admin/seo-workbench/paths'), false)
      assert.equal(await p.locator('.audit-row').filter({ hasText: '/pages/case-42' }).count(), 0)
      await tab('搜索表现')
      const local = p.getByRole('region', { name: '搜索表现', exact: true }).last()
      const marker = '本地查询词不允许外发'
      const leaks = []
      p.on('request', r => {
        if ([marker, '2024-01-04,6'].some(value => decodeURI(r.url()).includes(value) || (r.postData() || '').includes(value))) leaks.push(r.method())
      })
      const calls = t.calls.length
      const header = '平台,日期,页面,曝光,点击,查询词'
      const lines = ['01,10,5', '02,90,5', '03,400,300', '04,200,30', '05,0,0'].map(row => {
        const [d, impressions, clicks] = row.split(',')
        return `Google,2024-01-${d},/pages/case-42,${impressions},${clicks},`
      })
      const load = records => local.locator('input[type=file]').setInputFiles({
        name: 'search.csv', mimeType: 'text/csv', buffer: Buffer.from([header, ...records].join('\n')),
      })
      await local.getByText('我有权使用此文件中的搜索数据').click()
      await load(lines.map(s => s + marker))
      await button(/查看查询词/).click()
      await button('对比此词').click()
      const comparison = p.getByRole('region', { name: '采用前后效果对比' })
      const calculate = async () => {
        await comparison.getByLabel('每段天数').fill('2')
        await comparison.getByLabel('采用日期', { exact: true }).fill('2024-01-03')
        await comparison.getByText('+5.00 个百分点', { exact: true }).waitFor()
        assert.equal(await comparison.locator('table tr').filter({ hasText: '曝光' }).textContent(), '曝光100200+100')
        assert.equal(await comparison.locator('table tr').filter({ hasText: '点击率' }).textContent(), '点击率10.00%15.00%+5.00 个百分点')
      }
      await calculate()
      assert.equal(await comparison.getByRole('checkbox').count(), 0)
      await comparison.getByLabel('每段天数').fill('3')
      await comparison.getByText('统计日期未覆盖完整窗口', { exact: false }).waitFor()
      await load(lines)
      await button('对比采用前后').click()
      await calculate()
      await comparison.getByRole('checkbox').check()
      await comparison.getByRole('textbox', { name: /每日咨询量/ }).fill('2024-01-01,1\n2024-01-02,0\n2024-01-04,6')
      await comparison.getByText('咨询记录未覆盖全部日期', { exact: false }).waitFor()
      await comparison.getByRole('textbox', { name: /每日咨询量/ }).fill('2024-01-01,1\n2024-01-02,0\n2024-01-04,6\n2024-01-05,0')
      await comparison.getByText('+10.00 个百分点', { exact: true }).waitFor()
      assert.ok(await comparison.evaluate(el => el.scrollWidth <= el.clientWidth + 1))
      // 第三页的匹配项可对比并回跳，查询词和咨询量不进入请求。
      await button(/转到站内检查/).click()
      await p.locator('.audit-row .meta').filter({ hasText: '/pages/case-42' }).waitFor()
      assert.deepEqual(t.scopes, [{ keys: [{
        kind: 'page',
        id: 42,
      }] }])
      await tab('搜索表现')
      await button('清除数据').click()
      assert.equal(await comparison.count(), 0)
      assert.equal(await local.getByText(marker, { exact: false }).count(), 0)
      assert.equal(t.calls.length, calls)
      assert.deepEqual(leaks, [])
    } finally {
      await p.close()
    }
  }
  console.log('工作台桌面和手机的本机查询词、同词与按页等长对比、咨询授权和清除通过')
}
