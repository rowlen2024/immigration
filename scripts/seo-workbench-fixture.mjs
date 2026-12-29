import assert from 'node:assert/strict'

// 浏览器用例只模拟样本中的同名标题、同文描述和内容回退。相似度及完整官网规则由单元测试覆盖。
export function articleFixture({ pages }, query) {
  assert.equal(query.get('per_page'), '20')
  const requested = Number(query.get('page'))
  assert.ok(Number.isSafeInteger(requested) && requested > 0)
  assert.ok(!query.has('state') && !query.has('reasons'))
  const issues = query.get('issues')?.split(',')
  const kind = query.get('kind')
  const focus = query.get('focus_id')
  const keyword = query.get('q')?.toLowerCase()

  // 模拟完整文章范围上的统计。
  const summary = { all: pages.length, issues: {} }
  const count = (group, key) => { group[key] = (group[key] || 0) + 1 }
  const rows = pages.map((page, i) => {
    const flags = new Set()
    if (!page.meta_title || !page.meta_description) flags.add('内容回退')
    const related = []
    for (const other of pages) {
      if (other.id === page.id) continue
      const title = page.meta_title && page.meta_title === other.meta_title
      const description = page.meta_description && page.meta_description === other.meta_description
      if (title) flags.add('标题重复')
      if (description) flags.add('描述重复')
      if (title || description) related.push({
        title: other.meta_title, description: other.meta_description, path: '/pages/' + other.slug,
      })
    }
    if (flags.size) flags.forEach(issue => count(summary.issues, issue))
    else count(summary.issues, '无异常')
    return {
      source: {
        ...page,
        position: i + 1,
      },
      issues: [...flags],
      related: related.slice(0, 20),
    }
  })
  const matches = rows.filter(({ source, issues: flags }) =>
    (!focus || String(source.id) === focus)
    && (!kind || kind === (source.page_type === 'news' ? 'news' : 'page'))
    && (!issues || issues.some(issue => issue === '无异常' ? !flags.length : flags.includes(issue)))
    && query.get('indexable') !== 'false'
    && (!keyword || String(source.id) === keyword
      || [source.title, source.meta_title, '/pages/' + source.slug].some(value => value.toLowerCase().includes(keyword))))
  const page = Math.min(requested, Math.max(1, Math.ceil(matches.length / 20)))
  return { page, total: matches.length, summary, items: matches.slice((page - 1) * 20, page * 20) }
}
