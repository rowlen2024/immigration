<template>
  <p v-if="!platform">效果对比需使用同一个平台，请在筛选中指定平台。</p>
  <section v-else-if="selected" ref="panel" tabindex="-1" aria-label="采用前后效果对比">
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
</template>

<script setup lang="ts">
import type { AuditPath } from '~/utils/seo-audit';
import { searchPlatforms, type SearchData, type SearchFilters } from '~/utils/seo-search-data';
import { compareSeoPeriods, parseSeoInquiries, seoWindows } from '~/utils/seo-comparison';

// 搜索工作台传入的报表及当前可见范围。
const props = defineProps<{
  // 导入的完整搜索数据。
  data: SearchData;
  // 当前搜索条件。
  filters: SearchFilters;
  // 官网地址。
  siteUrl: string;
  // 当前可见的页面清单。
  rows: AuditPath[];
  // 操作人是否已确认用数授权。
  authorized: boolean;
}>();
// 多平台报表需要手动指定对比平台。
const platform = computed(() => props.filters.platform || (props.data.platforms.length === 1 ? props.data.platforms[0] : ''));
// 按最新的可见页面和授权状态关联完整报表。
const source = computed(() => ({ data: props.data, pages: props.rows, siteUrl: props.siteUrl, authorized: props.authorized }));
// 为整数指标添加千位分隔符。
const format = (n: number) => n.toLocaleString('zh-CN');
// 以两位小数显示百分比。
const percent = (n: number) => n.toFixed(2) + '%';
// 显示指标或前后差值，比率差值使用百分点。
function display(n: number | null | undefined, rate: boolean, change = false) {
  if (n == null) return '—';
  const value = rate ? Number(n.toFixed(2)) : n;
  const sign = change && value > 0 ? '+' : '';
  return sign + (rate ? (change ? value.toFixed(2) + ' 个百分点' : percent(value)) : format(value));
}
// 前三项来自搜索数据，后两项需要另行提供咨询量。
const allMetrics = [
  { key: 'impressions', name: '曝光', rate: false }, { key: 'clicks', name: '点击', rate: false },
  { key: 'ctr', name: '点击率', rate: true }, { key: 'consultations', name: '咨询量', rate: false },
  { key: 'conversion', name: '咨询转化率', rate: true },
] as const;
// 按授权情况选择展示的指标。
const metrics = computed(() => includeInquiries.value ? allMetrics : allMetrics.slice(0, 3));
// 工作台选中的对比对象。
interface Selection {
  // 页面标识。
  key: string;
  // 页面标题或类目名称。
  subject: string;
  // 站内路径。
  path: string;
  // 按查询词对比时指定的词。
  query?: string;
}
// 当前选择的页面和查询词。
const selected = ref<Selection>();
// 打开对比时接收键盘焦点的区域。
const panel = ref<HTMLElement>();
// 用户填写的采用日期。
const date = ref('');
// 采用前后各自统计的天数。
const duration = ref(7);
// 本次对比是否获准使用咨询量。
const includeInquiries = ref(false);
// 仅在当前面板保留的每日咨询量文本。
const inquiries = ref('');
// 清除选择、日期和已授权的咨询量。
function reset() {
  selected.value = undefined;
  date.value = '';
  includeInquiries.value = false;
  inquiries.value = '';
}
// 打开选中页面的对比面板并移入焦点。
function compare({ key, subject, path }: Selection, query?: string) {
  reset();
  if (!platform.value || !props.authorized || !key) return;
  selected.value = { key, subject, path, query };
  nextTick(() => panel.value?.focus());
}
defineExpose({ compare });
watch(includeInquiries, enabled => { if (!enabled) inquiries.value = ''; });
watch([() => props.filters, () => props.authorized], reset, { deep: true });
watch(() => props.rows, reset);
// 使用本地数据计算两个区间的表现，向编辑显示输入问题。
const comparison = computed(() => {
  const target = selected.value;
  if (!target || !date.value || !props.authorized || !platform.value) return {};
  try {
    const windows = seoWindows(date.value, Number(duration.value));
    const results = compareSeoPeriods(source.value, {
      key: target.key, platform: platform.value, query: target.query, ...windows,
    }, includeInquiries.value ? {
      authorized: true, origin: props.data.origin, platform: platform.value, path: target.path,
      daily: parseSeoInquiries(inquiries.value),
    } : undefined);
    return { results };
  } catch (err) {
    return { error: err instanceof Error ? err.message : '无法比较，请核对统计日期与数据范围。' };
  }
});
// 成功计算后用于表格展示的统计结果。
const results = computed(() => comparison.value.results);
</script>

<style scoped>
section { min-width: 0; padding: 14px 16px; background: var(--color-bg-light); border-radius: 8px; overflow-wrap: anywhere; }
.heading, .fields { display: flex; gap: 8px 12px; align-items: center; flex-wrap: wrap; }
.heading { justify-content: space-between; }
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
  section { padding: 12px; }
}
</style>
