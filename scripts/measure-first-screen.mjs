// 对同一组公开页面做冷缓存测量。可传入两个站点地址，交替测量优化前后的生产构建。
import assert from 'node:assert/strict'
import { createRequire } from 'node:module'

const [project, article, ...origins] = process.argv.slice(2)
assert(project?.startsWith('/projects/') && article?.startsWith('/pages/') && origins.length,
  '用法 node scripts/measure-first-screen.mjs /projects/项目 /pages/文章 http://localhost:3000 [对照站点]')
const { chromium } = createRequire(new URL('../frontend/package.json', import.meta.url))('playwright-core')
const duration = 4500 // 首页每 5 秒切换一次，截取首次轮播之前的表现。
const devices = {
  desktop: { width: 1440, height: 960 },
  mobile: { width: 390, height: 844 },
}

async function measure(browser, url, device) {
  const mobile = device === 'mobile'
  const page = await browser.newPage({
    viewport: devices[device], locale: 'zh-CN', deviceScaleFactor: mobile ? 2 : 1, isMobile: mobile, hasTouch: mobile,
  })
  try {
    const cdp = await page.context().newCDPSession(page)
    await cdp.send('Network.enable')
    await cdp.send('Network.setBlockedURLs', {
      urls: ['*://*.googletagmanager.com/*', '*://hm.baidu.com/*', '*://*.google-analytics.com/*'],
    })
    await cdp.send('Network.emulateNetworkConditions', {
      offline: false, latency: 40, downloadThroughput: 1250000, uploadThroughput: 500000,
    })
    await cdp.send('Emulation.setCPUThrottlingRate', { rate: mobile ? 4 : 1 })

    // 跨域字体的 Resource Timing 可能不公开传输量。用 CDP 统计实际接收的字节，排除缓存复用。
    const bytes = new Map()
    let end
    cdp.on('Network.requestWillBeSent', ({ type, timestamp }) => {
      if (type === 'Document') end ??= timestamp + duration / 1000
    })
    cdp.on('Network.dataReceived', ({ requestId, timestamp, encodedDataLength }) => {
      if (timestamp <= end) bytes.set(requestId, (bytes.get(requestId) ?? 0) + encodedDataLength)
    })
    cdp.on('Network.loadingFinished', ({ requestId, timestamp, encodedDataLength }) => {
      if (timestamp <= end) bytes.set(requestId, encodedDataLength)
    })
    await page.addInitScript(limit => {
      window.firstScreen = { lcp: 0, cls: 0 }
      new PerformanceObserver(list => {
        for (const entry of list.getEntries()) {
          if (entry.startTime <= limit) window.firstScreen.lcp = entry.startTime
        }
      }).observe({ type: 'largest-contentful-paint', buffered: true })
      // 整个观察期短于 5 秒，按相邻位移间隔 1 秒切分，保留最高分。
      let last = 0
      let score = 0
      new PerformanceObserver(list => {
        for (const entry of list.getEntries()) {
          if (entry.hadRecentInput || entry.startTime > limit) continue
          if (entry.startTime - last >= 1000) score = 0
          last = entry.startTime
          score += entry.value
          window.firstScreen.cls = Math.max(window.firstScreen.cls, score)
        }
      }).observe({ type: 'layout-shift', buffered: true })
    }, duration)

    const response = await page.goto(url, { waitUntil: 'domcontentloaded' })
    assert.equal(response.status(), 200, url)
    await page.waitForFunction(limit => performance.now() >= limit + 200, duration)
    const { lcp, cls, css } = await page.evaluate(limit => ({
      ...window.firstScreen,
      css: performance.getEntriesByType('resource').filter(entry => entry.startTime <= limit &&
        entry.renderBlockingStatus === 'blocking' && /\.css(?:\?|$)/.test(entry.name)).length,
    }), duration)
    assert(lcp > 0, url + ' 在观察期内没有 LCP 样本')
    const transfers = [...bytes.values()].filter(n => n > 0)
    return {
      requests: transfers.length,
      KiB: Math.round(transfers.reduce((a, b) => a + b, 0) / 1024),
      css, LCP: Math.round(lcp), CLS: +cls.toFixed(4),
    }
  } finally {
    await page.context().close()
  }
}

const browser = await chromium.launch(process.env.CHROME_PATH ? { executablePath: process.env.CHROME_PATH } : { channel: 'chrome' })
try {
  console.log('Chrome', browser.version(), project, article)
  const summary = []
  for (const device of Object.keys(devices)) {
    for (const [page, path] of Object.entries({ home: '/', project, article })) {
      const samples = new Map(origins.map(origin => [origin, []]))
      for (let run = 1; run <= 3; run++) {
        for (const [origin, rows] of samples) {
          const row = await measure(browser, new URL(path, origin).href, device)
          console.log(origin, device, page, run, row)
          rows.push(row)
        }
      }
      for (const [origin, rows] of samples) {
        const medians = Object.keys(rows[0]).map(key => [key, rows.map(row => row[key]).sort((a, b) => a - b)[1]])
        summary.push({ origin, device, page, ...Object.fromEntries(medians) })
      }
    }
  }
  console.table(summary)
} finally {
  await browser.close()
}
