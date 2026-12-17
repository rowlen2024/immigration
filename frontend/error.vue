<template>
  <div class="error-page">
    <div class="container error-inner">
      <p class="error-code">{{ statusCode }}</p>
      <h1 class="error-title">{{ titleText }}</h1>
      <p class="error-desc">{{ descText }}</p>

      <div class="error-actions">
        <NuxtLink to="/" class="btn-primary">返回首页</NuxtLink>
        <NuxtLink to="/projects" class="btn-outline">浏览移民项目</NuxtLink>
        <NuxtLink to="/contact" class="error-link">联系我们</NuxtLink>
      </div>

      <nav class="error-links" aria-label="热门入口">
        <NuxtLink to="/projects">移民项目总览</NuxtLink>
        <NuxtLink to="/cases">客户成功案例</NuxtLink>
        <NuxtLink to="/faq">常见问题</NuxtLink>
        <NuxtLink to="/about">关于我们</NuxtLink>
      </nav>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { NuxtError } from '#app'

const props = defineProps<{ error: NuxtError }>()

const statusCode = computed(() => Number(props.error?.statusCode) || 500)

const { siteConfig } = useMygoSiteConfig()
const siteName = computed(() => siteConfig.value?.site_name?.trim() || '')

const titleText = computed(() => {
  if (statusCode.value === 404) return '页面不存在或已迁移'
  if (statusCode.value === 410) return '该页面已永久移除'
  return '服务暂时不可用'
})

const descText = computed(() => {
  if (statusCode.value === 404) {
    return '您访问的页面可能已被更新、合并或删除。可以从下面的入口继续浏览，或直接联系我们获取一对一方案建议。'
  }
  if (statusCode.value === 410) {
    return '该内容已永久下线。若您在旧链接中寻找的信息已迁移至新的项目页面，可从下方入口进入。'
  }
  return '服务器出现了一点小状况，请稍后重试。若问题持续存在，欢迎直接联系我们。'
})

/**
 * 错误页必须 noindex。
 * 搜索引擎会把无 noindex 的 404 页当作正常内容收录，形成软 404（soft 404），
 * 稀释站点质量并占用抓取配额。
 */
useHead({
  title: () => `${statusCode.value} ${titleText.value}${siteName.value ? ` - ${siteName.value}` : ''}`,
  meta: [
    { name: 'robots', content: 'noindex, follow' },
    { name: 'description', content: descText.value },
  ],
  link: [{ rel: 'canonical', href: '/' }],
})

useSeo({
  title: () => `${statusCode.value} ${titleText.value}`,
  description: () => descText.value,
  robots: 'noindex, follow',
  canonicalPath: '/',
})
</script>

<style scoped>
.error-page {
  min-height: 60vh;
  display: flex;
  align-items: center;
  padding: 80px 0 100px;
  background: var(--color-bg-subtle, #f7f9fc);
}

.error-inner {
  max-width: 680px;
  text-align: center;
}

.error-code {
  font-family: var(--font-serif);
  font-size: clamp(64px, 10vw, 120px);
  font-weight: 700;
  line-height: 1;
  color: var(--color-primary);
  opacity: 0.16;
  margin-bottom: 8px;
}

.error-title {
  font-family: var(--font-serif);
  font-size: clamp(24px, 3.2vw, 36px);
  font-weight: 700;
  color: var(--text-primary);
  margin-bottom: 16px;
}

.error-desc {
  font-size: 16px;
  line-height: 1.9;
  color: var(--text-secondary);
  margin-bottom: 36px;
}

.error-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 16px;
  margin-bottom: 48px;
}

.error-link {
  color: var(--color-primary);
  font-size: 15px;
  text-decoration: underline;
  text-underline-offset: 4px;
}

.error-links {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 12px 28px;
  padding-top: 28px;
  border-top: 1px solid var(--color-border, #e5e9f0);
}

.error-links a {
  font-size: 14px;
  color: var(--text-secondary);
  transition: color 0.2s ease;
}

.error-links a:hover {
  color: var(--color-primary);
}
</style>
