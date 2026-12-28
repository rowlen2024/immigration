import { aiRequestId } from '~/utils/ai-request-id';
import { correctionError, inProgress, type CorrectionTask, type CorrectionList, type CorrectionSelection,
  type CorrectionReport, type CorrectionDraft, type CorrectionFinding, type CorrectionStatus } from '~/utils/ai-corrections';

const root = '/admin/ai-corrections';
const taskPath = (id: number) => '/tasks/' + id;

export function useCorrections() {
  const api = useApi();
  const { loaded, hasPermission, loadPermissions } = usePermissions();
  const auth = useAdminSeoSession();
  const owner = auth.session.value;
  const allowed = computed(() => loaded.value && auth.session.value === owner
    && ['ai:seo', 'ai:body', 'pages:read', 'pages:write'].every(hasPermission));
  let controller = new AbortController();
  const active = () => allowed.value && auth.valid(owner) && !controller.signal.aborted;
  watch(allowed, value => {
    if (!value) controller.abort();
    else controller = new AbortController();
  }, { flush: 'sync' });
  onScopeDispose(() => controller.abort());

  // 注销、权限变更或路由卸载后，不把上一个会话的结果交给表单。
  async function request<T>(path: string, options: { method?: 'POST'; body?: object; query?: object } = {}) {
    const { signal } = controller;
    if (!active()) throw new Error('会话已失效');
    try {
      const data = await api<T>(root + path, { ...options, signal, timeout: 18000, retry: 0, cache: 'no-store' });
      if (signal.aborted || !active()) throw new Error('会话已失效');
      return data;
    } catch (error) {
      if ((error as { response?: {status: number} })?.response?.status === 403 && active()) await loadPermissions();
      throw error;
    }
  }
  const post = <T>(path: string, body?: object) => request<T>(path, { method: 'POST', body });
  return {
    active, allowed,
    create: (pageId: number, base?: string) => post<CorrectionTask>('/pages/' + pageId, {
      client_request_id: aiRequestId(), ...(base ? { base_revision: base } : {}),
    }),
    batch: (ids: number[]) => post<{ items: CorrectionTask[] }>('/batches', { client_request_id: aiRequestId(), page_ids: ids }),
    statuses: (ids: number[]) => post<CorrectionList>('/statuses', { page_ids: ids }),
    page: <T>(task: number) => request<T>(taskPath(task) + '/page'),
    latest: (pageId: number) => request<{ task: CorrectionReport | null }>('/pages/' + pageId + '/report'),
    detail: (id: number) => request<CorrectionReport>(taskPath(id)),
    tasks: (page: number, status?: CorrectionStatus, pageId?: number) => request<CorrectionList>('/tasks', {
      query: { page, per_page: 20, ...(status ? { status } : {}), ...(pageId ? { page_id: pageId } : {}) },
    }),
    history: (id: number, page: number) => request<Pick<CorrectionList, 'items' | 'total'>>('/pages/' + id + '/history', {
      query: { page, per_page: 10 },
    }),
    cancel: (id: number) => post<CorrectionTask>(taskPath(id) + '/cancel'),
    retry: (id: number) => post<CorrectionTask>(taskPath(id) + '/retry'),
    decide: (id: number, decision: CorrectionFinding['decision']) => post<CorrectionReport>('/findings/' + id + '/decision', { decision }),
    draft: (choice: CorrectionSelection) => post<CorrectionDraft>(taskPath(choice.taskId) + '/draft', {
      base_revision: choice.revision, finding_ids: choice.ids,
    }),
  };
}

/** 翻页、筛选或关闭列表时，旧请求不能替换当前范围。只有当前可见任务在运行才持续轮询。 */
export function useCorrectionList(
  key: MaybeRefOrGetter<string>, fetch: () => Promise<CorrectionList>, trackOtherPages = false,
) {
  const list = shallowRef<CorrectionList>();
  const error = ref('');
  const loading = ref(false);
  let ticket = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  function stop() {
    ticket++;
    clearTimeout(timer);
    loading.value = false;
  }
  async function reload(silent = false) {
    stop();
    if (!toValue(key)) return;
    const current = ticket;
    loading.value = !silent;
    try {
      const result = await fetch();
      if (current !== ticket) return;
      list.value = { ...result, items: result.items || [] };
      error.value = '';
      if (list.value.items.some(inProgress) || (trackOtherPages && result.active)) {
        timer = setTimeout(() => reload(true), 5500);
      }
    } catch (e) {
      if (current !== ticket) return;
      list.value = undefined;
      error.value = correctionError(e);
    } finally {
      if (current === ticket) loading.value = false;
    }
  }
  watch(() => toValue(key), () => {
    list.value = undefined;
    error.value = '';
    void reload();
  }, { immediate: true });
  onScopeDispose(stop);
  return { list, error, loading, reload };
}

/** 工作台到页面编辑器的一次性交接。只传编号与版本，编辑器重新向服务端读取原稿和拟采用稿。 */
export function useCorrectionHandoff() {
  const router = useRouter();
  const auth = useAdminSeoSession();
  const transfer = useState<(CorrectionSelection & { deadline: number; session: number }) | null>('correction-selection', () => null);
  const valid = (entry: typeof transfer.value) => entry && auth.valid(entry.session) && entry.deadline >= Date.now();
  async function open(choice: CorrectionSelection) {
    const deadline = Date.now() + 30000;
    transfer.value = { ...choice, deadline, session: auth.session.value };
    const clear = () => { if (transfer.value?.deadline === deadline) transfer.value = null; };
    try {
      const stopped = await router.push('/admin/pages');
      if (stopped || router.currentRoute.value.path !== '/admin/pages') {
        clear();
        return false;
      }
      // out-in 过渡中目标页 setup 可能在 router.push 完成之后才运行。
      if (transfer.value) {
        const dispose = () => { clear(); clearTimeout(timer); remove(); };
        const timer = setTimeout(dispose, 30000);
        const remove = router.beforeEach(dispose);
      }
      return true;
    } catch {
      clear();
      return false;
    }
  }
  function take() {
    const entry = transfer.value;
    transfer.value = null;
    if (entry && valid(entry)) return entry;
  }
  return { open, take };
}
