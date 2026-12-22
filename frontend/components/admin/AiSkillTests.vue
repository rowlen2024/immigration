<template>
  <section>
    <div class="controls">
      <el-select v-model="selection" aria-label="选择材料" :disabled="running" class="sample">
        <el-option-group label="发布必测">
          <el-option v-if="detail.samples.length > 1" label="全部必测样例" value="all" />
          <el-option v-for="item in detail.samples" :key="item.id" :value="item.id" :label="trialScope(item) + ' · ' + item.name" />
        </el-option-group>
        <el-option label="临时材料" value="custom" />
      </el-select>
      <el-select v-if="custom && detail.samples.length > 1" v-model="customScope" aria-label="试跑阶段和场景" :disabled="running" class="scene">
        <el-option v-for="item in detail.samples" :key="item.id" :value="item.id" :label="trialScope(item)" />
      </el-select>
      <span v-if="custom" class="admin-row-meta">仅限经授权的脱敏材料。临时结果不计入必测。</span>
      <el-checkbox v-if="custom && scene !== 'seo-category'" v-model="enhanced" :disabled="running">
        增强摘录 · 最多 4000 字
      </el-checkbox>
    </div>

    <el-form v-if="custom" label-position="top" :disabled="running" @submit.prevent>
      <div class="columns">
        <el-form-item label="主题"><el-input v-model="input.subject" /></el-form-item>
        <el-form-item v-if="stage === 'seo'" label="SEO 标题"><el-input v-model="input.title" /></el-form-item>
        <el-form-item v-if="stage === 'seo'" label="SEO 描述"><el-input v-model="input.description" type="textarea" :rows="3" /></el-form-item>
        <el-form-item label="正文或类目介绍"><el-input v-model="input.content" type="textarea" :rows="3" /></el-form-item>
      </div>
      <div v-if="prepared.error" class="admin-row-meta">{{ prepared.error }}</div>
    </el-form>
    <details v-if="samples.length" :open="custom">
      <summary>查看发送内容{{ custom && prepared.partial ? ' · 已选取部分正文' : '' }}</summary>
      <div v-for="item in samples" :key="item.id" class="panel">
        <strong>{{ trialScope(item) }} · {{ item.name }}</strong>
        <div v-for="(label, key) in sources" :key="key">{{ label }} · {{ item.input[key] || '—' }}</div>
      </div>
    </details>
    <p class="admin-row-meta">按次调用模型，可能产生费用。仅供核对，不写入页面。完整结果仅本次可见，重新试跑会再次计费。</p>
    <div class="controls">
      <template v-if="!running">
        <el-button type="primary" :disabled="!canRun" @click="start(false)">仅测草稿 · {{ samples.length }} 次</el-button>
        <el-button :disabled="!canRun" @click="start(true)">对比生效版与草稿 · {{ samples.length * 2 }} 次</el-button>
      </template>
      <el-button v-else :disabled="stopping" @click="stopping = true">{{ stopping ? '将在本次完成后停止' : '停止后续请求' }}</el-button>
      <el-button v-if="!running && queue.length" :disabled="!canRun" @click="run">继续剩余 {{ queue.length }} 次</el-button>
      <span v-if="running || queue.length" aria-live="polite">剩余 {{ queue.length }} 次</span>
    </div>

    <div v-for="item in shown" :key="item.id" class="outcome">
      <strong>{{ item.name }}</strong>
      <div :class="{ columns: comparing }">
        <div v-for="target in targets" :key="target" class="panel">
          <strong>{{ target === 'draft' ? '草稿修订 ' + detail.draft_revision : '生效版 v' + detail.active_version }}</strong>
          <template v-for="trial in [results[item.id]?.[target]]" :key="trial?.test_id">
            <div v-if="!trial" class="admin-row-meta">尚未完成</div>
            <template v-else>
              <div class="admin-row-meta">{{ trialScope(trial) }} · {{ describeVersions(trial) }}</div>
              <div v-if="trial.sample_kind === 'custom'">已完成 · 不参与必测 · {{ trial.latency_ms }} ms</div>
              <div v-else :class="trial.passed ? 'pass' : 'warning'">
                {{ trial.passed ? '通过' : '未通过' }} · {{ trial.message }} · {{ trial.latency_ms }} ms
              </div>
              <div v-if="trial.preview" class="preview">{{ trial.preview }}</div>
              <div v-else :class="{ warning: trial.result.status.startsWith('needs_') }">{{ statuses[trial.result.status] }} · {{ trial.result.reason }}</div>
              <div v-if="trial.result.focus">主题 · {{ trial.result.focus }}</div>
              <template v-if="trial.result.status === 'suggested' && trial.result.suggestion">
                <div>标题 · {{ trial.result.suggestion.title }}</div>
                <div>描述 · {{ trial.result.suggestion.description }}</div>
                <div v-if="trial.result.apply" class="admin-row-meta">
                  <div v-for="(state, field) in trial.result.apply" :key="field">
                    {{ actions[field] }} · {{ state.allowed ? '可采用' : '不可采用' }} {{ state.reason }}
                  </div>
                </div>
              </template>
              <div v-for="(itemWarning, i) in trial.result.warnings" :key="i" class="warning">{{ itemWarning }}</div>
              <div v-for="(issue, i) in trial.result.issues" :key="i" class="warning">
                {{ issue.segment || issue.field }} {{ issue.quote }} · {{ issue.reason }}
              </div>
              <details v-if="trial.result.basis?.length">
                <summary>查看依据</summary>
                <div v-for="(basis, i) in trial.result.basis" :key="i">{{ sources[basis.source] }} · {{ basis.quote }}</div>
              </details>
            </template>
          </template>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { prepareSeoInput } from '~/utils/seo-input';
