#!/usr/bin/env node
/**
 * node scripts/test-mysql.mjs 8.0|8.4|upgrade
 * 使用新建的本地临时容器，不读取应用配置，不连接已有数据库。
 */
import { spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { setTimeout as sleep } from 'node:timers/promises'

const mode = process.argv[2]
if (!['8.0', '8.4', 'upgrade'].includes(mode) || process.argv.length !== 3) {
  console.error('用法：node scripts/test-mysql.mjs 8.0|8.4|upgrade')
  process.exit(2)
}

const schemas = {
  MIGRATION_TEST_DSN: 'ddl_migration_test',
  PROJECT_CATEGORY_TEST_DSN: 'repo_migration_test',
  TESTIMONIAL_TEST_DSN: 'service_migration_test',
}
const backend = new URL('../backend/', import.meta.url)

function docker(args, options = {}) {
  const result = spawnSync('docker', args, { windowsHide: true, encoding: 'utf8', ...options })
  if (result.error) throw result.error
  if (result.status !== 0) throw new Error(result.stderr || 'Docker 命令执行失败')
  return result.stdout
}

async function withMySQL(version, test) {
  const rootPassword = randomBytes(24).toString('hex')
  const password = randomBytes(24).toString('hex')
  const id = docker([
    'run', '--detach', '--rm', '--publish', '127.0.0.1::3306',
    '--env', 'MYSQL_ROOT_PASSWORD', '--env', 'MYSQL_ROOT_HOST=localhost',
    'mysql:' + version, '--character-set-server=utf8mb4', '--collation-server=utf8mb4_unicode_ci',
  ], { env: { ...process.env, MYSQL_ROOT_PASSWORD: rootPassword } }).trim()
  if (!/^[0-9a-f]{64}$/.test(id)) throw new Error('无法识别本轮临时容器 ID')

  const exec = (args, input) => docker(['exec', '-i', '-e', 'MYSQL_PWD', id, ...args], {
    env: { ...process.env, MYSQL_PWD: rootPassword }, input, timeout: 30000,
  })
  const query = (sql, db) => exec([
    'mysql', '--user=root', '--batch', '--skip-column-names', '--default-character-set=utf8mb4',
    ...(db ? [db] : []),
  ], sql)
  try {
    // 等待正式服务开放 TCP 端口，避免连上镜像初始化期间的临时服务。
    const deadline = Date.now() + 120000
    while (true) {
      try {
        exec(['mysqladmin', '--protocol=tcp', '--host=127.0.0.1', '--silent', 'ping'])
        break
      } catch (error) {
        if (Date.now() >= deadline) throw error
        await sleep(1000)
      }
    }
    const address = docker(['port', id, '3306/tcp']).trim()
    if (!/^127\.0\.0\.1:\d+$/.test(address)) throw new Error('临时实例未绑定独立的本机端口')
    console.log('测试容器', id.slice(0, 12), 'MySQL', query('SELECT VERSION();').trim())

    const env = { ...process.env, MYGO_REQUIRE_MYSQL: '1' }
    query("CREATE USER 'integration'@'%' IDENTIFIED BY '" + password + "';")
    for (const [key, db] of Object.entries(schemas)) {
      query("CREATE DATABASE " + db + "; GRANT ALL ON " + db + ".* TO 'integration'@'%';")
      env[key] = 'integration:' + password + '@tcp(' + address + ')/' + db + '?parseTime=true&charset=utf8mb4'
    }
    const run = () => {
      const result = spawnSync('go', ['test', '-count=1', './...'], {
        cwd: backend, env, windowsHide: true, stdio: 'inherit',
      })
      if (result.error) throw result.error
      if (result.status !== 0) throw new Error('MySQL ' + version + ' 集成测试失败')
    }
    return await test({ run, query, exec })
  } finally {
    docker(['rm', '--force', '--volumes', id])
  }
}

async function upgrade() {
  // 只导出本轮生成的合成数据。先销毁源容器，再用全新的 8.4 数据目录恢复。
  const db = schemas.PROJECT_CATEGORY_TEST_DSN
  const backup = await withMySQL('8.0', ({ run, query, exec }) => {
    run()
    query("INSERT INTO media (filename, variants) VALUES ('upgrade.jpg', JSON_OBJECT('thumb','升级验证.webp'));", db)
    return exec([
      'mysqldump', '--user=root', '--single-transaction', '--set-gtid-purged=OFF',
      '--default-character-set=utf8mb4', '--skip-add-drop-table', '--no-tablespaces', db,
    ])
  })
  await withMySQL('8.4', ({ run, query }) => {
    query(backup, db)
    run()
    const thumb = query("SELECT JSON_UNQUOTE(JSON_EXTRACT(variants, '$.thumb')) FROM media WHERE filename='upgrade.jpg';", db)
    if (thumb.trim() !== '升级验证.webp') throw new Error('恢复后媒体变体数据不一致')
    console.log('8.0 → 8.4 逻辑恢复和重启测试通过')
  })
}

if (mode === 'upgrade') await upgrade()
else await withMySQL(mode, ({ run }) => run())
