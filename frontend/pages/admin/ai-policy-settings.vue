<template>
  <div>
    <AdminPageHeader title="AI 政策监测" description="管理官方来源范围、定时监测、自动维护和模型预算。">
      <template #actions>
        <el-button v-if="canManagePolicySettings" @click="navigateTo('/admin/ai-policies')">返回政策知识库</el-button>
      </template>
    </AdminPageHeader>
    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="loadPermissions" />
    <AdminEmptyState v-else-if="!canManagePolicySettings" title="无权管理 AI 政策监测" />
    <AiPolicySettings v-else />
  </div>
</template>

<script setup lang="ts">
import AiPolicySettings from '~/components/admin/AiPolicySettings.vue';

definePageMeta({
  layout: 'admin',
  middleware: ['auth'],
});

// 直达时等待有效权限加载，缺少任一项都不挂载监测表单。
const { loaded, canManagePolicySettings, loadPermissions } = usePermissions();
</script>
