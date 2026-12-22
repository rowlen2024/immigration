/**
 * SSR 期间 API 代理中间件
 * Nuxt 服务端渲染时 useFetch('/api/...') 是进程内请求，
 * 不经过 nginx/Vite 反向代理，需要此中间件转发到 Go 后端。
 */

// server tsconfig doesn't include @types/node — declare process manually
declare const process: { env: Record<string, string | undefined> }

export default defineEventHandler(async (event) => {
  const path = event.path
  if (!path.startsWith('/api/')) return
  // 经 Nitro 访问公开接口时与 Go 的缓存策略保持一致。
  if (event.method === 'GET' && /^\/api\/v1\/(?!(?:admin|auth|health)(?:\/|\?|$))/.test(path)) {
    setResponseHeader(event, 'Cache-Control', 'no-store')
  }

  const backend = process.env.BACKEND_URL || 'http://localhost:8080'
  const start = Date.now()

  try {
    const response = await $fetch.raw(event.path, {
      baseURL: backend,
      method: event.method,
      query: getQuery(event),
      headers: getHeaders(event) as any,
      body: event.method !== 'GET' && event.method !== 'HEAD'
        ? await readBody(event).catch(() => undefined)
        : undefined,
    })
    const ms = Date.now() - start
    console.log(`[SSR API] [${start}] ${event.method} ${event.path} → ${backend} [${ms}ms]`)
    // 首页和网站设置的内容与版本来自同一次读取，SSR 不再事后查询并绑定其他版本。
    const version = response.headers.get('X-Public-Version')
    if (version) setResponseHeader(event, 'X-Public-Version', version)
    return response._data
  } catch (err: any) {
    const ms = Date.now() - start
    console.error(`[SSR API] [${start}] ${event.method} ${event.path} → ${backend} 失败 [${ms}ms]:`, err.message)
    throw err
  }
})
