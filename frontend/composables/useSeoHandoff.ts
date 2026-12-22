import { ElMessage } from 'element-plus';
import { useAdminSeoSession } from '~/composables/useAuth';
import { auditRevision, loadAuditSource, type AuditRow } from '~/utils/seo-audit';
import type { SeoFields } from '~/utils/seo-input';
import { homeSeoEditPermissions } from '~/utils/admin-settings';
import { LEGACY_ABOUT_PATH } from '~/utils/seo-indexing';

const targets = {
  page: '/admin/pages', news: '/admin/pages', category: '/admin/project-categories',
  project: '/admin/projects', home: '/admin/settings',
};
type Kind = AuditRow['kind'];
type Destination = Exclude<Kind, 'news' | 'home'>;
interface Transfer {
  row: AuditRow;
  suggestion?: SeoFields;
  session: number;
  expires: number;
}

export interface SeoOffer {
  suggestion: SeoFields;
  verify: () => Promise<boolean>;
  /** 本次交接已失去 AI 权限，不能重新启用。 */
  disabled: boolean;
}

function required(kind: Kind, suggested: boolean) {
  if (kind === 'home') return homeSeoEditPermissions;
  const resource = kind === 'page' || kind === 'news' ? 'pages' : 'projects';
  return [resource + ':read', resource + ':write', ...(suggested ? ['ai:seo'] : [])];
}

function allowed(row: AuditRow, suggestion?: SeoFields) {
  if (row.key !== row.kind + ':' + row.id) return false;
  if (row.kind === 'home') return row.id === 0 && !suggestion;
  if (!Number.isSafeInteger(row.page) || row.page < 1 || !Number.isSafeInteger(row.id) || row.id < 1 || !row.revision) return false;
  if (!suggestion) return true;
  return row.kind !== 'project' && row.indexable === true && row.path !== LEGACY_ABOUT_PATH
    && !!suggestion.title?.trim() && Array.from(suggestion.title).length <= 128
    && !!suggestion.description?.trim() && Array.from(suggestion.description).length <= 512;
}

export function useSeoHandoff() {
  const router = useRouter();
  const { loaded, hasPermission } = usePermissions();
  const { session, valid, discardWorkbench } = useAdminSeoSession();
  const pending = useState<Transfer | null>('seo-handoff', () => null);
  const permitted = (t: Transfer) => loaded.value && required(t.row.kind, !!t.suggestion).every(hasPermission);

  async function open(row: AuditRow, suggestion?: SeoFields) {
    const target = targets[row.kind];
    const entry: Transfer = {
      row: { ...row }, suggestion: suggestion && { ...suggestion },
      session: session.value, expires: Date.now() + 30_000,
    };
    if (!target || !valid(entry.session) || !permitted(entry) || !allowed(row, suggestion)) {
      ElMessage.warning('权限或记录状态已变化，请重新检查。');
      return false;
    }
    // 首页只定位到设置页。其余记录只在本次导航中传递，不进 URL 或本地存储。
    pending.value = row.kind === 'home' ? null : entry;
    const staged = pending.value;
    let arrived = false;
    try {
      if (await router.push(target)) return false;
      arrived = router.currentRoute.value.path === target;
      return arrived;
    } finally {
      if (pending.value === staged && staged) {
        if (!arrived) pending.value = null;
        // out-in 页面过渡会在 push 完成后才执行目标页的 setup。
        else expireOnLeave(staged.expires);
      }
    }
  }

  function expireOnLeave(expires: number) {
    const clear = () => {
      if (pending.value?.expires === expires) pending.value = null;
      window.clearTimeout(timer);
      remove();
    };
    const timer = window.setTimeout(clear, Math.max(0, expires - Date.now()));
    const remove = router.beforeEach(clear);
  }

  function take(destination: Destination) {
    const entry = pending.value;
    pending.value = null;
    if (!entry) return;
    if (targets[entry.row.kind] !== targets[destination] || !valid(entry.session)
      || Date.now() >= entry.expires || !permitted(entry) || !allowed(entry.row, entry.suggestion)) {
      ElMessage.warning('本次定位已失效，请返回 SEO 工作台重新检查。');
      return;
    }
    return entry;
  }
  return { open, take, permitted, session, valid, discardWorkbench };
}