import { aiTimeoutHint, withAIRequestTimeout } from '~/utils/ai-timeout';
import { describeVersions, skillVersions, trialScope, writingSkillsPath, type SkillDetail, type SkillSample, type SkillTests, type SkillTrial } from '~/utils/ai-skills';

type Target = 'active' | 'draft';
const props = defineProps<{ detail: SkillDetail; locked: boolean }>();
const emit = defineEmits<{
  busy: [value: boolean];
  tests: [value: SkillTests];
  error: [error: unknown, message: string];
}>();
const api = useApi();
const statuses = { suggested: '已生成建议', keep: '保留原稿', needs_input: '需补充', needs_review: '需核实' };
const sources = { subject: '主题', title: '标题', description: '描述', excerpt: '摘录' };
const actions = { title: '仅标题', description: '仅描述', both: '同时采用' };
const input = reactive({ subject: '', title: '', description: '', content: '' });
const selection = ref(props.detail.samples.length > 1 ? 'all' : props.detail.samples[0]?.id);
const customScope = ref(props.detail.samples[0]?.id);
const selectedScope = computed(() => props.detail.samples.find(item => item.id === customScope.value));
const scene = computed(() => selectedScope.value?.scene || '');
const stage = computed(() => selectedScope.value?.stage || '');
const custom = computed(() => selection.value === 'custom');
const enhanced = ref(false);
const prepared = computed(() => prepareSeoInput({
  ...input, title: stage.value === 'seo' ? input.title : '', description: stage.value === 'seo' ? input.description : '',
  kind: scene.value === 'seo-category' ? 'category' : 'page',
  pageType: scene.value === 'seo-news' ? 'news' : 'default',
}, { enhanced: enhanced.value && scene.value !== 'seo-category' }));
const samples = computed<SkillSample[]>(() => {
  if (custom.value) return prepared.value.error || !selectedScope.value ? [] : [{
    id: 'custom', name: '临时材料', scene: scene.value, stage: stage.value, input: prepared.value.payload,
  }];
  return props.detail.samples.filter(item => selection.value === 'all' || selection.value === item.id);
});

const running = ref(false);
const stopping = ref(false);
const comparing = ref(false);
const queue = ref<{ target: Target; sample: SkillSample }[]>([]);
const shown = ref<SkillSample[]>([]);
const results = ref<Record<string, Partial<Record<Target, SkillTrial>>>>({});
const canRun = computed(() => !props.locked && samples.value.length > 0);
const targets = computed<Target[]>(() => comparing.value ? ['active', 'draft'] : ['draft']);
let disposed = false;
onBeforeUnmount(() => { disposed = true; });
watch([selection, input, customScope, enhanced], () => {
  shown.value = [];
  results.value = {};
  queue.value = [];
});

function start(compare: boolean) {
  if (!canRun.value || running.value) return;
  comparing.value = compare;
  shown.value = samples.value;
  results.value = {};
  queue.value = shown.value.flatMap(sample => targets.value.map(target => ({ sample, target })));
  void run();
}

async function run() {
  if (running.value || !canRun.value) return;
  running.value = true;
  stopping.value = false;
  emit('busy', true);
  const versions = skillVersions(props.detail);
  try {
    // 逐条出队。遇到失败或限流，保留本条和剩余任务供人工继续。
    while (!disposed && !stopping.value && queue.value.length) {
      const { target, sample } = queue.value[0];
      if (target === 'draft' && !custom.value) {
        const pending = { ...props.detail.tests };
        delete pending[sample.id];
        emit('tests', pending);
      }
      const data = await withAIRequestTimeout(signal => api<SkillTrial>(writingSkillsPath + '/' + props.detail.key + '/test', {
        method: 'POST', retry: 0, signal,
        body: {
          ...versions, target, scene: sample.scene, stage: sample.stage,
          ...(custom.value ? { sample: sample.input } : { sample_id: sample.id }),
        },
      }));
      if (disposed) return;
      results.value[sample.id] = { ...results.value[sample.id], [target]: data };
      emit('tests', data.tests || {});
      queue.value.shift();
    }
  } catch (e) {
    if (!disposed) emit('error', e, aiTimeoutHint(e, '试跑未完成，请稍后手动继续'));
  } finally {
    running.value = false;
    if (!disposed) emit('busy', false);
  }
}
</script>

<style scoped>
section { font-size: 14px; line-height: 1.7; }
.controls { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; margin: 14px 0; }
.controls .el-button { margin-left: 0; }
.sample { width: min(360px, 100%); }
.scene { width: min(210px, 100%); }
.preview { margin-top: 10px; white-space: pre-wrap; }
.columns { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0 18px; }
summary { color: var(--color-primary); cursor: pointer; }
.outcome { margin-top: 20px; }
.panel { padding: 14px 16px; background: var(--color-bg-surface-muted); white-space: pre-wrap; overflow-wrap: anywhere; margin: 10px 0; border-radius: 8px; }
.pass { color: var(--color-success); }
.warning { color: var(--color-warning); }
@media (max-width: 767px) { .columns { grid-template-columns: minmax(0, 1fr); } }
</style>
