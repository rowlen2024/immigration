// v-html 内的图片没有 Vue 错误处理器。变体失败时交给原有 src，单张图片只回退一次。
export default defineNuxtPlugin((app) => {
  const selector = ':is(.case-content, .page-content) img[srcset]'
  function onError(event: Event) {
    if (event.target instanceof HTMLImageElement && event.target.matches(selector)) {
      event.target.removeAttribute('srcset')
    }
  }

  document.addEventListener('error', onError, true)
  app.vueApp.onUnmount(() => document.removeEventListener('error', onError, true))
  app.hook('app:mounted', () => {
    // SSR 图片可能在 JS 接管前就已加载失败。
    for (const img of document.querySelectorAll<HTMLImageElement>(selector)) {
      if (img.complete && !img.naturalWidth) img.removeAttribute('srcset')
    }
  })
})
