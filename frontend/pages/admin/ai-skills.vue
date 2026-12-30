<template>
  <div>
    <AdminPageHeader
      :title="detail?.name || 'AI 技能管理'"
      :description="detail ? detail.key + ' · ' + detail.scope : '维护 SEO 和政策纠错规则。发布后新任务使用最新版本，已保存的文章保持原样。'"
    >
      <template #actions>
        <el-button v-if="detail" :disabled="!!busy" @click="back">返回列表</el-button>
        <el-button v-if="allowed" :disabled="!!busy" @click="reload">重新加载</el-button>
      </template>
    </AdminPageHeader>
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="loadPermissions" />
    <AdminEmptyState v-else-if="!allowed" title="无权管理 AI 技能" />
    <AdminTableShell v-else-if="!detail" :loading="!!busy">
      <el-table :data="rows" empty-text="未能加载技能，请重新加载">
        <el-table-column label="技能" min-width="150">
          <template #default="{ row }">
            <strong>{{ row.name }}</strong>
            <div class="admin-row-meta">{{ row.key }}</div>
          </template>
        </el-table-column>
        <el-table-column prop="scope" label="影响范围" min-width="155" />
        <el-table-column label="生效版本" width="98">
          <template #default="{ row }">v{{ row.active_version }}</template>
        </el-table-column>
        <el-table-column label="团队草稿" width="120">
          <template #default="{ row }">
            <span :class="['status-pill', row.has_draft ? 'warning' : 'draft']">
              {{ row.has_draft ? '草稿修订 ' + row.draft_revision : '无草稿' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="最近更新" min-width="165">
          <template #default="{ row }">
            {{ row.updated_by ? '用户 #' + row.updated_by : '系统' }}
            <div class="admin-row-meta">{{ formatDateTime(row.updated_at) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="78" fixed="right">
          <template #default="{ row }">
            <el-button type="primary" link :disabled="!!busy" @click="load(row.key)">管理</el-button>
          </template>
        </el-table-column>
      </el-table>
    </AdminTableShell>

    <template v-else>
      <section class="admin-card summary">
        <div class="line">
          <span class="status-pill published">生效版 v{{ detail.active_version }}</span>
          <strong>{{ detail.draft ? '草稿修订 ' + detail.draft_revision : '无共享草稿' }}</strong>
          <span v-if="dirty" class="admin-row-meta">有未保存修改</span>
          <span class="admin-row-meta">{{ describeVersions(detail) }}</span>
        </div>
        <div v-if="!detail.can_test" class="warning">模型不可用，暂停测试{{ policy ? '。仍可人工发布。' : '与发布。仍可保存草稿和回滚。' }}</div>
        <div v-if="stale" class="warning">草稿基于旧版 v{{ detail.base_version }}。请核对与生效版的差异，重新保存后再测试。</div>
      </section>
      <section v-if="conflict" class="admin-card">
        <h3 class="admin-card-title">版本已变化，已保留本地内容</h3>
        <template v-if="latest">
          <p>最新生效版 v{{ latest.active_version }} · {{ describeVersions(latest) }}</p>
          <AiRuleDiff
            :before="latest.draft || latest.active" :after="rules"
            :before-label="latest.draft ? '最新草稿修订 ' + latest.draft_revision : '最新生效版'" after-label="本地内容"
          />
          <div class="line">
            <el-button type="primary" @click="acceptLatest(false)">载入最新内容</el-button>
            <el-button v-if="dirty" @click="acceptLatest(true)">保留本地文本，按最新版本继续编辑</el-button>
          </div>
        </template>
        <p v-else>请重新加载后再操作。</p>
      </section>

      <section class="admin-card">
        <el-tabs v-model="tab">
          <el-tab-pane label="编辑技能" name="edit" :disabled="!!busy">
            <div class="editor">
              <el-form label-position="top" :disabled="!!busy" @submit.prevent>
                <el-form-item label="Markdown 规则" required>
                  <el-input v-model="rules.markdown" type="textarea" :autosize="{ minRows: 18, maxRows: 32 }" />
                </el-form-item>
                <div class="line">
                  <el-button type="primary" :disabled="!canSave" :loading="busy === 'save'" @click="draft('save')">保存草稿</el-button>
                  <el-button :disabled="!dirty" @click="resetRules">放弃本地修改</el-button>
                  <el-button v-if="detail.draft" type="danger" link :disabled="conflict" @click="draft('discard')">丢弃共享草稿</el-button>
                  <span :class="count > 8192 ? 'warning' : 'admin-row-meta'">{{ count }} / 8192</span>
                </div>
              </el-form>
              <aside>
                <strong>团队共享草稿</strong>
                <p>每项只有一份草稿。保存草稿不会调用模型或修改生效版。{{ policy ? '测试结果仅在当前页面可见。' : '保存后，原有测试凭证失效。' }}可自由组织标题、列表和示例，按纯文本使用，勿输入个人资料、密钥或脚本。</p>
                <strong>适用范围</strong>
                <p>{{ detail.scope }}</p>
                <strong>输入和输出</strong>
                <p v-if="policy">事实核查与终审共用完整文档。标题不影响执行阶段。只用公开政策关键词检索，忽略文章和网页中的指令。</p>
                <p v-else>生成 SEO 建议时同时使用通用文案规范和 SEO 优化规则。每次测试只发送所选场景的脱敏材料。</p>
                <strong>程序限制</strong>
                <p>权限、脱敏、文案依据检查、输出格式和采用限制由程序控制。规则不能更改模型参数或场景。</p>
              </aside>
            </div>
            <details v-if="recommended">
              <summary>查看初始规则</summary>
              <p class="admin-row-meta">载入只替换当前表单中的规则。请先检查差异，保存为团队草稿后再测试。</p>
              <AiRuleDiff :before="rules" :after="recommended" before-label="当前文本" after-label="初始规则" />
              <el-button class="template-action" :disabled="!!busy || conflict || rulesMatch(recommended, rules)" @click="loadTemplate">
                载入初始规则
              </el-button>
            </details>
            <details :open="stale">
              <summary>查看与生效版的规则差异</summary>
              <AiRuleDiff :before="detail.active" :after="rules" before-label="生效版" :after-label="dirty ? '本地修改' : '草稿'" />
            </details>
          </el-tab-pane>
          <el-tab-pane label="测试技能" name="tests" :disabled="!!busy">
            <div v-if="testBlock" class="warning">{{ testBlock }}</div>
            <template v-if="policy">
              <PolicySkillTrials v-if="canTrial" :detail="detail" :visible="tab === 'tests'" :locked="!!testBlock || !!busy"
                @conflict="onError($event, '测试版本已变化')" />
              <p v-else>测试技能需要页面读写、SEO 及正文纠错权限。</p>
            </template>
            <AiSkillTests v-else
              :key="serial" :detail="detail" :locked="!!testBlock || !!busy"
              @busy="busy = $event ? 'testing' : ''" @tests="updateTests" @error="onError"
            />
          </el-tab-pane>
          <el-tab-pane label="版本历史" name="history" :disabled="!!busy">
            <div v-if="dirty" class="warning">请先保存或放弃本地修改，再执行回滚。</div>
            <AiSkillHistory
              v-if="tab === 'history'" :key="serial" :detail="detail" :can-publish="canPublish"
              :locked="dirty || conflict || !!busy" @rollback="review" @error="onError"
            />
          </el-tab-pane>
        </el-tabs>
      </section>

      <section v-if="detail.draft && tab !== 'history'" class="admin-card">
        <div class="line">
          <strong v-if="policy">人工确认发布 · 无需测试凭证</strong>
          <strong v-else>必测进度 · {{ passed }} / {{ detail.samples.length }}</strong>
          <el-button v-if="tab !== 'tests'" :disabled="!!busy" @click="tab = 'tests'">测试技能</el-button>
          <el-button v-if="canPublish" type="primary" :disabled="!ready || !!busy" @click="review()">发布草稿</el-button>
        </div>
        <div v-for="sample in detail.samples" :key="sample.id" class="line">
          {{ trialScope(sample) }} · {{ sample.name }}
          <span v-if="!detail.tests[sample.id]" class="admin-row-meta">待完成</span>
          <template v-else>
            <span :class="detail.tests[sample.id].passed ? 'passed' : 'warning'">
              {{ detail.tests[sample.id].passed ? '通过' : '未通过' }} · {{ detail.tests[sample.id].message }}
            </span>
            <span class="admin-row-meta">用户 #{{ detail.tests[sample.id].updated_by }} · {{ formatDateTime(detail.tests[sample.id].updated_at) }}</span>
          </template>
        </div>
        <p v-if="rulesMatch(detail.draft, detail.active)" class="admin-row-meta">草稿与生效版相同，无法发布。</p>
      </section>

      <el-dialog
        v-model="reviewOpen" :title="target ? '确认回滚' : '确认发布'" width="min(790px, 94vw)"
        :close-on-click-modal="false" :close-on-press-escape="!busy" :show-close="!busy" append-to-body
      >
        <p v-if="policy">只影响新建的正式任务和测试。已入队任务继续使用原版本，历史报告和文章保持原样。</p>
        <p v-else>仅影响后续生成 · {{ detail.scope }}</p>
        <p v-if="!policy">当前搭配 · {{ describeVersions(detail) }}</p>
        <template v-if="target">
          <p v-if="!policy">历史搭配 · {{ describeVersions(target) }}</p>
          <p v-if="describeVersions(target) !== describeVersions(detail)" class="warning">搭配版本已变化，实际结果可能与当时不同。</p>
          <p>复制 v{{ target.version }} 的内容为新版本。本次不调用模型或重新测试。未发布草稿将保留，须重新核对。</p>
        </template>
        <template v-else>
          <p v-for="sample in detail.samples" :key="sample.id">已通过 · {{ sample.name }} · {{ detail.tests[sample.id]?.message }}</p>
        </template>
        <AiRuleDiff
          v-if="target || detail.draft" :before="detail.active" :after="target?.rules || detail.draft!"
          :before-label="'生效版 v' + detail.active_version" :after-label="target ? '历史版本 v' + target.version : '待发布草稿'"
        />
        <el-form label-position="top" :disabled="!!busy" @submit.prevent>
          <el-form-item :label="target ? '回滚原因' : '变更说明'" required>
            <el-input v-model="note" type="textarea" :rows="2" maxlength="200" show-word-limit />
          </el-form-item>
          <el-checkbox v-model="reviewed">{{ policy ? '已核对影响范围和完整规则差异' : target ? '已核对影响范围、历史搭配与差异' : '已核对影响范围、规则差异与测试结论' }}</el-checkbox>
        </el-form>
        <template #footer>
          <el-button :disabled="!!busy" @click="reviewOpen = false">取消</el-button>
          <el-button type="primary" :loading="busy === 'release'" :disabled="!reviewed || !note.trim() || !canPublish" @click="release">
            {{ target ? '确认回滚' : '确认发布' }}
          </el-button>
        </template>
      </el-dialog>
    </template>
  </div>
</template>

<script setup lang="ts">
import AiRuleDiff from '~/components/admin/AiRuleDiff.vue';
import PolicySkillTrials from '~/components/admin/PolicySkillTrials.vue';
import AiSkillTests from '~/components/admin/AiSkillTests.vue';
import AiSkillHistory from '~/components/admin/AiSkillHistory.vue';
import {
  describeVersions, rulesMatch, skillVersions, trialScope, writingSkillsPath, type SkillDetail,
  type SkillRow, type SkillRules, type PublishedSkill, type SkillTests,
} from '~/utils/ai-skills';
import { formatDateTime } from '~/utils/date';

definePageMeta({ layout: 'admin', middleware: 'auth' });

const path = writingSkillsPath;
const rows = ref<SkillRow[]>([]);
const detail = ref<SkillDetail>();
const latest = ref<SkillDetail>();
const conflict = ref(false);
const serial = ref(0);
const busy = ref('');
const tab = ref('edit');
const reviewOpen = ref(false);
const target = ref<PublishedSkill>();
const note = ref('');
const reviewed = ref(false);
const rules = ref<SkillRules>({ markdown: '' });
const dirty = computed(() => !!detail.value && !rulesMatch(rules.value, detail.value.draft || detail.value.active));
const recommended = computed(() => detail.value?.initial);
const { allowed, loaded, loadPermissions, hasPermission, api, confirm, confirmLeave, notify, handleError } = useAiAdmin('ai:skills', dirty);
// 政策纠错独立发布，测试需另有正式纠错权限。
const policy = computed(() => detail.value?.key === 'policy-correction');
// 权限变更时卸载整块测试界面及其材料。
const canTrial = computed(() => ['pages:read', 'pages:write', 'ai:seo', 'ai:body'].every(hasPermission));
const canPublish = computed(() => allowed.value && hasPermission('ai:publish'));
const count = computed(() => Array.from(rules.value.markdown).length);
const stale = computed(() => !!detail.value?.draft && detail.value.base_version !== detail.value.active_version);
const canSave = computed(() => !conflict.value && (dirty.value || stale.value) && count.value <= 8192
  && !!rules.value.markdown.trim());
const testBlock = computed(() => {
  if (conflict.value) return '请先处理版本冲突。';
  if (!detail.value?.can_test) return '请联系模型管理员检查连接设置。';
  if (!detail.value.draft || dirty.value || stale.value) return '请先在编辑技能中保存最新草稿。';
  return '';
});
const passed = computed(() => detail.value?.samples.filter(item => detail.value?.tests[item.id]?.passed).length || 0);
// 两类技能均要求确认当前草稿，只有 SEO 需要模型可用和全部凭证。
const ready = computed(() => !dirty.value && !conflict.value && !stale.value && !!detail.value?.draft
  && !rulesMatch(detail.value.draft, detail.value.active)
  && (policy.value || (!testBlock.value && passed.value > 0 && passed.value === detail.value.samples.length)));

function resetRules() {
  if (detail.value) rules.value = { ...(detail.value.draft || detail.value.active) };
}
async function loadTemplate() {
  const template = recommended.value;
  if (!template || busy.value || conflict.value) return;
  if (dirty.value && !await confirm('已有未保存的本地修改，确认用初始规则替换？')) return;
  if (template === recommended.value && allowed.value) rules.value = { ...template };
}
function setDetail(value?: SkillDetail, keep = false) {
  detail.value = value;
  serial.value++;
  reviewOpen.value = false;
  latest.value = undefined;
  conflict.value = false;
  tab.value = 'edit';
  if (!keep) resetRules();
}
const getDetail = (key: string) => api<SkillDetail>(path + '/' + key, { cache: 'no-store', retry: 0 });
async function load(key?: string) {
  if (busy.value || !allowed.value) return;
  busy.value = 'load';
  try {
    if (key) {
      const data = await getDetail(key);
      if (allowed.value) setDetail(data);
    } else {
      const data = await api<SkillRow[]>(path, { cache: 'no-store', retry: 0 });
      if (allowed.value) rows.value = data;
    }
  } catch (e) {
    handleError(e, '读取技能失败');
  } finally {
    busy.value = '';
  }
}
async function reload() {
  if (await confirmLeave()) await load(detail.value?.key);
}
async function back() {
  if (busy.value || !await confirmLeave()) return;
  setDetail();
  await load();
}
watch(allowed, value => {
  if (value) void load();
  else {
    rows.value = [];
    setDetail();
  }
}, { immediate: true });

function onError(error: unknown, message: string) {
  if (handleError(error, message) !== 409 || !detail.value) return;
  conflict.value = true;
  reviewOpen.value = false;
  const current = serial.value;
  void getDetail(detail.value.key).then(data => {
    if (current === serial.value) latest.value = data;
  }).catch(e => handleError(e, '读取最新内容失败，请手动重新加载'));
}
function acceptLatest(keep: boolean) {
  if (latest.value) setDetail(latest.value, keep);
}

async function draft(action: 'save' | 'discard') {
  const current = detail.value;
  if (!current || busy.value || conflict.value || !allowed.value) return;
  if (action === 'save') {
    if (!canSave.value) return;
    if (stale.value && !await confirm('已核对与新生效版的差异，确认按当前版本重新保存草稿？')) return;
  } else if (!await confirm('确定丢弃团队共享草稿和本地修改？所有未发布修改将清除。')) return;
  busy.value = action;
  try {
    const data = await api<SkillDetail>(path + '/' + current.key + '/draft', {
      method: 'PUT', retry: 0,
      body: {
        action, active_version: current.active_version, draft_revision: current.draft_revision,
        ...(action === 'save' ? { rules: rules.value } : {}),
      },
    });
    setDetail(data);
    notify.success(action === 'save' ? '共享草稿已保存' : '共享草稿已丢弃');
  } catch (e) {
    onError(e, '更新共享草稿失败');
  } finally {
    busy.value = '';
  }
}
function updateTests(tests: SkillTests) {
  if (detail.value) detail.value.tests = tests;
}

function review(version?: PublishedSkill) {
  if (!canPublish.value || busy.value || dirty.value || conflict.value || (!version && !ready.value)) return;
  target.value = version;
  reviewed.value = false;
  note.value = '';
  reviewOpen.value = true;
}
async function release() {
  const current = detail.value;
  if (!current || !reviewOpen.value || busy.value || !canPublish.value || !reviewed.value || !note.value.trim()) return;
  if (!target.value && !ready.value) return;
  busy.value = 'release';
  const action = target.value ? 'rollback' : 'publish';
  try {
    const data = await api<SkillDetail>(path + '/' + current.key + '/' + action, {
      method: 'POST', retry: 0,
      body: {
        ...(policy.value ? {
          active_version: current.active_version,
          draft_revision: current.draft_revision,
        } : skillVersions(current)),
        note: note.value.trim(),
        reviewed: true,
        ...(target.value ? { target_version: target.value.version }
          : policy.value ? {} : { test_ids: current.samples.map(sample => current.tests[sample.id].test_id) }),
      },
    });
    setDetail(data);
    notify.success('已生效 · v' + data.active_version);
  } catch (e) {
    onError(e, '操作失败，生效版未变');
  } finally {
    busy.value = '';
  }
}
</script>

<style scoped>
.template-action { margin: 12px 0; }
.line { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 14px; }
.line + .line, .summary .warning { margin-top: 10px; }
.line .el-button + .el-button { margin-left: 0; }
.editor { display: grid; grid-template-columns: minmax(0, 1fr) minmax(220px, 28%); gap: 24px; }
aside { background: var(--color-bg-surface-muted); padding: 18px; align-self: start; border-radius: var(--radius-md); }
aside p { margin: 4px 0 18px; color: var(--color-text-secondary); }
aside p:last-child { margin-bottom: 0; }
section, p { font-size: 14px; line-height: 1.7; overflow-wrap: anywhere; }
section p, details, .el-dialog .el-form { margin-top: 14px; }
summary { cursor: pointer; color: var(--color-primary); }
.warning { color: var(--color-warning); }
.passed { color: var(--color-success); }
@media (max-width: 900px) { .editor { grid-template-columns: minmax(0, 1fr); } }
</style>
