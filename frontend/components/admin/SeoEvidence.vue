<template>
  <section class="evidence" aria-label="补充依据">
    <details>
      <summary>从正文选取依据</summary>
      <p v-if="!paragraphs">正文可能含个人资料或密钥，请先在编辑器中处理。</p>
      <template v-else>
        <el-input v-model="keyword" clearable placeholder="查找正文中的关键词" aria-label="查找正文依据" />
        <div class="passages">
          <label v-for="text in matches" :key="text">
            <input type="checkbox" :checked="includes(text)" @change="toggle({ text })" />
            {{ text }}
          </label>
          <small v-if="!matches.length">没有匹配的正文段落。</small>
        </div>
      </template>
    </details>
    <details>
      <summary>从政策知识库选择</summary>
      <template v-if="hasPermission('ai:policy')">
        <PaginatedMultiSelect v-model="policyId" single :load-options="loadOptions" :page-size="20"
          aria-label="搜索已发布政策" placeholder="搜索已发布政策" />
        <p v-if="status" role="status">{{ status }}</p>
        <template v-if="candidate">
          <p>{{ candidate.text }}</p>
          <el-button plain type="primary" :disabled="includes(candidate.text)" @click="toggle(candidate)">加入这条政策依据</el-button>
        </template>
      </template>
      <p v-else>当前账号没有政策知识库权限，可从正文选取依据。</p>
    </details>
    <small>已选 {{ selected.length }} 项 · {{ [...text].length }} / {{ limit }} 字。政策仅作参考，需核对适用对象与日期。</small>
    <div v-for="item in selected" :key="item.text" class="selected">
      <p>{{ item.text }}</p>
      <el-button link type="primary" @click="toggle(item)">移除依据</el-button>
    </div>
  </section>
</template>

<script setup lang="ts">
import type { PaginatedSelectRequest } from '~/types/paginated-select';
import type { PolicyDetail, PolicySummary } from '~/utils/ai-policies';
import { seoEvidencePassages } from '~/utils/seo-input';
import { policyExcerpt, type ReviewEvidence } from '~/utils/seo-review';
import PaginatedMultiSelect from './PaginatedMultiSelect.vue';

/** 选取时不改变编辑器原稿。 */
const props = defineProps<{
  /** 打开审核时读取的原文。 */
  content: string;
  /** 当前写作场景允许的材料字数。 */
  limit: number;
}>();
/** 已核对的依据保留选择顺序。 */
const selected = defineModel<ReviewEvidence[]>({ required: true });
/** 当前预览文字和发送材料使用相同的分隔方式。 */
const text = computed(() => selected.value.map(item => item.text).join('\n'));
/** 远程检索沿用后台账号权限。 */
const { hasPermission } = usePermissions();
/** 政策知识库的后台请求入口。 */
const api = useApi();
/** 只在本地检索正文。 */
const keyword = ref('');
/** 含正文限定条件的可见段落。 */
const paragraphs = computed(() => seoEvidencePassages(props.content));
/** 筛选不改变已勾选的原文。 */
const matches = computed(() => paragraphs.value?.filter(row => row.includes(keyword.value)) || []);
/** 正在查看的政策编号。 */
const policyId = ref<number | null>(null);
/** 核对后才能加入的适用政策。 */
const candidate = shallowRef<ReviewEvidence>();
/** 最近一次查询进展或失败原因。 */
const status = ref('');

/** 每次只请求一页已发布政策。 */
async function loadOptions({ page, perPage, keyword }: PaginatedSelectRequest) {
  const data = await api<{ items: PolicySummary[]; total: number }>('/admin/ai-policies', {
    query: {
      page,
      per_page: perPage,
      state: 'published',
      keyword,
    },
    cache: 'no-store',
    retry: 0,
  });
  return {
    items: data.items.map(item => ({
      value: item.id,
      label: item.title + ' · v' + item.current_version,
    })),
    total: data.total,
  };
}

// 切换选择时中止旧请求，不让迟到的详情替换当前预览。
watch(policyId, async (id, _, cleanup) => {
  candidate.value = undefined;
  status.value = '';
  if (!id) return;
  const request = new AbortController();
  cleanup(() => request.abort());
  status.value = '正在核对版本…';
  try {
    const detail = await api<PolicyDetail>('/admin/ai-policies/' + id, {
      signal: request.signal,
      cache: 'no-store',
      retry: 0,
    });
    if (request.signal.aborted) return;
    candidate.value = policyExcerpt(detail);
    status.value = candidate.value ? '' : '这条政策当前没有适用的已发布版本。';
  } catch {
    if (!request.signal.aborted) status.value = '读取失败，请重新选择政策。';
  }
});

/** 同一段材料只发送一次。 */
function includes(value: string) {
  return selected.value.some(item => item.text === value);
}

/** 选入或撤下整段材料，超长时由发送预览提示精简。 */
function toggle(value: ReviewEvidence) {
  selected.value = includes(value.text) ? selected.value.filter(item => item.text !== value.text) : [...selected.value, value];
}
</script>

<style scoped>
.evidence { display: grid; gap: 10px; }
summary { color: #205989; cursor: pointer; font-weight: 600; margin-bottom: 6px; }
.passages { max-height: 200px; overflow: auto; }
label, .selected { display: block; padding: 8px; border-bottom: 1px solid #e2eaf1; cursor: pointer; }
.selected { background: #eef7f5; cursor: auto; }
p { white-space: pre-line; margin: 4px 0; }
</style>
