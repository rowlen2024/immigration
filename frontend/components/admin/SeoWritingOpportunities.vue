<template>
  <p v-if="!platform" class="hint">选题和效果对比需使用同一个平台，请在筛选中指定平台。</p>
  <div v-else class="opportunities">
    <details v-if="data.byQuery" @toggle="toggleTopics">
      <summary>从搜索词找选题 · {{ searchPlatforms[platform] }}</summary>
      <template v-if="topics">
        <p>同一词仅展示曝光最多的可收录页面，按单词的曝光和点击率筛选。{{ topics.notice }}</p>
        <p v-if="!topics.topics.length">没有符合条件的查询词。可以调整曝光或点击率筛选。</p>
        <article v-for="topic in shown" :key="topic.query">
          <div>
            <strong>{{ topic.topic }}</strong>
            <p>{{ topic.reason }}</p>
            <p>{{ topic.subject }} · {{ topic.path }}</p>
            <details>
              <summary>{{ topic.days }} 个有记录的日期 · 曝光 {{ format(topic.impressions) }} · 点击 {{ format(topic.clicks) }} · 点击率 {{ percent(topic.ctr) }}</summary>
              <p>原 CSV 第 {{ topic.lines.join('、') }} 行</p>
            </details>
          </div>
          <div class="buttons">
            <el-button size="small" @click="compare(topic, topic.query)">对比此词</el-button>
            <el-button size="small" @click="emit('select', topic.key)">检查对应页面</el-button>
          </div>
        </article>
        <el-pagination v-if="topics.topics.length > size" v-model:current-page="pageNumber" small
          :page-size="size" :total="topics.topics.length" :pager-count="5" layout="prev, pager, next" />
      </template>
    </details>
    <p v-else class="hint">按页汇总支持对比采用前后的搜索指标和实际咨询量。按搜索词找选题需导入含查询词的明细。</p>
    <section v-if="selected" ref="panel" tabindex="-1" aria-label="采用前后效果对比">
      <div class="heading">
        <strong>采用前后效果对比</strong>
        <el-button link @click="reset">关闭对比</el-button>
      </div>
      <p>{{ searchPlatforms[platform] }} · {{ selected.subject }} · {{ selected.path }}</p>
      <p v-if="selected.query">仅比较查询词「{{ selected.query }}」。查询词明细无法推算整页咨询量。</p>
      <div class="fields">
        <label>采用日期<input v-model="date" type="date" /></label>
        <label>每段天数<input v-model.number="duration" type="number" min="1" max="365" /></label>
      </div>
      <p>从完整文件取采用日期前后各一段，排除采用当天。缺少记录的日期不补零。</p>
      <template v-if="!selected.query">
        <label class="check"><input v-model="includeInquiries" type="checkbox" />
          我有权使用此平台和页面的每日实际咨询量，并已按点击去重
        </label>
        <label v-if="includeInquiries">每日咨询量（每行仅填日期和数量，含零值，不填客户资料）
          <textarea v-model="inquiries" rows="4" maxlength="30000" spellcheck="false" autocomplete="off" placeholder="YYYY-MM-DD,数量" />
        </label>
      </template>
      <div aria-live="polite">
        <p v-if="comparison.error" class="warn">{{ comparison.error }}</p>
        <template v-if="results">
          <p>采用前 {{ results.before.start }} 至 {{ results.before.end }} · 已覆盖 {{ results.before.days }}/{{ results.before.expectedDays }} 天</p>
          <p>采用后 {{ results.after.start }} 至 {{ results.after.end }} · 已覆盖 {{ results.after.days }}/{{ results.after.expectedDays }} 天</p>
          <table>
            <thead><tr><th>指标</th><th>采用前</th><th>采用后</th><th>变化</th></tr></thead>
            <tbody>
              <tr v-for="item in metrics" :key="item.key">
                <th scope="row">{{ item.name }}</th>
                <td>{{ display(results.before[item.key], item.rate) }}</td>
                <td>{{ display(results.after[item.key], item.rate) }}</td>
                <td>{{ display(results.delta?.[item.key], item.rate, true) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-if="includeInquiries && (results.before.consultations === null || results.after.consultations === null)" class="warn">
            咨询记录未覆盖全部日期，缺失区间不估算转化率。
          </p>
          <p :class="{ warn: !results.delta }">{{ results.notice }} “—”表示数据不足或分母为零。</p>
        </template>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import type { AuditRow } from '~/utils/seo-audit';
import { searchPlatforms, type SearchData, type SearchFilters } from '~/utils/seo-search-data';
import { compareWritingPeriods, parseWritingInquiries, suggestWritingTopics, writingWindows } from '~/utils/seo-writing-opportunities';

const props = defineProps<{ data: SearchData; filters: SearchFilters; siteUrl: string; rows: AuditRow[]; authorized: boolean }>();
const emit = defineEmits<{ select: [key: string] }>();
const platform = computed(() => props.filters.platform || (props.data.platforms.length === 1 ? props.data.platforms[0] : ''));
const source = computed(() => ({ data: props.data, pages: props.rows, siteUrl: props.siteUrl, authorized: props.authorized }));
const open = ref(false);
const pageNumber = ref(1);
const size = 5;
function toggleTopics(event: Event) {
  open.value = (event.currentTarget as HTMLDetailsElement).open;
}
const topics = computed(() => open.value && platform.value && props.authorized && props.data.byQuery
  ? suggestWritingTopics(source.value, props.filters) : undefined);
const shown = computed(() => topics.value?.topics.slice((pageNumber.value - 1) * size, pageNumber.value * size));
const format = (n: number) => n.toLocaleString('zh-CN');
const percent = (n: number) => n.toFixed(2) + '%';
function display(n: number | null | undefined, rate: boolean, change = false) {
  if (n == null) return '—';
  const value = rate ? Number(n.toFixed(2)) : n;
  const sign = change && value > 0 ? '+' : '';
  return sign + (rate ? (change ? value.toFixed(2) + ' 个百分点' : percent(value)) : format(value));
}
const allMetrics = [
  { key: 'impressions', name: '曝光', rate: false }, { key: 'clicks', name: '点击', rate: false },
  { key: 'ctr', name: '点击率', rate: true }, { key: 'consultations', name: '咨询量', rate: false },
  { key: 'conversion', name: '咨询转化率', rate: true },
] as const;
const metrics = computed(() => includeInquiries.value ? allMetrics : allMetrics.slice(0, 3));
interface Selection { key: string; subject: string; path: string; query?: string }
const selected = ref<Selection>();
const panel = ref<HTMLElement>();
const date = ref('');
const duration = ref(7);
const includeInquiries = ref(false);
const inquiries = ref('');
function reset() {
  selected.value = undefined;
  date.value = '';
  includeInquiries.value = false;
  inquiries.value = '';
}
function compare({ key, subject, path }: Selection, query?: string) {
  reset();
  if (!platform.value || !props.authorized || !key) return;
  selected.value = { key, subject, path, query };
  nextTick(() => panel.value?.focus());
}
defineExpose({ compare });
watch(includeInquiries, enabled => { if (!enabled) inquiries.value = ''; });
watch([() => props.filters, () => props.authorized], () => { reset(); pageNumber.value = 1; }, { deep: true });
watch(() => props.rows, reset);
const comparison = computed(() => {
  const target = selected.value;
  if (!target || !date.value || !props.authorized || !platform.value) return {};
  try {
    const windows = writingWindows(date.value, Number(duration.value));
    const results = compareWritingPeriods(source.value, {
      key: target.key, platform: platform.value, query: target.query, ...windows,
    }, includeInquiries.value ? {
      authorized: true, origin: props.data.origin, platform: platform.value, path: target.path,
      daily: parseWritingInquiries(inquiries.value),
    } : undefined);
    return { results };
  } catch (err) {
    return { error: err instanceof Error ? err.message : '无法比较，请核对统计日期与数据范围。' };
  }
});
const results = computed(() => comparison.value.results);
</script>

<style scoped>
.opportunities { display: grid; min-width: 0; gap: 12px; font-size: 14px; overflow-wrap: anywhere; }
.opportunities > details, section { min-width: 0; padding: 14px 16px; background: var(--color-bg-light); border-radius: 8px; }
summary { cursor: pointer; font-weight: 600; }
article, .heading, .buttons, .fields { display: flex; gap: 8px 12px; align-items: center; flex-wrap: wrap; }
article, .heading { justify-content: space-between; }
article { padding: 12px 0; border-top: 1px solid var(--color-border); }
article summary { font-weight: 400; font-size: 13px; }
.buttons .el-button { margin: 0; }
p, label { font-size: 13px; line-height: 1.7; margin: 4px 0; color: var(--color-text-muted); }
.warn { color: #984617; }
label:not(.check) { display: grid; gap: 4px; }
input:not([type=checkbox]), textarea { color: var(--color-primary); font: inherit; padding: 5px 8px; min-width: 0; border: 1px solid var(--color-border); border-radius: 5px; }
textarea { resize: vertical; }
table { width: 100%; border-collapse: collapse; font-variant-numeric: tabular-nums; margin: 10px 0; }
th, td { font-weight: 400; padding: 8px 4px; text-align: right; border-bottom: 1px solid var(--color-border); }
th:first-child { text-align: left; }
@media (max-width: 560px) {
  table { table-layout: fixed; font-size: 12px; }
  .opportunities > details, section { padding: 12px; }
}
</style>
