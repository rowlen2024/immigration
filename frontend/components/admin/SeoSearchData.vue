<template>
  <section class="search-data" aria-label="搜索表现">
    <div class="source">
      <div class="line">
        <strong>从本机导入搜索数据</strong>
        <el-button link type="primary" @click="download">下载 CSV 模板</el-button>
      </div>
      <p>文件仅在当前工作台内存中分析，不会上传。转到站内检查只传递页面编号，不向模型提供查询词或统计数据。</p>
      <p v-if="origin">核对站点　{{ origin }}　·　UTF-8 CSV，最多 4 MB、50,000 条记录。重新导入会清除当前数据。</p>
      <p v-else class="warn" role="alert">未取得有效站点域名，暂时无法核对页面。</p>
      <details>
        <summary>查看列名和填写示例</summary>
        <p>必填平台、日期、页面、曝光、点击，查询词可选。兼容英文列名 platform、date、page、impressions、clicks、query。</p>
        <p>平台支持百度、Google、必应。日期为 YYYY-MM-DD。页面用站内路径或同源网址，不含查询参数与片段。曝光和点击用整数。</p>
        <p>每个文件只用一种维度。按页汇总可省略查询词或全部留空，按词统计时每行都要填写。同一平台、日期、页面和查询词不可重复。</p>
        <code>示例行　Google,2026-01-15,/about,150,3,香港身份</code>
      </details>
      <div class="line">
        <el-checkbox v-model="authorized">我有权使用此文件中的搜索数据</el-checkbox>
        <div>
          <input ref="picker" hidden type="file" accept=".csv,text/csv" aria-label="搜索表现 CSV 文件"
            :disabled="!authorized || !origin || busy" @change="importData" />
          <el-button type="primary" :loading="busy" :disabled="!authorized || !origin" @click="picker?.click()">
            {{ data ? '重新导入 CSV' : '导入 CSV' }}
          </el-button>
          <el-button v-if="data || busy || notice" @click="clear">清除数据</el-button>
        </div>
      </div>
      <p v-if="notice" class="warn" role="alert">{{ notice }}</p>
    </div>
    <template v-if="data && authorized">
      <div class="info" role="status">
        <strong>{{ data.platforms.map(p => searchPlatforms[p]).join('、') }} · {{ data.byQuery ? '查询词明细' : '按页汇总' }}</strong>
        <span>{{ data.start }} 至 {{ data.end }} · 共 {{ data.days }} 个有记录的日期，{{ format(data.rows.length) }} 条记录</span>
      </div>
      <p>只统计文件中出现的日期和{{ data.byQuery ? '查询词，部分词的合计不能代表整页流量' : '页面，未提供查询词明细' }}。点击率按合计点击量除以合计曝光量计算，低点击率也可能受排名和搜索意图影响。</p>
      <div class="filters">
        <label>平台
          <select v-model="filters.platform">
            <option value="">全部平台</option>
            <option v-for="platform in data.platforms" :key="platform" :value="platform">{{ searchPlatforms[platform] }}</option>
          </select>
        </label>
        <label>起始日期<input v-model="filters.start" type="date" :min="data.start" :max="data.end" /></label>
        <label>结束日期<input v-model="filters.end" type="date" :min="data.start" :max="data.end" /></label>
        <label>页面<input v-model="filters.page" type="search" placeholder="页面名称或路径" autocomplete="off" /></label>
        <label>查询词<input v-model="filters.query" type="search" :disabled="!data.byQuery"
          :placeholder="data.byQuery ? '筛选词后再汇总' : '本文件无查询词'" autocomplete="off" /></label>
        <label>最低曝光<input v-model.trim="filters.minImpressions" inputmode="numeric" maxlength="16" placeholder="不限" /></label>
        <label>最高点击率（%）<input v-model.trim="filters.maxCtr" inputmode="decimal" maxlength="6" placeholder="不限" /></label>
        <el-button @click="resetFilters">重置筛选</el-button>
      </div>
      <p v-if="filterIssue" class="warn" role="alert">{{ filterIssue }}</p>
      <template v-if="report">
        <div class="line">
          <div class="stats" aria-live="polite">
            <span>筛选后 <b>{{ format(report.pages.length) }}</b> 个路径</span>
            <span>曝光 <b>{{ format(report.totals.impressions) }}</b></span>
            <span>点击 <b>{{ format(report.totals.clicks) }}</b></span>
            <span>点击率 <b>{{ searchCtr(report.totals) }}</b></span>
            <span>未匹配 <b>{{ format(report.totals.unmatched) }}</b></span>
          </div>
          <el-button type="primary" :disabled="!report.keys.length" @click="select">
            转到站内检查（{{ report.keys.length }}）
          </el-button>
        </div>
        <p>汇总包含未匹配路径。零曝光显示“—”，限定最高点击率时会排除。仅将成功匹配且允许收录的普通页面、新闻和类目带到站内检查，仍需逐项选择。</p>
        <SeoWritingOpportunities
          ref="opportunities" :rows="rows" :data="data" :filters="filters" :site-url="siteUrl" :authorized="authorized"
          @select="key => emit('select', [key])"
        />
        <div v-if="report.pages.length" class="results">
          <div class="grid headings" aria-hidden="true"><span>页面 · 按曝光降序</span><span>曝光</span><span>点击</span><span>点击率</span></div>
          <article v-for="page in visible" :key="page.path">
            <div class="grid">
              <div class="identity">
                <strong v-if="page.subject">{{ page.subject }}</strong>
                <span>{{ page.path }}</span>
                <span v-if="page.reason" class="warn">{{ page.reason }}</span>
                <el-button v-if="page.key && !data.byQuery" type="primary" link :disabled="!onePlatform"
                  @click="opportunities?.compare(page)">对比采用前后</el-button>
                <el-button v-if="page.terms.size" type="primary" link :aria-expanded="expanded === page.path" @click="toggle(page.path)">
                  {{ expanded === page.path ? '收起查询词' : '查看查询词' }}（{{ page.terms.size }}）
                </el-button>
              </div>
              <span><small>曝光</small>{{ format(page.impressions) }}</span>
              <span><small>点击</small>{{ format(page.clicks) }}</span>
              <span><small>点击率</small>{{ searchCtr(page) }}</span>
            </div>
            <div v-if="expanded === page.path" class="terms">
              <div v-for="term in visibleTerms" :key="term.name" class="grid">
                <span class="identity">{{ term.name }}
                  <el-button v-if="page.key" type="primary" link :disabled="!onePlatform"
                    @click="opportunities?.compare(page, term.name)">对比此词</el-button>
                </span>
                <span><small>曝光</small>{{ format(term.impressions) }}</span>
                <span><small>点击</small>{{ format(term.clicks) }}</span>
                <span><small>点击率</small>{{ searchCtr(term) }}</span>
              </div>
              <el-pagination v-if="page.terms.size > size" v-model:current-page="termPage" small
                :page-size="size" :total="page.terms.size" :pager-count="5" layout="prev, pager, next" />
            </div>
          </article>
        </div>
        <p v-else class="empty">没有符合条件的记录，请调整筛选范围。</p>
        <el-pagination v-if="report.pages.length > size" v-model:current-page="pageNumber" small
          :page-size="size" :total="report.pages.length" :pager-count="5" layout="prev, pager, next" />
      </template>
    </template>
  </section>