interface ListedRecord {
  id: string | number;
  status: number | string;
  page_type?: string;
  deleted_at?: string | null;
}

// 一次性交给首个已发布列表请求。搜索或翻页抢先完成时，不得再自动打开旧记录。
export function useSeoEditorHandoff<T extends ListedRecord>(
  destination: Destination, visible: Ref<boolean>, editingId: Ref<string | number | null>,
) {
  const { take, permitted, session, valid, discardWorkbench } = useSeoHandoff();
  const entry = take(destination);
  const fromWorkbench = ref(!!entry);
  const offer = ref<SeoOffer>();
  let first = true;
  if (!entry) return { fromWorkbench, offer, page: undefined, takeRequest: () => undefined };

  const { row, suggestion, expires } = entry;
  const { permissions, hasPermission, loaded } = usePermissions();
  const api = useApi();
  const router = useRouter();
  const controller = new AbortController();
  let attached = false;
  const active = () => !controller.signal.aborted && valid(entry.session) && permitted(entry)
    && router.currentRoute.value.path === targets[destination];
  const close = () => {
    controller.abort();
    offer.value = undefined;
    attached = false;
  };
  watch(visible, value => { if (attached && !value) close(); }, { flush: 'sync' });
  // 登录会话或资源权限变化时仍要关闭；单独失去 AI 权限只撤回建议，避免丢弃人工编辑。
  watch([session, () => loaded.value && required(row.kind, false).every(hasPermission), () => permitted(entry)], ([id, editable, ok]) => {
    // 工作台路由已卸载，失权时须同时清空队列，防止重新授权后旧建议再次出现。
    if (id === entry.session && !ok) discardWorkbench();
    if (id === entry.session && editable) {
      if (ok) return;
      if (attached && offer.value) {
        controller.abort();
        offer.value.disabled = true;
        return;
      }
    }
    if (attached) {
      visible.value = false;
      if (id === entry.session) ElMessage.warning('编辑权限已变化，已关闭工作台交接的表单。');
    }
    close();
    fromWorkbench.value = false;
  }, { flush: 'sync' });
  onScopeDispose(close);

  async function authorize() {
    if (!active()) return false;
    const data = await api<{ permissions: string[] }>('/admin/me/permissions', {
      signal: controller.signal, retry: 0, cache: 'no-store',
    });
    if (!active()) return false;
    // 与编辑器其他 AI 入口同步权限，由上面的同步监听统一处理撤权。
    if (!required(row.kind, !!suggestion).every(p => data.permissions.includes(p))) permissions.value = data.permissions;
    return active();
  }

  async function verify() {
    try {
      if (!await authorize()) return false;
      await loadAuditSource(api, row, controller.signal);
      return active() && attached && visible.value && Number(editingId.value) === row.id;
    } catch {
      return false;
    }
  }

  function takeRequest() {
    if (!first) return;
    first = false;
    return async (rows: T[], edit: (record: T) => void, current: () => boolean) => {
      const matches = rows.filter(item => Number(item.id) === row.id);
      const record = matches.length === 1 ? matches[0] : undefined;
      const kind = destination === 'page' && record?.page_type === 'news' ? 'news' : destination;
      if (!record || record.deleted_at || kind !== row.kind
        || record.status !== (kind === 'project' ? 1 : 'published')
        || auditRevision(kind, record) !== row.revision || !await authorize().catch(() => false)
        || !current() || visible.value || Date.now() >= expires) {
        if (!controller.signal.aborted) ElMessage.warning('记录、分页或权限已变化，请返回 SEO 工作台重新检查。');
        return;
      }
      edit(record);
      attached = true;
      if (suggestion) offer.value = {
        suggestion,
        verify,
        disabled: false,
      };
    };
  }

  return { fromWorkbench, offer, page: row.page, takeRequest };
}
