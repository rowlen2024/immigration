import type { PaginatedSelectRequest, PaginatedSelectResult } from '~/types/paginated-select';

/** 工作稿复审和写作都只允许选择已发布项目，不改变页面关联。 */
export function useWritingProjects(allowed: ComputedRef<boolean>) {
  const api = useApi();
  const projectIds = ref<number[]>([]);
  const projectNames = new Map<number, string>();
  let request: AbortController | undefined;
  onScopeDispose(() => request?.abort());
  watch(allowed, ok => {
    if (!ok) {
      request?.abort();
      projectIds.value = [];
      projectNames.clear();
    }
  });
  async function loadOptions({ page, perPage, keyword }: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> {
    if (!allowed.value) return { items: [], total: 0 };
    request?.abort();
    const controller = request = new AbortController();
    const timer = setTimeout(() => controller.abort(), 10000);
    try {
      const data = await api<{ items: { id: number; name: string }[]; total: number }>('/projects/options', {
        query: { page, per_page: perPage, name: keyword }, retry: 0, signal: controller.signal,
      });
      if (!allowed.value || controller.signal.aborted) return { items: [], total: 0 };
      for (const row of data.items) projectNames.set(row.id, row.name);
      return { items: data.items.map(row => ({ value: row.id, label: row.name })), total: data.total };
    } finally {
      clearTimeout(timer);
    }
  }
  return { projectIds, projectNames, loadOptions };
}
