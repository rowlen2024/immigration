<template>
  <section class="reviews" aria-label="政策待复查文章">
    <div class="toolbar">
      <el-select v-model="status" aria-label="待复查类型" style="width: 172px" :disabled="confirming !== undefined" @change="load(1)">
        <el-option label="全部待复查" value="" />
        <el-option label="需要修订" value="revise" />
        <el-option label="依据待核" value="review" />
        <el-option label="尚未建立引用" value="untracked" />
      </el-select>
      <el-button :loading="loading" :disabled="confirming !== undefined" @click="load(page)">刷新清单</el-button>
      <el-button type="primary" :disabled="busy || !chosen.length" @click="emit('prepare', chosen)">预览全文优化（{{ chosen.length }}）</el-button>
    </div>
    <p>站内检查完成后，可勾选允许收录且有编辑权限的已发布文章，每批最多 20 篇。仅 SEO 变动的文章可单独人工复核，无需生成全文。</p>
    <p v-if="focusId && scanned" role="status">从政策影响清单打开文章 #{{ focusId }}。{{ target ? target.subject : '当前检查中尚未定位到可用记录。' }}
      <el-button v-if="target && canWrite(target)" link type="primary" :disabled="busy" @click="emit('prepare', [target])">预览这篇文章</el-button>
    </p>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="!loading && !items.length">本次筛选没有待复查记录。</p>
    <article v-for="item in items" :key="item.page_id">
      <el-checkbox :disabled="busy || !eligible(item)" :model-value="selected.includes(item.page_id)"
        :aria-label="'选择复查 '+item.title" @change="toggle(item.page_id)" />
      <div>
        <strong>{{ item.title }}</strong>
        <small>{{ names[item.status] }} · {{ item.event_date || item.updated_at?.slice(0,10) }}</small>
        <p>{{ item.reason }}</p>
        <p v-if="item.suggestion" class="suggestion">{{ item.suggestion }}</p>
        <el-button v-if="eligible(item)" link type="primary" :disabled="confirming !== undefined"
          @click="inspect(item)">{{ reviewLabel(pages.get(item.page_id)!, true) }}</el-button>
        <template v-if="item.seo_review">
          <p>SEO 标题：{{ item.seo_review.title || '（未填写）' }}</p>
          <p>SEO 描述：{{ item.seo_review.description || '（未填写）' }}</p>
          <el-button v-if="eligible(item)" plain :disabled="confirming !== undefined"
            @click="emit('inspect', pages.get(item.page_id)!, false, item.reason, '')">核对标题与描述</el-button>
          <!-- 人工复核只更新审核依据，不要求编辑先清空批量任务。 -->
          <el-button v-if="hasPermission('pages:write')" type="primary" plain
            :loading="confirming === item.page_id" :disabled="confirming !== undefined"
            @click="confirmSEO(item)">确认 SEO 已复核</el-button>
        </template>
      </div>
    </article>
    <el-pagination v-if="total > 20" :disabled="confirming !== undefined" :current-page="page" :page-size="20" :total="total" layout="prev, pager, next" @current-change="load" />
  </section>
</template>

<script setup lang="ts">
import type { AuditRow } from '~/utils/seo-audit';

