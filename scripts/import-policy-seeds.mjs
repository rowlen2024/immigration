#!/usr/bin/env node
// 默认离线预览。只有显式 --apply 和 --origin 才会通过后台接口新增政策草稿。
import { readFileSync, readdirSync } from 'node:fs'
import { pathToFileURL } from 'node:url'
import { parseArgs } from 'node:util'

const dir = new URL('../docs/plans/policy-seeds/', import.meta.url)
const endpoint = '/api/v1/admin/ai-policies'

export function loadSeeds(keys = []) {
  const seen = new Set()
  const drafts = []
  for (const name of readdirSync(dir).filter(name => name.endsWith('.json')).sort()) {
    const rows = JSON.parse(readFileSync(new URL(name, dir), 'utf8'))
    if (!Array.isArray(rows) || !rows.length) throw new Error('无效的政策资料文件 ' + name)
    for (const row of rows) {
      const key = row.policy_key
      if (!/^[a-z][a-z0-9_-]{1,63}$/.test(key || '') || seen.has(key)) throw new Error('政策编号无效或重复 ' + key)
      if (!row.draft?.title || !row.draft.sources?.length || !row.draft.review_due_at || !row.draft.checked_at) throw new Error('草稿不完整 ' + key)
      seen.add(key)
      if (!keys.length || keys.includes(key)) drafts.push({ policy_key: key, draft: row.draft })
    }
  }
  if (keys.some(key => !seen.has(key)) || drafts.length === 0) throw new Error('指定的政策编号不存在')
  return drafts
}

export async function importDrafts(rows, origin, token, request = fetch) {
  const base = new URL(origin)
  if (!['https:', 'http:'].includes(base.protocol) || base.username || base.password || base.pathname !== '/' || base.search || base.hash) {
    throw new Error('--origin 只接受后台站点的协议、主机及端口')
  }
  if (!token || /\s/.test(token)) throw new Error('请在当前进程设置临时后台登录凭据 POLICY_ADMIN_TOKEN')
  if (base.protocol === 'http:') console.warn('后台使用 HTTP，登录凭据和草稿会明文传输。')
  const url = new URL(endpoint, base)
  const headers = { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' }
  async function call(path, method, body) {
    const res = await request(path, { method, body, redirect: 'error', signal: AbortSignal.timeout(15000), headers })
    const reply = await res.json().catch(() => null)
    if (!res.ok || reply?.code !== 200 || !reply.data) throw new Error('后台请求失败，HTTP ' + res.status)
    return reply.data
  }
  let created = 0
  let skipped = 0
  for (const row of rows) {
    const key = row.policy_key
    try {
      let found = false
      for (let page = 1; ; page++) {
        const search = new URL(url)
        search.search = new URLSearchParams({ keyword: key, page: String(page), per_page: '20' })
        const { items, total } = await call(search, 'GET')
        if (!Number.isSafeInteger(total) || total < 0 || !Array.isArray(items) || items.some(i => !i?.policy_key)) throw new Error('列表响应无效')
        found = items.some(i => i.policy_key === key)
        if (found || 20 * page >= total) break
        if (!items.length) throw new Error('分页不完整')
      }
      if (found) {
        skipped++
        continue
      }
      const saved = await call(url, 'POST', JSON.stringify(row))
      if (saved.policy_key !== key || saved.state !== 'draft' || !saved.id) throw new Error('请核实草稿状态')
      created++
    } catch (err) {
      throw new Error('停止于 ' + key + '，已创建 ' + created + ' 条，跳过 ' + skipped + ' 条。' + err.message)
    }
  }
  return { created, skipped }
}

async function main() {
  const { values } = parseArgs({ options: {
    origin: { type: 'string' }, apply: { type: 'boolean' }, key: { type: 'string', multiple: true },
  } })
  const rows = loadSeeds(values.key)
  const today = new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10)
  const due = rows.filter(({ draft }) => draft.review_due_at <= today || draft.checked_at > today)
  console.log('选中 ' + rows.length + ' 条，涉及 ' + new Set(rows.map(r => r.draft.jurisdiction)).size + ' 个地区。')
  if (due.length) console.warn('请先重新核验或排除日期异常或到期条目：' + due.map(r => r.policy_key).join('、'))
  if (!values.apply) {
    for (const { policy_key, draft } of rows) console.log(policy_key, draft.title, '复核日', draft.review_due_at)
    console.log('离线预览完成，未请求后台。')
    return
  }
  if (!values.origin || due.length) throw new Error('写入须指定 --origin，且选中条目均须在复核期内')
  const result = await importDrafts(rows, values.origin, process.env.POLICY_ADMIN_TOKEN)
  console.log('新增草稿 ' + result.created + ' 条，按编号跳过已有条目 ' + result.skipped + ' 条。未提交审核或发布。')
}

if (process.argv[1] && pathToFileURL(process.argv[1]).href === import.meta.url) {
  main().catch(err => {
    console.error(err.message)
    process.exitCode = 1
  })
}
