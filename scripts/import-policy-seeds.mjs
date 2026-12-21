#!/usr/bin/env node
// 只读预览。整库替换仅由 backend/cmd/policy-rebuild 在数据库事务内执行。
import { readFileSync, readdirSync } from 'node:fs'
import { pathToFileURL } from 'node:url'
import { parseArgs } from 'node:util'

const dir = new URL('../docs/plans/policy-seeds/', import.meta.url)

export function loadSeeds(keys = []) {
  const files = readdirSync(dir).filter(name => name.endsWith('.json'))
  if (files.length !== 1 || files[0] !== 'current.json') throw new Error('只允许使用 current.json 一份清单')
  const rows = JSON.parse(readFileSync(new URL('current.json', dir), 'utf8'))
  if (!Array.isArray(rows) || !rows.length) throw new Error('政策资料为空')
  const seen = new Set()
  for (const { policy_key: key, draft } of rows) {
    if (!/^[a-z][a-z0-9_-]{1,63}$/.test(key || '') || seen.has(key)) throw new Error('政策编号无效或重复 ' + key)
    seen.add(key)
    if (!draft?.title || !draft.sources?.length || !draft.review_due_at || !draft.checked_at) throw new Error('资料不完整 ' + key)
  }
  if (keys.some(key => !seen.has(key))) throw new Error('指定的政策编号不存在')
  return keys.length ? rows.filter(row => keys.includes(row.policy_key)) : rows
}

export function sourceURLs(rows) {
  return [...new Set(rows.flatMap(r => r.draft.sources.map(s => s.url.split('#')[0])))].sort()
}

export function renderCatalog(rows) {
  const lines = [
    '# 政策审阅目录', '',
    '共 ' + rows.length + ' 条政策，涉及 ' + sourceURLs(rows).length + ' 个来源资源。按编号查阅[完整清单](current.json)中的条件、例外、适用区间和短引。日期均按北京时间，复核日当天停止匹配。', '',
    '[复核与重建说明](README.md) · [政策知识库方案](../policy-knowledge.md)', '',
  ]
  const groups = new Map()
  for (const row of rows) {
    const { jurisdiction } = row.draft
    if (!groups.has(jurisdiction)) groups.set(jurisdiction, [])
    groups.get(jurisdiction).push(row)
  }
  for (const [jurisdiction, entries] of groups) {
    lines.push('## ' + jurisdiction, '', '| 编号 | 项目及事项 | 复核日 | 原文 |', '| --- | --- | --- | --- |')
    for (const { policy_key: key, draft } of entries) {
      const sources = [...new Set(draft.sources.map(s => s.url))].map((url, i) => '[' + (i + 1) + '](' + url + ')')
      lines.push('| `' + key + '` | ' + draft.program + ' · ' + draft.title + ' | ' + draft.review_due_at + ' | ' + sources.join(' ') + ' |')
    }
    lines.push('')
  }
  return lines.join('\n')
}

function main() {
  const { values } = parseArgs({ options: {
    key: { type: 'string', multiple: true }, sources: { type: 'boolean' }, catalog: { type: 'boolean' },
  } })
  const rows = loadSeeds(values.key)
  if (values.sources && values.catalog) throw new Error('请分别输出来源和目录')
  if (values.sources) return console.log(sourceURLs(rows).join('\n'))
  if (values.catalog) return process.stdout.write(renderCatalog(rows))
  const today = new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10)
  for (const { policy_key, draft } of rows) {
    const due = draft.review_due_at <= today || draft.checked_at > today
    console.log(policy_key, draft.title, '复核日', draft.review_due_at, due ? '需核对日期' : '')
  }
  console.log('离线预览', rows.length, '条政策，', sourceURLs(rows).length, '个资源。未请求后台。')
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  try {
    main()
  } catch (err) {
    console.error(err.message)
    process.exitCode = 1
  }
}
