#!/usr/bin/env node
// node scripts/test-nginx.mjs。只启动临时容器，使用自签证书和容器内的模拟上游。
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import http from 'node:http'
import https from 'node:https'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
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
      response.resume()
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
  assert.equal(response.statusCode, status, label)
  assert.equal(response.headers['x-test-port'], upstream, label + ' 上游')
  assert.equal(response.headers['x-powered-by'], undefined, label + ' 暴露框架标识')
  for (const [key, value] of Object.entries(headers)) {
    assert.deepEqual(response.headersDistinct[key], [value], label + ' ' + key)
  }
  // 模拟上游未设置缓存头，单独验证 /uploads/ 的 Nginx 缓存策略。
  if (path.startsWith('/uploads/')) {
    assert.deepEqual(response.headersDistinct['cache-control'], ['public, max-age=2592000'], label + ' 缓存策略')
  }
  console.log('通过', label, status)
}

const work = mkdtempSync(join(tmpdir(), 'mygo-nginx-'))
let id
try {
  const host = 'www.northstarvisa.com'
  execFileSync(openssl, [
    'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1', '-subj', '/CN=' + host,
    '-addext', 'subjectAltName=DNS:' + host, '-keyout', 'northstarvisa.com.key', '-out', 'northstarvisa.com.pem',
  ], { cwd: work, windowsHide: true, stdio: 'pipe' })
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
  await check(https, site, '/uploads/example.jpg', 200, '8080')
  await check(https, site, '/api/v1/health', 200, '8080')
  await check(https, site, '/missing', 404, '3000')
  await check(https, site, '/admin', 410)
  const admin = { hostname: '127.0.0.1', port: port(80), headers: { Host: 'admin.northstarvisa.com' } }
  await check(http, admin, '/admin', 200, '3000')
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
