import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { loadSeeds, renderCatalog, sourceURLs } from './import-policy-seeds.mjs'

test('离线清单、目录及单条预览指向同一批资料', () => {
  const rows = loadSeeds()
  for (const row of rows) {
    assert.deepEqual(loadSeeds([row.policy_key]), [row])
    assert.ok(row.draft.sources.every(s => s.quote && s.section && s.authority && s.language))
  }
  assert.throws(() => loadSeeds(['not-an-existing-policy-code']))
  const catalog = readFileSync(new URL('../docs/plans/policy-seeds/catalog.md', import.meta.url), 'utf8')
  assert.equal(catalog.replaceAll('\r\n', '\n'), renderCatalog(rows))
})

test('来源保留原始编码，监测按资源去重，政策保留页码', () => {
  const rows = loadSeeds()
  const urls = sourceURLs(rows)
  assert.equal(urls.length, new Set(urls).size)
  assert.ok(urls.every(url => url.startsWith('https://') && !/[?#]/.test(url)))
  assert.ok(rows.some(r => r.draft.sources.some(s => s.url.includes('#page='))))
  for (const row of rows) {
    for (const source of row.draft.sources) {
      assert.ok(urls.includes(source.url.split('#')[0]))
    }
  }
})

test('旧的追加草稿参数不能再触发写入', () => {
  const cli = fileURLToPath(new URL('./import-policy-seeds.mjs', import.meta.url))
  for (const arg of ['--apply', '--origin']) {
    const result = spawnSync(process.execPath, [cli, arg], { encoding: 'utf8' })
    assert.equal(result.status, 1)
    assert.ok(result.stderr.includes(arg))
  }
})
