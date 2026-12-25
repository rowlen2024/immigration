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
        <article v-for="item in rows" :key="item.id">
          <header>
            <el-tag :type="item.result === 'approved' ? 'success' : 'warning'" size="small">{{ results[item.result] }}</el-tag>
            <strong>{{ actions[item.action] }}</strong>
            <time :datetime="item.created_at">{{ reviewTime.format(new Date(item.created_at)) }}</time>
          </header>
          <p v-if="item.action !== 'seo'">已核对 {{ item.assessed }} / {{ item.total }} 处<span v-if="item.missing"> · {{ item.missing }} 处缺少依据</span></p>
          <p class="hint">{{ item.current ? '与当前底稿一致' : '底稿已变化' }}<span v-if="item.action === 'candidate'"> · 候选稿结论，未更新已发布文章</span></p>
        </article>
        <el-pagination v-if="total > size" layout="prev, pager, next" :pager-count="5" :total="total" :page-size="size"
          :current-page="page" @current-change="load" />
      </template>
    </section>
  </el-dialog>
</template>

<script setup lang="ts">
import { reviewTime } from '~/utils/seo-review';

interface Entry {
  id: number;
  action: keyof typeof actions;
  result: keyof typeof results;
  created_at: string;
  total: number;
  assessed: number;
  missing: number;
  current: boolean;
}
const props = defineProps<{ pageId: number; title: string }>();
const actions = { original: '原文审查', candidate: '候选稿审查', adopt: '整稿采用', seo: '人工复核 SEO' };
const results = { approved: '已通过', evidence: '待补证', revise: '待修订' };
const api = useApi();
const size = 10;
const page = ref(1);
const total = ref(0);
const rows = shallowRef<Entry[]>([]);
const visible = ref(false);
const failed = ref(false);
const busy = ref(false);
let request: AbortController | undefined;

function stop() {
  request?.abort();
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
    const data = await api<{ items: Entry[]; total: number }>('/admin/seo-workbench/articles/' + props.pageId + '/history', {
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
onBeforeUnmount(stop);
</script>

<style scoped>
.history { line-height: 1.65; overflow-wrap: anywhere; }
.history p { margin: 4px 0; }
.history .hint, .history time { color: var(--el-text-color-secondary); font-size: 13px; }
.history article { padding: 14px 0; border-top: 1px solid var(--el-border-color-lighter); }
.history header { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.history time { margin-left: auto; }
</style>
