// 在镜像版部署目录执行。只读取部署配置，不打印配置值、拉取镜像或连接服务。
import { spawnSync } from 'node:child_process'
import { statSync } from 'node:fs'

const args = process.argv.slice(2)
if (args.length > 1 || (args.length && !['--template', 'docker-compose.yml'].includes(args[0]))) {
  throw new Error('用法：node scripts/release-check.mjs [--template | docker-compose.yml]')
}
const template = args[0] === '--template'
const file = args[0] === 'docker-compose.yml' ? 'docker-compose.yml' : 'docker-compose.deploy.yml'
if (!template && !statSync('.env', { throwIfNoEntry: false })?.isFile()) {
  console.error('部署目录中缺少有效的 .env 文件，请确认当前目录并检查配置文件。')
  process.exit(1)
}

const result = spawnSync('docker', [
  'compose', ...(template ? ['--env-file', '.env.production.example'] : []),
  '-f', file, 'config', '--format', 'json',
], { encoding: 'utf8', windowsHide: true })
if (result.error) throw result.error
if (result.status !== 0) throw new Error(`请核对环境文件和 ${file}`)
const { services: { backend, frontend, nginx, mysql }, volumes } = JSON.parse(result.stdout)
const failures = []
const data = mysql?.volumes?.find(v => v.target === '/var/lib/mysql')
const volume = volumes?.mysql84_data
if (data?.type !== 'volume' || data.source !== 'mysql84_data' || data.read_only ||
    volume?.external !== true || volume.name !== 'immigration_mysql84_data') {
  failures.push('MySQL 必须将外部卷 immigration_mysql84_data 可写挂载到 /var/lib/mysql')
}
if (!/^mysql:8\.4\.\d+@sha256:[a-f0-9]{64}$/.test(mysql?.image ?? '')) {
  failures.push('生产 MySQL 需固定 8.4 补丁版本和镜像摘要')
}
for (const [name, service] of Object.entries({ backend, frontend, nginx })) {
  const image = service?.image || ''
  if (/@sha256:[a-f0-9]{64}$/i.test(image)) continue
  if (!/:(?!latest$)[\w.-]+$/i.test(image)) {
    failures.push(`${name} 需指定发布标签或摘要，禁止使用 latest`)
  }
}
const uploads = backend?.volumes?.find(v => v.target === '/app/uploads')
const secrets = backend?.volumes?.find(v => v.target === '/app/ai-secrets')
if (secrets?.type !== 'volume' || secrets.source !== 'ai_secrets' || secrets.read_only ||
    [frontend, nginx, mysql].some(service => service?.volumes?.some(v => v.source === secrets.source))) {
  failures.push('AI 凭据保护卷必须独立持久化且仅挂载到后端')
}
if (uploads?.type !== 'bind' || uploads.source !== '/root/workspace/immigration/uploads' || uploads.read_only) {
  failures.push('核对生产上传目录 /root/workspace/immigration/uploads 的可写挂载')
}
const cert = nginx?.volumes?.find(v => v.target === '/etc/ssl/cert')
if (cert?.type !== 'bind' || cert.source !== '/etc/ssl/cert') {
  failures.push('Nginx 需要挂载宿主机 /etc/ssl/cert 到容器同名目录')
}
if (frontend?.environment?.BACKEND_URL !== 'http://backend:8080') failures.push('核对前端 BACKEND_URL')
if (backend?.environment?.MIGRATION_MODE !== 'check') failures.push('生产后端 MIGRATION_MODE 必须为 check')

function checkValue(key, value) {
  if (!value?.trim() || /^<.*>$/.test(value.trim()) || /your-domain\.com/i.test(value)) {
    failures.push(key + ' 为空或仍使用模板占位符')
  }
}
if (!template) {
  for (const key of ['DB_USER', 'DB_NAME', 'DB_PASSWORD', 'JWT_SECRET', 'CORS_ORIGIN']) {
    checkValue(key, backend?.environment?.[key])
  }
  checkValue('MYSQL_ROOT_PASSWORD', mysql?.environment?.MYSQL_ROOT_PASSWORD)
}
if (failures.length) {
  for (const issue of failures) console.error(issue)
  process.exitCode = 1
} else if (template) {
  console.log('生产模板检查通过。未检查服务器 .env、实际挂载或运行状态。')
} else {
  console.log('生产配置检查通过。发布前仍需核对运行中的 MySQL 挂载、证书和备份。')
}
