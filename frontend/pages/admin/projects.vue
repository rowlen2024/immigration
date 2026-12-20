<template>
  <div>
    <AdminPageHeader title="项目管理">
      <template #actions>
        <el-button v-if="fromWorkbench" @click="navigateTo('/admin/seo-workbench')">返回 SEO 工作台</el-button>
        <el-button v-if="canWriteProjects" type="primary" @click="openCreate">新建项目</el-button>
      </template>
    </AdminPageHeader>

    <!-- Toolbar -->
    <AdminToolbar v-if="canReadProjects">
      <el-input
        v-model="searchQuery"
        placeholder="搜索项目名称..."
        :prefix-icon="Search"
        clearable
        class="admin-search-input"
        @input="onSearch"
      />
      <el-select
        v-model="statusFilter"
        placeholder="状态筛选"
        clearable
        class="admin-filter-select"
        @change="loadList"
      >
        <el-option label="全部" value="" />
        <el-option label="已发布" value="1" />
        <el-option label="草稿" value="0" />
      </el-select>
      <el-button :icon="Refresh" circle @click="searchQuery='';statusFilter='';loadList()" :loading="loading" />
    </AdminToolbar>

    <!-- Table -->
    <AdminTableShell v-if="canReadProjects" :loading="loading || unpublishing">
      <el-table :data="list">
        <el-table-column prop="name" label="项目名称" min-width="180">
          <template #default="{ row }">
            <div>
              <div class="admin-row-title">{{ row.name }}</div>
              <div class="admin-row-meta">{{ row.country }}</div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="investment_amount" label="投资金额" width="130">
          <template #default="{ row }">{{ row.investment_amount || '—' }}</template>
        </el-table-column>
        <el-table-column prop="processing_period" label="办理周期" width="120">
          <template #default="{ row }">{{ row.processing_period || '—' }}</template>
        </el-table-column>
        <el-table-column prop="sort_order" label="排序" width="70">
          <template #default="{ row }">{{ row.sort_order ?? '—' }}</template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <span :class="['status-pill', row.status === 1 ? 'published' : 'draft']">
              {{ row.status === 1 ? '已发布' : '草稿' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="is_pinned" label="置顶状态" width="100">
          <template #default="{ row }">
            <span :class="['status-pill', row.is_pinned ? 'warning' : 'draft']">
              {{ row.is_pinned ? '已置顶' : '未置顶' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="160">
          <template #default="{ row }">{{ formatDateTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column prop="updated_at" label="修改时间" width="160">
          <template #default="{ row }">{{ formatDateTime(row.updated_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="140" fixed="right">
          <template #default="{ row }">
            <AdminRowActions :inert="unpublishing">
              <el-popconfirm
                v-if="canWriteProjects && row.status === 1"
                :key="row.id"
                title="下架后官网将不再展示该项目，确定下架？"
                width="240"
                confirm-button-text="下架"
                cancel-button-text="取消"
                @confirm="handleUnpublish(row)"
              >
                <template #reference>
                  <button class="action-btn warning" type="button" title="下架" aria-label="下架" v-html="getIconSvg('archive', 16)"></button>
                </template>
              </el-popconfirm>
              <button class="action-btn" type="button" :title="canWriteProjects ? '编辑' : '查看'" :aria-label="canWriteProjects ? '编辑' : '查看'" @click="openEdit(row)" v-html="getIconSvg(canWriteProjects ? 'pencil' : 'eye', 16)"></button>
              <el-popconfirm
                v-if="canWriteProjects"
                title="确定删除该项目？"
                confirm-button-text="删除"
                cancel-button-text="取消"
                @confirm="handleDelete(row.id)"
              >
                <template #reference>
                  <button class="action-btn danger" type="button" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                </template>
              </el-popconfirm>
            </AdminRowActions>
          </template>
        </el-table-column>
      </el-table>
    </AdminTableShell>

    <!-- Empty state -->
    <AdminEmptyState v-if="permissionsLoaded && !canReadProjects" title="无权查看项目" />
    <AdminEmptyState
      v-else-if="canReadProjects && !loading && list.length === 0"
      icon="folder"
      title="暂无项目"
      :description="canWriteProjects ? '点击上方按钮创建第一个项目' : ''"
      :action-label="canWriteProjects ? '新建项目' : ''"
      @action="openCreate"
    />

    <div class="admin-pagination-wrap" v-if="total > pageSize">
      <el-pagination
        v-model:current-page="page"
        :page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="loadList"
      />
    </div>

    <!-- Drawer -->
    <el-drawer
      v-model="drawerVisible"
      :title="!editingId ? '新建项目' : canWriteProjects ? '编辑项目' : '查看项目'"
      size="750px"
      destroy-on-close
      @opened="onDialogOpened"
    >
      <el-tabs v-model="activeTab">
        <div v-if="activeStatus === 'loading'" class="admin-loading-state" role="status" aria-label="加载中">
          <el-skeleton :rows="3" animated />
        </div>
        <AdminEmptyState
          v-else-if="activeStatus === 'error'"
          title="当前页签加载失败"
          action-label="重试"
          @action="loadTab(activeTab, true)"
        />
        <el-tab-pane label="基本信息" name="basic">
          <el-form ref="formRef" :model="form" :rules="rules" :disabled="!canWriteProjects" label-position="top">
            <section class="project-form-section">
              <h3 class="project-form-section-title">基础信息</h3>
            <el-row :gutter="12">
              <el-col :span="12">
                <el-form-item label="标识(slug)" prop="slug">
                  <el-input v-model="form.slug">
                    <template #suffix>
                      <el-button
                        link
                        type="primary"
                        size="small"
                        :disabled="!form.name || !form.name.trim()"
                        @click="generateSlug"
                      >自动生成</el-button>
                    </template>
                  </el-input>
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="项目名称" prop="name">
                  <el-input v-model="form.name" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-row :gutter="12">
              <el-col :span="12">
                <el-form-item label="国家／地区" prop="region_id">
                  <el-select
                    v-model="form.region_id"
                    filterable
                    :loading="regionsLoading"
                    :placeholder="form.country ? `待关联（原地区：${form.country}）` : '请选择国家或地区'"
                  >
                    <el-option v-for="region in regions" :key="region.id" :label="region.name" :value="region.id" />
                  </el-select>
                  <el-button v-if="regionsLoadFailed" link type="primary" @click="loadRegions">
                    地区加载失败，重试
                  </el-button>
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="国旗图标" prop="flag_emoji">
                  <el-input v-model="form.flag_emoji" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-form-item label="项目类目" prop="category_ids">
              <PaginatedMultiSelect
                v-model="selectedCategoryIds"
                :load-options="loadCategoryOptions"
                placeholder="输入类目名称搜索..."
                empty-text="未找到匹配的类目"
                class="admin-full-width"
              >
                <template #label="{ label, value }">
                  {{ label === value ? categoryLabels.get(value) || label : label }}
                </template>
              </PaginatedMultiSelect>
            </el-form-item>
            <el-form-item label="标语" prop="tagline">
              <el-input v-model="form.tagline" />
            </el-form-item>
            </section>
            <section class="project-form-section">
              <h3 class="project-form-section-title">金额与周期</h3>
            <el-row :gutter="12">
              <el-col :span="12">
                <el-form-item label="投资金额" prop="investment_amount">
                  <el-input v-model="form.investment_amount" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="投资价值" prop="investment_value">
                  <el-input-number v-model="form.investment_value" :min="0" :precision="2" class="w-full" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-form-item label="办理周期" prop="processing_period">
              <el-input v-model="form.processing_period" />
            </el-form-item>
            <el-form-item label="目标人群" prop="target_crowd">
              <el-input v-model="form.target_crowd" />
            </el-form-item>
            </section>
            <section class="project-form-section">
              <h3 class="project-form-section-title">内容文案</h3>
            <el-form-item label="概览标题" prop="overview_title">
              <el-input v-model="form.overview_title" />
            </el-form-item>
            <el-form-item label="概览内容" prop="overview_text">
              <el-input v-model="form.overview_text" type="textarea" :rows="3" />
            </el-form-item>
            <el-form-item label="政策标题" prop="policy_title">
              <el-input v-model="form.policy_title" />
            </el-form-item>
            <el-form-item label="政策内容" prop="policy_text">
              <el-input v-model="form.policy_text" type="textarea" :rows="3" />
            </el-form-item>
            <el-row :gutter="12">
              <el-col :span="12">
                <el-form-item label="费用总计" prop="costs_total">
                  <el-input v-model="form.costs_total" />
                </el-form-item>
              </el-col>
              <el-col :span="12">
                <el-form-item label="费用备注" prop="costs_note">
                  <el-input v-model="form.costs_note" />
                </el-form-item>
              </el-col>
            </el-row>
            <el-form-item label="CTA 文字" prop="cta_text">
              <el-input v-model="form.cta_text" />
            </el-form-item>
            </section>
            <section class="project-form-section">
              <h3 class="project-form-section-title">Hero 展示</h3>
            <el-form-item label="Hero 标题" prop="hero_title">
              <el-input v-model="form.hero_title" />
            </el-form-item>
            <el-form-item label="封面图片">
              <ImageInput v-model="form.cover_image" placeholder="图片 URL 或上传" size-hint="推荐 800×450px (16:9 横向)" context="project" />
            </el-form-item>
            <el-form-item label="Hero 描述" prop="hero_desc">
              <el-input v-model="form.hero_desc" type="textarea" :rows="2" />
            </el-form-item>
            <el-form-item label="Hero 渐变" prop="hero_gradient">
              <el-input v-model="form.hero_gradient" />
            </el-form-item>
            </section>
            <section class="project-form-section">
              <h3 class="project-form-section-title">发布设置</h3>
              <el-row :gutter="12">
                <el-col :xs="24" :sm="8">
                  <el-form-item label="排序" prop="sort_order">
                    <el-input-number v-model="form.sort_order" :min="0" />
                  </el-form-item>
                </el-col>
                <el-col :xs="24" :sm="8">
                  <el-form-item label="状态" prop="status">
                    <el-select v-model="form.status">
                      <el-option label="草稿" :value="0" />
                      <el-option label="已发布" :value="1" />
                    </el-select>
                  </el-form-item>
                </el-col>
                <el-col :xs="24" :sm="8">
                  <el-form-item label="是否置顶" prop="is_pinned">
                    <el-switch v-model="form.is_pinned" active-text="是" inactive-text="否" />
                  </el-form-item>
                </el-col>
              </el-row>
            </section>
          </el-form>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadProjects" label="申请条件" name="requirements">
          <AdminSubResourceActions v-if="canWriteProjects && isTabReady('requirements')">
            <el-button type="primary" size="small" @click="openSubDialog('requirement')">添加条件</el-button>
          </AdminSubResourceActions>
          <el-table v-if="isTabReady('requirements')" :data="subData.requirements" border size="small">
            <el-table-column prop="label" label="条件描述" min-width="180">
              <template #default="{ row: r }">{{ r.label || '—' }}</template>
            </el-table-column>
            <el-table-column label="必需" width="70">
              <template #default="{ row: r }">
                <span :class="['status-pill', r.is_required ? 'published' : 'draft']">
                  {{ r.is_required ? '必需' : '可选' }}
                </span>
              </template>
            </el-table-column>
            <el-table-column prop="sort_order" label="排序" width="60">
              <template #default="{ row: r }">{{ r.sort_order ?? '—' }}</template>
            </el-table-column>
            <el-table-column v-if="canWriteProjects" label="操作" width="120" fixed="right">
              <template #default="{ row: r }">
                <div class="table-actions">
                  <button class="action-btn" title="编辑" aria-label="编辑" @click="openSubDialog('requirement', r)" v-html="getIconSvg('pencil', 16)"></button>
                  <el-popconfirm title="确定删除？" @confirm="deleteSubItem('requirement', r.id)">
                    <template #reference>
                      <button class="action-btn danger" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                    </template>
                  </el-popconfirm>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadProjects" label="费用明细" name="costItems">
          <AdminSubResourceActions v-if="canWriteProjects && isTabReady('costItems')">
            <el-button type="primary" size="small" @click="openSubDialog('costItem')">添加费用</el-button>
          </AdminSubResourceActions>
          <el-table v-if="isTabReady('costItems')" :data="subData.costItems" border size="small">
            <el-table-column prop="name" label="费用名称" min-width="140">
              <template #default="{ row: r }">{{ r.name || '—' }}</template>
            </el-table-column>
            <el-table-column prop="amount" label="金额" width="100">
              <template #default="{ row: r }">{{ r.amount || '—' }}</template>
            </el-table-column>
            <el-table-column prop="note" label="说明" min-width="160">
              <template #default="{ row: r }">{{ r.note || '—' }}</template>
            </el-table-column>
            <el-table-column prop="sort_order" label="排序" width="60">
              <template #default="{ row: r }">{{ r.sort_order ?? '—' }}</template>
            </el-table-column>
            <el-table-column v-if="canWriteProjects" label="操作" width="120" fixed="right">
              <template #default="{ row: r }">
                <div class="table-actions">
                  <button class="action-btn" title="编辑" aria-label="编辑" @click="openSubDialog('costItem', r)" v-html="getIconSvg('pencil', 16)"></button>
                  <el-popconfirm title="确定删除？" @confirm="deleteSubItem('costItem', r.id)">
                    <template #reference>
                      <button class="action-btn danger" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                    </template>
                  </el-popconfirm>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadProjects" label="申请流程" name="timelinePhases">
          <AdminSubResourceActions v-if="canWriteProjects && isTabReady('timelinePhases')">
            <el-button type="primary" size="small" @click="openSubDialog('timelinePhase')">添加步骤</el-button>
          </AdminSubResourceActions>
          <el-table v-if="isTabReady('timelinePhases')" :data="subData.timelinePhases" border size="small">
            <el-table-column prop="phase_number" label="步骤号" width="70">
              <template #default="{ row: r }">{{ r.phase_number ?? '—' }}</template>
            </el-table-column>
            <el-table-column prop="title" label="标题" min-width="130">
              <template #default="{ row: r }">{{ r.title || '—' }}</template>
            </el-table-column>
            <el-table-column prop="description" label="描述" min-width="160">
              <template #default="{ row: r }">{{ r.description || '—' }}</template>
            </el-table-column>
            <el-table-column prop="duration" label="周期" width="90">
              <template #default="{ row: r }">{{ r.duration || '—' }}</template>
            </el-table-column>
            <el-table-column prop="sort_order" label="排序" width="60">
              <template #default="{ row: r }">{{ r.sort_order ?? '—' }}</template>
            </el-table-column>
            <el-table-column v-if="canWriteProjects" label="操作" width="120" fixed="right">
              <template #default="{ row: r }">
                <div class="table-actions">
                  <button class="action-btn" title="编辑" aria-label="编辑" @click="openSubDialog('timelinePhase', r)" v-html="getIconSvg('pencil', 16)"></button>
                  <el-popconfirm title="确定删除？" @confirm="deleteSubItem('timelinePhase', r.id)">
                    <template #reference>
                      <button class="action-btn danger" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                    </template>
                  </el-popconfirm>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadProjects" label="项目优势" name="advantages">
          <AdminSubResourceActions v-if="canWriteProjects && isTabReady('advantages')">
            <el-button type="primary" size="small" @click="openSubDialog('advantage')">添加优势</el-button>
          </AdminSubResourceActions>
          <el-table v-if="isTabReady('advantages')" :data="subData.advantages" border size="small">
            <el-table-column label="图标" width="70">
              <template #default="{ row: r }">
                <span
                  v-if="getIconByName(r.icon)"
                  v-html="getIconSvg(r.icon, 18)"
                  class="project-icon-preview"
                ></span>
                <span v-else>{{ r.icon }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="title" label="标题" min-width="130">
              <template #default="{ row: r }">{{ r.title || '—' }}</template>
            </el-table-column>
            <el-table-column prop="description" label="描述" min-width="160">
              <template #default="{ row: r }">{{ r.description || '—' }}</template>
            </el-table-column>
            <el-table-column prop="sort_order" label="排序" width="60">
              <template #default="{ row: r }">{{ r.sort_order ?? '—' }}</template>
            </el-table-column>
            <el-table-column v-if="canWriteProjects" label="操作" width="120" fixed="right">
              <template #default="{ row: r }">
                <div class="table-actions">
                  <button class="action-btn" title="编辑" aria-label="编辑" @click="openSubDialog('advantage', r)" v-html="getIconSvg('pencil', 16)"></button>
                  <el-popconfirm title="确定删除？" @confirm="deleteSubItem('advantage', r.id)">
                    <template #reference>
                      <button class="action-btn danger" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                    </template>
                  </el-popconfirm>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadCases" label="成功案例" name="cases">
          <AdminSubResourceActions v-if="canWriteCases && isTabReady('cases')">
            <el-button type="primary" size="small" @click="openSubDialog('caseItem')">添加案例</el-button>
          </AdminSubResourceActions>
          <el-table v-if="isTabReady('cases')" :data="subData.cases" border size="small" max-height="360">
            <el-table-column prop="name" label="名称" min-width="120">
              <template #default="{ row: r }">{{ r.name || '—' }}</template>
            </el-table-column>
            <el-table-column prop="country_from" label="来源国" width="80">
              <template #default="{ row: r }">{{ r.country_from || '—' }}</template>
            </el-table-column>
            <el-table-column prop="investment_amount" label="投资金额" width="100">
              <template #default="{ row: r }">{{ r.investment_amount || '—' }}</template>
            </el-table-column>
            <el-table-column prop="processing_period" label="处理周期" width="90">
              <template #default="{ row: r }">{{ r.processing_period || '—' }}</template>
            </el-table-column>
            <el-table-column prop="sort_order" label="排序" width="60">
              <template #default="{ row: r }">{{ r.sort_order ?? '—' }}</template>
            </el-table-column>
            <el-table-column v-if="canWriteCases" label="操作" width="120" fixed="right">
              <template #default="{ row: r }">
                <div class="table-actions">
                  <button class="action-btn" title="编辑" aria-label="编辑" @click="openSubDialog('caseItem', r)" v-html="getIconSvg('pencil', 16)"></button>
                  <el-popconfirm title="确定删除？" @confirm="deleteSubItem('caseItem', r.id)">
                    <template #reference>
                      <button class="action-btn danger" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                    </template>
                  </el-popconfirm>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadTestimonials" label="客户评价" name="testimonials">
          <AdminSubResourceActions v-if="canWriteTestimonials && isTabReady('testimonials')">
            <el-button type="primary" size="small" @click="openSubDialog('testimonial')">添加评价</el-button>
          </AdminSubResourceActions>
          <el-table v-if="isTabReady('testimonials')" :data="subData.testimonials" border size="small" max-height="360">
            <el-table-column label="头像" width="64">
              <template #default="{ row }">
                <ResponsiveImage v-if="row.avatar_url" :src="row.avatar_url" :variants="row.avatar_variants" :alt="row.nickname" variant="thumb" sizes="40px" class="thumb-preview" />
                <span v-else class="admin-no-thumb">—</span>
              </template>
            </el-table-column>
            <el-table-column prop="nickname" label="昵称" width="120">
              <template #default="{ row: r }">{{ r.nickname || '—' }}</template>
            </el-table-column>
            <el-table-column label="星级" width="140">
              <template #default="{ row }">
                <el-rate v-model="row.rating" disabled show-score size="small" />
              </template>
            </el-table-column>
            <el-table-column prop="content" label="评价内容" min-width="200" show-overflow-tooltip>
              <template #default="{ row: r }">{{ r.content || '—' }}</template>
            </el-table-column>
            <el-table-column prop="sort_order" label="排序" width="60">
              <template #default="{ row: r }">{{ r.sort_order ?? '—' }}</template>
            </el-table-column>
            <el-table-column v-if="canWriteTestimonials" label="操作" width="120" fixed="right">
              <template #default="{ row: r }">
                <div class="table-actions">
                  <button class="action-btn" title="编辑" aria-label="编辑" @click="openSubDialog('testimonial', r)" v-html="getIconSvg('pencil', 16)"></button>
                  <el-popconfirm title="确定删除？" @confirm="deleteSubItem('testimonial', r.id)">
                    <template #reference>
                      <button class="action-btn danger" title="删除" aria-label="删除" v-html="getIconSvg('trash-2', 16)"></button>
                    </template>
                  </el-popconfirm>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadPages" label="资讯" name="news">
          <AdminSubResourceActions v-if="canWritePages && isTabReady('news')">
            <el-button type="primary" size="small" @click="openNewsDialog">添加资讯</el-button>
          </AdminSubResourceActions>
          <el-table v-if="isTabReady('news')" :data="subNews" border size="small" max-height="360">
            <el-table-column label="标题" min-width="180">
              <template #default="{ row }">
                <span>{{ row.title || '—' }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="sort_order" label="排序" width="60">
              <template #default="{ row }">{{ row.sort_order ?? '—' }}</template>
            </el-table-column>
            <el-table-column label="状态" width="80">
              <template #default="{ row }">
                <span :class="['status-pill', row.status === 'published' ? 'published' : 'draft']">
                  {{ row.status === 'published' ? '已发布' : '草稿' }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="canWritePages" label="操作" width="80" fixed="right">
              <template #default="{ row }">
                <div class="table-actions">
                  <el-popconfirm title="确定解除关联？" @confirm="removeNewsLink(row.id)">
                    <template #reference>
                      <button class="action-btn danger" title="移除" aria-label="移除" v-html="getIconSvg('x', 16)"></button>
                    </template>
                  </el-popconfirm>
                </div>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="editingId && canReadProjects" label="项目对比" name="compare">
          <AdminSubResourceActions v-if="canWriteProjects && isTabReady('compare')">
            <el-button type="primary" size="small" :disabled="compareConfig.compare_with.length < 2" @click="saveCompareConfig">保存对比配置</el-button>
          </AdminSubResourceActions>
          <el-form v-if="isTabReady('compare')" :disabled="!canWriteProjects" label-position="top">
            <el-form-item label="对比项目（至少 2 个）">
              <PaginatedMultiSelect
                v-model="compareConfig.compare_with"
                :load-options="loadProjectOptions"
                :disabled="!canWriteProjects"
                placeholder="输入项目名称搜索..."
                empty-text="未找到匹配的项目"
                aria-label="选择对比项目"
                class="admin-full-width"
              >
                <template #label="{ label, value }">
                  {{ label === value ? compareLabel(value) : label }}
                </template>
              </PaginatedMultiSelect>
              <div v-if="compareConfig.compare_with.length < 2" class="compare-helper compare-helper--danger">
                当前项目默认在内，请至少追加 1 个其他项目
              </div>
              <div v-else class="compare-helper">
                已选择 {{ compareConfig.compare_with.length }} 个项目
              </div>
            </el-form-item>
            <el-form-item label="对比属性">
              <el-checkbox-group v-model="compareConfig.compare_fields">
                <el-checkbox v-for="f in compareFields" :key="f.key" :label="f.key" :value="f.key">
                  {{ f.label }}
                </el-checkbox>
              </el-checkbox-group>
            </el-form-item>
          </el-form>
        </el-tab-pane>
      </el-tabs>

      <template #footer>
        <AdminDrawerFooter
          v-if="canWriteProjects"
          :loading="saving"
          @cancel="drawerVisible = false"
          @confirm="handleSave"
        />
        <el-button v-else @click="drawerVisible = false">关闭</el-button>
      </template>
    </el-drawer>

    <!-- Sub-entity dialog -->
    <el-dialog
      v-model="subDialogVisible"
      :title="subDialogTitle"
      :width="subType === 'caseItem' ? '860px' : '500px'"
      :top="subType === 'caseItem' ? '3vh' : '15vh'"
      destroy-on-close
    >
      <el-form ref="subFormRef" :model="subForm" label-position="top">
        <template v-if="subType === 'requirement'">
          <el-form-item label="条件描述" prop="label">
            <el-input v-model="subForm.label" />
          </el-form-item>
          <el-form-item label="是否必需" prop="is_required">
            <el-switch v-model="subForm.is_required" />
          </el-form-item>
          <el-form-item label="排序" prop="sort_order">
            <el-input-number v-model="subForm.sort_order" :min="0" />
          </el-form-item>
        </template>
        <template v-else-if="subType === 'costItem'">
          <el-form-item label="费用名称" prop="name">
            <el-input v-model="subForm.name" />
          </el-form-item>
          <el-form-item label="金额" prop="amount">
            <el-input v-model="subForm.amount" />
          </el-form-item>
          <el-form-item label="说明" prop="note">
            <el-input v-model="subForm.note" />
          </el-form-item>
          <el-form-item label="排序" prop="sort_order">
            <el-input-number v-model="subForm.sort_order" :min="0" />
          </el-form-item>
        </template>
        <template v-else-if="subType === 'timelinePhase'">
          <el-form-item label="步骤号" prop="phase_number">
            <el-input-number v-model="subForm.phase_number" :min="1" />
          </el-form-item>
          <el-form-item label="标题" prop="title">
            <el-input v-model="subForm.title" />
          </el-form-item>
          <el-form-item label="描述" prop="description">
            <el-input v-model="subForm.description" type="textarea" :rows="3" />
          </el-form-item>
          <el-form-item label="周期" prop="duration">
            <el-input v-model="subForm.duration" />
          </el-form-item>
          <el-form-item label="排序" prop="sort_order">
            <el-input-number v-model="subForm.sort_order" :min="0" />
          </el-form-item>
        </template>
        <template v-else-if="subType === 'caseItem'">
          <el-form-item label="名称" prop="name">
            <el-input v-model="subForm.name" />
          </el-form-item>
          <el-form-item label="来源国" prop="country_from">
            <el-input v-model="subForm.country_from" />
          </el-form-item>
          <el-form-item label="投资金额" prop="investment_amount">
            <el-input v-model="subForm.investment_amount" />
          </el-form-item>
          <el-form-item label="处理周期" prop="processing_period">
            <el-input v-model="subForm.processing_period" />
          </el-form-item>
          <el-form-item label="内容" prop="content">
            <RichEditor ref="bodyEditor" v-model="subForm.content" body />
          </el-form-item>
          <el-form-item label="封面图片" prop="photo_url">
            <ImageInput v-model="subForm.photo_url" placeholder="图片 URL 或上传" size-hint="推荐 800×450px (16:9 横向)" context="case" />
          </el-form-item>
          <el-form-item label="排序" prop="sort_order">
            <el-input-number v-model="subForm.sort_order" :min="0" />
          </el-form-item>
        </template>
        <template v-else-if="subType === 'advantage'">
          <el-form-item label="图标" prop="icon">
            <IconPicker v-model="subForm.icon" />
          </el-form-item>
          <el-form-item label="标题" prop="title">
            <el-input v-model="subForm.title" />
          </el-form-item>
          <el-form-item label="描述" prop="description">
            <el-input v-model="subForm.description" type="textarea" :rows="3" />
          </el-form-item>
          <el-form-item label="排序" prop="sort_order">
            <el-input-number v-model="subForm.sort_order" :min="0" />
          </el-form-item>
        </template>
        <template v-else-if="subType === 'testimonial'">
          <el-form-item label="头像" prop="avatar_url">
            <ImageInput v-model="subForm.avatar_url" placeholder="图片 URL 或上传" size-hint="推荐 200×200px (1:1 正方形)" preview-ratio="1 / 1" context="testimonial" />
          </el-form-item>
          <el-form-item label="昵称" prop="nickname">
            <el-input v-model="subForm.nickname" />
          </el-form-item>
          <el-form-item label="星级评分" prop="rating">
            <el-rate v-model="subForm.rating" show-score />
          </el-form-item>
          <el-form-item label="评价内容" prop="content">
            <el-input v-model="subForm.content" type="textarea" :rows="4" />
          </el-form-item>
          <el-form-item label="排序" prop="sort_order">
            <el-input-number v-model="subForm.sort_order" :min="0" />
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <AdminDrawerFooter
          :loading="subSaving"
          @cancel="subDialogVisible = false"
          @confirm="handleSubSave"
        />
      </template>
    </el-dialog>

    <el-dialog v-model="newsDialogVisible" title="添加资讯" width="500px" destroy-on-close>
      <PaginatedMultiSelect
        v-model="newsSelected"
        :load-options="loadNewsOptions"
        placeholder="输入标题搜索新闻页面..."
        empty-text="未找到匹配的已发布新闻"
        aria-label="选择新闻页面"
        class="admin-full-width"
      />
      <template #footer>
        <el-button @click="newsDialogVisible = false">取消</el-button>
        <el-button type="primary" :disabled="newsSelected.length === 0" @click="addNewsLinks">确认添加</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { Search, Refresh } from '@element-plus/icons-vue';
import { ElMessage, type FormInstance, type FormRules } from 'element-plus';
import { useNotify } from '~/composables/useNotify';
import { useSeoEditorHandoff } from '~/composables/useSeoHandoff';
import ImageInput from '~/components/admin/ImageInput.vue';
import IconPicker from '~/components/admin/IconPicker.vue';
import RichEditor from '~/components/RichEditor.vue';
import PaginatedMultiSelect from '~/components/admin/PaginatedMultiSelect.vue';
import type { AdminProjectCategoryOption } from '~/types/admin-project-category';
import type { PaginatedSelectRequest, PaginatedSelectResult } from '~/types/paginated-select';
import { getIconByName, getIconSvg } from '~/composables/lucideIcons';
import { formatDateTime } from '~/utils/date';
import { generateSlugFromText } from '~/utils/slug';

definePageMeta({ layout: 'admin', middleware: 'auth' });

const notify = useNotify();
const { hasPermission, loaded: permissionsLoaded } = usePermissions();

interface Project {
  id: string;
  slug: string;
  name: string;
  country: string;
  region_id?: number | null;
  category_ids?: number[];
  categories?: AdminProjectCategoryOption[];
  flag_emoji: string;
  tagline: string;
  investment_amount: string;
  investment_value: number;
  processing_period: string;
  target_crowd: string;
  overview_title: string;
  overview_text: string;
  policy_title: string;
  policy_text: string;
  costs_total: string;
  costs_note: string;
  cta_text: string;
  hero_title: string;
  hero_desc: string;
  hero_gradient: string;
  cover_image: string;
  sort_order: number;
  is_pinned: boolean;
  status: number;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

interface CaseItem {
  id: number;
  name: string;
  country_from: string;
  investment_amount: string;
  processing_period: string;
  content: string;
  photo_url: string;
  sort_order: number;
}

interface NewsItem {
  id: number;
  title: string;
  slug: string;
  status?: string;
  created_at?: string;
}

/** 后台分页新闻选项接口经 useApi 解包后的数据。 */
interface NewsOptionsResponse {
  /** 当前页的新闻选项。 */
  items: NewsItem[];
  /** 当前标题筛选对应的新闻总数。 */
  total: number;
}

interface CompareField {
  key: string;
  label: string;
  from: string;
}

interface CompareConfig {
  compare_with: string[];
  compare_fields: string[];
}

interface ProjectOption {
  slug: string;
  name: string;
}

const list = ref<Project[]>([]);
const loading = ref(false);
const unpublishing = ref(false);
const saving = ref(false);
const page = ref(1);
const pageSize = ref(10);
const total = ref(0);
const regions = ref<Array<{ id: number; name: string }>>([]);
const regionsLoading = ref(false);
const regionsLoadFailed = ref(false);

const drawerVisible = ref(false);
const editingId = ref<string | null>(null);
const formRef = ref<FormInstance>();
const activeTab = ref<ProjectTab>('basic');

const searchQuery = ref('');
const statusFilter = ref('');
const { fromWorkbench, page: auditPage, takeRequest } = useSeoEditorHandoff<Project>('project', drawerVisible, editingId);
if (auditPage) {
  page.value = auditPage;
  pageSize.value = 20;
  statusFilter.value = '1';
}

let searchTimer: ReturnType<typeof setTimeout>;
const onSearch = () => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    page.value = 1;
    loadList();
  }, 300);
};

const defaultForm = (): Omit<Project, 'id' | 'created_at' | 'updated_at' | 'deleted_at' | 'categories'> => ({
  slug: '',
  name: '',
  country: '',
  region_id: undefined,
  category_ids: [],
  flag_emoji: '',
  tagline: '',
  investment_amount: '',
  investment_value: 0,
  processing_period: '',
  target_crowd: '',
  overview_title: '',
  overview_text: '',
  policy_title: '',
  policy_text: '',
  costs_total: '',
  costs_note: '',
  cta_text: '',
  hero_title: '',
  hero_desc: '',
  hero_gradient: '',
  cover_image: '',
  sort_order: 0,
  is_pinned: false,
  status: 0,
});

const form = reactive(defaultForm());
const categoryLabels = ref(new Map<number, string>());
const selectedCategoryIds = computed({
  get: () => form.category_ids ?? [],
  set: (values: number[]) => { form.category_ids = values; },
});

const rules: FormRules = {
  slug: [{ required: true, message: '请输入标识', trigger: 'blur' }],
  name: [{ required: true, message: '请输入项目名称', trigger: 'blur' }],
  region_id: [{
    validator: (_rule, value, callback) => {
      if (value || (editingId.value && form.country)) return callback();
      callback(new Error('请选择国家或地区'));
    },
    trigger: 'change',
  }],
};

type SubType = 'requirement' | 'costItem' | 'timelinePhase' | 'caseItem' | 'advantage' | 'testimonial';
const subTypeLabels: Record<SubType, string> = {
  requirement: '申请条件',
  costItem: '费用明细',
  timelinePhase: '申请流程',
  caseItem: '成功案例',
  advantage: '项目优势',
  testimonial: '客户评价',
};

interface SubState {
  requirements: any[];
  costItems: any[];
  timelinePhases: any[];
  cases: CaseItem[];
  advantages: any[];
  testimonials: any[];
}

type ChildTab = keyof SubState | 'news' | 'compare';
type ProjectTab = ChildTab | 'basic';
type TabLoad = { status: 'loading' | 'ready' | 'error' };

const subTabs: Record<SubType, keyof SubState> = {
  requirement: 'requirements',
  costItem: 'costItems',
  timelinePhase: 'timelinePhases',
  caseItem: 'cases',
  advantage: 'advantages',
  testimonial: 'testimonials',
};
const subPaths: Record<keyof SubState, string> = {
  requirements: 'requirements',
  costItems: 'cost-items',
  timelinePhases: 'timeline-phases',
  cases: 'cases',
  advantages: 'advantages',
  testimonials: 'testimonials',
};

const subData = reactive<SubState>({
  requirements: [],
  costItems: [],
  timelinePhases: [],
  cases: [],
  advantages: [],
  testimonials: [],
});

const subDialogVisible = ref(false);
const subSaving = ref(false);
const subType = ref<SubType>('requirement');
const subEditingId = ref<number | null>(null);
const subFormRef = ref<FormInstance>();
const bodyEditor = ref<InstanceType<typeof RichEditor>>();
const subForm = reactive<Record<string, any>>({});
const subDialogTitle = computed(() => {
  const prefix = subEditingId.value ? '编辑' : '新增';
  return `${prefix}${subTypeLabels[subType.value]}`;
});

const subNews = ref<NewsItem[]>([]);
/** 资讯选择弹窗是否打开。 */
const newsDialogVisible = ref(false);
/** 待关联的新闻页面 ID，翻页和搜索时保留。 */
const newsSelected = ref<number[]>([]);

const compareFields = ref<CompareField[]>([]);
const compareConfig = reactive<CompareConfig>({ compare_with: [], compare_fields: [] });
const currentProject = ref<ProjectOption | null>(null);

const canReadProjects = computed(() => hasPermission('projects:read'));
const canWriteProjects = computed(() => hasPermission('projects:write'));
const canReadCases = computed(() => hasPermission('cases:read'));
const canWriteCases = computed(() => hasPermission('cases:write'));
const canReadTestimonials = computed(() => hasPermission('testimonials:read'));
const canWriteTestimonials = computed(() => hasPermission('testimonials:write'));
const canReadPages = computed(() => hasPermission('pages:read'));
const canWritePages = computed(() => hasPermission('pages:write'));

const defaultSubForm = (type: SubType): Record<string, any> => {
  switch (type) {
    case 'requirement':
      return { label: '', is_required: true, sort_order: 0 };
    case 'costItem':
      return { name: '', amount: '', note: '', sort_order: 0 };
    case 'timelinePhase':
      return { phase_number: 1, title: '', description: '', duration: '', sort_order: 0 };
    case 'caseItem':
      return { name: '', country_from: '', investment_amount: '', processing_period: '', content: '', photo_url: '', sort_order: 0 };
    case 'advantage':
      return { icon: '', icon_type: 'lucide', title: '', description: '', sort_order: 0 };
    case 'testimonial':
      return { avatar_url: '', nickname: '', rating: 5, content: '', sort_order: 0 };
  }
};

let listRequest = 0;
const loadList = async () => {
  if (!canReadProjects.value) return;
  const request = ++listRequest;
  const locate = takeRequest();
  loading.value = true;
  try {
    const api = useApi();
    let url = `/admin/projects?page=${page.value}&per_page=${pageSize.value}`;
    if (searchQuery.value) url += `&name=${encodeURIComponent(searchQuery.value)}`;
    if (statusFilter.value) url += `&status=${statusFilter.value}`;
    const data = await api<{ items: Project[]; total: number }>(url, locate ? { cache: 'no-store', retry: 0 } : {});
    if (request !== listRequest) return;
    list.value = data.items ?? [];
    total.value = data.total ?? 0;
    await locate?.(list.value, openEdit, () => request === listRequest && !searchQuery.value
      && page.value === auditPage && statusFilter.value === '1');
  } catch {
    if (request !== listRequest) return;
    list.value = [];
    total.value = 0;
    ElMessage.error('加载项目列表失败');
  } finally {
    if (request === listRequest) loading.value = false;
  }
};

const loadRegions = async () => {
  if (regionsLoading.value) return;
  regionsLoading.value = true;
  regionsLoadFailed.value = false;
  try {
    regions.value = await useApi()<Array<{ id: number; name: string }>>('/admin/projects/regions');
  } catch {
    regionsLoadFailed.value = true;
  } finally {
    regionsLoading.value = false;
  }
};

const loadCategoryOptions = async (request: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> => {
  const data = await useApi()<{ items: AdminProjectCategoryOption[]; total: number }>('/admin/project-categories/options', {
    query: {
      page: request.page,
      per_page: request.perPage,
      name: request.keyword,
    },
  });
  return {
    items: data.items.map(category => ({
      value: category.id,
      label: category.status === 'draft' ? `${category.name}（草稿）` : category.name,
    })),
    total: data.total,
  };
};

const openCreate = () => {
  if (!canWriteProjects.value) return;
  currentProject.value = null;
  editingId.value = null;
  Object.assign(form, defaultForm());
  categoryLabels.value = new Map();
  resetSubData();
  activeTab.value = 'basic';
  drawerVisible.value = true;
};

const openEdit = (row: Project) => {
  currentProject.value = { slug: row.slug, name: row.name };
  editingId.value = row.id;
  const { id, created_at, updated_at, deleted_at, categories, category_ids, ...cleanRow } = row;
  categoryLabels.value = new Map((categories || []).map(category => [
    category.id,
    category.status === 'draft' ? `${category.name}（草稿）` : category.name,
  ]));
  Object.assign(form, cleanRow, {
    region_id: row.region_id ?? undefined,
    category_ids: category_ids ? [...category_ids] : categories?.map(category => category.id),
  });
  resetSubData();
  activeTab.value = 'basic';
  drawerVisible.value = true;
};

const onDialogOpened = () => {
  if (canReadProjects.value && !regions.value.length) loadRegions();
};

// 抽屉关闭重开会清空请求表，即使仍是同一项目也不能沿用之前的响应。
let drawerSession = 0;
const tabLoads = reactive(new Map<ChildTab, TabLoad>());
const isTabReady = (tab: ChildTab) => tabLoads.get(tab)?.status === 'ready';
const activeStatus = computed(() => activeTab.value === 'basic' ? undefined : tabLoads.get(activeTab.value)?.status);

const canReadTab = (tab: ChildTab) => {
  if (tab === 'cases') return canReadCases.value;
  if (tab === 'testimonials') return canReadTestimonials.value;
  if (tab === 'news') return canReadPages.value;
  return canReadProjects.value;
};

const loadTab = async (tab: ProjectTab, refresh = false) => {
  const id = editingId.value;
  if (tab === 'basic' || !id || !drawerVisible.value || !canReadTab(tab)) return;
  if (!refresh && tabLoads.has(tab)) return;
  const request = reactive<TabLoad>({ status: 'loading' });
  tabLoads.set(tab, request);
  const current = () => tabLoads.get(tab) === request && drawerVisible.value && editingId.value === id && canReadTab(tab);
  const api = useApi();
  try {
    if (tab === 'compare') {
      const [fields, config] = await Promise.all([
        api<CompareField[]>('/admin/compare-fields'),
        api<CompareConfig | null>(`/admin/projects/${id}/compare-config`),
      ]);
      if (!current()) return;
      compareFields.value = fields ?? [];
      compareConfig.compare_with = config?.compare_with ?? [];
      compareConfig.compare_fields = config?.compare_fields ?? [];
      const slug = currentProject.value?.slug;
      if (slug && !compareConfig.compare_with.includes(slug)) compareConfig.compare_with.unshift(slug);
    } else if (tab === 'news') {
      const data = await api<NewsItem[]>(`/admin/projects/${id}/news`);
      if (!current()) return;
      subNews.value = data ?? [];
    } else {
      const data = await api<SubState[typeof tab]>(`/admin/projects/${id}/${subPaths[tab]}`);
      if (!current()) return;
      subData[tab] = data ?? [];
    }
    request.status = 'ready';
  } catch {
    if (current()) request.status = 'error';
  }
};

watch(activeTab, tab => loadTab(tab));

const resetSubData = () => {
  drawerSession++;
  saving.value = false;
  tabLoads.clear();
  subDialogVisible.value = false;
  subSaving.value = false;
  newsDialogVisible.value = false;
  newsSelected.value = [];
  subNews.value = [];
  compareFields.value = [];
  compareConfig.compare_with = [];
  compareConfig.compare_fields = [];
  for (const key of Object.keys(subData) as (keyof SubState)[]) subData[key] = [];
};

const handleSave = async () => {
  if (!canWriteProjects.value) return;
  const session = drawerSession;
  const valid = await formRef.value?.validate().catch(() => false);
  if (!valid || session !== drawerSession || !drawerVisible.value) return;

  saving.value = true;
  try {
    const api = useApi();
    if (editingId.value) {
      await api(`/admin/projects/${editingId.value}`, {
        method: 'PUT',
        body: form,
      });
    } else {
      await api('/admin/projects', { method: 'POST', body: form });
    }
    loadList();
    if (session !== drawerSession) return;
    notify.success(editingId.value ? '更新成功' : '创建成功');
    drawerVisible.value = false;
  } catch (e) {
    if (session === drawerSession) notify.error(e, editingId.value ? '更新项目失败' : '创建项目失败');
  } finally {
    if (session === drawerSession) saving.value = false;
  }
};

const handleUnpublish = async (row: Project) => {
  if (!canWriteProjects.value || row.status !== 1 || unpublishing.value || loading.value) return;
  unpublishing.value = true;
  try {
    await useApi()(`/admin/projects/${row.id}/unpublish`, { method: 'PUT' });
    notify.success('项目已下架');
    if (statusFilter.value === '1' && page.value > 1 && list.value.length === 1 && list.value[0]?.id === row.id) {
      page.value--;
    }
    await loadList();
  } catch (e) {
    notify.error(e, '下架项目失败');
  } finally {
    unpublishing.value = false;
  }
};

const handleDelete = async (id: string) => {
  if (!canWriteProjects.value) return;
  try {
    const api = useApi();
    await api(`/admin/projects/${id}`, { method: 'DELETE' });
    notify.success('已删除');
    loadList();
  } catch (e) {
    notify.error(e, '删除项目失败');
  }
};

const generateSlug = () => {
  if (!form.name || !form.name.trim()) {
    ElMessage.warning('请先输入项目名称');
    return;
  }
  const slug = generateSlugFromText(form.name);
  if (!slug) {
    ElMessage.warning('未识别到可生成 slug 的有效内容');
    return;
  }
  form.slug = slug;
};

const openSubDialog = (type: SubType, row?: any) => {
  if (!canWriteSubType(type)) {
    ElMessage.warning('无权限操作');
    return;
  }
  for (const key of Object.keys(subForm)) delete subForm[key];
  subType.value = type;
  subEditingId.value = row?.id ?? null;
  if (row) {
    const { id, created_at, updated_at, deleted_at, project_id, project, ...cleanRow } = row;
    Object.assign(subForm, cleanRow);
  } else {
    Object.assign(subForm, defaultSubForm(type));
    delete subForm.id;
  }
  if (type === 'requirement') {
    subForm.is_required = subForm.is_required === true || subForm.is_required === 1;
  }
  subDialogVisible.value = true;
};

const canWriteSubType = (type: SubType) => {
  if (type === 'caseItem') return canWriteCases.value;
  if (type === 'testimonial') return canWriteTestimonials.value;
  return canWriteProjects.value;
};

const handleSubSave = async () => {
  if (!editingId.value || !canWriteSubType(subType.value)) return;
  const session = drawerSession;
  if (subType.value === 'caseItem' && (!await bodyEditor.value?.confirmSave() || session !== drawerSession)) return;
  const tab = subTabs[subType.value];
  const id = subEditingId.value;
  subSaving.value = true;
  try {
    const endpoint = `/admin/projects/${editingId.value}/${subPaths[tab]}`;
    await useApi()(id ? `${endpoint}/${id}` : endpoint, { method: id ? 'PUT' : 'POST', body: subForm });
    if (session !== drawerSession) return;
    notify.success(id ? '更新成功' : '添加成功');
    subDialogVisible.value = false;
    loadTab(tab, true);
  } catch (e) {
    if (session === drawerSession) notify.error(e, '保存失败');
  } finally {
    if (session === drawerSession) subSaving.value = false;
  }
};

const deleteSubItem = async (type: SubType, id: number) => {
  if (!editingId.value || !canWriteSubType(type)) return;
  const session = drawerSession;
  const tab = subTabs[type];
  try {
    await useApi()(`/admin/projects/${editingId.value}/${subPaths[tab]}/${id}`, { method: 'DELETE' });
    if (session !== drawerSession) return;
    notify.success('已删除');
    loadTab(tab, true);
  } catch (e) {
    if (session === drawerSession) notify.error(e, '删除失败');
  }
};

/** 打开资讯选择并清空本次待关联的页面。 */
const openNewsDialog = () => {
  if (!canWritePages.value) {
    ElMessage.warning('无权限操作');
    return;
  }
  newsSelected.value = [];
  newsDialogVisible.value = true;
};

/** 将通用分页查询映射为后台已发布新闻筛选，并映射选项展示字段。 */
const loadNewsOptions = async (request: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> => {
  /** 后台 API 客户端负责携带鉴权信息及解包分页信封。 */
  const api = useApi();
  /** 当前页的新闻选项和筛选总数。 */
  const data = await api<NewsOptionsResponse>('/admin/pages/options', {
    query: {
      page: request.page,
      per_page: request.perPage,
      page_type: 'news',
      status: 'published',
      title: request.keyword,
    },
  });
  return {
    items: data.items.map(item => ({
      value: item.id,
      label: item.title,
    })),
    total: data.total,
  };
};

const addNewsLinks = async () => {
  if (!editingId.value || !canWritePages.value || newsSelected.value.length === 0) return;
  const session = drawerSession;
  try {
    const api = useApi();
    await api(`/admin/projects/${editingId.value}/news`, { method: 'POST', body: { page_ids: newsSelected.value } });
    if (session !== drawerSession) return;
    notify.success('已关联');
    newsDialogVisible.value = false;
    loadTab('news', true);
  } catch (e) {
    if (session === drawerSession) notify.error(e, '添加资讯失败');
  }
};

const removeNewsLink = async (pageId: number) => {
  if (!editingId.value || !canWritePages.value) return;
  const session = drawerSession;
  try {
    const api = useApi();
    await api(`/admin/projects/${editingId.value}/news/${pageId}`, { method: 'DELETE' });
    if (session !== drawerSession) return;
    notify.success('已解除关联');
    loadTab('news', true);
  } catch (e) {
    if (session === drawerSession) notify.error(e, '解除关联失败');
  }
};

const loadProjectOptions = async ({ page, perPage, keyword }: PaginatedSelectRequest): Promise<PaginatedSelectResult<string>> => {
  const data = await useApi()<{ items: ProjectOption[]; total: number }>('/admin/projects/options', {
    query: { page, per_page: perPage, name: keyword },
  });
  return {
    items: data.items.map(project => ({ value: project.slug, label: project.name })),
    total: data.total,
  };
};

// 配置只返回 slug，未加载的选项优先从当前项目和列表回显名称。
const compareLabel = (slug: string) => currentProject.value?.slug === slug
  ? currentProject.value.name
  : list.value.find(project => project.slug === slug)?.name || slug;

const saveCompareConfig = async () => {
  if (!editingId.value || !canWriteProjects.value || activeStatus.value !== 'ready') return;
  const session = drawerSession;
  if (compareConfig.compare_with.length < 2) {
    ElMessage.warning('请至少选择 2 个对比项目');
    return;
  }
  try {
    const api = useApi();
    await api(`/admin/projects/${editingId.value}/compare-config`, {
      method: 'PUT',
      body: {
        project_id: Number(editingId.value),
        compare_with: compareConfig.compare_with,
        compare_fields: compareConfig.compare_fields,
      },
    });
    if (session === drawerSession) notify.success('项目对比配置已保存');
  } catch (e) {
    if (session === drawerSession) notify.error(e, '保存对比配置失败');
  }
};

watch(canReadProjects, allowed => {
  if (allowed) return loadList();
  listRequest++;
  list.value = [];
  total.value = 0;
  drawerVisible.value = false;
}, { immediate: true });

onBeforeUnmount(() => {
  clearTimeout(searchTimer);
  listRequest++;
  drawerSession++;
  tabLoads.clear();
});
</script>

<style scoped>
.project-form-section {
  padding: 16px;
  margin-bottom: 14px;
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
}

.project-form-section-title {
  margin: 0 0 14px;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.thumb-preview {
  width: 40px;
  height: 40px;
  object-fit: cover;
  border-radius: 50%;
}

.project-icon-preview {
  display: inline-flex;
  align-items: center;
  color: var(--color-accent);
}

.compare-helper {
  margin-top: 4px;
  font-size: 12px;
  color: var(--color-text-muted);
}

.compare-helper--danger {
  color: var(--color-danger);
}
</style>
