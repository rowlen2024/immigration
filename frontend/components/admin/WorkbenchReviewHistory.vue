<template>
  <el-button link type="primary" @click="open">审查历史</el-button>
  <el-dialog v-model="visible" title="审查历史" width="min(640px, 94vw)" append-to-body destroy-on-close @close="stop">
    <section class="history">
      <strong>#{{ pageId }} · {{ title }}</strong>
      <p class="hint">时间按北京时间显示。记录对应当时的底稿，当前是否通过请看工作台。</p>
      <p v-if="busy" role="status">正在读取审查历史…</p>
      <p v-else-if="failed" role="alert">读取失败，请核对权限与发布状态。<el-button link type="primary" @click="load(page)">重试</el-button></p>
      <p v-else-if="!total">暂无审查历史。启用记录前的审核仍按已有凭据判断，未补录历史时间。</p>
      <template v-else>
        <el-button v-if="selected" link type="primary" @click="back">返回历史列表</el-button>
        <article v-for="item in selected ? [selected] : rows" :key="item.id">
          <header>
            <el-tag :type="item.result === 'approved' ? 'success' : 'warning'" size="small">{{ results[item.result] }}</el-tag>
            <strong>{{ actions[item.action] }}</strong>
            <time :datetime="item.created_at">{{ reviewTime.format(new Date(item.created_at)) }}</time>
          </header>
          <p v-if="item.action !== 'seo'">已核对 {{ item.assessed }} / {{ item.total }} 处<span v-if="item.missing"> · {{ item.missing }} 处缺少依据</span></p>
          <p class="hint">{{ item.current ? '底稿与当前版本一致' : '底稿已变化' }}<span v-if="item.action === 'candidate'"> · 候选稿结论，未更新已发布文章</span></p>
          <el-button v-if="!selected && item.has_detail && canWrite" link type="primary" @click="showDetail(item)">查看明细</el-button>
          <p v-else-if="!item.has_detail && item.result !== 'approved'" class="hint">旧记录只保存了统计，无法恢复当时的明细。</p>
        </article>
        <template v-if="selected">
          <p v-if="detailError" role="alert">{{ detailError }} <el-button link type="primary" @click="showDetail(selected)">重试</el-button></p>
          <p v-else-if="!detail" role="status">正在读取审查明细…</p>
          <template v-else>
            <p class="hint">位置和摘录来自当时的{{ selected.action === 'candidate' ? '工作稿' : '原文' }}。仅展示政策核对结果，不能还原整稿。</p>
            <section v-if="detail.issues?.length" class="issues">
              <strong>整篇问题</strong>
              <p v-for="(issue, i) in detail.issues" :key="i">{{ issue }}</p>
            </section>
            <template v-if="pending.length || supported.length">
              <el-radio-group v-model="filter" size="small" aria-label="核对状态" @change="detailPage = 1">
                <el-radio-button value="unverified" :disabled="!pending.length">待核 {{ pending.length }}</el-radio-button>
                <el-radio-button value="supported" :disabled="!supported.length">有依据 {{ supported.length }}</el-radio-button>
              </el-radio-group>
              <section v-for="(check, i) in visibleChecks" :key="check.ref + '-' + i" class="check">
                <strong>{{ locationLabel(check.ref) }}</strong>
                <blockquote v-if="check.quote">{{ check.quote }}</blockquote>
                <p>{{ check.reason || '当次未记录具体理由。' }}</p>
                <details v-for="id in check.evidence_ids" :key="id">
                  <summary>核对依据 {{ id }}　{{ proofs.get(id)?.title }}</summary>
                  <SeoPolicyEvidence v-if="proofs.has(id)" :check="proofs.get(id)!" show-dates />
                </details>
              </section>
              <el-pagination v-if="checks.length > size" v-model:current-page="detailPage" layout="prev, pager, next"
                :pager-count="5" :total="checks.length" :page-size="size" />
            </template>
            <p v-else-if="!detail.issues?.length">当次未记录可展示的政策位置或整篇问题。</p>
            <details v-if="detail.evidence?.length" class="sources">
              <summary>当次选用的政策（{{ detail.evidence.length }} 条）</summary>
              <p class="hint">这些资料未必支持待核说法。请核对适用对象、条件和日期。</p>
              <SeoPolicyEvidence v-for="check in detail.evidence" :key="check.id" :check="check" show-dates />
            </details>
          </template>
        </template>
        <el-pagination v-else-if="total > size" layout="prev, pager, next" :pager-count="5" :total="total" :page-size="size"
          :current-page="page" @current-change="load" />
      </template>
    </section>
  </el-dialog>
