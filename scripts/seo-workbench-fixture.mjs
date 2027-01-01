import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'

/** 模拟当前权限范围内的来源，返回检查字段与原稿的对应关系。 */
function records(test) {
  const all = []
  /** 仅为测试样例建立确定版本，真实官网文案由共享样例和数据库测试核验。 */
  function add(kind, raw, path, subject, title, description, indexable = true) {
    const item = {
      kind,
      id: raw.id,
      path,
      subject,
      indexable,
      title: (title || subject) + ' - 演示站点',
      description: (description || raw.intro || '站点描述').replace(/。$/, ''),
      title_source: title ? 'SEO 标题' : '类目名称',
      description_source: description ? 'SEO 描述' : '类目简介',
      revision: createHash('sha256').update(JSON.stringify(raw)).digest('hex'),
      issues: !indexable ? ['不收录'] : title && description ? [] : ['内容回退'],
      related: [],
    }
    all.push({
      item,
      raw,
    })
  }
  if (test.permissions.includes('settings:read')) add('home', { id: 0 }, '/', '演示站点', '网站标题', '站点描述')
  if (test.permissions.includes('pages:read')) {
    for (const row of test.pages.filter(row => row.status === 'published')) {
      add(row.page_type === 'news' ? 'news' : 'page', row, '/pages/' + row.slug, row.title, row.meta_title, row.meta_description, row.slug !== 'about')
    }
  }
  const cat = test.category
  if (test.permissions.includes('projects:read') && cat.status === 'published') {
    add('category', cat, '/projects/category/' + cat.slug, cat.name, cat.seo_title, cat.seo_description, cat.project_count > 0)
  }
  const project = test.project
  if (test.permissions.includes('projects:read') && project?.status === 1) {
    add('project', project, '/projects/' + project.slug, project.name, project.name, project.overview_text)
  }
  return all
}

/** 只按用户能查看的路径匹配，不随目录发送完整底稿。 */
export function pathFixture(test) {
  return {
    canonical_base: 'https://example.org',
    items: records(test).map(({ item: { kind, id, path, indexable, subject } }) => ({
      kind,
      id,
      path,
      indexable,
      subject,
    })),
  }
}

/** 模拟按类型、编号、检查版本及可选底稿版本读取。 */
export function recordFixture(test, ref, editor = false) {
  const found = records(test).find(({ item }) => item.id === ref.id && item.kind === ref.kind && item.revision === ref.revision)
  if (!found) return
  const { raw, item } = found
  const base = raw.base_revision || item.revision
  if (ref.base_revision && ref.base_revision !== base) return
  if (editor) return raw
  if (!item.indexable) return
  return {
    kind: item.kind,
    id: item.id,
    subject: item.subject,
    title: raw.meta_title ?? raw.seo_title,
    description: raw.meta_description ?? raw.seo_description,
    content: raw.content ?? raw.intro,
    base_revision: base,
  }
}

/** 按全站已授权样本统计并返回一页，不返回底稿或后台列表位置。 */
export function checkFixture(test, query, keys) {
  assert.equal(query.get('per_page'), '20')
  const requested = Number(query.get('page'))
  assert.ok(Number.isSafeInteger(requested) && requested > 0)
  const issues = query.get('issues')?.split(',')
  const kinds = query.get('kind')?.split(',')
  const focus = query.get('focus_id')
  const keyword = query.get('q')?.toLowerCase()
  const rows = records(test).map(row => row.item)
  const filter = query.get('correction')
  const progress = { today: 0, active: 0, partial: 0, completed: 0, handling: {}, recheck: 0, active_tasks: [] }
  if (filter) {
    assert.ok(['pages:read', 'pages:write', 'ai:seo', 'ai:body'].every(code => test.permissions.includes(code)))
    for (const row of rows) {
      if (!['page', 'news'].includes(row.kind) || row.path === '/pages/about') continue
      const records = test.corrections.filter(task => task.page_id === row.id)
      const task = records[0]
      const ready = item => ['partial', 'completed'].includes(item.status)
      const state = !task ? 'unchecked' : ['queued', 'running'].includes(task.status) ? 'active'
        : ready(task) ? task.status : 'recheck'
      row.correction = {
        state, handling: task?.handling, saved_count: task?.saved_count, ignored_count: task?.ignored_count,
        id: task?.id || 0, status: task?.status || '', stale: !!task?.stale, count: task?.count || 0,
        stage: state === 'partial' ? task.limits.length + ' 项未核实' : undefined,
      }
      if (records.some(ready)) progress.today++
      if (state !== 'unchecked') progress[state]++
      if (task?.handling) progress.handling[task.handling] = (progress.handling[task.handling] || 0) + 1
      if (state === 'active') progress.active_tasks.push({ id: task.id, page_id: row.id, status: task.status })
    }
  }
  const summary = {
    all: rows.length,
    issues: {},
  }
  for (const row of rows) {
    const flags = new Set(row.issues)
    for (const other of rows) {
      if (other === row || !other.indexable || !row.indexable) continue
      const title = row.title === other.title
      const description = row.description === other.description
      if (title) flags.add('标题重复')
      if (description) flags.add('描述重复')
      if ((title || description) && row.related.length < 20) row.related.push({
        id: other.id,
        kind: other.kind,
        title: other.title,
        description: other.description,
        path: other.path,
      })
    }
    row.issues = [...flags]
    for (const key of flags.size ? flags : ['无异常']) summary.issues[key] = (summary.issues[key] || 0) + 1
  }
  const matches = rows.filter(row =>
    (!focus || (['page', 'news'].includes(row.kind) && String(row.id) === focus))
    && (!query.get('handling') || row.correction?.handling === query.get('handling'))
    && (!filter || filter === 'all' || row.correction?.state === filter)
    && (!keys || keys.some(key => key.kind === row.kind && key.id === row.id))
    && (!kinds || kinds.includes(row.kind))
    && (!issues || issues.some(issue => issue === '无异常' ? !row.issues.length : row.issues.includes(issue)))
    && (!query.has('indexable') || query.get('indexable') === String(row.indexable))
    && (!keyword || String(row.id) === keyword.replace(/^#/, '')
      || [row.title, row.subject, row.path].some(value => value.toLowerCase().includes(keyword))))
  const page = Math.min(requested, Math.max(1, Math.ceil(matches.length / 20)))
  return {
    correction_progress: filter ? progress : undefined,
    page,
    total: matches.length,
    summary,
    items: matches.slice((page - 1) * 20, page * 20),
  }
}
