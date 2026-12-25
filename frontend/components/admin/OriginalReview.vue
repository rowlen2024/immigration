<template>
  <el-drawer :model-value="true" title="审核原文" size="min(840px, 100%)" :show-close="!locked"
    :close-on-click-modal="false" :close-on-press-escape="!locked" @close="emit('close')">
    <div class="original-review">
      <h3>{{ preview?.subject || row.subject }}</h3>
      <p class="muted">只审核已保存的标题和正文。通过后自动记录结果，保留现有正文和 SEO。</p>
      <div v-if="!started">
        <fieldset :disabled="locked" :inert="locked">
          <details :open="!!note?.evidence.length">
            <summary>{{ canReadProjects ? '读者、参考资料和关联项目' : '读者和参考资料' }}（选填）</summary>
            <label>目标读者<el-input v-model="reader" maxlength="200" aria-label="目标读者" /></label>
            <label>政策依据与公开参考资料
              <el-input v-model="references" type="textarea" :rows="4" maxlength="4000" aria-label="公开参考资料"
                placeholder="请填写可公开的纯文本，勿粘贴客户档案" />
            </label>
            <template v-if="canReadProjects">
              <label>引用已发布项目
                <PaginatedMultiSelect v-model="projectIds" :load-options="loadOptions" :page-size="20" :disabled="locked"
                  placeholder="搜索项目名称" aria-label="引用已发布项目" />
              </label>
              <small>最多选 12 个，仅作审核资料，不改变页面关联。</small>
            </template>
          </details>
        </fieldset>
        <p v-if="locked" role="status">正在核对已保存的原文和资料…</p>
        <p v-else-if="blocked" role="alert" class="warning">{{ blocked }}</p>
        <p v-else-if="changed" class="warning">补充资料已变化，请更新预览再开始审核。更新预览不调用模型。</p>
      </div>

      <template v-if="preview && !changed">
        <p>已读取 {{ preview.blocks.length }} 个文本块，共 {{ preview.part_count }} 批，最多调用 {{ task?.budget ?? preview.task.budget }} 次。</p>
        <p v-if="!started" class="muted">请核对发送内容。确认后通过后台配置的 Sub2API 或 OpenAI 渠道发送，可能产生费用。HTTP 传输可能为明文。</p>
        <details>
          <summary>查看发送内容</summary>
          <div class="material">
            <p>标题　{{ preview.subject }}</p>
            <p v-if="input.reader">读者　{{ input.reader }}</p>
            <p v-if="input.references">资料　{{ input.references }}</p>
            <p v-if="input.project_ids?.length">项目　{{ input.project_ids.map(id => projectNames.get(id)).join('、') }}（名称、地区、简介和适用人群）</p>
            <p>SEO 标题　{{ preview.seo.title || '未填写' }}</p>
            <p>SEO 描述　{{ preview.seo.description || '未填写' }}</p>
            <p v-for="block in preview.blocks" :key="block.id">{{ block.text }}</p>
          </div>
        </details>
      </template>

      <section v-if="started && task && preview">
        <div class="line" role="status">
          <strong>{{ status }}</strong>
          <span class="muted">已用 {{ task.calls }} 次 · 剩余 {{ Math.max(0, task.budget - task.calls) }} 次</span>
        </div>
        <progress v-if="running && !recording" :max="task.budget" :value="task.calls" aria-label="已用调用次数" />
        <p v-if="recorded" class="success">已记录审核结果，原文和 SEO 未改动。</p>
        <p v-else-if="approved && !recording" class="warning">尚未确认审核结果已记录。重试记录不会调用模型。</p>
        <p v-if="approved && task.state === 'failed'" class="warning">正文已通过，SEO 建议生成失败。</p>
        <p v-if="task.reason" class="warning">{{ task.reason }}</p>
        <p v-if="needsRevision">请核对下方问题，再选择 AI 或手动修订。原文未改动。</p>
        <p v-if="retryable && !locked" class="warning">继续任务可能产生费用{{ extraBudget ? '，本次追加 1 次调用额度' : '' }}。</p>
        <WritingPreview v-if="approved || needsRevision" :task="task" :blocks="preview.blocks" :subject="preview.subject"
          content="" :fields="preview.seo" :seo-only="false" saved-original />
      </section>
      <p v-if="message || error" class="warning" role="alert">{{ message || error }}</p>
    </div>
    <template #footer>
      <div class="line">
        <el-button v-if="running && !recording" @click="cancel">{{ started ? '停止后续步骤' : '取消预览' }}</el-button>
        <template v-else-if="!locked">
          <el-button @click="emit('close')">返回列表</el-button>
          <template v-if="!started">
            <el-button v-if="!preview || changed" type="primary" :disabled="!!blocked" @click="prepare">更新预览</el-button>
            <el-button v-else type="primary" :disabled="!!blocked" @click="start">开始全文审核</el-button>
          </template>
          <template v-else-if="needsRevision">
            <el-button @click="revise('manual')">手动修订</el-button>
            <el-button type="primary" @click="revise('ai')">让 AI 按意见修订</el-button>
          </template>
          <el-button v-else-if="approved && !recorded" type="primary" @click="record">重试记录</el-button>
          <el-button v-else-if="retryable" type="primary" @click="start">{{ task?.stage === 'seo' ? '只重试 SEO' : '继续任务' }}</el-button>
        </template>
        <span v-else role="status">{{ recording ? '正在记录审核结果…' : '正在核对材料…' }}</span>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import { useWritingTask, type OriginalReview } from '~/composables/useWritingTask';