const props = defineProps<{ rows: AuditRow[]; scanned: boolean; busy: boolean; focusId: number; canWrite: (row: AuditRow) => boolean;
  /** 显示当前文章的下一步处理操作。 */
  reviewLabel: (row: AuditRow, full: boolean) => string;
}>();
// 复查清单沿用工作台的检查结果，仅向工作台提交选中的文章。
const emit = defineEmits<{ prepare: [rows: AuditRow[]];
  /** 将清单中的修订建议和审核原因交给单篇审核面板。 */
  inspect: [row: AuditRow, full: boolean, reason: string, opinion: string];
}>();
const api = useApi();
// 待复查清单入口已校验阅读和复核权限，确认操作另外要求页面写入权限。
const { hasPermission } = usePermissions();
// 复核前展示确认框，失败时保留清单并提示原因。
const notify = useNotify();
// 当前正在确认的文章编号，同时只允许提交一篇。
const confirming = ref<number>();
const names = { review: '依据待核', revise: '需要修订', untracked: '尚未建立引用' };
interface Review {
  page_id: number; title: string; reason: string; suggestion?: string; status: keyof typeof names; event_date?: string; updated_at: string;
  /** 服务端判断仅有 SEO 待核时才提供人工复核数据。 */
  seo_review?: {
    /** 锁定复核所见的页面版本。 */
    base_revision: string;
    /** 当前保存的 SEO 标题。 */
    title: string;
    /** 当前保存的 SEO 描述。 */
    description: string;
  };
}
const status = ref('');
const page = ref(1);
const total = ref(0);
const items = shallowRef<Review[]>([]);
const loading = ref(false);
const error = ref('');
const selected = ref<number[]>([]);
const pages = computed(() => new Map(props.rows.filter(r => ['page', 'news'].includes(r.kind)).map(r => [r.id, r])));
const target = computed(() => pages.value.get(props.focusId));
const chosen = computed(() => selected.value.flatMap(id => pages.value.get(id) || []).filter(props.canWrite));
function eligible(item: Review) {
  const row = pages.value.get(item.page_id);
  return row && props.canWrite(row);
}
/** 单条处理不占用批次，保留清单位置与筛选。 */
function inspect(item: Review) {
  emit('inspect', pages.value.get(item.page_id)!, true, item.reason, item.suggestion || '');
}
function toggle(id: number) {
  selected.value = selected.value.includes(id) ? selected.value.filter(i => i !== id) : [...selected.value, id].slice(0, 20);
}
let request: AbortController | undefined;
// 只提交清单版本；由服务端锁定页面并重新判断是否仍可单独复核 SEO。
async function confirmSEO(item: Review) {
  const signal = request!.signal;
  confirming.value = item.page_id;
  try {
    if (!await notify.confirm('已核对《' + item.title + '》的 SEO 标题和描述，确认与正文及政策依据一致？此次只记录复核结果，不修改页面。', '人工复核 SEO')
      .then(() => true, () => false) || signal.aborted) return;
    await api('/admin/ai-writing/reviews/' + item.page_id + '/confirm-seo', {
      signal,
      method: 'POST',
      retry: 0,
      body: { base_revision: item.seo_review!.base_revision },
    });
    if (signal.aborted) return;
    notify.success('已记录 SEO 人工复核结果。');
    await load(items.value.length === 1 && page.value > 1 ? page.value - 1 : page.value);
  } catch (err) {
    if (signal.aborted) return;
    notify.error(err, '无法确认复核结果，请刷新清单重试。');
    await load(page.value);
  } finally {
    confirming.value = undefined;
  }
}

async function load(current: number) {
  request?.abort();
  request = new AbortController();
  const { signal } = request;
  loading.value = true;
  page.value = current;
  selected.value = [];
  items.value = [];
  error.value = '';
  try {
    const data = await api<{ items: Review[]; total: number }>('/admin/ai-writing/reviews', {
      signal, retry: 0, cache: 'no-store', query: { page: current, per_page: 20, status: status.value || undefined },
    });
    if (signal.aborted) return;
    items.value = data.items;
    total.value = data.total;
  } catch {
    if (!signal.aborted) error.value = '无法读取待复查记录，请确认授权并重试。';
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}
onMounted(() => load(1));
onBeforeUnmount(() => request?.abort());
/** 只在当前清单内逐条处理，保留原有筛选和页码。 */
function following(row: AuditRow, full: boolean) {
  return items.value.slice(items.value.findIndex(item => item.page_id === row.id) + 1)
    .filter(item => eligible(item) && (full || item.seo_review)).map(item => pages.value.get(item.page_id)!.key);
}

/** 打开清单中的下一篇时同时交回该篇的审核原因和修订提示。 */
function inspectNext(row: AuditRow, full: boolean) {
  const item = items.value.find(item => item.page_id === row.id);
  if (item) emit('inspect', row, full, item.reason, full ? item.suggestion || '' : '');
}

defineExpose({
  /** 保存搜索文案后同步更新待核清单。 */
  refresh: () => load(page.value),
  following,
  inspectNext,
});
</script>

<style scoped>
.reviews { padding: 8px 0; }
.toolbar, article { display: flex; align-items: center; gap: 12px; }
.toolbar { flex-wrap: wrap; }
article { padding: 16px 0; border-top: 1px solid #e3e8ef; }
p, small { color: #586c80; line-height: 1.65; font-size: 14px; overflow-wrap: anywhere; }
article p { margin: 4px 0 0; }
.suggestion { border-left: 3px solid var(--color-border-light); padding-left: 12px; white-space: pre-line; }
small { display: block; font-size: 13px; }
strong { overflow-wrap: anywhere; }
</style>
