/**
 * 移除框架标识（x-powered-by: Nuxt）。
 *
 * 注意：必须改 render:response 回调里的 response.headers，而不是
 * event.node.res。Nuxt 的 renderer 把 "x-powered-by": "Nuxt" 放在返回值的
 * headers 对象里，Nitro 会在这之后才把它合并到实际响应上，
 * 此时对 res 做 removeHeader 已经太晚。
 */
export default defineNitroPlugin((nitroApp) => {
  nitroApp.hooks.hook('render:response', (response, { event }) => {
    if (response.headers) {
      delete response.headers['x-powered-by']
      delete response.headers['server']
    }

    const headers = event.node.res
    headers.removeHeader('x-powered-by')
    headers.removeHeader('server')
  })
})
