<template>
  <section class="metrics" aria-label="审查统计">
    <form class="dates" @submit.prevent="load">
      <label>开始日期<input v-model="from" :max="today" type="date" required /></label>
      <label>结束日期<input v-model="to" :max="today" type="date" required /></label>
      <el-button native-type="submit" type="primary" :loading="loading">查询</el-button>
      <el-button text :disabled="loading" @click="recent(7)">近 7 天</el-button>
      <el-button text :disabled="loading" @click="recent(30)">近 30 天</el-button>
    </form>
    <p class="hint">按北京时间统计已发布文章的写作审核和历史登记，涉及文章按编号去重。仅 SEO 复核单独计算。政策纠错任务不计入通过率。</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-else-if="loading" role="status">正在汇总审查记录…</p>
    <template v-else-if="report">
      <h3>{{ period }}</h3>
      <div class="totals">
        <div v-for="[key, label] in fields" :key="key">
          <span>{{ label }}</span><strong>{{ key === 'rate' ? rate(report.total) : report.total[key] }}</strong>
        </div>
      </div>
      <p class="hint">通过率按全文通过次数除以审查次数计算。只统计启用审查历史之后登记的结果。</p>
      <p v-if="!report.days.length" class="empty">所选日期内暂无审查记录。</p>
      <div v-else class="daily" tabindex="0" role="region" aria-label="每日审查明细">
        <table>
          <thead>
            <tr><th scope="col">日期</th><th v-for="[key, label] in fields" :key="key" scope="col">{{ label }}</th></tr>
          </thead>
          <tbody>
            <tr v-for="day in report.days" :key="day.date">
              <th scope="row">{{ day.date }}</th>
              <td v-for="[key] in fields" :key="key">{{ key === 'rate' ? rate(day) : day[key] }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
const fields = [
  ['attempts', '审查次数'], ['articles', '涉及文章'], ['approved', '通过次数'], ['rate', '通过率'],
  ['evidence', '待补证'], ['revise', '待修订'], ['seo', '仅 SEO 复核'],
] as const;
type Counts = Record<Exclude<typeof fields[number][0], 'rate'>, number>;
interface Report { total: Counts; days: (Counts & { date: string })[] }

const api = useApi();
const dayMs = 86_400_000;
const chinaDay = (daysAgo = 0) => new Date(Date.now() + 8 * 3_600_000 - daysAgo * dayMs).toISOString().slice(0, 10);
const today = ref(chinaDay());
const from = ref('');
const to = ref('');
const period = ref('');
const report = shallowRef<Report>();
const loading = ref(false);
const error = ref('');
const rate = (counts: Counts) => counts.attempts ? Number((counts.approved * 100 / counts.attempts).toFixed(2)) + '%' : '—';
let request: AbortController | undefined;

function recent(days: number) {
  today.value = chinaDay();
  from.value = chinaDay(days - 1);
  to.value = today.value;
  void load();
}
async function load() {
  request?.abort();
  const query = { from: from.value, to: to.value };
  const distance = Date.parse(query.to) - Date.parse(query.from);
  loading.value = false;
  if (!Number.isFinite(distance) || distance < 0 || distance >= 366 * dayMs) {
    error.value = '请按先后顺序选择日期，一次最多查询 366 天。';
    return;
  }
  request = new AbortController();
  const { signal } = request;
  loading.value = true;
  error.value = '';
  try {
    const data = await api<Report>('/admin/seo-workbench/metrics', { query, retry: 0, cache: 'no-store', signal });
    if (signal.aborted) return;
    period.value = query.from + ' 至 ' + query.to;
    report.value = data;
  } catch {
    if (!signal.aborted) error.value = '审查统计读取失败，请重新查询。';
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}
onMounted(() => recent(7));
onBeforeUnmount(() => request?.abort());
</script>

<style scoped>
.metrics { color: var(--el-text-color-primary); padding-block: 6px 20px; }
.dates, .dates label { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.dates .el-button { margin-left: 0; }
input { color: inherit; background: var(--el-bg-color); border: 1px solid var(--el-border-color); border-radius: 4px; padding: 6px 10px; font: inherit; }
.hint { color: var(--el-text-color-secondary); font-size: 13px; line-height: 1.7; }
h3 { margin: 24px 0 12px; font-size: 15px; }
.totals { display: grid; grid-template-columns: repeat(auto-fit, minmax(108px, 1fr)); gap: 10px; }
.totals div { padding: 14px; border-radius: 8px; background: var(--el-fill-color-light); }
.totals span { color: var(--el-text-color-regular); font-size: 13px; }
.totals strong { display: block; font-size: 21px; margin-top: 6px; font-variant-numeric: tabular-nums; }
.daily { overflow-x: auto; }
table { width: 100%; white-space: nowrap; text-align: right; font-variant-numeric: tabular-nums; border-collapse: collapse; }
th, td { padding: 12px 14px; border-bottom: 1px solid var(--el-border-color-lighter); }
th:first-child { text-align: left; }
thead { background: var(--el-fill-color-light); }
.empty { text-align: center; margin: 38px 0; }
[role="alert"] { color: var(--el-color-danger); }
</style>
