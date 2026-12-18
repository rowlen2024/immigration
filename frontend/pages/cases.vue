<template>
  <div class="cases-page">
    <div class="container">
      <ProjectBreadcrumb :items="breadcrumbs" />

      <h1 class="page-title">北极星移民客户成功案例</h1>
      <p class="page-subtitle">浏览北极星移民不同项目的客户案例，了解申请背景、办理路径与获批结果。</p>

      <div v-if="initialLoading" class="page-skeleton-wrapper"><PageSkeleton variant="cards" :count="6" /></div>

      <div v-else-if="loadError && items.length === 0" class="error-state">{{ loadError }}</div>

      <div v-else class="cases-grid">
        <CaseCard
          v-for="item in items"
          :key="item.id"
          :slug="item.slug"
          :name="item.name"
          :country="item.country"
          :project="item.project || undefined"
          :summary="item.summary"
          :image="item.image"
          :image-variants="item.imageVariants"
          :show-result="true"
          result-text="成功获批"
        />
      </div>

      <div v-if="loadingMore" class="page-skeleton-wrapper" style="margin-top: 32px;">
        <PageSkeleton variant="cards" :count="3" />
      </div>

      <div v-if="allLoaded && items.length > 0" class="end-of-list">已加载全部案例</div>

      <div v-if="!initialLoading && items.length === 0 && !loadError" class="empty-state">
        暂无成功案例展示
      </div>

      <div ref="sentinel" class="scroll-sentinel"></div>
    </div>
  </div>
</template>

<script setup lang="ts">
import type { ImageVariantInfo } from '~/utils/image'
import { HOME_BREADCRUMB } from '~/utils/breadcrumb'
import { buildItemListJsonLd, toJsonLdScripts } from '~/utils/jsonld'

/** 案例列表的稳定面包屑路径。 */
const breadcrumbs = [
  HOME_BREADCRUMB,
  { label: '成功案例', href: '/cases' },
]

useSeo({ title: '成功案例', breadcrumbs })

// 列表页结构化数据：便于搜索结果以列表富摘要展示案例。
//
// ⚠️ 这个 useHead 必须放在 items 声明【之后】。
//    useHead 传入响应式回调时，客户端（hydration 后）会立即求值一次，
//    此时若 items 还没声明，会触发 TDZ 错误：
//      ReferenceError: Cannot access 'items' before initialization
//    SSR 路径不报错（服务端在 setup 结束后才解析 head），
//    所以只检查 SSR 输出发现不了这个问题。
const { siteConfig } = useMygoSiteConfig()

interface ApiCaseItem {
  id: number
  slug: string
  name: string
  country_from: string
  photo_url: string
  photo_variants?: Record<string, ImageVariantInfo>
  content: string
  project?: { name: string }
}

interface CasesResponse {
  data: ApiCaseItem[]
  pagination?: {
    page: number
    per_page: number
    total: number
  }
}

interface CaseItem {
  id: string
  slug: string
  name: string
  country: string
  project: string
  summary: string
  image: string
  imageVariants?: Record<string, ImageVariantInfo>
}

import { stripHtml } from '~/utils/html'

const PER_PAGE = 12
const page = ref(1)
const items = ref<CaseItem[]>([])
const totalCount = ref(0)
const loadingMore = ref(false)
const sentinel = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | null = null

// items 声明之后再注册列表结构化数据（见上方注释里的 TDZ 说明）。
useHead(() => {
  const list = (items.value ?? []).filter(item => item?.name && item?.slug)
  if (!list.length) return {}

  const base = siteConfig.value?.canonical_base || ''

  return {
    script: toJsonLdScripts(
      buildItemListJsonLd({
        name: `${siteConfig.value?.site_name?.trim() || ''}客户成功案例`.trim(),
        items: list.map(item => ({
          name: item.name,
          url: base ? `${base}/case/${item.slug}` : `/case/${item.slug}`,
          image: item.image,
        })),
      }),
    ),
  }
})

function mapCase(api: ApiCaseItem): CaseItem {
  return {
    id: String(api.id),
    slug: api.slug,
    name: api.name,
    country: api.country_from,
    project: api.project?.name ?? '',
    summary: stripHtml(api.content),
    image: api.photo_url,
    imageVariants: api.photo_variants,
  }
}

usePublicDataFreshness([{ versionKey: 'public:cases:list', dataKey: 'public:cases:list:page1' }])

onMounted(() => {
  observer = new IntersectionObserver(
    (entries) => {
      if (entries[0]?.isIntersecting) loadMore()
    },
    { rootMargin: '200px' },
  )
  if (sentinel.value) observer.observe(sentinel.value)
})

onUnmounted(() => {
  observer?.disconnect()
})

const { data: firstPageResponse, pending, error: fetchError } = await useFetch<CasesResponse>(
  () => `/api/v1/cases?page=1&per_page=${PER_PAGE}`,
  {
    key: 'public:cases:list:page1',
  },
)

watch(firstPageResponse, (body) => {
  items.value = (body?.data ?? []).map(mapCase)
  totalCount.value = body?.pagination?.total ?? 0
  page.value = 1
}, { immediate: true })

const initialLoading = computed(() => pending.value && items.value.length === 0)
const allLoaded = computed(() => items.value.length >= totalCount.value && totalCount.value > 0)
const loadError = computed(() => computedError.value)
const computedError = computed(() => (fetchError.value ? '加载失败，请刷新重试' : null))

async function loadMore() {
  if (loadingMore.value || pending.value || !firstPageResponse.value || allLoaded.value) return
  const firstPage = firstPageResponse.value
  loadingMore.value = true
  const nextPage = page.value + 1
  try {
    const body = await $fetch<CasesResponse>(`/api/v1/cases?page=${nextPage}&per_page=${PER_PAGE}`)
    if (firstPage !== firstPageResponse.value) return
    const newItems = (body.data ?? []).map(mapCase)
    items.value.push(...newItems)
    totalCount.value = body.pagination?.total ?? totalCount.value
    page.value = nextPage
  } catch {
    // silent retry on next scroll
  } finally {
    loadingMore.value = false
  }
}

</script>

<style scoped>
.page-title {
  font-size: var(--text-3xl);
  font-weight: 700;
  color: var(--color-text);
  margin-bottom: 12px;
}

.page-subtitle {
  font-size: var(--text-base);
  color: var(--color-text-muted);
  margin-bottom: 40px;
}

.cases-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 32px;
  margin-bottom: 0;
}

.error-state,
.empty-state {
  text-align: center;
  padding: 80px 20px;
  color: var(--color-text-muted);
  font-size: 16px;
}

.error-state {
  color: var(--color-danger);
}

.end-of-list {
  text-align: center;
  padding: 40px 20px;
  color: var(--text-light);
  font-size: 14px;
}

.scroll-sentinel {
  height: 1px;
}

@media (max-width: 1023px) {
  .cases-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 767px) {
  .cases-grid {
    grid-template-columns: 1fr;
  }

  .page-title {
    font-size: 28px;
  }
}
</style>