</template>

<script setup lang="ts">
import type { AuditRow } from '~/utils/seo-audit';
import SeoWritingOpportunities from './SeoWritingOpportunities.vue';
import {
  emptySearchFilters, parseSearchCsv, searchCsvMaxBytes, searchCsvTemplate, searchCtr, searchFilterIssue,
  searchOrigin, searchPlatforms, summarizeSearch, type SearchData,
} from '~/utils/seo-search-data';

const props = defineProps<{ rows: AuditRow[]; siteUrl: string }>();
const emit = defineEmits<{ select: [keys: string[]] }>();
const origin = computed(() => searchOrigin(props.siteUrl));
const authorized = ref(false);
const picker = ref<HTMLInputElement>();
const busy = ref(false);
const notice = ref('');
const data = shallowRef<SearchData>();
const filters = reactive(emptySearchFilters());
const opportunities = ref<InstanceType<typeof SeoWritingOpportunities>>();
const onePlatform = computed(() => !!filters.platform || data.value?.platforms.length === 1);
const size = 20;
const pageNumber = ref(1);
const termPage = ref(1);
const expanded = ref('');
let revision = 0;

const format = (n: number) => n.toLocaleString('zh-CN');
const filterIssue = computed(() => searchFilterIssue(filters));
const report = computed(() => data.value && authorized.value && origin.value && !filterIssue.value
  ? summarizeSearch(data.value, origin.value, props.rows, filters) : undefined);
const visible = computed(() => report.value?.pages.slice((pageNumber.value - 1) * size, pageNumber.value * size) ?? []);
const terms = computed(() => {
  const page = visible.value.find(item => item.path === expanded.value);
  return page ? Array.from(page.terms.values()).sort((a, b) => b.impressions - a.impressions || a.name.localeCompare(b.name)) : [];
});
const visibleTerms = computed(() => terms.value.slice((termPage.value - 1) * size, termPage.value * size));

