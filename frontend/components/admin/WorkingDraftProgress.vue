<template>
  <el-drawer :model-value="true" title="继续核对工作稿" size="min(840px, 100%)" :show-close="!locked"
    :close-on-click-modal="false" :close-on-press-escape="!locked" @close="emit('close')">
    <div class="working-progress">
      <h3>{{ row.subject }}</h3>
      <p>这是上次提交的工作稿文字。请到编辑器核对后采用和保存。结构不符时，仍可逐段复制。</p>
      <p v-if="locked" role="status">正在查询工作稿进度…</p>
      <section v-if="snapshot && task">
        <p>本篇已用 {{ task.calls }} 次 · 剩余 {{ Math.max(0, task.budget - task.calls) }} 次
          · 暂存至 {{ reviewTime.format(new Date(task.expires_at)) }}</p>
        <p v-if="task.reason" class="warning">{{ task.reason }}</p>
        <p v-if="retryable" class="warning">{{ retryHint(task, snapshot.part_count) }}</p>
        <details>
          <summary>查看提交材料</summary>
          <p v-if="snapshot.reader">读者　{{ snapshot.reader }}</p>
          <p v-if="snapshot.references">资料　{{ snapshot.references }}</p>
          <p v-if="snapshot.brief">修订意见　{{ snapshot.brief }}</p>
          <p v-if="snapshot.project_ids?.length">项目　{{ snapshot.project_ids.join('、') }}</p>
          <p>SEO 标题　{{ snapshot.seo.title || '空' }}</p>
          <p>SEO 描述　{{ snapshot.seo.description || '空' }}</p>
          <p v-for="block in snapshot.blocks" :key="block.id">{{ block.text }}</p>
        </details>
        <WritingPreview v-if="task.checks?.length || task.blocks?.length || task.issues?.length"
          :task="task" :blocks="snapshot.blocks" :subject="snapshot.subject" content="" :fields="snapshot.seo"
          :seo-only="false" submitted />
      </section>
      <p v-if="message || error" class="warning" role="alert">{{ message || error }}</p>
    </div>
    <template #footer>
      <div class="actions">
        <el-button v-if="running && snapshot" @click="cancel">停止任务</el-button>
        <template v-else-if="!locked">
          <el-button @click="emit('close')">返回列表</el-button>
          <el-button v-if="!snapshot" @click="restore">重新查询进度</el-button>
          <el-button v-else-if="retryable" type="primary" @click="start">{{ task?.stage === 'seo' ? '只重试 SEO' : '继续任务' }}</el-button>
          <el-button v-if="snapshot && task?.blocks?.length && ['done','needs_review','failed'].includes(task.state)"
            type="primary" @click="emit('candidate', { ...snapshot, task })">到编辑器核对</el-button>
          <el-button v-if="hasNext" @click="emit('next')">下一篇工作稿</el-button>
        </template>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import { useWritingTask, retryHint, type ReviewSnapshot } from '~/composables/useWritingTask';
import type { AuditRow } from '~/utils/seo-audit';
import { reviewTime } from '~/utils/seo-review';
import WritingPreview from './WritingPreview.vue';

const props = defineProps<{ row: AuditRow; progressId: string; hasNext: boolean; busy: boolean; message: string }>();
const emit = defineEmits<{ close: []; next: []; candidate: [snapshot: ReviewSnapshot]; denied: []; pending: [] }>();
const { task, running, error, resume, cancel, restoreProgress } = useWritingTask(() => emit('denied'));
const snapshot = shallowRef<ReviewSnapshot>();
const locked = computed(() => props.busy || running.value);
const retryable = computed(() => task.value && ['failed', 'ready', 'waiting', 'running'].includes(task.value.state));
async function restore() {
  if (!locked.value) snapshot.value = await restoreProgress(props.progressId, props.row.id, props.row.baseRevision || '');
}
async function start() {
  if (locked.value || !retryable.value || !task.value) return;
  await resume(task.value.state === 'failed' && task.value.calls >= task.value.budget ? 1 : 0);
  emit('pending');
}
onMounted(restore);
</script>

<style scoped>
.working-progress { color: #253e53; font-size: 14px; line-height: 1.7; overflow-wrap: anywhere; }
h3 { font-size: 17px; margin: 0; }
p { margin: 6px 0; white-space: pre-line; }
details { margin: 14px 0; }
summary { color: #205989; cursor: pointer; }
.actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.actions .el-button { margin: 0; }
.warning { color: #965214; }
</style>
