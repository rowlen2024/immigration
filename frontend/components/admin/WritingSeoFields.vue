<template>
  <section class="seo-editor" aria-label="SEO 文案">
    <el-form-item label="SEO 标题" :prop="category ? 'seo_title' : 'meta_title'">
      <el-input v-model="title" :maxlength="category ? 128 : undefined"
        :placeholder="category ? '留空时使用类目名称' : '留空时使用页面标题'">
        <template #suffix><span class="count">{{ Array.from(title || '').length }} / 128</span></template>
      </el-input>
    </el-form-item>
    <el-form-item label="SEO 描述" :prop="category ? 'seo_description' : 'meta_description'">
      <el-input v-model="description" type="textarea" :maxlength="category ? 512 : undefined"
        :autosize="{ minRows: 3, maxRows: 8 }" :placeholder="category ? '留空时使用类目简介' : '留空时使用正文摘要'" />
      <div class="count">{{ Array.from(description || '').length }} / 512</div>
      <el-button v-if="!category && !redirected && authorized" link type="primary" :disabled="saving" @click="$emit('optimize')">仅优化 SEO</el-button>
    </el-form-item>
    <p v-if="redirected">此页面重定向到独立的「关于我们」页，修改这里的 SEO 文案不会更新 {{ ABOUT_PATH }}。</p>
  </section>
</template>

<script setup lang="ts">
import { ABOUT_PATH, LEGACY_ABOUT_SLUG } from '~/utils/seo-indexing';

const props = defineProps<{ category?: boolean; slug: string; saving: boolean }>();
defineEmits<{ optimize: [] }>();
const title = defineModel<string>('title', { required: true });
const description = defineModel<string>('description', { required: true });
const { hasPermission } = usePermissions();
const authorized = computed(() => hasPermission('ai:seo') && hasPermission('pages:write'));
const redirected = computed(() => !props.category && props.slug?.trim().replace(/^\/+|\/+$/g, '') === LEGACY_ABOUT_SLUG);
</script>

<style scoped>
.count { font-size: 12px; color: var(--color-text-muted); margin-right: auto; }
p { color: #925008; margin: 0 0 16px; }
</style>
