import { ElMessage } from 'element-plus';
import { useAdminSeoSession } from '~/composables/useAuth';
import { loadEditorRecord, loadAuditSource, type AuditRow } from '~/utils/seo-audit';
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
  /** 交接建议时绑定预览过的完整底稿版本。 */
  baseRevision?: string;
  session: number;
  expires: number;
}

export interface SeoOffer {
  suggestion: SeoFields;
  verify: () => Promise<boolean>;
  /** 在目标编辑器成功保存后更新当前批次。 */
  saved: () => void;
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
  if (!Number.isSafeInteger(row.id) || row.id < 1 || !row.revision) return false;
  if (!suggestion) return true;
  const { title, description } = suggestion;
  if (typeof title !== 'string' || typeof description !== 'string' ||
    Array.from(title).length > 128 || Array.from(description).length > 512) return false;
  // 类目面板允许只改一项，另一项留空时继续使用官网回退。
  return row.kind !== 'project' && row.indexable === true && row.path !== LEGACY_ABOUT_PATH
    && (row.kind === 'category' ? !!(title.trim() || description.trim()) : !!(title.trim() && description.trim()));
}

export function useSeoHandoff() {
  const router = useRouter();
  const { loaded, hasPermission } = usePermissions();
  const { session, valid, discardWorkbench } = useAdminSeoSession();
  const pending = useState<Transfer | null>('seo-handoff', () => null);
  const permitted = (t: Transfer) => loaded.value && required(t.row.kind, !!t.suggestion).every(hasPermission);

  async function open(row: AuditRow, suggestion?: SeoFields, baseRevision?: string) {
    const target = targets[row.kind];
    const entry: Transfer = {
      row: { ...row },
      suggestion: suggestion && { ...suggestion },
      baseRevision,
      session: session.value,
      expires: Date.now() + 30_000,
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

/** 首次列表加载后按编号交接。搜索、翻页或手动打开其他记录后不再自动打开。 */
export function useSeoEditorHandoff<T>(
  destination: Destination, visible: Ref<boolean>, editingId: Ref<string | number | null>,
) {
  const { take, permitted, session, valid, discardWorkbench } = useSeoHandoff();
  const entry = take(destination);
  const fromWorkbench = ref(!!entry);
  const offer = ref<SeoOffer>();
  let first = true;
  if (!entry) return { fromWorkbench, offer, takeRequest: () => undefined };

  const { row, suggestion, expires, baseRevision } = entry;
  const { markSaved } = useSeoReviewSession();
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
      await loadAuditSource(api, row, controller.signal, baseRevision);
      return active() && attached && visible.value && Number(editingId.value) === row.id;
    } catch {
      return false;
    }
  }

  function takeRequest() {
    if (!first) return;
    first = false;
    // 列表只提供编辑器的上下文，目标记录可能位于任何一页。
    return async (edit: (record: T) => void, current: () => boolean) => {
      const record = await authorize().then(ok => ok
        ? loadEditorRecord<T>(api, row, controller.signal, baseRevision) : undefined).catch(() => undefined);
      if (!record || !active() || !current() || visible.value || Date.now() >= expires) {
        if (!controller.signal.aborted) ElMessage.warning('记录或权限已变化，或定位已过期，请返回 SEO 工作台重新检查。');
        return;
      }
      edit(record);
      attached = true;
      if (suggestion) offer.value = {
        suggestion,
        verify,
        saved: () => {
          if (baseRevision && active() && attached && Number(editingId.value) === row.id) markSaved(row, baseRevision);
        },
        disabled: false,
      };
    };
  }

  return { fromWorkbench, offer, takeRequest };
}