</template>

<script setup lang="ts">
import { reviewTime } from '~/utils/seo-review';
import type { WritingTask } from '~/composables/useWritingTask';
import SeoPolicyEvidence from './SeoPolicyEvidence.vue';

type Detail = Pick<WritingTask, 'checks' | 'evidence' | 'issues'>;

interface Entry {
  id: number;
  action: keyof typeof actions;
  result: keyof typeof results;
  created_at: string;
  total: number;
  assessed: number;
  missing: number;
  current: boolean;
  has_detail?: boolean;
}
const props = defineProps<{ pageId: number; title: string }>();
const actions = { original: '原文审查', candidate: '工作稿审查', adopt: '整稿采用', seo: '人工复核 SEO' };
const results = { approved: '已通过', evidence: '待补证', revise: '待修订' };
const api = useApi();
const { hasPermission, permissions } = usePermissions();
const canWrite = computed(() => hasPermission('pages:write'));
const path = computed(() => '/admin/seo-workbench/articles/' + props.pageId + '/history');
const size = 10;
const page = ref(1);
const total = ref(0);
const rows = shallowRef<Entry[]>([]);
const visible = ref(false);
const failed = ref(false);
const busy = ref(false);
const selected = shallowRef<Entry>();
const detail = shallowRef<Detail>();
const detailError = ref('');
const detailPage = ref(1);
const filter = ref('unverified');
const pending = computed(() => detail.value?.checks?.filter(c => c.status === 'unverified') || []);
const supported = computed(() => detail.value?.checks?.filter(c => c.status === 'supported') || []);
const checks = computed(() => filter.value === 'unverified' ? pending.value : supported.value);
const visibleChecks = computed(() => checks.value.slice((detailPage.value - 1) * size, detailPage.value * size));
const proofs = computed(() => new Map(detail.value?.evidence?.map(p => [p.id, p])));
let request: AbortController | undefined;

function locationLabel(ref: string) {
  if (ref === 'H1') return '文章标题';
  const [block, sentence] = ref.split('.S');
  return sentence ? '正文块 ' + block + ' · 第 ' + sentence + ' 句' : '正文块 ' + ref;
}
function back() {
  request?.abort();
  selected.value = undefined;
  detail.value = undefined;
  detailError.value = '';
  detailPage.value = 1;
}
async function showDetail(item: Entry) {
  if (!canWrite.value || !item.has_detail) return;
  back();
  selected.value = item;
  request = new AbortController();
  const { signal } = request;
  try {
    const data = await api<Detail>(path.value + '/' + item.id, { cache: 'no-store', retry: 0, signal });
    if (signal.aborted) return;
    detail.value = data;
    filter.value = pending.value.length ? 'unverified' : 'supported';
  } catch {
    if (!signal.aborted) detailError.value = '无法读取明细，请核对文章发布状态及页面、项目权限。';
  }
}
function stop() {
  back();
  rows.value = [];
}
function open() {
  visible.value = true;
  void load(1);
}
async function load(target: number) {
  stop();
  request = new AbortController();
  const { signal } = request;
  failed.value = false;
  busy.value = true;
  page.value = target;
  try {
    const data = await api<{ items: Entry[]; total: number }>(path.value, {
      query: { page: target, per_page: size }, cache: 'no-store', retry: 0, signal,
    });
    if (signal.aborted) return;
    rows.value = data.items;
    total.value = data.total;
  } catch {
    if (!signal.aborted) failed.value = true;
  } finally {
    if (!signal.aborted) busy.value = false;
  }
}
watch([() => props.pageId, () => [...permissions.value].sort().join('|')], () => {
  visible.value = false;
  stop();
});
onBeforeUnmount(stop);
</script>

<style scoped>
.history { line-height: 1.65; overflow-wrap: anywhere; }
.history p { margin: 4px 0; }
.history .hint, .history time { color: var(--el-text-color-secondary); font-size: 13px; }
.history article { padding: 14px 0; border-top: 1px solid var(--el-border-color-lighter); }
.history header { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.history time { margin-left: auto; }
.history .issues { background: var(--el-color-warning-light-9); padding: 10px; margin: 10px 0; border-radius: 6px; }
.history .check { margin: 12px 0; padding-bottom: 12px; border-bottom: 1px solid var(--el-border-color-lighter); }
.history blockquote { margin: 6px 0; padding-left: 10px; border-left: 3px solid var(--el-border-color); }
.history summary { cursor: pointer; color: var(--el-color-primary); }
.history .sources, .history .el-radio-group { margin-top: 12px; }
</style>