function toggle(path: string) {
  expanded.value = expanded.value === path ? '' : path;
  termPage.value = 1;
}

function resetFilters() {
  Object.assign(filters, emptySearchFilters(), { start: data.value?.start || '', end: data.value?.end || '' });
  pageNumber.value = 1;
  toggle('');
}

function discard() {
  revision++;
  busy.value = false;
  data.value = undefined;
  notice.value = '';
  if (picker.value) picker.value.value = '';
  resetFilters();
}
function clear() {
  if (authorized.value) authorized.value = false;
  else discard();
}
watch(authorized, ok => { if (!ok) discard(); }, { flush: 'sync' });
watch(origin, clear, { flush: 'sync' });
watch(report, () => { pageNumber.value = 1; toggle(''); });
watch(pageNumber, () => toggle(''));
onBeforeUnmount(clear);
defineExpose({ clear });

async function importData(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file || !authorized.value || !origin.value || busy.value) return;
  const current = ++revision;
  data.value = undefined;
  notice.value = '';
  resetFilters();
  if (!/\.csv$/i.test(file.name) || file.size > searchCsvMaxBytes) {
    notice.value = '请选择 4 MB 以内的 UTF-8 CSV 文件。';
    return;
  }
  busy.value = true;
  try {
    const bytes = await file.arrayBuffer();
    if (revision !== current || !authorized.value) return;
    data.value = parseSearchCsv(bytes, origin.value);
    resetFilters();
  } catch (err) {
    if (current === revision) notice.value = err instanceof Error ? err.message : '无法读取文件，请重试。';
  } finally {
    if (current === revision) busy.value = false;
  }
}

function select() {
  if (authorized.value && report.value?.keys.length) emit('select', [...report.value.keys]);
}

function download() {
  const url = URL.createObjectURL(new Blob([searchCsvTemplate], { type: 'text/csv;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = '搜索表现模板.csv';
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
</script>

<style scoped>
.search-data { display: grid; gap: 14px; min-width: 0; color: var(--color-primary); font-size: 14px; }
.search-data p, .info span, .identity span { margin: 0; font-size: 13px; line-height: 1.7; color: var(--color-text-muted); }
.source { display: grid; gap: 8px; background: var(--color-bg-light); padding: 14px 16px; border-radius: 8px; }
.line, .info, .stats { display: flex; align-items: center; justify-content: space-between; gap: 8px 16px; flex-wrap: wrap; }
.info, .stats { justify-content: flex-start; }
.info strong { font-weight: 600; }
summary, .identity .el-button { color: var(--color-primary); cursor: pointer; }
details p, code { display: block; margin-top: 5px; }
.source :deep(.el-checkbox) { white-space: normal; height: auto; }
.filters { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); align-items: end; gap: 10px; }
.filters label { display: grid; gap: 5px; font-size: 13px; min-width: 0; }
.filters input, .filters select { box-sizing: border-box; width: 100%; min-width: 0; height: 34px; color: inherit; background: white; font: inherit; border: 1px solid var(--color-border); border-radius: 5px; padding: 5px 8px; }
.filters input:disabled { background: var(--color-bg-light); }
.results, .terms, .source { min-width: 0; overflow-wrap: anywhere; }
.results { border: 1px solid var(--color-border); border-radius: 8px; }
.grid { display: grid; grid-template-columns: minmax(0, 1fr) repeat(3, minmax(90px, 15%)); align-items: center; gap: 10px; padding: 12px; }
.grid > span:not(:first-child) { text-align: right; font-variant-numeric: tabular-nums; }
.grid small { display: none; }
.headings { background: var(--color-bg-light); color: var(--color-text-muted); font-size: 13px; }
article { border-top: 1px solid var(--color-border); }
.identity { display: grid; justify-items: start; overflow-wrap: anywhere; }
.search-data .warn { color: #984617; }
.terms { background: var(--color-bg-light); font-size: 13px; }
.terms .grid { border-top: 1px solid var(--color-border); }
.empty { text-align: center; padding: 18px; }
.search-data :deep(.el-pagination) { justify-self: end; max-width: 100%; overflow-x: auto; }
@media (max-width: 760px) {
  .filters { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .grid > :first-child { grid-column: 1 / -1; }
  .grid > span:not(:first-child) { text-align: left; }
  .grid small { display: block; color: var(--color-text-muted); }
  .headings { display: none; }
}
@media (max-width: 390px) {
  .filters { grid-template-columns: minmax(0, 1fr); }
}
</style>
