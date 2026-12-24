import assert from 'node:assert/strict'

// 复用工作台的浏览器和请求模拟，检查筛选、授权撤销和本机隔离。
export async function testWritingOpportunities(open) {
  for (const width of [1370, 390]) {
    const t = await open(undefined, width)
    const { p, tab, button } = t
    try {
      await tab('搜索表现')
      await button('全站检查').click()
      const local = p.getByRole('region', { name: '搜索表现', exact: true }).last()
      const marker = '本地选题不允许外发'
      const leaks = []
      p.on('request', r => {
        if (decodeURI(r.url()).includes(marker) || (r.postData() || '').includes(marker)) leaks.push(r.method())
      })
      const calls = t.calls.length
      const header = '平台,日期,页面,曝光,点击,查询词'
      const lines = ['01,10,5', '02,90,5', '03,400,300', '04,200,30', '05,0,0'].map(row => {
        const [d, impressions, clicks] = row.split(',')
        return `Google,2024-01-${d},/pages/a/1,${impressions},${clicks},`
      })
      const load = records => local.locator('input[type=file]').setInputFiles({
        name: 'search.csv', mimeType: 'text/csv', buffer: Buffer.from([header, ...records].join('\n')),
      })
      await local.getByText('我有权使用此文件中的搜索数据').click()
      await load(lines.map(s => s + marker))
      await local.getByText('从搜索词找选题', { exact: false }).click()
      await local.getByText(marker, { exact: true }).waitFor()
      await local.getByText('5 个有记录的日期 · 曝光', { exact: false }).click()
      await local.getByText('原 CSV 第 2、3、4、5、6 行').waitFor()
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
      await button('清除数据').click()
      assert.equal(await comparison.count(), 0)
      assert.equal(await local.getByText(marker, { exact: false }).count(), 0)
      assert.equal(t.calls.length, calls)
      assert.deepEqual(leaks, [])
    } finally {
      await p.close()
    }
  }
  console.log('工作台桌面和手机的本机选题、同词与按页等长对比、咨询授权和清除通过')
}
