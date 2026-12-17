#!/usr/bin/env node
/**
 * 百度搜索资源平台 —— 普通收录 API 推送脚本。
 *
 * 用法:
 *   node scripts/baidu-push.mjs <token>                       # 推送全站 sitemap
 *   node scripts/baidu-push.mjs <token> --limit 200           # 分批推送
 *   node scripts/baidu-push.mjs <token> --url https://.../page # 只推送指定 URL
 *
 * token 获取路径: 百度搜索资源平台 → 链接提交 → 普通收录 → API 提交
 *
 * ⚠️ 退出码：
 *   0 = 推送成功
 *   1 = 推送失败（HTTP 状态非 200 / 业务 error_code 非 0 / token 失效）
 *   这样在 CI / 定时任务里才能真正发现推送失败，
 *   不会出现「令牌已失效但脚本返回 0」的情况。
 *
 * 依赖: 仅 Node 内置模块。
 */

const args = process.argv.slice(2)
const token = args.find((a) => !a.startsWith('--') && a !== 'baidu-push.mjs')
const getArg = (name, fallback) => {
  const i = args.indexOf(`--${name}`)
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback
}

const SITE_URL = getArg('site', 'https://www.northstarvisa.com').replace(/\/+$/, '')
const LIMIT = Number(getArg('limit', '2000'))
const SINGLE = getArg('url', '')
// 推送接口地址做成可覆盖：默认是百度的正式地址，
// 联调 / 自测时可用 --api 指向 mock 服务。
const PUSH_API = getArg(
  'api',
  'https://data.zz.baidu.com/urls?site=' + SITE_URL + '&token='
)

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function fetchSitemapUrls() {
  const res = await fetch(`${SITE_URL}/sitemap.xml`, {
    headers: { 'User-Agent': 'Mozilla/5.0 (compatible; NorthstarVisa-SEO/1.0)' },
  })
  // 🚨 sitemap 拉取失败必须直接报错，不能当作「0 条 URL」继续跑 ——
  //    否则会以退出码 0 结束，看起来像推送成功。
  if (!res.ok) {
    throw new Error(`拉取 sitemap 失败：HTTP ${res.status} ${res.statusText}`)
  }
  const xml = await res.text()
  return [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => m[1].trim())
}

async function push(urls) {
  if (!urls.length) {
    console.log('没有待推送的 URL')
    return { success: 0, remain: 0, not_same_site: 0 }
  }

  const res = await fetch(PUSH_API + token, {
    method: 'POST',
    headers: { 'Content-Type': 'text/plain' },
    body: urls.join('\n'),
  })
  // 🚨 必须检查 HTTP 状态码：
  //    token 失效时百度返回 HTTP 400（而不是 200），
  //    旧版脚本不检查状态，直接 res.json()，
  //    解析失败抛错也只在部分情况下被 catch 到 ——
  //    实际表现是「推送失败但退出码 0」，CI / 定时任务完全看不出来。
  const raw = await res.text()
  if (!res.ok) {
    throw new Error(
      `推送失败：HTTP ${res.status} ${res.statusText}\n` +
      `  响应内容：${raw.slice(0, 500)}\n` +
      `  常见原因：token 失效 / 站点未验证 / 配额用尽`
    )
  }

  let body
  try {
    body = JSON.parse(raw)
  } catch {
    throw new Error(`推送失败：响应不是合法 JSON\n  原始内容：${raw.slice(0, 500)}`)
  }

  // 🚨 必须检查业务错误码：
  //    百度在 HTTP 200 的情况下也会用 error_code 表示业务失败
  //    （如 401 token 失效、400 postBody 格式错误、404 站点不存在）。
  if (body.error_code !== undefined && body.error_code !== 0) {
    throw new Error(
      `推送失败：error_code=${body.error_code} ${body.error_msg || ''}`
    )
  }

  console.log(`推送 ${urls.length} 条 →`, body)
  return body
}

async function main() {
  if (!token) {
    console.error('用法: node scripts/baidu-push.mjs <token> [--limit 2000] [--url <单条URL>]')
    process.exit(1)
  }

  let urls
  if (SINGLE) {
    urls = [SINGLE]
    console.log(`单条推送: ${SINGLE}`)
  } else {
    urls = (await fetchSitemapUrls()).slice(0, LIMIT)
    console.log(`从 sitemap 取到 ${urls.length} 条待推送 URL`)
    if (!urls.length) {
      throw new Error('sitemap 里没有解析到任何 URL，推送中止')
    }
  }

  let pushed = 0
  let remain = 0
  for (let i = 0; i < urls.length; i += 2000) {
    const batch = urls.slice(i, i + 2000)
    const result = await push(batch)
    pushed += result.success ?? 0
    remain = result.remain ?? remain
    if (i + 2000 < urls.length) await sleep(2000)
  }

  console.log(`\n完成：成功 ${pushed} 条，剩余配额 ${remain}`)
  console.log('提示: 百度「剩余配额」按站点每日计算，普通收录配额通常为当天剩余量。')
}

main().catch((e) => {
  console.error('推送失败:', e.message)
  process.exit(1)
})
