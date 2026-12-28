#!/usr/bin/env node
// 百度普通收录。先运行 node scripts/baidu-push.mjs --dry-run --limit 10，详见 docs/官网搜索优化与验收.md。
import { mkdir, readFile, rename, unlink, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const baidu = 'https://data.zz.baidu.com/urls'
const baiduHttp = 'http://data.zz.baidu.com/urls'
const day = () => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format(new Date())
const isCount = value => Number.isSafeInteger(value) && value >= 0

function options() {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: {
      'dry-run': { type: 'boolean' },
      site: { type: 'string', default: 'https://www.northstarvisa.com' },
      url: { type: 'string' },
      api: { type: 'string' },
      state: { type: 'string' },
      limit: { type: 'string', default: '2000' },
      'batch-size': { type: 'string', default: '2000' },
      retries: { type: 'string', default: '2' },
    },
  })
  const token = positionals[0] ?? process.env.BAIDU_TOKEN
  const dryRun = values['dry-run']
  if (positionals.length > 1 || (!dryRun && !token?.trim())) {
    throw new Error('请设置 BAIDU_TOKEN 或使用 --dry-run 预演')
  }
  const site = values.site.replace(/\/+$/, '')
  const api = new URL(values.api ?? baidu)
  // 仅在明确指定百度官方 HTTP 端点时使用明文。证书错误不触发自动降级。
  const explicitHttp = values.api === baiduHttp
  if (explicitHttp && !dryRun) console.warn('风险提示：百度官方 HTTP 端点会明文传输令牌和网址。')
  const homepage = new URL(site)
  if (homepage.origin !== site) throw new Error('--site 应为无路径和参数的站点根地址')
  if (values.state === '') throw new Error('--state 不能为空')
  for (const url of [homepage, api]) {
    const local = ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)
    const allowedHttp = url.protocol === 'http:' && (local || (url === api && explicitHttp))
    if ((url.protocol !== 'https:' && !allowedHttp) ||
        url.username || url.password || url.hash) {
      throw new Error('请使用 HTTPS 站点根地址和推送接口，本机模拟可用 HTTP')
    }
  }
  // 令牌仅进入查询参数，模拟回执与正式记录隔离。
  const target = api.origin + api.pathname
  const filename = target === baidu || explicitHttp ? 'baidu.json' : 'baidu-mock.json'
  if (values.api && !explicitHttp) api.searchParams.set('token', token ?? '')
  else api.search = `?site=${site}&token=${encodeURIComponent(token ?? '')}`
  function number(name, min, max) {
    const n = Number(values[name])
    if (!/^\d+$/.test(values[name]) || !isCount(n) || n < min || n > max) throw new Error(`--${name} 参数无效`)
    return n
  }
  return {
    dryRun, site, target, api,
    file: values.state ? resolve(values.state) : fileURLToPath(new URL('../.seo/' + filename, import.meta.url)),
    single: values.url === undefined ? null : canonical(values.url, site),
    limit: number('limit', 1, Number.MAX_SAFE_INTEGER),
    batchSize: number('batch-size', 1, 2000),
    retries: number('retries', 0, 5),
  }
}

