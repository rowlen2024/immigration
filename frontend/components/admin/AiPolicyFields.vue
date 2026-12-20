<template>
  <el-form :model="rule" label-position="top" :disabled="disabled" class="fields">
    <el-form-item label="政策编号" required>
      <el-input v-model="code" :disabled="locked" placeholder="例如 hk-study-employment" maxlength="64" />
    </el-form-item>
    <el-form-item label="政策标题" required>
      <el-input v-model="rule.title" maxlength="120" placeholder="一条政策只描述一个事项" />
    </el-form-item>
    <p class="hint full">编号在创建后固定。检索按下列范围匹配，建议用正文中常用的简称。除“当前”外的触发事件须指定事件日期。</p>
    <el-form-item v-for="[key, label, example, limit] in scopeLabels" :key="key" :label="label">
      <el-input v-model="rule[key]" :placeholder="example" :maxlength="limit" />
    </el-form-item>
    <div class="hint event">“当前”按核对时点匹配。历史公告按指定事件日期检索。</div>
    <el-form-item v-for="[key, label] in dates" :key="key" :label="label">
      <input v-model="rule[key]" class="day" type="date" :aria-label="label" :disabled="disabled" />
    </el-form-item>
    <div class="hint event">仅在原文明确生效日时填写。适用起日不能早于生效日，核验日和资料发布日期另记。</div>
    <p class="hint full">
      复核日起暂停使用，建议按风险安排复核。
      <el-button v-for="n in [30,90]" :key="n" link type="primary" @click="rule.review_due_at = policyDateAfter(n)">{{ n }} 天后</el-button>
    </p>
    <el-form-item v-for="[key, label, example] in rules" :key="key" :label="label" :class="{full:key==='conclusion'}">
      <el-input type="textarea" v-model="rule[key]" :rows="3" :placeholder="example" maxlength="500" show-word-limit />
    </el-form-item>
    <h3 class="full">官方依据</h3>
    <p class="hint full">仅录入认可的官方 HTTPS 链接，移除查询参数。院校来源仅限审核通过的浸大 2026/27 本科收费页和港大建筑学硕士招生页。填写链接不会启动检查，监测来源须另行核准。</p>
    <div v-for="(source, i) of rule.sources" :key="i" class="fields source full">
      <div class="full line">
        <strong>来源 {{ i+1 }}</strong>
        <el-button v-if="rule.sources.length > 1" type="danger" link @click="rule.sources.splice(i,1)">移除</el-button>
      </div>
      <el-form-item label="主管机构"><el-input v-model="source.authority" maxlength="120" /></el-form-item>
      <el-form-item label="文件或页面标题"><el-input v-model="source.title" maxlength="180" /></el-form-item>
      <el-form-item label="官方链接" class="full"><el-input v-model="source.url" maxlength="1500" placeholder="https://" /></el-form-item>
      <el-form-item label="原文语言"><el-input v-model="source.language" maxlength="40" /></el-form-item>
      <el-form-item label="发布日期（可选）">
        <input class="day" v-model="source.issued_on" type="date" aria-label="发布日期" :disabled="disabled" />
      </el-form-item>
      <el-form-item label="条文、页码或小节" class="full"><el-input v-model="source.section" maxlength="120" /></el-form-item>
      <el-form-item class="full" label="原文短引">
        <el-input type="textarea" v-model="source.quote" :rows="3" maxlength="280" show-word-limit />
      </el-form-item>
    </div>
    <div class="full">
      <el-button v-if="rule.sources.length < 3" @click="rule.sources.push(newPolicySource())">添加来源</el-button>
    </div>
  </el-form>
</template>

<script setup lang="ts">
import { dates, rules, scopeLabels, newPolicySource, policyDateAfter, type PolicyRule } from '~/utils/ai-policies';

defineProps<{ locked: boolean; disabled: boolean }>();
const rule = defineModel<PolicyRule>({ required: true });
const code = defineModel<string>('code', { required: true });
</script>

<style scoped>
.fields { display: grid; grid-template-columns: repeat(2, minmax(0,1fr)); column-gap: 16px; }
.full { grid-column: 1 / -1; }
.hint { font-size: 13px; color: var(--color-text-secondary); line-height: 1.6; margin: 0 0 16px; }
.event { align-self: end; }
.source { padding: 14px 16px 0; border: 1px solid var(--color-border-light); border-radius: 8px; margin-bottom: 14px; }
.line { display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px; }
.day { width: 100%; box-sizing: border-box; background: var(--color-bg-surface); color: inherit; border-radius: 4px;
       min-width: 0; font: inherit; padding: 0 10px; height: 32px; border: 1px solid var(--color-border-light); }
h3 { font-size: 16px; margin: 0 0 6px; }
@media (max-width: 560px) { .fields { grid-template-columns: minmax(0, 1fr); } }
</style>
