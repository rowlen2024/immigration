// 只用模拟后台验证初始化脚本的边界，真实接口验证在隔离 MySQL 套件中。
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { importDrafts, loadSeeds } from './import-policy-seeds.mjs'

const origin = 'http://127.0.0.1:18080'
const token = 'fixture'
const path = '/api/v1/admin/ai-policies'
const reply = data => Response.json({ code: 200, data })

test('只创建草稿，逐页查重，重复执行不覆盖', async () => {
  const rows = loadSeeds(['hk-dependant-parents', 'hk-cies-account-cutover'])
  const stored = new Map([[rows[0].policy_key, 'existing']])
  const writes = []
  const request = async (url, options) => {
    assert.equal(url.origin, origin)
    assert.equal(url.pathname, path)
    assert.equal(options.redirect, 'error')
    assert.equal(options.headers.Authorization, 'Bearer ' + token)
    if (options.method === 'GET') {
      const key = url.searchParams.get('keyword')
      const first = url.searchParams.get('page') === '1'
      const items = first ? Array.from({ length: 20 }, (_, i) => ({ policy_key: key + '-' + i })) : [{ policy_key: key }]
      return reply({ items, total: stored.has(key) ? 21 : 20 })
    }
    assert.equal(options.method, 'POST')
    const body = JSON.parse(options.body)
    assert.deepEqual(Object.keys(body).sort(), ['draft', 'policy_key'])
    assert.equal(stored.has(body.policy_key), false)
    stored.set(body.policy_key, 'draft')
    writes.push(body)
    return reply({ policy_key: body.policy_key, state: 'draft', id: 7 })
  }
  assert.deepEqual(await importDrafts(rows, origin, token, request), { created: 1, skipped: 1 })
  assert.deepEqual(await importDrafts(rows, origin, token, request), { created: 0, skipped: 2 })
  assert.deepEqual(writes, [rows[1]])
})

test('无凭据、非法站点、查询失败、并发冲突时停止，不尝试更新或发布', async () => {
  const rows = loadSeeds()
  assert.throws(() => loadSeeds(['not-an-existing-policy-code']))
  const blocked = async () => assert.fail('unexpected API call')
  await assert.rejects(importDrafts(rows, origin, '', blocked), /POLICY_ADMIN_TOKEN/)
  for (const bad of ['ftp://example.test', 'https://user@example.test', 'https://example.test/extra']) {
    await assert.rejects(importDrafts(rows, bad, token, blocked), /--origin/)
  }
  for (const status of [403, 409]) {
    const calls = []
    await assert.rejects(importDrafts(rows, 'https://example.test', token, async (url, options) => {
      calls.push(options.method)
      if (options.method === 'GET' && status === 409) return reply({ items: [], total: 0 })
      return Response.json({ code: status }, { status })
    }), new RegExp('HTTP ' + status))
    assert.deepEqual(calls, status === 409 ? ['GET', 'POST'] : ['GET'])
  }
})