function canonical(loc, site) {
  if (typeof loc !== 'string' || !/^(?:https?:\/\/|\/(?!\/))/i.test(loc) ||
      /[\\?#\x00-\x1f\x7f]|%2f|(?:^|\/)(?:\.|%2e){1,2}(?:\/|$)/i.test(loc)) {
    throw new Error('站点地图地址格式错误')
  }
  const url = new URL(loc, site)
  const path = decodeURIComponent(url.pathname).replace(/\/+$/, '') || '/'
  if (url.origin !== site || url.username || url.password || /[\\?#\x00-\x1f\x7f]|\/\//.test(path) ||
      !/^\/(?:(?:projects|pages|case)\/.+|projects|cases|faq|about|contact|compare)?$/.test(path)) {
    throw new Error('非本站公开页面')
  }
  return site + encodeURI(path)
}

// 使用数据源的更新时间，保留小数秒。XML 中的自动生成日期不能代表一次内容更新。
function version(value) {
  if (value == null) return null
  const match = typeof value === 'string' && value.match(/^(\d{4}-\d\d-\d\d)(?:T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.(\d{1,9}))?(?:Z|[+-]\d\d:\d\d))?$/)
  if (!match || !Number.isFinite(Date.parse(value)) || new Date(match[1]).toISOString().slice(0, 10) !== match[1]) {
    throw new Error('站点地图 lastmod 无效')
  }
  const fraction = match[2]?.replace(/0+$/, '')
  return new Date(value).toISOString().slice(0, 19) + (fraction ? '.' + fraction : '') + 'Z'
}

async function loadSitemap(site) {
  async function get(path) {
    const response = await fetch(site + path, {
      signal: AbortSignal.timeout(15000), redirect: 'manual', headers: { 'Cache-Control': 'no-cache' },
    })
    if (response.status !== 200) throw new Error(`${path} HTTP ${response.status}`)
    return response.text()
  }
  const [source, xml] = await Promise.all([get('/sitemap-urls'), get('/sitemap.xml')])
  const entries = JSON.parse(source)
  if (!Array.isArray(entries) || !entries.length) throw new Error('站点地图数据源为空或格式错误')
  const urls = new Map()
  for (const entry of entries) {
    const url = canonical(entry.loc, site)
    // 旧部署可能同时在两张地图中列出跳转地址。仅阻断新提交，保留历史回执的可读性。
    if (url === site + '/pages/about') throw new Error('站点地图含重定向地址 /pages/about，请先核对 /about')
    const stamp = version(entry.lastmod)
    if (urls.has(url) && urls.get(url) !== stamp) throw new Error(`重复地址的版本冲突 ${url}`)
    urls.set(url, stamp)
  }

  const published = nuxtLocations(xml, site)
  if (published.size !== urls.size || [...urls.keys()].some(url => !published.has(url))) {
    throw new Error('/sitemap.xml 与 /sitemap-urls 地址不一致，请先运行 check-seo.py')
  }
  return urls
}

// 只接受本站 Nuxt 生成的 urlset。完整的 XML 校验和发布范围核对由 check-seo.py 负责。
function nuxtLocations(xml, site) {
  const content = xml.replace(/<!--[\s\S]*?-->/g, '').trim()
  const root = content.match(/^(?:<\?[^<>]*\?>\s*)*<urlset\s+([^<>]+)>([\s\S]*)<\/urlset>$/)
  if (!root || !/\bxmlns=["']http:\/\/www\.sitemaps\.org\/schemas\/sitemap\/0\.9["']/.test(root[1]) || content.includes('<!')) {
    throw new Error('站点地图 XML 格式不符合预期')
  }
  const published = new Set()
  const rest = root[2].replace(/<url>\s*<loc>([^<]+)<\/loc>\s*(?:<(lastmod|changefreq|priority)>[^<]*<\/\2>\s*)*<\/url>/g, (_, loc) => {
    const value = loc.trim().replaceAll('&apos;', "'").replaceAll('&amp;', '&')
    if (!value.startsWith(site + '/')) throw new Error('XML 需要本站绝对 URL')
    published.add(canonical(value, site))
    return ''
  })
  if (rest.trim()) throw new Error('站点地图 XML 存在无法核对的条目')
  return published
}

// 生产任务仅挂载此脚本。在 Nuxt 首屏的 head 中逐标签读属性，排除注释和脚本里的示例字符串。
function indexMetadata(html) {
  // 指令按单词匹配，防止将 noindex 误当作 index。
  const head = html.match(/<head\b[^>]*>([\s\S]*?)<\/head\s*>/i)?.[1] ?? ''
  const canonicalLinks = []
  const tags = /<!--[\s\S]*?-->|<(script|style|title)\b[^>]*>[\s\S]*?<\/\1\s*>|<([a-z][\w:-]*)\b((?:[^>"']|"[^"]*"|'[^']*')*)>/gi
  for (const [, , name, raw] of head.matchAll(tags)) {
    if (!name || !/^(meta|link)$/i.test(name)) continue
    const attrs = Object.create(null)
    for (const [, key, double, single, bare] of raw.matchAll(/([^\s=/>]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/g)) {
      attrs[key.toLowerCase()] = double ?? single ?? bare
    }
    if (name.toLowerCase() === 'link' && attrs.rel?.toLowerCase().split(/\s+/).includes('canonical')) {
      canonicalLinks.push(attrs.href?.replaceAll('&amp;', '&'))
    }
    if (name.toLowerCase() === 'meta' && /^(robots|baiduspider|googlebot|bingbot)$/i.test(attrs.name)
        && /\b(noindex|none)\b/i.test(attrs.content)) return { noindex: true }
  }
  return { canonicalLinks }
}

// 地图快照与页面可能跨越一次下架。预演和提交都检查最终页面，不跟随跳转，也不改写回执。
async function checkCandidate(url, site) {
  const response = await fetch(url, {
    signal: AbortSignal.timeout(15000), redirect: 'manual', headers: { 'Cache-Control': 'no-cache' },
  })
  if (response.status !== 200) throw new Error(url + ' HTTP ' + response.status)
  const { noindex, canonicalLinks } = indexMetadata(await response.text())
  if (noindex || /\b(noindex|none)\b/i.test(response.headers.get('x-robots-tag'))) {
    throw new Error(url + ' 标记了 noindex')
  }
  const loc = canonicalLinks[0]
  if (canonicalLinks.length !== 1 || !loc?.startsWith(site + '/') || (loc !== site + '/' && loc.endsWith('/'))
      || canonical(loc, site) !== url) throw new Error(url + ' 的 canonical 缺失、重复或与页面地址不一致')
}

async function loadState({ file, site, target }) {
  let raw
  try {
    raw = await readFile(file, 'utf8')
  } catch (error) {
    if (error.code === 'ENOENT') return { site, target, sent: {} }
    throw error
  }
  let state
  try {
    state = JSON.parse(raw)
  } catch {
    throw new Error(`无法解析状态文件 ${file}`)
  }
  const { sent, quota } = state
  if (state.site !== site || state.target !== target || !sent || typeof sent !== 'object' || Array.isArray(sent) ||
      Object.entries(sent).some(([url, stamp]) => canonical(url, site) !== url || version(stamp) !== stamp) ||
      (quota && (!isCount(quota.remain) || !/^\d{4}-\d\d-\d\d$/.test(quota.day)))) {
    throw new Error(`状态文件无效或站点、推送接口不匹配 ${file}`)
  }
  return state
}

async function saveState(file, state) {
  const temp = `${file}.${process.pid}.tmp`
  await writeFile(temp, JSON.stringify(state, null, 2) + '\n', { flag: 'wx', mode: 0o600, flush: true })
  try {
    await rename(temp, file)
  } finally {
    await unlink(temp).catch(() => {})
  }
}

async function submit({ api, retries }, batch) {
  for (let attempt = 0; ; attempt++) {
    let response, raw
    try {
      response = await fetch(api, {
        method: 'POST', headers: { 'Content-Type': 'text/plain' }, body: batch.join('\n'),
        redirect: 'manual', signal: AbortSignal.timeout(15000),
      })
      raw = await response.text()
    } catch (error) {
      // 不输出带 token 的请求地址、底层异常或响应原文。
      if (error.cause?.code === 'ERR_TLS_CERT_ALTNAME_INVALID') {
        throw new Error('百度接口的 HTTPS 证书与域名不匹配，已停止提交')
      }
      if (attempt === retries) throw new Error('百度请求超时或网络失败')
      response = undefined
    }
    if (response?.status === 200) {
      let result
      try {
        result = JSON.parse(raw)
      } catch {
        throw new Error('百度响应不是合法 JSON')
      }
      if (!result || result.error || result.error_code) throw new Error('百度返回业务错误，请检查站点、令牌和配额')
      return result
    }
    const status = response?.status
    if (status && status !== 429 && status < 500) {
      let message
      try { message = JSON.parse(raw)?.message } catch {}
      const known = ['site error', 'site init fail', 'empty content', 'over quota', 'token is not valid', 'not found']
      throw new Error(`百度 HTTP ${status}，${known.includes(message) ? message : '请检查站点、令牌和配额'}`)
    }
    if (attempt === retries) throw new Error(`百度 HTTP ${status}，已达重试上限`)
    console.warn(`百度请求失败，即将进行第 ${attempt + 1} 次重试`)
    await sleep(500 * 2 ** attempt)
  }
}

// 只有成功数与逐条拒绝清单能完全对上时，才能确定哪些地址已提交。
function accepted(batch, { success, remain, not_valid = [], not_same_site = [] }, site) {
  const confirmed = new Set(batch)
  if (!isCount(success) || !isCount(remain) || !Array.isArray(not_valid) || !Array.isArray(not_same_site)) {
    throw new Error('百度回执格式异常，未记录本批成功状态')
  }
  for (const url of [...not_valid, ...not_same_site]) {
    if (!confirmed.delete(canonical(url, site))) throw new Error('百度拒绝清单与提交地址不符')
  }
  if (confirmed.size !== success) throw new Error('百度成功数与拒绝清单不符，未记录本批成功状态')
  return confirmed
}

async function run(config) {
  const { site, file, single, limit, batchSize, dryRun } = config
  const state = await loadState(config)
  const urls = await loadSitemap(site)
  if (single && !urls.has(single)) throw new Error('指定地址不在站点地图中')
  const pending = (single ? [single] : [...urls.keys()]).filter(url =>
    !Object.hasOwn(state.sent, url) || (urls.get(url) !== null && state.sent[url] !== urls.get(url)))
  const remain = state.quota?.day === day() ? state.quota.remain : Infinity
  const selected = pending.slice(0, Math.min(limit, remain))
  // 先完成整个选中集合的核对，任一页面异常时不发送首批，限制并发避免压满官网。
  for (let i = 0; i < selected.length; i += 3) {
    await Promise.all(selected.slice(i, i + 3).map(url => checkCandidate(url, site)))
  }
  console.log(`站点地图 ${urls.size} 条，新增或变更 ${pending.length} 条，本次计划 ${selected.length} 条`)
  if (remain === 0 && pending.length) console.log('当天百度剩余配额为 0，保留待提交地址')
  if (dryRun) {
    for (const url of selected) console.log(`[预演] ${url} ${urls.get(url) ?? '无内容时间'}`)
    return
  }

  let pushed = 0
  let available = remain
  while (pushed < selected.length && available > 0) {
    const batch = selected.slice(pushed, pushed + Math.min(batchSize, available))
    const result = await submit(config, batch)
    available = result.remain
    // 即使无法确认部分成功的具体地址，也应遵守平台明确返回的剩余配额。
    if (isCount(available)) state.quota = { day: day(), remain: available }
    let confirmed
    try {
      confirmed = accepted(batch, result, site)
    } catch (error) {
      if (isCount(available)) await saveState(file, state)
      throw error
    }
    for (const url of confirmed) state.sent[url] = urls.get(url)
    await saveState(file, state)
    pushed += confirmed.size
    console.log(`本批成功 ${confirmed.size} 条，百度剩余配额 ${available}`)
    if (confirmed.size !== batch.length) {
      throw new Error('百度拒绝以下地址，请核对后重试\n' + batch.filter(url => !confirmed.has(url)).join('\n'))
    }
  }
  console.log(`成功 ${pushed} 条，待下次提交 ${pending.length - pushed} 条`)
}

async function main() {
  const config = options()
  if (config.dryRun) return run(config)
  // 避免定时与手工任务并发读取旧状态、重复推送。
  await mkdir(dirname(config.file), { recursive: true })
  const lock = config.file + '.lock'
  await writeFile(lock, String(process.pid), { flag: 'wx' })
  try {
    await run(config)
  } finally {
    await unlink(lock)
  }
}

main().catch(error => {
  console.error('推送失败', error.message)
  process.exitCode = 1
})
