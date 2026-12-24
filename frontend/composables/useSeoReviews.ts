import type { AuditRow } from '~/utils/seo-audit';
import { fetchReviews, type ArticleReview } from '~/utils/seo-review';

/** 站内检查仅为本页文章关联复查状态，状态查询失败时仍允许检查 SEO。 */
export function useSeoReviews(visible: ComputedRef<AuditRow[]>, pending: ShallowRef<ArticleReview[] | undefined>, refresh: () => Promise<void>) {
  /** 与后台页面管理共用的请求客户端。 */
  const api = useApi();
  /** 提交前确认当前核对的文章和搜索文案。 */
  const notify = useNotify();
  /** 用文章编号匹配待办，不依赖接口返回的分类顺序。 */
  const statuses = shallowRef(new Map<number, ArticleReview>());
  /** 正在查询状态，区别于没有待办。 */
  const loading = ref(false);
  /** 状态读取错误可单独重试。 */
  const failed = ref(false);
  /** 单次仅提交一条人工确认。 */
  const confirming = ref<number>();
  let request: AbortController | undefined;

  /** 只处理普通页面和新闻，项目和类目可能有相同的编号。 */
  function reviewFor(row: AuditRow) {
    return row.kind === 'page' || row.kind === 'news' ? statuses.value.get(row.id) : undefined;
  }

  /** 首次加载用站内当前页的编号，按待办筛选时直接沿用同一页结果。 */
  async function load() {
    request?.abort();
    request = new AbortController();
    const { signal } = request;
    statuses.value = new Map();
    failed.value = false;
    const ids = visible.value.filter(r => r.kind === 'page' || r.kind === 'news').map(r => r.id);
    loading.value = !!ids.length;
    if (!ids.length) return;
    try {
      const items = pending.value ?? (await fetchReviews(api, signal, 1, undefined, ids)).items;
      if (!signal.aborted) statuses.value = new Map(items.map(item => [item.page_id, item]));
    } catch {
      if (!signal.aborted) failed.value = true;
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  }
  watch([visible, pending], load, { immediate: true });
  onBeforeUnmount(() => request?.abort());

  /** 服务端锁定所见底稿并重判是否还有其他待核原因，只记录复核，不改写原稿。 */
  async function confirmSEO(item: ArticleReview) {
    const signal = request!.signal;
    confirming.value = item.page_id;
    try {
      if (!await notify.confirm('已核对《' + item.title + '》的 SEO 标题和描述，确认与正文及政策依据一致？此次只记录复核结果，不修改页面。', '人工复核 SEO')
        .then(() => true, () => false) || signal.aborted) return;
      await api('/admin/ai-writing/reviews/' + item.page_id + '/confirm-seo', {
        signal,
        method: 'POST',
        retry: 0,
        body: {
          base_revision: item.seo_review!.base_revision,
        },
      });
      if (!signal.aborted) notify.success('已记录 SEO 人工复核结果。');
    } catch (err) {
      if (!signal.aborted) notify.error(err, '无法确认复核结果，请重新检查。');
    } finally {
      confirming.value = undefined;
    }
    if (signal.aborted) return;
    if (pending.value) await refresh();
    else await load();
  }
  return {
    reviewFor,
    loading,
    failed,
    load,
    confirming,
    confirmSEO,
  };
}
