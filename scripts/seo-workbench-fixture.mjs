import assert from 'node:assert/strict'

// 两个工作台入口使用同一份样本。reviews 仅列出待办，成功登记后从数组移除。
export function reviewFixture(page, reviews) {
  return reviews.find(review => review.page_id === page.id) || {
    page_id: page.id, title: page.title, status: 'approved', reason: '审核记录有效。',
    approved_at: '2026-12-23T10:00:00+08:00',
  }
}

// 浏览器用例只模拟样本中的同名标题、同文描述和内容回退。相似度及完整官网规则由单元测试覆盖。
export function articleFixture({ pages, reviews, permissions }, query) {
  assert.equal(query.get('per_page'), '20')
  const requested = Number(query.get('page'))
  assert.ok(Number.isSafeInteger(requested) && requested > 0)
  const canReview = ['pages:read', 'ai:seo', 'ai:body'].every(code => permissions.includes(code))
  const reasons = query.get('reasons')?.split(',')
  const issues = query.get('issues')?.split(',')
  const state = query.get('state')
  const kind = query.get('kind')
  const focus = query.get('focus_id')
  const keyword = query.get('q')?.toLowerCase()
  if (!canReview) assert.ok(!reasons && !state)

  // 模拟完整文章范围上的统计。
  const summary = { all: pages.length, issues: {} }
  if (canReview) Object.assign(summary, { pending: 0, approved: 0, reasons: {} })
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
    const row = { source: { ...page, position: i + 1 }, issues: [...flags], related: related.slice(0, 20) }
    if (canReview) {
      row.review = reviewFixture(page, reviews)
      if (row.review.status === 'approved') summary.approved++
      else {
        summary.pending++
        count(summary.reasons, row.review.seo_review ? 'seo' : row.review.status)
      }
    }
    return row
  })
  const matches = rows.filter(({ source, review, issues: flags }) =>
    (!focus || String(source.id) === focus)
    && (!state || state === (review.status === 'approved' ? 'approved' : 'pending'))
    && (!kind || kind === (source.page_type === 'news' ? 'news' : 'page'))
    && (!reasons || reasons.includes(review.seo_review ? 'seo' : review.status))
    && (!issues || issues.some(issue => issue === '无异常' ? !flags.length : flags.includes(issue)))
    && query.get('indexable') !== 'false'
    && (!keyword || String(source.id) === keyword
      || [source.title, source.meta_title, '/pages/' + source.slug].some(value => value.toLowerCase().includes(keyword))))
  const page = Math.min(requested, Math.max(1, Math.ceil(matches.length / 20)))
  return { page, total: matches.length, summary, items: matches.slice((page - 1) * 20, page * 20) }
}
