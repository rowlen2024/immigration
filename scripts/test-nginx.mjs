#!/usr/bin/env node
// node scripts/test-nginx.mjs。只启动临时容器，使用自签证书和容器内的模拟上游。
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import http from 'node:http'
import https from 'node:https'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { text } from 'node:stream/consumers'
import { setTimeout as sleep } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

const config = fileURLToPath(new URL('../nginx/nginx.conf', import.meta.url))
const gitOpenSSL = join(process.env.ProgramFiles || 'C:/Program Files', 'Git/usr/bin/openssl.exe')
const openssl = process.platform === 'win32' && existsSync(gitOpenSSL) ? gitOpenSSL : 'openssl'
const docker = (...args) => execFileSync('docker', args, { windowsHide: true, encoding: 'utf8' }).trim()
const headers = {
  'strict-transport-security': 'max-age=31536000; includeSubDomains',
  'x-content-type-options': 'nosniff',
  'x-frame-options': 'SAMEORIGIN',
  'referrer-policy': 'strict-origin-when-cross-origin',
  'permissions-policy': 'camera=(), microphone=(), geolocation=(), interest-cohort=()',
  'x-dns-prefetch-control': 'off',
}

// 独立进程模拟两个上游，主动发出与 Nitro 相同的头，避免仅测试无上游的重定向。
const mock = `
pid /tmp/mock.pid;
events {}
http {
  server {
    listen 127.0.0.1:3000;
    listen 127.0.0.1:8080;
    add_header X-Test-Port $server_port always;
    add_header X-Powered-By Nuxt always;
    ${Object.entries(headers).map(([key, value]) => `add_header ${key} "${value}" always;`).join('\n    ')}
    location = /missing { return 404; }
    location / { return 200 "ok"; }
  }
}`

async function request(client, options, path) {
  for (let attempt = 0; ; attempt++) {
    try {
      const req = client.get({ ...options, path, agent: false, signal: AbortSignal.timeout(3000) })
      const [response] = await once(req, 'response')
      return response
    } catch (error) {
      if (attempt >= 20 || !['ECONNREFUSED', 'ECONNRESET'].includes(error.code)) throw error
      await sleep(100)
    }
  }
}

async function check(client, options, path, status, upstream) {
  const label = options.headers.Host + path
  const response = await request(client, options, path)
  response.resume()
  assert.equal(response.statusCode, status, label)
  assert.equal(response.headers['x-test-port'], upstream, label + ' 上游')
  assert.equal(response.headers['x-powered-by'], undefined, label + ' 暴露框架标识')
  for (const [key, value] of Object.entries(headers)) {
    assert.deepEqual(response.headersDistinct[key], [value], label + ' ' + key)
  }
  console.log('通过', label, status)
  return response.headersDistinct
}

const work = mkdtempSync(join(tmpdir(), 'mygo-nginx-'))
let id
try {
  const host = 'www.northstarvisa.com'
  // 两个域名各自信任独立的测试证书，确保按 SNI 选择正确证书。
  const adminHost = 'admin.northstarvisa.com'
  for (const [domain, name] of [[host, 'northstarvisa.com'], [adminHost, adminHost]]) {
    execFileSync(openssl, [
      'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1', '-subj', '/CN=' + domain,
      '-addext', 'subjectAltName=DNS:' + domain, '-keyout', name + '.key', '-out', name + '.pem',
    ], { cwd: work, windowsHide: true, stdio: 'pipe' })
  }
  // 允许容器内的非特权 Nginx 工作进程穿过临时目录，读取 HTTP-01 验证文件。
  chmodSync(work, 0o711)
  // 验证文件在磁盘和请求中共用相对于站点根目录的路径。
  const challenge = '/.well-known/acme-challenge/'
  mkdirSync(join(work, 'acme-webroot', challenge), { recursive: true })
  writeFileSync(join(work, 'acme-webroot', challenge, 'probe'), 'probe.validation')
  writeFileSync(join(work, 'mock.conf'), mock)
  const container = docker('create', '--publish', '127.0.0.1::443', '--publish', '127.0.0.1::80',
    '--add-host', 'frontend:127.0.0.1', '--add-host', 'backend:127.0.0.1',
    '--mount', 'type=bind,source=' + config + ',target=/etc/nginx/nginx.conf,readonly',
    '--mount', 'type=bind,source=' + work + ',target=/etc/ssl/cert,readonly',
    '--entrypoint', 'sh', 'nginx:alpine', '-ec',
    'nginx -t && nginx -c /etc/ssl/cert/mock.conf && exec nginx -g "daemon off;"')
  assert.match(container, /^[0-9a-f]{64}$/)
  id = container
  docker('start', id)
  const port = number => {
    const address = docker('port', id, number + '/tcp')
    assert.match(address, /^127\.0\.0\.1:\d+$/)
    return Number(address.split(':')[1])
  }
  const site = {
    hostname: '127.0.0.1', port: port(443), headers: { Host: host }, servername: host,
    ca: readFileSync(join(work, 'northstarvisa.com.pem')),
  }
  await check(https, site, '/', 200, '3000')
  // 官网的长期缓存头由 Nginx 添加，模拟上游不提供缓存头。
  const siteUpload = await check(https, site, '/uploads/example.jpg', 200, '8080')
  assert.deepEqual(siteUpload['cache-control'], ['public, max-age=2592000'], '官网上传缓存策略')
  await check(https, site, '/api/v1/health', 200, '8080')
  await check(https, site, '/missing', 404, '3000')
  await check(https, site, '/admin', 410)
  await check(https, site, '/admin/login', 410)

  // 后台明文入口只提供域名验证，其他请求升级到 HTTPS 并保留路径和查询参数。
  const adminHTTP = {
    hostname: '127.0.0.1',
    port: port(80),
    headers: { Host: adminHost },
  }
  // 校验跳转不会切换到官网域名或丢失原始参数。
  const redirect = await check(http, adminHTTP, '/admin/login?from=test', 308)
  assert.deepEqual(redirect.location, ['https://' + adminHost + '/admin/login?from=test'])
  // 验证请求直接读取文件，避免前端兜底页面返回 200 导致误判。
  const proof = await request(http, adminHTTP, challenge + 'probe')
  assert.equal(proof.statusCode, 200)
  assert.equal(proof.headers['x-test-port'], undefined)
  assert.equal(await text(proof), 'probe.validation', 'HTTP-01 验证文件内容')
  await check(http, adminHTTP, challenge + 'missing', 404)

  // 后台使用独立证书，保留首页跳转和前后端分流，不附加官网上传缓存策略。
  const admin = {
    ...adminHTTP,
    port: site.port,
    servername: adminHost,
    ca: readFileSync(join(work, adminHost + '.pem')),
  }
  // 加密入口保留原有的后台首页跳转。
  const root = await check(https, admin, '/?from=test', 302)
  assert.deepEqual(root.location, ['https://' + adminHost + '/admin?from=test'])
  await check(https, admin, '/admin/login', 200, '3000')
  await check(https, admin, '/api/v1/health', 200, '8080')
  // 检查后台上传不会误用官网的长期缓存头。
  const adminUpload = await check(https, admin, '/uploads/example.jpg', 200, '8080')
  assert.equal(adminUpload['cache-control'], undefined, '后台上传缓存策略')
} catch (error) {
  if (id) docker('logs', id)
  throw error
} finally {
  try {
    if (id) docker('rm', '--force', '--volumes', id)
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
}
