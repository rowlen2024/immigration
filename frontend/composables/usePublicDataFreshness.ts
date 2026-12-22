type PublicVersionsResponse = {
  data?: Record<string, string>
}

type PublicFreshnessKey = string | {
  versionKey: string
  dataKey?: string
}

type PublicFreshnessKeys = PublicFreshnessKey[] | Ref<PublicFreshnessKey[]> | (() => PublicFreshnessKey[])

type FreshnessEntry = {
  versionKey: string
  dataKey: string
}

let pendingEntries = new Map<string, FreshnessEntry>()
let flushTimer: ReturnType<typeof setTimeout> | null = null
let inflight: Promise<void> | null = null
const CHECK_DEDUPE_MS = 5_000

const resolveFreshnessEntries = (keys: PublicFreshnessKeys): FreshnessEntry[] => {
  const value = typeof keys === 'function' ? keys() : unref(keys)
  const entries = (value || [])
    .filter(Boolean)
    .map((item) => {
      if (typeof item === 'string') {
        return { versionKey: item, dataKey: item }
      }
      return { versionKey: item.versionKey, dataKey: item.dataKey || item.versionKey }
    })
    .filter((item) => item.versionKey && item.dataKey)

  return Array.from(new Map(entries.map((item) => [`${item.versionKey}:${item.dataKey}`, item])).values())
}

const scheduleFreshnessCheck = (
  initialKeys: ReadonlySet<string>,
  entries: FreshnessEntry[],
  routeKey: string,
  force: boolean,
  resumed: boolean,
  versions: Ref<Record<string, string>>,
  refreshing: Ref<Record<string, boolean>>,
  checked: Ref<Record<string, number>>,
) => {
  const now = Date.now()
  for (const entry of entries) {
    const checkKey = `${routeKey}:${entry.versionKey}:${entry.dataKey}`
    const lastCheckedAt = checked.value[checkKey] || 0
    if (!force && !resumed && now - lastCheckedAt < CHECK_DEDUPE_MS) continue
    pendingEntries.set(`${entry.versionKey}:${entry.dataKey}`, entry)
    checked.value[checkKey] = now
  }

  if (pendingEntries.size === 0 || flushTimer) return

  flushTimer = setTimeout(() => {
    flushTimer = null
    inflight = flushFreshnessQueue(initialKeys, force, versions, refreshing).finally(() => {
      inflight = null
    })
  }, 0)
}

const flushFreshnessQueue = async (
  initialKeys: ReadonlySet<string>,
  force: boolean,
  versions: Ref<Record<string, string>>,
  refreshing: Ref<Record<string, boolean>>,
) => {
  if (inflight) await inflight

  const entries = Array.from(pendingEntries.values())
  pendingEntries.clear()
  if (entries.length === 0) return

  const versionKeys = Array.from(new Set(entries.map((entry) => entry.versionKey)))
  try {
    const response = await $fetch<PublicVersionsResponse>('/api/v1/public-versions', {
      query: { keys: versionKeys.join(',') },
    })
    const freshVersions = response?.data || {}
    const versionKeysWithFreshValue = versionKeys.filter((key) => freshVersions[key])
    const changedDataKeys = entries
      .filter((entry) => {
        const next = freshVersions[entry.versionKey]
        if (!next || refreshing.value[entry.dataKey]) return false
        const previous = versions.value[entry.versionKey]
        return force
          || (previous !== undefined && previous !== next)
          || (previous === undefined && initialKeys.has(entry.dataKey))
      })
      .map((entry) => entry.dataKey)

    if (changedDataKeys.length === 0) {
      for (const key of versionKeysWithFreshValue) versions.value[key] = freshVersions[key]
      return
    }

    const uniqueDataKeys = Array.from(new Set(changedDataKeys))
    for (const key of uniqueDataKeys) refreshing.value[key] = true
    try {
      await refreshNuxtData(uniqueDataKeys)
      for (const key of versionKeysWithFreshValue) versions.value[key] = freshVersions[key]
    } finally {
      for (const key of uniqueDataKeys) refreshing.value[key] = false
    }
  } catch {
    // Freshness checks should never break page rendering.
  }
}

