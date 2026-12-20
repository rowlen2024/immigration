<template>
  <div>
    <div class="options">
      <span>对比已发布版本</span>
      <el-input-number v-model="left" aria-label="较早版本" :min="1" :max="detail.active_version" :precision="0" controls-position="right" />
      <span>与</span>
      <el-input-number v-model="right" aria-label="另一版本" :min="1" :max="detail.active_version" :precision="0" controls-position="right" />
      <el-button :disabled="busy || !left || !right || left === right" @click="compare">查看规则差异</el-button>
      <span class="admin-row-meta">仅比较文本，不调用模型</span>
    </div>
    <AiRuleDiff
      v-if="pair" :before="pair[0].rules" :after="pair[1].rules"
      :before-label="'v' + pair[0].version" :after-label="'v' + pair[1].version"
    />

    <el-table v-loading="busy" :data="history" class="history">
      <el-table-column label="版本" width="95">
        <template #default="{ row }">
          <strong>v{{ row.version }}</strong>
          <div class="admin-row-meta">{{ row.version === detail.active_version ? '正在生效' : '' }}</div>
        </template>
      </el-table-column>
      <el-table-column label="发布记录" min-width="220">
        <template #default="{ row }">
          <div>{{ row.note }}</div>
          <div v-if="row.rollback_from" class="admin-row-meta">恢复自 v{{ row.rollback_from }} · 未重新试跑</div>
          <div class="admin-row-meta">{{ formatDateTime(row.published_at) }}</div>
          <div class="admin-row-meta">编辑 {{ operator(row.edited_by) }} · 发布 {{ operator(row.published_by) }}</div>
        </template>
      </el-table-column>
      <el-table-column label="试跑摘要与搭配版本" min-width="220">
        <template #default="{ row }">
          <div v-for="(summary, id) in row.tests" :key="id">
            {{ sampleName(String(id)) }} · {{ summary.passed ? '通过' : '未通过' }} · {{ summary.message }}
          </div>
          <div class="admin-row-meta">{{ describeVersions(row) }}</div>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="126" fixed="right">
        <template #default="{ row }">
          <el-button type="primary" link :disabled="busy" @click="show(row.version, false)">查看</el-button>
          <el-button
            v-if="canPublish && row.version !== detail.active_version" type="danger" link
            :disabled="busy || locked" @click="show(row.version, true)"
          >回滚</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination
      v-if="total > 20" :current-page="page" :total="total" :page-size="20" :disabled="busy"
      layout="prev, pager, next" @current-change="load"
    />
    <el-dialog v-model="visible" :title="'已发布版本 v' + selected?.version" width="min(690px, 92vw)" append-to-body>
      <template v-if="selected">
        <div class="admin-row-meta">{{ describeVersions(selected) }}</div>
        <section v-for="field in ruleFields" :key="field.key" class="rule">
          <strong>{{ field.title }}</strong>
          <div>{{ selected.rules[field.key] || '—' }}</div>
        </section>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import AiRuleDiff from '~/components/admin/AiRuleDiff.vue';
import { describeVersions, ruleFields, writingSkillsPath, type PublishedSkill, type SkillDetail, type SkillVersion } from '~/utils/ai-skills';
import { formatDateTime } from '~/utils/date';

const props = defineProps<{ detail: SkillDetail; canPublish: boolean; locked: boolean }>();
const emit = defineEmits<{ rollback: [target: PublishedSkill]; error: [error: unknown, message: string] }>();
const api = useApi();
const path = writingSkillsPath + '/' + props.detail.key + '/versions';
const page = ref(1);
const total = ref(0);
const history = ref<SkillVersion[]>([]);
const busy = ref(false);
const left = ref(Math.max(1, props.detail.active_version - 1));
const right = ref(props.detail.active_version);
const pair = ref<[PublishedSkill, PublishedSkill]>();
const selected = ref<PublishedSkill>();
const visible = ref(false);
const sampleName = (id: string) => props.detail.samples.find(item => item.id === id)?.name || id;
const operator = (id: number) => id ? '#' + id : '系统';
const version = (id: number) => api<PublishedSkill>(path + '/' + id, { cache: 'no-store', retry: 0 });

async function load(target: number) {
  busy.value = true;
  try {
    const data = await api<{ items: SkillVersion[]; total: number }>(path, {
      query: { page: target, per_page: 20 }, cache: 'no-store', retry: 0,
    });
    history.value = data.items;
    total.value = data.total;
    page.value = target;
  } catch (e) {
    emit('error', e, '读取历史版本失败');
  } finally {
    busy.value = false;
  }
}
onMounted(() => load(1));
async function show(id: number, rollback: boolean) {
  busy.value = true;
  try {
    const data = await version(id);
    if (rollback) emit('rollback', data);
    else {
      selected.value = data;
      visible.value = true;
    }
  } catch (e) {
    emit('error', e, '读取版本详情失败');
  } finally {
    busy.value = false;
  }
}
async function compare() {
  busy.value = true;
  try {
    pair.value = await Promise.all([version(left.value), version(right.value)]);
  } catch (e) {
    emit('error', e, '获取对比版本失败');
  } finally {
    busy.value = false;
  }
}
</script>

<style scoped>
.options { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; font-size: 14px; }
.options .el-input-number { width: 98px; }
.history, .el-pagination { margin-top: 18px; }
.rule { white-space: pre-wrap; overflow-wrap: anywhere; margin-top: 18px; line-height: 1.7; }
</style>
