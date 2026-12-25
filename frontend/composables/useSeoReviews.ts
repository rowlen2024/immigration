import type { AuditRow } from '~/utils/seo-audit';
import { fetchReviews, type ArticleReview } from '~/utils/seo-review';

/** 文章列表直接使用服务端判定，混合来源的全站检查只补查当前页待办。 */
export function useSeoReviews(visible: ComputedRef<AuditRow[]>, reviews: ShallowRef<ArticleReview[] | undefined>, refresh: () => Promise<void>) {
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

  /** 全站模式保留状态查询的取消和重试。 */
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
      const items = reviews.value ?? (await fetchReviews(api, signal, ids)).items;
      if (!signal.aborted) statuses.value = new Map(items.map(item => [item.page_id, item]));
    } catch {
      if (!signal.aborted) failed.value = true;
    } finally {
      if (!signal.aborted) loading.value = false;
    }
  }
  watch([visible, reviews], load, { immediate: true });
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
    if (reviews.value) await refresh();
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
