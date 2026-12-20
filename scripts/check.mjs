// 本地与 CI 共用。数据库集成测试由 test-mysql.mjs 单独启动。
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, globSync, readFileSync, readdirSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const args = process.argv.slice(2)
if (args.some(arg => !['--install', '--build', '--browser'].includes(arg))) {
  throw new Error('用法: node scripts/check.mjs [--install] [--build] [--browser]')
}
const env = { ...process.env, NUXT_TELEMETRY_DISABLED: '1' }
for (const key of ['MIGRATION_TEST_DSN', 'PROJECT_CATEGORY_TEST_DSN', 'TESTIMONIAL_TEST_DSN', 'MYGO_REQUIRE_MYSQL']) {
  delete env[key]
}

function run(dir, command, ...params) {
  console.log('>', dir, command, ...params)
  // Windows uses npm.cmd. Only fixed argument lists defined below are passed.
  const isCmd = process.platform === 'win32' && command === 'npm'
  const result = spawnSync(isCmd ? 'cmd.exe' : command, isCmd ? ['/d', '/c', 'npm.cmd', ...params] : params, {
    cwd: resolve(root, dir), env, stdio: 'inherit', windowsHide: true,
  })
  if (result.error) throw result.error
  if (result.status !== 0) process.exit(result.status ?? 1)
}

function listDocs() {
  if (!existsSync(resolve(root, '.git'))) return globSync('docs/**/*.md', { cwd: root })
  // 同时检查新建文档，跳过本地忽略的文件和已移走的旧路径。
  const files = execFileSync('git', ['ls-files', '-z', '--cached', '--others', '--exclude-standard', '--', ':(glob)docs/**/*.md'], {
    cwd: root, encoding: 'utf8', windowsHide: true,
  })
  return files.split('\0').filter(file => file && existsSync(resolve(root, file)))
}

for (const doc of ['AGENTS.md', 'CLAUDE.md', 'README.md', 'DEPLOY.md', ...listDocs()]) {
  const file = resolve(root, doc)
  for (const [, target] of readFileSync(file, 'utf8').matchAll(/\]\(([^)#\s]+)(?:#[^)]*)?\)/g)) {
    if (/^[a-z]+:|^\//i.test(target)) continue
    if (!existsSync(resolve(dirname(file), decodeURIComponent(target)))) throw new Error(doc + ' 链接缺失 ' + target)
  }
}
const legacy = readdirSync(resolve(root, 'database/migrations'))
if (legacy.some(file => !/^000024_add_media_variants\.(up|down)\.sql$/.test(file))) {
  throw new Error('新增 SQL 应放在 backend/database/migrations/')
}

run('backend', 'go', 'build', './...')
run('backend', 'go', 'test', '-count=1', './...')
if (args.includes('--install')) run('frontend', 'npm', 'ci')
run('frontend', 'npm', 'run', 'typecheck')
run('.', process.execPath, '--test', 'scripts/test-policy-seeds.mjs', 'scripts/test-seo-audit.mjs', 'scripts/test-seo-search-data.mjs',
  'scripts/test-seo-writing-document.mjs', 'scripts/test-seo-writing-opportunities.mjs')
const browser = args.includes('--browser')
if (args.includes('--build') || browser) {
  run('frontend', 'npm', 'run', 'build')
  run('.', process.execPath, 'scripts/test-ssr.mjs', ...(browser ? ['--browser'] : []))
}
if (browser) {
  run('.', process.execPath, 'scripts/test-admin-projects.mjs')
  run('.', process.execPath, 'scripts/test-project-compare.mjs')
  run('.', process.execPath, 'scripts/test-rich-editor.mjs')
  run('.', process.execPath, 'scripts/test-ai-editor.mjs')
  run('.', process.execPath, 'scripts/test-ai-admin.mjs')
  run('.', process.execPath, 'scripts/test-seo-workbench.mjs')
}
