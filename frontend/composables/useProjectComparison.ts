interface ProjectChoice {
  slug: string
  title: string
}

interface ProjectOption {
  slug: string
  name: string
}

export async function fetchComparisonOptions(signal: AbortSignal) {
  const projects: ProjectOption[] = []
  const perPage = 500
  for (let page = 1; ; page++) {
    const { data, pagination } = await $fetch<{ data: ProjectOption[] | null; pagination?: { total: number } }>(
      '/api/v1/projects/options', { query: { page, per_page: perPage }, signal },
    )
    if (!data?.length) return projects
    projects.push(...data)
    if (!pagination || page * perPage >= pagination.total) return projects
  }
}

// 同一次选择可跨筛选、类目和详情。只在恢复已有选择或版本变化时复核，
// 不能用当前卡片列表判断其他分页或类目里的项目是否仍然公开。
export function useCheckedProjectComparison() {
  const comparison = useProjectComparison()
  const { selection } = comparison
  const key = 'public:comparison-selection:options'
  usePublicDataFreshness([{ versionKey: 'public:projects:list', dataKey: key }])
  const { data, error } = useLazyAsyncData(key, (_app, { signal }) =>
    selection.value.length ? fetchComparisonOptions(signal) : Promise.resolve(null),
  { server: false, immediate: selection.value.length > 0 })
  watch([data, error], ([options, issue]) => {
    if (!options && !issue) return
    const names = new Map(options?.map(project => [project.slug, project.name]))
    selection.value = selection.value.flatMap(({ slug }) => {
      const title = names.get(slug)
      return title ? [{ slug, title }] : []
    })
  })
  return comparison
}

export function useProjectComparison() {
  const selection = useState<ProjectChoice[]>('public:comparison-selection', () => [])
  const isFull = computed(() => selection.value.length >= 2)
  const isSelected = (slug: string) => selection.value.some(project => project.slug === slug)
  const compareTo = computed(() => ({
    path: '/compare',
    query: { a: selection.value[0]?.slug, b: selection.value[1]?.slug },
  }))

  function remove(slug: string) {
    selection.value = selection.value.filter(project => project.slug !== slug)
  }

  function toggle(project: ProjectChoice) {
    if (isSelected(project.slug)) remove(project.slug)
    else if (!isFull.value) selection.value = [...selection.value, project]
  }

  return { selection, isFull, isSelected, compareTo, remove, toggle }
}
