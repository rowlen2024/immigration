<template>
  <section class="reviews" aria-label="政策待复查文章">
    <div class="toolbar">
      <el-select v-model="status" aria-label="待复查类型" style="width: 172px" @change="load(1)">
        <el-option label="全部待复查" value="" />
        <el-option label="需要修订" value="revise" />
        <el-option label="依据待核" value="review" />
        <el-option label="尚未建立引用" value="untracked" />
      </el-select>
      <el-button :loading="loading" @click="load(page)">刷新清单</el-button>
      <el-button v-if="!scanned" :disabled="busy" @click="emit('scan')">检查可优化的文章</el-button>
      <el-button v-else type="primary" :disabled="busy || !chosen.length" @click="emit('prepare', chosen)">预览全文优化（{{ chosen.length }}）</el-button>
    </div>
    <p>仅可批量处理站内检查中可收录、可编辑的已发布文章。草稿请回页面管理处理。每批最多 20 篇。</p>
    <p v-if="focusId" role="status">从政策影响清单打开文章 #{{ focusId }}。{{ target ? target.subject : '当前检查中尚未定位到可用记录。' }}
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
      </div>
    </article>
    <el-pagination v-if="total > 20" :current-page="page" :page-size="20" :total="total" layout="prev, pager, next" @current-change="load" />
  </section>
</template>

<script setup lang="ts">
import type { AuditRow } from '~/utils/seo-audit';

const props = defineProps<{ rows: AuditRow[]; scanned: boolean; busy: boolean; focusId: number; canWrite: (row: AuditRow) => boolean }>();
const emit = defineEmits<{ scan: []; prepare: [rows: AuditRow[]] }>();
const api = useApi();
const names = { review: '依据待核', revise: '需要修订', untracked: '尚未建立引用' };
interface Review { page_id: number; title: string; reason: string; suggestion?: string; status: keyof typeof names; event_date?: string; updated_at: string }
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
function toggle(id: number) {
  selected.value = selected.value.includes(id) ? selected.value.filter(i => i !== id) : [...selected.value, id].slice(0, 20);
}
let request: AbortController | undefined;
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