import { useWritingProjects } from '~/composables/useWritingProjects';
import type { AuditRow } from '~/utils/seo-audit';
import type { ReviewNote } from '~/utils/seo-review';
import { redact, sensitive, unmaskedContact } from '~/utils/seo-input';
import { revisionSource, type RevisionRequest } from '~/utils/seo-writing-handoff';
import PaginatedMultiSelect from './PaginatedMultiSelect.vue';
import WritingPreview from './WritingPreview.vue';

const props = defineProps<{
  row: AuditRow;
  note?: ReviewNote;
  check: () => Promise<boolean>;
  busy: boolean;
  message: string;
}>();
const emit = defineEmits<{ close: []; denied: []; recorded: []; pending: []; revise: [request: RevisionRequest] }>();
const { hasPermission } = usePermissions();
const canReadProjects = computed(() => hasPermission('projects:read'));
const { projectIds, projectNames, loadOptions } = useWritingProjects(canReadProjects);
const { task, running, error, previewOriginal, startOriginal, resume, cancel, recordOriginal } = useWritingTask(() => emit('denied'));
const reader = ref('');
const references = ref(props.note?.evidence.map(item => item.text).join('\n') || '');
const input = computed(() => ({
  base_revision: props.row.baseRevision || '',
  reader: redact(reader.value),
  references: redact(references.value),
  ...(canReadProjects.value && projectIds.value.length ? { project_ids: [...projectIds.value] } : {}),
}));
const blocked = computed(() => {
  if (!input.value.base_revision) return '缺少原稿版本，请重新检查。';
  for (const [label, value] of [['目标读者', reader.value], ['参考资料', references.value]]) {
    if (sensitive(value) || unmaskedContact(value) || /[<>\p{Cf}]/u.test(value)) return label + '可能包含敏感信息或非纯文本内容。';
  }
  if ([...input.value.references].length > 4000) return '参考资料超过 4000 字，请精简后再发送。';
  if (projectIds.value.length > 12) return '最多选择 12 个已发布项目。';
  return '';
});

const preview = shallowRef<OriginalReview>();
const signature = ref('');
const changed = computed(() => !!preview.value && signature.value !== JSON.stringify(input.value));
const started = ref(false);
const recording = ref(false);
const recorded = ref(false);
const locked = computed(() => props.busy || running.value || recording.value);
const needsRevision = computed(() => task.value?.state === 'needs_review');
const approved = computed(() => task.value?.body_approved && (task.value.state === 'done'
  || (task.value.state === 'failed' && task.value.stage === 'seo')));
const retryable = computed(() => task.value && (!approved.value || recorded.value)
  && ['failed', 'ready', 'waiting', 'running'].includes(task.value.state));
const extraBudget = computed(() => task.value?.state === 'failed' && task.value.calls >= task.value.budget ? 1 : 0);
const status = computed(() => {
  const state = task.value!;
  if (needsRevision.value) return '全文审核未通过';
  if (approved.value) return '全文审核通过';
  if (state.state === 'cancelled') return '已停止审核';
  if (!running.value) return '审核未完成';
  if (state.state === 'waiting') return '等待可用额度…';
  if (state.stage === 'plan') return '正在检索政策依据…';
  if (state.stage === 'seo') return '正在生成 SEO 建议…';
  return '正在审核第 ' + state.part + ' / ' + preview.value!.part_count + ' 批…';
});

/** 打开时读取一次，修改可选资料后由用户重新预览。 */
async function prepare() {
  if (locked.value || started.value || blocked.value || !await props.check()) return;
  signature.value = JSON.stringify(input.value);
  preview.value = undefined;
  preview.value = await previewOriginal(props.row.id, input.value);
}
onMounted(prepare);

async function start() {
  if (locked.value || blocked.value || changed.value || !preview.value || !await props.check()) return;
  if (started.value) await resume(extraBudget.value);
  else {
    started.value = true;
    await startOriginal(preview.value);
  }
  if (approved.value) await record();
  else if (needsRevision.value) emit('pending');
}

/** 记结果与模型调用分开，失败时只重试记录。 */
async function record() {
  if (!approved.value || recorded.value || recording.value) return;
  recording.value = true;
  try {
    recorded.value = await recordOriginal();
    if (recorded.value) emit('recorded');
  } finally {
    recording.value = false;
  }
}

function revise(action: RevisionRequest['action']) {
  if (!task.value || !needsRevision.value) return;
  emit('revise', {
    action,
    sourceReview: revisionSource(task.value),
    opinion: props.note?.opinion || '',
    references: references.value,
    reader: reader.value,
    projects: input.value.project_ids?.map(id => ({ id, name: projectNames.get(id) || String(id) })),
  });
}
</script>

<style scoped>
.original-review { --muted: #53677b; --line: #dce4ee; --blue: #205989; color: #253e53; font-size: 14px; line-height: 1.7; overflow-wrap: anywhere; }
h3 { font-size: 17px; margin: 0; }
p { margin: 6px 0; white-space: pre-line; }
fieldset { border: 0; padding: 0; margin: 0; min-width: 0; }
details, section { margin: 14px 0; }
summary { color: var(--blue); cursor: pointer; }
label { display: grid; gap: 5px; margin: 12px 0; }
.line { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.line .el-button { margin-left: 0; }
.muted, small { color: var(--muted); font-size: 13px; }
.material { background: #f5f8fc; padding: 12px; border-radius: 8px; margin-top: 8px; max-height: 40vh; overflow: auto; }
.warning { color: #965214; }
.success { color: #136747; }
progress { width: 100%; }
</style>