/** 在 SSR 取回配置时绑定实际的版本，防止渲染期间发生保存后把新版本配给旧内容。 */
export function usePublicSnapshot(key: 'public:home' | 'public:site-config') {
  const versions = useState<Record<string, string>>('public-data-versions', () => ({}))
  // 仅首屏需要登记。客户端刷新仍在整组请求完成后统一推进版本。
  return ({ response }: { response: Response }) => {
    if (import.meta.server) {
      const version = response.headers.get('X-Public-Version')
      if (version) versions.value[key] = version
    }
  }
}

export const usePublicDataFreshness = (keys: PublicFreshnessKeys) => {
  const nuxtApp = useNuxtApp()
  const route = useRoute()
  const versions = useState<Record<string, string>>('public-data-versions', () => ({}))
  const refreshing = useState<Record<string, boolean>>('public-data-refreshing', () => ({}))
  const checked = useState<Record<string, number>>('public-data-checked', () => ({}))

  if (import.meta.server) {
    // Layout and page components register independently. Keep their keys on
    // this request only and populate the initial versions before serialization.
    const context = nuxtApp.ssrContext?.event.context
    if (!context) return
    let keysForRequest: Set<string> | undefined = context.mygoVersionKeys
    if (!keysForRequest) {
      const batch = new Set<string>()
      context.mygoVersionKeys = keysForRequest = batch
      nuxtApp.hook('app:rendered', async () => {
        const missing = [...batch].filter(key => !versions.value[key])
        if (!missing.length) return
        try {
          const response = await $fetch<PublicVersionsResponse>('/api/v1/public-versions', {
            query: { keys: missing.join(',') },
          })
          for (const key of missing) {
            const value = response?.data?.[key]
            if (value) versions.value[key] = value
          }
        } catch {
          // A missing baseline is retried on the client without breaking SSR.
        }
      })
    }
    for (const entry of resolveFreshnessEntries(keys)) keysForRequest.add(entry.versionKey)
    return
  }

  // 版本基线缺失时仅重取初始 SSR 数据。客户端导航刚加载的结果也会写入
  // payload.data，不能依据异步检查返回时的 payload 判断数据来自 SSR。
  const initialKeys = useState('public-ssr-keys', () =>
    new Set(nuxtApp.isHydrating ? Object.keys(nuxtApp.payload.data) : []),
  )
  const check = (resumed = false) => {
    const entries = resolveFreshnessEntries(keys)
    if (entries.length === 0) return
    scheduleFreshnessCheck(initialKeys.value, entries, route.fullPath, route.query.fresh === '1', resumed, versions, refreshing, checked)
  }

  // 页面切回时即使刚刚检查过，也重新验证发布状态。只有版本变化才刷新数据。
  const handleFocus = () => check(true)
  const handleVisibilityChange = () => {
    if (document.visibilityState === 'visible') check(true)
  }
  const handlePageShow = (event: PageTransitionEvent) => {
    if (event.persisted) check(true)
  }

  onMounted(() => {
    check()
    window.addEventListener('focus', handleFocus)
    window.addEventListener('pageshow', handlePageShow)
    document.addEventListener('visibilitychange', handleVisibilityChange)
  })

  onUnmounted(() => {
    window.removeEventListener('focus', handleFocus)
    window.removeEventListener('pageshow', handlePageShow)
    document.removeEventListener('visibilitychange', handleVisibilityChange)
  })
  watch(() => resolveFreshnessEntries(keys).map((entry) => `${entry.versionKey}:${entry.dataKey}`).join(','), () => check())
  watch(() => route.fullPath, () => check())
}
