import type { Ref } from 'vue'

// 只检查详情主请求。推荐、关联列表等独立请求失败时仍展示正文。
export function usePublicDetailError(
  status: Ref<string>,
  error: Ref<{ statusCode?: number } | null | undefined>,
  hasDetail: () => boolean,
) {
  const failure = computed(() => {
    if (status.value === 'error') {
      const code = error.value?.statusCode
      return code && code >= 400 && code < 600 ? code : 502
    }
    // 代理即使返回 200，也不能把空响应或错误信封当作详情。
    return status.value === 'success' && !hasDetail() ? 502 : null
  })

  function detailError(statusCode: number) {
    return createError({
      statusCode,
      message: statusCode === 404 ? '页面不存在或已迁移' : '服务暂时不可用',
      fatal: true,
    })
  }

  if (failure.value) throw detailError(failure.value)
  // 同一页面切换 slug 或公开版本刷新时，setup 不一定重新执行。
  watch(failure, (code) => {
    if (code) showError(detailError(code))
  })
}
