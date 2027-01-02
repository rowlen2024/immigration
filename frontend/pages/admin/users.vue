<template>
  <div>
    <AdminPageHeader title="用户管理">
      <template #actions>
        <el-button :icon="Refresh" circle @click="loadList" :loading="loading" />
        <el-button v-if="canWriteUsers" type="primary" @click="openCreate">新建用户</el-button>
      </template>
    </AdminPageHeader>

    <AdminTableShell v-if="loading || list.length > 0" :loading="loading">
      <el-table :data="list">
        <el-table-column prop="username" label="用户名" min-width="140" />
        <el-table-column prop="display_name" label="显示名称" min-width="140">
          <template #default="{ row }">{{ row.display_name || '-' }}</template>
        </el-table-column>
        <el-table-column prop="role" label="角色" width="140">
          <template #default="{ row }">{{ roleLabel(row.role) }}</template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="90">
          <template #default="{ row }">
            <span :class="['status-pill', row.status === 1 ? 'published' : 'warning']">
              {{ row.status === 1 ? '正常' : '禁用' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="160">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <AdminRowActions v-if="canWriteUsers">
              <button class="action-btn" type="button" title="编辑" aria-label="编辑" @click="openEdit(row)" v-html="getIconSvg('pencil', 16)"></button>
              <button
                class="action-btn"
                :class="{ danger: row.status === 1 }"
                type="button"
                :title="row.status === 1 ? '禁用' : '启用'"
                :aria-label="row.status === 1 ? '禁用' : '启用'"
                @click="handleToggleStatus(row)"
                v-html="getIconSvg(row.status === 1 ? 'ban' : 'circle-check', 16)"
              ></button>
            </AdminRowActions>
          </template>
        </el-table-column>
      </el-table>
    </AdminTableShell>
    <AdminEmptyState
      v-else
      icon="users"
      title="暂无用户"
      description="点击上方按钮创建第一个用户"
      :action-label="canWriteUsers ? '新建用户' : undefined"
      @action="openCreate"
    />

    <div class="admin-pagination-wrap" v-if="total > pageSize">
      <el-pagination v-model:current-page="page" :page-size="pageSize" :total="total" layout="total, prev, pager, next" @current-change="loadList" />
    </div>

    <el-drawer v-model="drawerVisible" :title="editingUserId ? '编辑用户' : '新建用户'" size="760px" destroy-on-close>
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
        <el-form-item label="用户名" prop="username">
          <el-input v-model="form.username" :disabled="!!editingUserId" />
        </el-form-item>
        <el-form-item :label="editingUserId ? '新密码' : '密码'" prop="password">
          <el-input v-model="form.password" type="password" show-password placeholder="编辑时留空表示不修改密码" />
        </el-form-item>
        <el-form-item label="显示名称" prop="display_name">
          <el-input v-model="form.display_name" />
        </el-form-item>
        <el-form-item label="角色" prop="role">
          <el-select v-model="form.role" class="admin-full-width">
            <el-option v-for="role in roles" :key="role.code" :label="role.name" :value="role.code" />
          </el-select>
        </el-form-item>

        <el-divider content-position="left">个人权限微调</el-divider>
        <div class="permission-groups">
          <section v-for="group in permissionGroups" :key="group.module" class="permission-group">
            <h3>{{ moduleLabel(group.module) }}</h3>
            <p v-if="group.module === 'ai'" class="admin-row-meta">
              文案生成还需对应内容的写权限。发布和回滚须同时具备「编辑与测试 AI 技能」。个人拒绝优先于角色授权。
            </p>
            <p v-if="group.module === 'settings'" class="admin-row-meta">
              网站各分组独立授权。在线编辑需要同时具备对应分组的查看和维护权限。
            </p>
            <div class="permission-options">
              <div v-for="permission in group.items" :key="permission.code" class="permission-option">
                <div class="permission-info">
                  <span class="permission-name">{{ permission.name }}</span>
                  <span class="permission-code">{{ permission.code }}</span>
                </div>
                <el-radio-group
                  :model-value="overrideMap[permission.code] || ''"
                  size="small"
                  @change="(value) => setOverride(permission.code, value)"
                >
                  <el-radio-button value="">继承角色</el-radio-button>
                  <el-radio-button value="allow">额外允许</el-radio-button>
                  <el-radio-button value="deny">明确拒绝</el-radio-button>
                </el-radio-group>
              </div>
            </div>
          </section>
        </div>
      </el-form>
      <template #footer>
        <AdminDrawerFooter
          :loading="saving"
          @cancel="drawerVisible = false"
          @confirm="handleSave"
        />
      </template>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ElMessage, type FormInstance, type FormRules } from 'element-plus';
import { Refresh } from '@element-plus/icons-vue';
import { formatDateTime } from '~/utils/date';
import { getIconSvg } from '~/composables/lucideIcons';
import { sitePermissionLabels } from '~/utils/admin-settings';

definePageMeta({ layout: 'admin', middleware: 'auth' });

interface User {
  id: string;
  username: string;
  display_name: string;
  role: string;
  status: number;
  created_at: string;
}

interface Role {
  id: number;
  code: string;
  name: string;
}

interface Permission {
  code: string;
  name: string;
  module: string;
}

const { hasPermission } = usePermissions();
const canWriteUsers = computed(() => hasPermission('users:write'));

const list = ref<User[]>([]);
const roles = ref<Role[]>([]);
const permissions = ref<Permission[]>([]);
const overrideMap = reactive<Record<string, string>>({});
const loading = ref(false);
const saving = ref(false);
const page = ref(1);
const pageSize = ref(10);
const total = ref(0);
const drawerVisible = ref(false);
const editingUserId = ref<string | null>(null);
const formRef = ref<FormInstance>();

const form = reactive({
  username: '',
  password: '',
  display_name: '',
  role: 'viewer',
});

const rules = computed<FormRules>(() => ({
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: editingUserId.value ? [] : [{ required: true, message: '请输入密码', trigger: 'blur', min: 6 }],
  display_name: [{ required: true, message: '请输入显示名称', trigger: 'blur' }],
  role: [{ required: true, message: '请选择角色', trigger: 'change' }],
}));

const roleLabel = (code: string) => roles.value.find((role) => role.code === code)?.name || code;

const permissionGroups = computed(() => {
  const groups = new Map<string, Permission[]>();
  for (const permission of permissions.value) {
    if (!groups.has(permission.module)) groups.set(permission.module, []);
    groups.get(permission.module)!.push(permission);
  }
  return Array.from(groups.entries()).map(([module, items]) => ({ module, items }));
});

const moduleLabel = (module: string) => {
  const labels: Record<string, string> = {
    dashboard: '控制台',
    projects: '项目',
    homepage: '首页配置',
    navigation: '导航',
    pages: '页面',
    media: '媒体库',
    faqs: 'FAQ',
    cases: '案例',
    lawyers: '律师团队',
    testimonials: '客户评价',
    leads: '咨询',
    ...sitePermissionLabels,
    ai: 'AI 文案助手',
    users: '用户',
    roles: '角色权限',
    operation_logs: '操作日志',
  };
  return labels[module] || module;
};

const resetOverrides = () => {
  for (const key of Object.keys(overrideMap)) {
    delete overrideMap[key];
  }
};

const setOverride = (code: string, value: string | number | boolean | undefined) => {
  if (value === 'allow' || value === 'deny') {
    overrideMap[code] = value;
    return;
  }
  delete overrideMap[code];
};

const loadMeta = async () => {
  const api = useApi();
  const [roleData, permissionData] = await Promise.all([
    api<Role[]>('/admin/roles'),
    api<Permission[]>('/admin/permissions'),
  ]);
  roles.value = roleData ?? [];
  permissions.value = permissionData ?? [];
};

const loadList = async () => {
  loading.value = true;
  try {
    const api = useApi();
    const data = await api<{ items: User[]; total: number }>(`/admin/users?page=${page.value}&per_page=${pageSize.value}`);
    list.value = data.items ?? [];
    total.value = data.total ?? 0;
  } catch {
    list.value = [];
    ElMessage.error('加载用户列表失败');
  } finally {
    loading.value = false;
  }
};

let editRequest = 0;
const openCreate = async () => {
  editRequest++;
  editingUserId.value = null;
  Object.assign(form, { username: '', password: '', display_name: '', role: roles.value[0]?.code || 'viewer' });
  resetOverrides();
  drawerVisible.value = true;
};

const openEdit = async (row: User) => {
  const request = ++editRequest;
  try {
    const api = useApi();
    const data = await api<{
      permission_overrides: Array<{ permission: Permission; effect: string }> | null;
    }>(`/admin/users/${row.id}`);
    if (request !== editRequest) return;
    const overrides = data?.permission_overrides;
    if (overrides !== null && !Array.isArray(overrides)) throw new Error('缺少个人权限');
    resetOverrides();
    for (const item of overrides ?? []) {
      if (!item.permission?.code || !['allow', 'deny'].includes(item.effect)) throw new Error('个人权限不完整');
      overrideMap[item.permission.code] = item.effect;
    }
  } catch {
    if (request === editRequest) ElMessage.error('加载用户权限失败，请重试');
    return;
  }
  editingUserId.value = row.id;
  Object.assign(form, { username: row.username, password: '', display_name: row.display_name, role: row.role });
  drawerVisible.value = true;
};

const buildOverrides = () => Object.entries(overrideMap)
  .filter(([, effect]) => effect === 'allow' || effect === 'deny')
  .map(([permission_code, effect]) => ({ permission_code, effect }));

const handleSave = async () => {
  const valid = await formRef.value?.validate().catch(() => false);
  if (!valid) return;

  saving.value = true;
  try {
    const api = useApi();
    const body: Record<string, any> = {
      display_name: form.display_name,
      role: form.role,
      permission_overrides: buildOverrides(),
    };
    if (form.password) body.password = form.password;
    if (editingUserId.value) {
      await api(`/admin/users/${editingUserId.value}`, { method: 'PUT', body });
      ElMessage.success('用户已更新');
    } else {
      await api('/admin/users', {
        method: 'POST',
        body: { ...body, username: form.username, password: form.password },
      });
      ElMessage.success('用户已创建');
    }
    drawerVisible.value = false;
    loadList();
  } catch (e: any) {
    ElMessage.error(e?.data?.message || '保存用户失败');
  } finally {
    saving.value = false;
  }
};

const handleToggleStatus = async (row: User) => {
  try {
    const api = useApi();
    await api(`/admin/users/${row.id}`, { method: 'PUT', body: { status: row.status === 1 ? 0 : 1 } });
    ElMessage.success('状态已更新');
    loadList();
  } catch (e: any) {
    ElMessage.error(e?.data?.message || '更新用户状态失败');
  }
};

onMounted(async () => {
  await loadMeta();
  await loadList();
});
</script>

<style scoped>
.permission-groups {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
  gap: 16px;
}

.permission-group {
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  padding: 12px;
}

.permission-group h3 {
  margin: 0 0 10px;
  font-size: 14px;
}

.permission-options {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.permission-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.permission-info {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.permission-name {
  font-size: 14px;
  color: var(--color-text);
}

.permission-code {
  color: var(--color-text-muted);
  font-size: 12px;
}

.permission-option :deep(.el-radio-group) {
  flex-shrink: 0;
}

@media (max-width: 767px) {
  .permission-option {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
