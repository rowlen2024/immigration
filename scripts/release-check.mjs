// 在镜像版部署目录执行。只读取部署配置，不打印配置值、拉取镜像或连接服务。
import { spawnSync } from 'node:child_process'
import { statSync } from 'node:fs'

if (!statSync('.env', { throwIfNoEntry: false })?.isFile()) {
  console.error('部署目录中缺少有效的 .env 文件，请确认当前目录并检查配置文件。')
  process.exit(1)
}

const result = spawnSync('docker', [
  'compose', '-f', 'docker-compose.deploy.yml', 'config', '--format', 'json',
], { encoding: 'utf8', windowsHide: true })
if (result.error) throw result.error
if (result.status !== 0) throw new Error('请核对部署目录中的 .env 和 docker-compose.deploy.yml')
const { backend, frontend, nginx, mysql } = JSON.parse(result.stdout).services
const failures = []
const tags = new Set()
for (const service of [backend, frontend, nginx]) {
  const image = service?.image || ''
  if (/@sha256:[a-f0-9]{64}$/i.test(image)) continue
  const tag = image.match(/:(?!latest$)([\w.-]+)$/i)?.[1]
  if (!tag) {
    failures.push('三个应用镜像均需指定独立发布标签或摘要，禁止使用 latest')
    break
  }
  tags.add(tag)
}
if (tags.size > 1) failures.push('三个应用的发布标签不一致')
if (!nginx?.volumes?.some(v => v.type === 'bind' && v.target === '/etc/ssl/cert' && v.read_only)) {
  failures.push('Nginx 需要将宿主机证书目录只读挂载到 /etc/ssl/cert')
}
if (frontend?.environment?.BACKEND_URL !== 'http://backend:8080') failures.push('核对前端 BACKEND_URL')
if (!['check', 'auto'].includes(backend?.environment?.MIGRATION_MODE)) failures.push('核对 MIGRATION_MODE')
function checkValue(key, value) {
  if (!value?.trim() || /^<.*>$/.test(value.trim()) || /your-domain\.com/i.test(value)) {
    failures.push(key + ' 为空或仍使用模板占位符')
  }
}
for (const key of ['DB_USER', 'DB_NAME', 'DB_PASSWORD', 'JWT_SECRET', 'CORS_ORIGIN']) {
  checkValue(key, backend?.environment?.[key])
}
checkValue('MYSQL_ROOT_PASSWORD', mysql?.environment?.MYSQL_ROOT_PASSWORD)
if (failures.length) {
  for (const issue of failures) console.error(issue)
  process.exitCode = 1
} else {
  console.log('配置检查通过。发布前另行确认镜像摘要、证书有效期、数据库版本、备份恢复与回滚目标。')
}
