<template>
  <div class="homepage-config">
    <AdminPageHeader title="首页配置" />

    <AdminEmptyState v-if="!loaded" title="正在核对权限" action-label="重新检查" @action="loadPermissions" />
    <AdminEmptyState v-else-if="!canRead" title="无权查看首页配置" />
    <AdminEmptyState v-else-if="loadFailed" title="首页配置读取失败" action-label="重新加载首页配置" @action="load" />
    <div v-else class="homepage-tabs-loading">
      <AdminLoadingOverlay :show="loading" />
      <el-tabs v-if="!loading" v-model="activeConfigTab" tab-position="left" class="homepage-tabs">
      <el-tab-pane label="轮播管理" name="slides">
      <!-- Hero Slides Card -->
      <AdminConfigCard title="轮播管理">
        <div v-if="heroSlides.length === 0" class="admin-empty-hint">暂无轮播，点击"新增 Slide"添加。</div>
        <div v-else class="config-list">
          <div v-for="(slide, i) in heroSlides" :key="i" class="config-item">
            <ResponsiveImage v-if="slide.image" :src="slide.image" :variants="slide.image_variants" :alt="slide.title" variant="thumb" sizes="120px" class="slide-thumb" />
            <span v-else class="slide-label">(无图片)</span>
            <span v-if="!canWrite" class="config-item-name">{{ slide.title }}</span>
            <div v-if="canWrite" class="config-item-actions">
              <button class="action-btn" title="上移" aria-label="上移" :disabled="i === 0" @click="moveSlide(i, -1)"><span class="sort-icon up" v-html="getIconSvg('chevron-right', 16)"></span></button>
              <button class="action-btn" title="下移" aria-label="下移" :disabled="i === heroSlides.length - 1" @click="moveSlide(i, 1)"><span class="sort-icon down" v-html="getIconSvg('chevron-right', 16)"></span></button>
              <button class="action-btn" type="button" title="编辑" aria-label="编辑" @click="openEditSlide(i)" v-html="getIconSvg('pencil', 16)"></button>
              <button class="action-btn danger" type="button" title="删除" aria-label="删除" @click="removeSlide(i)" v-html="getIconSvg('trash-2', 16)"></button>
            </div>
          </div>
        </div>
        <template v-if="canWrite" #actions>
          <el-button type="primary" size="small" @click="openAddSlide">新增 Slide</el-button>
        </template>
        <template v-if="canWrite" #footer>
          <el-button type="primary" :loading="slideSaving" @click="saveSlides">保存轮播</el-button>
        </template>
      </AdminConfigCard>
      </el-tab-pane>

      <el-tab-pane label="项目展示区" name="showcase">
      <!-- Project Showcase Card -->
      <AdminConfigCard title="项目展示区">
        <el-form :disabled="!canWrite" label-width="100px" class="showcase-form">
          <el-form-item label="区域标题">
            <el-input v-model="projectShowcase.section_title" placeholder="精选移民项目" />
          </el-form-item>
          <el-form-item label="区域副标题">
            <el-input v-model="projectShowcase.section_subtitle" placeholder="为您量身定制的移民方案" />
          </el-form-item>
          <el-form-item label="精选项目">
            <div class="featured-area">
              <div v-if="projectShowcase.featured_project_ids.length === 0" class="admin-empty-hint">
                未选择精选项目时，首页显示「暂无精选项目」。
              </div>
              <div v-else class="config-list">
                <div v-for="(id, i) in projectShowcase.featured_project_ids" :key="id" class="config-item">
                  <span class="config-item-name">{{ getProjectTitle(id) }}</span>
                  <div v-if="canWrite" class="config-item-actions">
                    <button class="action-btn" type="button" title="上移" aria-label="上移" :disabled="i === 0" @click="moveFeatured(i, -1)"><span class="sort-icon up" v-html="getIconSvg('chevron-right', 16)"></span></button>
                    <button class="action-btn" type="button" title="下移" aria-label="下移" :disabled="i === projectShowcase.featured_project_ids.length - 1" @click="moveFeatured(i, 1)"><span class="sort-icon down" v-html="getIconSvg('chevron-right', 16)"></span></button>
                    <button class="action-btn danger" type="button" title="移除" aria-label="移除" @click="removeFeatured(i)" v-html="getIconSvg('x', 16)"></button>
                  </div>
                </div>
              </div>
              <PaginatedMultiSelect
                v-if="canWrite"
                v-model="projectToAdd"
                single
                :load-options="loadProjectOptions"
                placeholder="搜索项目名称..."
                popper-class="showcase-option-popper"
                class="add-project-select"
                @update:model-value="addFeatured"
              />
            </div>
          </el-form-item>
        </el-form>
        <template v-if="canWrite" #footer>
          <el-button type="primary" :loading="showcaseSaving" @click="saveShowcase">保存</el-button>
        </template>
      </AdminConfigCard>
      </el-tab-pane>

      <el-tab-pane label="优势管理" name="advantages">
      <!-- Advantage Items Card -->
      <AdminConfigCard title="优势管理">
        <el-form :disabled="!canWrite" label-width="100px" class="section-form">
          <el-form-item label="区域标题">
            <el-input v-model="advantageSection.section_title" placeholder="为什么选择 北极星移民？" />
          </el-form-item>
          <el-form-item label="区域副标题">
            <el-input v-model="advantageSection.section_subtitle" placeholder="专业服务，值得信赖" />
          </el-form-item>
          <el-form-item label="区域图片">
            <ImageInput v-if="canWrite" v-model="advantageSection.image" placeholder="图片地址（选填）" size-hint="推荐 1920×480px (约4:1 横向)" context="general" />
            <span v-else>{{ advantageSection.image || '未设置' }}</span>
          </el-form-item>
        </el-form>
        <div v-if="advantageItems.length === 0" class="admin-empty-hint">暂无优势项，点击"新增优势项"添加。</div>
        <div v-else class="config-list">
          <div v-for="(item, i) in advantageItems" :key="i" class="config-item">
            <div class="adv-icon-preview">
              <span
                v-if="getIconByName(item.icon)"
                v-html="getIconSvg(item.icon, 18)"
                class="adv-icon-svg"
              ></span>
              <span v-else class="adv-icon-emoji">{{ item.icon }}</span>
            </div>
            <div class="config-item-info">
              <strong>{{ item.title }}</strong>
              <span class="config-item-desc">{{ item.description }}</span>
            </div>
            <div v-if="canWrite" class="config-item-actions">
              <button class="action-btn" title="上移" aria-label="上移" :disabled="i === 0" @click="moveAdv(i, -1)"><span class="sort-icon up" v-html="getIconSvg('chevron-right', 16)"></span></button>
              <button class="action-btn" title="下移" aria-label="下移" :disabled="i === advantageItems.length - 1" @click="moveAdv(i, 1)"><span class="sort-icon down" v-html="getIconSvg('chevron-right', 16)"></span></button>
              <button class="action-btn" type="button" title="编辑" aria-label="编辑" @click="openEditAdv(i)" v-html="getIconSvg('pencil', 16)"></button>
              <button class="action-btn danger" type="button" title="删除" aria-label="删除" @click="removeAdv(i)" v-html="getIconSvg('trash-2', 16)"></button>
            </div>
          </div>
        </div>
        <template v-if="canWrite" #actions>
          <el-button type="primary" size="small" @click="openAddAdv">新增优势项</el-button>
        </template>
        <template v-if="canWrite" #footer>
          <el-button type="primary" :loading="advSaving" @click="saveAdvantages">保存优势设置</el-button>
        </template>
      </AdminConfigCard>
      </el-tab-pane>

      <el-tab-pane label="案例展示区" name="cases">
        <AdminConfigCard title="案例展示区">
          <el-form :disabled="!canWrite" label-width="100px" class="showcase-form">
            <el-form-item label="区域标题">
              <el-input v-model="caseShowcase.section_title" placeholder="成功案例" />
            </el-form-item>
            <el-form-item label="区域副标题">
              <el-input v-model="caseShowcase.section_subtitle" placeholder="数百家庭的信赖之选" />
            </el-form-item>
            <el-form-item label="精选案例">
              <div class="featured-area">
                <div v-if="caseShowcase.featured_case_ids.length === 0" class="admin-empty-hint">
                  未选择精选案例时，首页显示「暂无成功案例」。
                </div>
                <div v-else class="config-list">
                  <div v-for="(id, i) in caseShowcase.featured_case_ids" :key="id" class="config-item">
                    <span class="config-item-name">{{ getCaseTitle(id) }}</span>
                    <div v-if="canWrite" class="config-item-actions">
                    <button class="action-btn" type="button" title="上移" aria-label="上移" :disabled="i === 0" @click="moveCaseFeatured(i, -1)"><span class="sort-icon up" v-html="getIconSvg('chevron-right', 16)"></span></button>
                    <button class="action-btn" type="button" title="下移" aria-label="下移" :disabled="i === caseShowcase.featured_case_ids.length - 1" @click="moveCaseFeatured(i, 1)"><span class="sort-icon down" v-html="getIconSvg('chevron-right', 16)"></span></button>
                      <button class="action-btn danger" type="button" title="移除" aria-label="移除" @click="removeCaseFeatured(i)" v-html="getIconSvg('x', 16)"></button>
                    </div>
                  </div>
                </div>
                <PaginatedMultiSelect
                  v-if="canWrite"
                  v-model="caseToAdd"
                  single
                  :load-options="loadCaseOptions"
                  placeholder="搜索案例名称..."
                  popper-class="showcase-option-popper"
                  class="add-project-select"
                  @update:model-value="addCaseFeatured"
                />
              </div>
            </el-form-item>
          </el-form>
          <template v-if="canWrite" #footer>
            <el-button type="primary" :loading="caseSaving" @click="saveCaseShowcase">保存</el-button>
          </template>
        </AdminConfigCard>
      </el-tab-pane>

      <el-tab-pane label="评价展示区" name="testimonials">
        <AdminConfigCard title="评价展示区">
          <el-form :disabled="!canWrite" label-width="100px" class="showcase-form">
            <el-form-item label="区域标题">
              <el-input v-model="testimonialShowcase.section_title" placeholder="客户评价" />
            </el-form-item>
            <el-form-item label="区域副标题">
              <el-input v-model="testimonialShowcase.section_subtitle" placeholder="来自真实客户的评价" />
            </el-form-item>
            <el-form-item label="精选评价">
              <div class="featured-area">
                <div v-if="testimonialShowcase.featured_testimonial_ids.length === 0" class="admin-empty-hint">
                  未选择精选评价时，首页显示「暂无客户评价」。
                </div>
                <div v-else class="config-list">
                  <div v-for="(id, i) in testimonialShowcase.featured_testimonial_ids" :key="id" class="config-item">
                    <span class="config-item-name">{{ getTestimonialTitle(id) }}</span>
                    <div v-if="canWrite" class="config-item-actions">
                    <button class="action-btn" type="button" title="上移" aria-label="上移" :disabled="i === 0" @click="moveTestimonialFeatured(i, -1)"><span class="sort-icon up" v-html="getIconSvg('chevron-right', 16)"></span></button>
                    <button class="action-btn" type="button" title="下移" aria-label="下移" :disabled="i === testimonialShowcase.featured_testimonial_ids.length - 1" @click="moveTestimonialFeatured(i, 1)"><span class="sort-icon down" v-html="getIconSvg('chevron-right', 16)"></span></button>
                      <button class="action-btn danger" type="button" title="移除" aria-label="移除" @click="removeTestimonialFeatured(i)" v-html="getIconSvg('x', 16)"></button>
                    </div>
                  </div>
                </div>
                <PaginatedMultiSelect
                  v-if="canWrite"
                  v-model="testimonialToAdd"
                  single
                  :load-options="loadTestimonialOptions"
                  placeholder="搜索评价昵称..."
                  popper-class="showcase-option-popper"
                  class="add-project-select"
                  @update:model-value="addTestimonialFeatured"
                />
              </div>
            </el-form-item>
          </el-form>
          <template v-if="canWrite" #footer>
            <el-button type="primary" :loading="testimonialSaving" @click="saveTestimonialShowcase">保存</el-button>
          </template>
        </AdminConfigCard>
      </el-tab-pane>

      <el-tab-pane label="信任数据" name="trust">
        <AdminConfigCard title="信任数据">
          <div v-if="trustItems.length === 0" class="admin-empty-hint">暂无信任数据，点击"新增条目"添加。</div>
          <div v-else class="config-list">
            <div v-for="(item, i) in trustItems" :key="i" class="config-item">
              <div class="config-item-info">
                <strong>{{ item.number }}</strong>
                <span class="config-item-desc">{{ item.label }}</span>
              </div>
              <div v-if="canWrite" class="config-item-actions">
                <button class="action-btn" title="上移" aria-label="上移" :disabled="i === 0" @click="moveTrust(i, -1)"><span class="sort-icon up" v-html="getIconSvg('chevron-right', 16)"></span></button>
                <button class="action-btn" title="下移" aria-label="下移" :disabled="i === trustItems.length - 1" @click="moveTrust(i, 1)"><span class="sort-icon down" v-html="getIconSvg('chevron-right', 16)"></span></button>
                <button class="action-btn" type="button" title="编辑" aria-label="编辑" @click="openEditTrust(i)" v-html="getIconSvg('pencil', 16)"></button>
                <button class="action-btn danger" type="button" title="删除" aria-label="删除" @click="removeTrust(i)" v-html="getIconSvg('trash-2', 16)"></button>
              </div>
            </div>
          </div>
          <template v-if="canWrite" #actions>
            <el-button type="primary" size="small" @click="openAddTrust">新增条目</el-button>
          </template>
          <template v-if="canWrite" #footer>
            <el-button type="primary" :loading="trustSaving" @click="saveTrust">保存</el-button>
          </template>
        </AdminConfigCard>
      </el-tab-pane>
      </el-tabs>
    </div>

    <!-- Slide Edit Drawer -->
    <el-drawer
      v-if="canWrite"
      v-model="slideDialogVisible"
      :title="slideEditIndex >= 0 ? '编辑 Slide' : '新增 Slide'"
      size="560px"
      destroy-on-close
      @open="loadSlideProjects"
    >
      <el-form label-position="top">
        <el-form-item label="背景图" required>
          <ImageInput v-model="slideForm.image" placeholder="图片地址" size-hint="推荐 1920×800px (约2.4:1 横向)" context="homepage-slide" />
        </el-form-item>
        <el-form-item label="标题">
          <el-input v-model="slideForm.title" placeholder="主标题(可选)" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="slideForm.desc" placeholder="描述文案(可选)" />
        </el-form-item>
        <el-form-item label="关联项目">
          <el-select v-model="slideForm.project_slug" placeholder="(可选)" clearable :loading="slideProjectsLoading">
            <el-option v-for="p in allProjects" :key="p.slug" :label="p.name" :value="p.slug" />
          </el-select>
        </el-form-item>
        <el-form-item label="背景渐变色">
          <el-input v-model="slideForm.gradient" placeholder="linear-gradient(135deg, #1a3a5c, #2d5a8e)" />
        </el-form-item>
        <el-form-item label="跳转链接">
          <el-input v-model="slideForm.link" placeholder="点击跳转链接(可选)" />
        </el-form-item>
      </el-form>
      <template #footer>
        <AdminDrawerFooter
          confirm-text="确定"
          @cancel="slideDialogVisible = false"
          @confirm="saveSlide"
        />
      </template>
    </el-drawer>

    <!-- Advantage Edit Drawer -->
    <el-drawer
      v-if="canWrite"
      v-model="advDialogVisible"
      :title="advEditIndex >= 0 ? '编辑优势项' : '新增优势项'"
      size="500px"
      destroy-on-close
    >
      <el-form label-position="top">
        <el-form-item label="图标">
          <IconPicker v-model="advForm.icon" />
        </el-form-item>
        <el-form-item label="标题" required>
          <el-input v-model="advForm.title" placeholder="标题" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="advForm.description" type="textarea" :rows="3" placeholder="描述文案" />
        </el-form-item>
      </el-form>
      <template #footer>
        <AdminDrawerFooter
          confirm-text="确定"
          @cancel="advDialogVisible = false"
          @confirm="saveAdv"
        />
      </template>
    </el-drawer>

    <!-- Trust Edit Drawer -->
    <el-drawer
      v-if="canWrite"
      v-model="trustDialogVisible"
      :title="trustEditIndex >= 0 ? '编辑信任数据' : '新增信任数据'"
      size="500px"
      destroy-on-close
    >
      <el-form label-position="top">
        <el-form-item label="数值" required>
          <el-input v-model="trustForm.number" placeholder="如：3,000+" />
        </el-form-item>
        <el-form-item label="标签" required>
          <el-input v-model="trustForm.label" placeholder="如：服务家庭" />
        </el-form-item>
      </el-form>
      <template #footer>
        <AdminDrawerFooter
          confirm-text="确定"
          @cancel="trustDialogVisible = false"
          @confirm="saveTrustItem"
        />
      </template>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
definePageMeta({ layout: 'admin', middleware: ['auth'] });

const notify = useNotify();
const { loaded, hasPermission, loadPermissions } = usePermissions();
const canRead = computed(() => loaded.value && hasPermission('homepage:read'));
const loading = ref(false);
const loadFailed = ref(false);
// 读取期间或失败时不允许从弹窗或保存回调提交未初始化的区块。
const canWrite = computed(() => canRead.value && !loading.value && !loadFailed.value && hasPermission('homepage:write'));

import ImageInput from '~/components/admin/ImageInput.vue';
import IconPicker from '~/components/admin/IconPicker.vue';
import PaginatedMultiSelect from '~/components/admin/PaginatedMultiSelect.vue';
import { getIconByName, getIconSvg } from '~/composables/lucideIcons';
import { useNotify } from '~/composables/useNotify';
import type { PaginatedSelectRequest, PaginatedSelectResult } from '~/types/paginated-select';
import type { ImageVariants } from '~/utils/image';

interface HeroSlide {
  title: string;
  desc: string;
  project_slug: string;
  gradient: string;
  image: string;
  image_variants?: ImageVariants;
  link: string;
}

interface AdvantageItem {
  icon: string;
  icon_type: string;
  title: string;
  description: string;
}

interface ProjectShowcase {
  section_title: string;
  section_subtitle: string;
  featured_project_ids: number[];
  /** 与已选项目标识顺序一致的现有项目明细，仅用于回显。 */
  featured_projects?: Pick<ProjectOption, 'name'>[];
}

interface FeaturedCaseData {
  id: number;
  name: string;
}

interface CaseShowcase {
  section_title: string;
  section_subtitle: string;
  featured_case_ids: number[];
  featured_cases?: FeaturedCaseData[];
}

interface ProjectOption {
  id: number;
  slug: string;
  name: string;
}

const activeConfigTab = ref('slides');
const heroSlides = ref<HeroSlide[]>([]);
const advantageItems = ref<AdvantageItem[]>([]);
const advantageSection = ref<{ section_title: string; section_subtitle: string; image: string }>({
  section_title: '',
  section_subtitle: '',
  image: '',
});
const projectShowcase = ref<ProjectShowcase>({
  section_title: '',
  section_subtitle: '',
  featured_project_ids: [],
});
const allProjects = ref<ProjectOption[]>([]);
/** 轮播编辑中的项目选项加载状态。 */
const slideProjectsLoading = ref(false);
/** 当前待添加的项目标识，添加完成后清空选择器。 */
const projectToAdd = ref<number | null>(null);
/** 缓存配置明细和分页查询中的项目名称，供已选列表回显。 */
const projectLabels = ref(new Map<number, string>());

const caseShowcase = ref<CaseShowcase>({
  section_title: '',
  section_subtitle: '',
  featured_case_ids: [],
});

interface CaseOption {
  id: number;
  name: string;
}

interface FeaturedTestimonialData {
  id: number;
  nickname: string;
  /** 评价当前关联的项目名称，未关联项目时为空。 */
  project_name: string;
}

interface TestimonialShowcase {
  section_title: string;
  section_subtitle: string;
  featured_testimonial_ids: number[];
  featured_testimonials?: FeaturedTestimonialData[];
}

interface TestimonialOption {
  id: number;
  nickname: string;
  /** 用于区分同名客户针对不同项目的评价。 */
  project_name: string;
}

interface TrustItem {
  number: string;
  label: string;
}

const trustItems = ref<TrustItem[]>([]);
const trustDialogVisible = ref(false);
const trustForm = ref<TrustItem>({ number: '', label: '' });
const trustEditIndex = ref(-1);
const trustSaving = ref(false);

/** 当前待添加的案例标识，添加完成后清空选择器。 */
const caseToAdd = ref<number | null>(null);
/** 缓存配置明细和分页查询中的案例名称，供已选列表回显。 */
const caseLabels = ref(new Map<number, string>());
const caseSaving = ref(false);

const testimonialShowcase = ref<TestimonialShowcase>({
  section_title: '',
  section_subtitle: '',
  featured_testimonial_ids: [],
});
/** 当前待添加的评价标识，添加完成后清空选择器。 */
const testimonialToAdd = ref<number | null>(null);
/** 按需缓存已读取评价的标题，供跨页选择和已选列表回显。 */
const testimonialLabels = ref(new Map<number, string>());
const testimonialSaving = ref(false);

let loadRequest = 0;

const load = async () => {
  if (!canRead.value || loading.value) return;
  const request = ++loadRequest;
  loading.value = true;
  loadFailed.value = false;
  try {
    const api = useApi();
    const config = await api<{
      hero_slides: HeroSlide[];
      advantage_items: AdvantageItem[];
      advantage_section: { section_title: string; section_subtitle: string; image: string } | null;
      project_showcase: ProjectShowcase | null;
      case_showcase: CaseShowcase | null;
      testimonial_showcase: TestimonialShowcase | null;
      hero_trust: TrustItem[] | null;
    }>('/admin/home-config');

    if (request !== loadRequest || !canRead.value) return;
    if (config) {
      heroSlides.value = config.hero_slides || [];
      advantageItems.value = config.advantage_items || [];
      if (config.advantage_section) {
        // 只保留编辑字段，避免把旧图的展示变体保存回配置。
        const { section_title, section_subtitle, image } = config.advantage_section;
        advantageSection.value = { section_title, section_subtitle, image };
      }
      if (config.project_showcase) {
        projectShowcase.value = config.project_showcase;
        // 后台已按配置顺序返回项目明细，不依赖下拉选项所在分页。
        projectLabels.value = new Map((config.project_showcase.featured_projects ?? []).map((item, index) => [
          config.project_showcase!.featured_project_ids[index],
          item.name,
        ]));
      }
      if (config.case_showcase) {
        caseShowcase.value = config.case_showcase;
        caseLabels.value = new Map((config.case_showcase.featured_cases ?? []).map(item => [
          item.id,
          item.name,
        ]));
      }
      if (config.testimonial_showcase) {
        testimonialShowcase.value = config.testimonial_showcase;
        testimonialLabels.value = new Map((config.testimonial_showcase.featured_testimonials ?? []).map(item => [
          item.id,
          formatTestimonialLabel(item),
        ]));
      }
      trustItems.value = config.hero_trust || [];
    } else loadFailed.value = true;
  } catch (e) {
    if (request !== loadRequest) return;
    loadFailed.value = true;
    notify.error(e, '首页配置读取失败');
  } finally {
    if (request === loadRequest) loading.value = false;
  }
};

/** 读取后台配置或分页查询缓存的项目名称。 */
function getProjectTitle(id: number): string {
  return projectLabels.value.get(id)!;
}

// --- Hero Slides ---
const slideDialogVisible = ref(false);
const slideForm = ref<HeroSlide>(blankSlide());
const slideEditIndex = ref(-1);
const slideSaving = ref(false);

/** 打开轮播编辑时加载其原有项目选项，不占用展示区的初始加载请求。 */
async function loadSlideProjects(): Promise<void> {
  slideProjectsLoading.value = true;
  try {
    /** 轮播关联项目继续使用原有的选项查询。 */
    const data = await useApi()<{ items: ProjectOption[] }>('/admin/projects/options?page=1&per_page=500');
    allProjects.value = data.items;
  } catch (e) {
    notify.error(e, '加载轮播项目失败');
  } finally {
    slideProjectsLoading.value = false;
  }
}

function blankSlide(): HeroSlide {
  return { title: '', desc: '', project_slug: '', gradient: '', image: '', link: '' };
}

function openAddSlide() {
  slideEditIndex.value = -1;
  slideForm.value = blankSlide();
  slideDialogVisible.value = true;
}

function openEditSlide(index: number) {
  slideEditIndex.value = index;
  slideForm.value = { ...heroSlides.value[index] };
  slideDialogVisible.value = true;
}

function removeSlide(index: number) {
  heroSlides.value.splice(index, 1);
}

function moveSlide(index: number, direction: -1 | 1) {
  const target = index + direction;
  if (target < 0 || target >= heroSlides.value.length) return;
  const items = [...heroSlides.value];
  [items[index], items[target]] = [items[target], items[index]];
  heroSlides.value = items;
}

async function saveSlide() {
  if (!slideForm.value.image.trim()) {
    ElMessage.warning('请上传背景图');
    return;
  }
  if (slideEditIndex.value >= 0) {
    if (heroSlides.value[slideEditIndex.value]?.image !== slideForm.value.image) {
      delete slideForm.value.image_variants;
    }
    heroSlides.value[slideEditIndex.value] = { ...slideForm.value };
  } else {
    heroSlides.value.push({ ...slideForm.value });
  }
  slideDialogVisible.value = false;
  await saveSlides();
}

async function saveSlides() {
  if (!canWrite.value) return;
  slideSaving.value = true;
  try {
    const api = useApi();
    await api('/admin/home-config', {
      method: 'PUT',
      body: { hero_slides: heroSlides.value.map(({ image_variants, ...slide }) => slide) },
    });
    notify.success('轮播已保存');
  } catch (e) {
    notify.error(e, '保存失败');
  } finally {
    slideSaving.value = false;
  }
}

// --- Project Showcase ---
const showcaseSaving = ref(false);

/** 按页和名称查询项目选项，并缓存名称以支持跨页添加。 */
async function loadProjectOptions(request: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> {
  /** 后台返回的当前页项目及筛选后总数。 */
  const data = await useApi()<{ items: ProjectOption[]; total: number }>('/admin/projects/options', {
    query: {
      page: request.page,
      per_page: request.perPage,
      name: request.keyword,
    },
  });
  return {
    items: data.items.map(item => {
      projectLabels.value.set(item.id, item.name);
      return {
        value: item.id,
        label: item.name,
      };
    }),
    total: data.total,
  };
}

// --- Case Showcase ---
/** 按页和名称查询案例选项，并缓存名称以支持跨页添加。 */
async function loadCaseOptions(request: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> {
  /** 后台返回的当前页案例及筛选后总数。 */
  const data = await useApi()<{ items: CaseOption[]; total: number }>('/admin/cases/options', {
    query: {
      page: request.page,
      per_page: request.perPage,
      name: request.keyword,
    },
  });
  return {
    items: data.items.map(item => {
      caseLabels.value.set(item.id, item.name);
      return {
        value: item.id,
        label: item.name,
      };
    }),
    total: data.total,
  };
}

/** 读取后台配置或分页查询缓存的案例名称。 */
function getCaseTitle(id: number): string {
  return caseLabels.value.get(id)!;
}

function moveCaseFeatured(index: number, direction: -1 | 1) {
  const target = index + direction;
  if (target < 0 || target >= caseShowcase.value.featured_case_ids.length) return;
  const ids = [...caseShowcase.value.featured_case_ids];
  [ids[index], ids[target]] = [ids[target], ids[index]];
  caseShowcase.value.featured_case_ids = ids;
}

function removeCaseFeatured(index: number) {
  caseShowcase.value.featured_case_ids.splice(index, 1);
}

/** 添加下拉选择的案例，保持原有顺序及去重行为。 */
async function addCaseFeatured(id: number | null): Promise<void> {
  if (id === null) return;
  if (!caseShowcase.value.featured_case_ids.includes(id)) {
    caseShowcase.value.featured_case_ids.push(id);
  }
  // 等选择值同步后再清空，确保下一次仍可选择同一页的其他案例。
  await nextTick();
  caseToAdd.value = null;
}

async function saveCaseShowcase() {
  if (!canWrite.value) return;
  caseSaving.value = true;
  try {
    const api = useApi();
    await api('/admin/home-config', {
      method: 'PUT',
      body: {
        case_showcase: {
          section_title: caseShowcase.value.section_title,
          section_subtitle: caseShowcase.value.section_subtitle,
          featured_case_ids: caseShowcase.value.featured_case_ids,
        },
      },
    });
    notify.success('案例展示区已保存');
  } catch (e) {
    notify.error(e, '保存失败');
  } finally {
    caseSaving.value = false;
  }
}

/** 昵称后附上关联项目名称，未关联项目的评价保留昵称。 */
function formatTestimonialLabel(item: TestimonialOption): string {
  return item.project_name ? `${item.nickname} · ${item.project_name}` : item.nickname;
}

/** 按页和昵称查询评价选项，不预取其他分页。 */
async function loadTestimonialOptions(request: PaginatedSelectRequest): Promise<PaginatedSelectResult<number>> {
  /** 复用后台客户端解包后的当前页评价。 */
  const data = await useApi()<{ items: TestimonialOption[]; total: number }>('/admin/testimonials/options', {
    query: {
      page: request.page,
      per_page: request.perPage,
      nickname: request.keyword,
    },
  });
  return {
    items: data.items.map(item => {
      /** 下拉选项和已选列表使用同一份展示文本。 */
      const label = formatTestimonialLabel(item);
      testimonialLabels.value.set(item.id, label);
      return {
        value: item.id,
        label,
      };
    }),
    total: data.total,
  };
}

/** 读取后台返回或分页查询缓存的评价标题。 */
function getTestimonialTitle(id: number): string {
  return testimonialLabels.value.get(id)!;
}

function moveTestimonialFeatured(index: number, direction: -1 | 1) {
  const target = index + direction;
  if (target < 0 || target >= testimonialShowcase.value.featured_testimonial_ids.length) return;
  const ids = [...testimonialShowcase.value.featured_testimonial_ids];
  [ids[index], ids[target]] = [ids[target], ids[index]];
  testimonialShowcase.value.featured_testimonial_ids = ids;
}

function removeTestimonialFeatured(index: number) {
  testimonialShowcase.value.featured_testimonial_ids.splice(index, 1);
}

/** 添加下拉选择的评价，保持原有顺序及去重行为。 */
async function addTestimonialFeatured(id: number | null): Promise<void> {
  if (id === null) return;
  if (!testimonialShowcase.value.featured_testimonial_ids.includes(id)) {
    testimonialShowcase.value.featured_testimonial_ids.push(id);
  }
  // 等选择值同步到组件后再清空，避免同一轮更新丢失清空动作。
  await nextTick();
  testimonialToAdd.value = null;
}

async function saveTestimonialShowcase() {
  if (!canWrite.value) return;
  testimonialSaving.value = true;
  try {
    const api = useApi();
    await api('/admin/home-config', {
      method: 'PUT',
      body: {
        testimonial_showcase: {
          section_title: testimonialShowcase.value.section_title,
          section_subtitle: testimonialShowcase.value.section_subtitle,
          featured_testimonial_ids: testimonialShowcase.value.featured_testimonial_ids,
        },
      },
    });
    notify.success('评价展示区已保存');
  } catch (e) {
    notify.error(e, '保存失败');
  } finally {
    testimonialSaving.value = false;
  }
}

function moveFeatured(index: number, direction: -1 | 1) {
  const target = index + direction;
  if (target < 0 || target >= projectShowcase.value.featured_project_ids.length) return;
  const ids = [...projectShowcase.value.featured_project_ids];
  [ids[index], ids[target]] = [ids[target], ids[index]];
  projectShowcase.value.featured_project_ids = ids;
}

function removeFeatured(index: number) {
  projectShowcase.value.featured_project_ids.splice(index, 1);
}

/** 添加下拉选择的项目，保持原有顺序及去重行为。 */
async function addFeatured(id: number | null): Promise<void> {
  if (id === null) return;
  if (!projectShowcase.value.featured_project_ids.includes(id)) {
    projectShowcase.value.featured_project_ids.push(id);
  }
  // 等选择值同步后再清空，确保下一次仍可选择同一页的其他项目。
  await nextTick();
  projectToAdd.value = null;
}

async function saveShowcase() {
  if (!canWrite.value) return;
  showcaseSaving.value = true;
  try {
    const api = useApi();
    await api('/admin/home-config', {
      method: 'PUT',
      body: {
        project_showcase: {
          section_title: projectShowcase.value.section_title,
          section_subtitle: projectShowcase.value.section_subtitle,
          featured_project_ids: projectShowcase.value.featured_project_ids,
        },
      },
    });
    notify.success('项目展示区已保存');
  } catch (e) {
    notify.error(e, '保存失败');
  } finally {
    showcaseSaving.value = false;
  }
}

// --- Advantage Items ---
const advDialogVisible = ref(false);
const advForm = ref<AdvantageItem>({ icon: '', icon_type: 'lucide', title: '', description: '' });
const advEditIndex = ref(-1);
const advSaving = ref(false);

function openAddAdv() {
  advEditIndex.value = -1;
  advForm.value = { icon: '', icon_type: 'lucide', title: '', description: '' };
  advDialogVisible.value = true;
}

function openEditAdv(index: number) {
  advEditIndex.value = index;
  advForm.value = { ...advantageItems.value[index] };
  advDialogVisible.value = true;
}

function removeAdv(index: number) {
  advantageItems.value.splice(index, 1);
}

function moveAdv(index: number, direction: -1 | 1) {
  const target = index + direction;
  if (target < 0 || target >= advantageItems.value.length) return;
  const items = [...advantageItems.value];
  [items[index], items[target]] = [items[target], items[index]];
  advantageItems.value = items;
}

async function saveAdv() {
  if (!advForm.value.title.trim()) {
    ElMessage.warning('请填写标题');
    return;
  }
  if (advEditIndex.value >= 0) {
    advantageItems.value[advEditIndex.value] = { ...advForm.value };
  } else {
    advantageItems.value.push({ ...advForm.value });
  }
  advDialogVisible.value = false;
  await saveAdvantages();
}

async function saveAdvantages() {
  if (!canWrite.value) return;
  advSaving.value = true;
  try {
    const api = useApi();
    await api('/admin/home-config', {
      method: 'PUT',
      body: {
        advantage_items: advantageItems.value,
        advantage_section: advantageSection.value,
      },
    });
    notify.success('优势设置已保存');
  } catch (e) {
    notify.error(e, '保存失败');
  } finally {
    advSaving.value = false;
  }
}

// --- Trust Items ---
function openAddTrust() {
  trustEditIndex.value = -1;
  trustForm.value = { number: '', label: '' };
  trustDialogVisible.value = true;
}

function openEditTrust(index: number) {
  trustEditIndex.value = index;
  trustForm.value = { ...trustItems.value[index] };
  trustDialogVisible.value = true;
}

function removeTrust(index: number) {
  trustItems.value.splice(index, 1);
}

function moveTrust(index: number, direction: -1 | 1) {
  const target = index + direction;
  if (target < 0 || target >= trustItems.value.length) return;
  const items = [...trustItems.value];
  [items[index], items[target]] = [items[target], items[index]];
  trustItems.value = items;
}

async function saveTrustItem() {
  if (!trustForm.value.number.trim() || !trustForm.value.label.trim()) {
    ElMessage.warning('请填写数值和标签');
    return;
  }
  if (trustEditIndex.value >= 0) {
    trustItems.value[trustEditIndex.value] = { ...trustForm.value };
  } else {
    trustItems.value.push({ ...trustForm.value });
  }
  trustDialogVisible.value = false;
  await saveTrust();
}

async function saveTrust() {
  if (!canWrite.value) return;
  trustSaving.value = true;
  try {
    const api = useApi();
    await api('/admin/home-config', {
      method: 'PUT',
      body: { hero_trust: trustItems.value },
    });
    notify.success('信任数据已保存');
  } catch (e) {
    notify.error(e, '保存失败');
  } finally {
    trustSaving.value = false;
  }
}

watch(canRead, allowed => {
  if (allowed) return load();
  loadRequest++;
  loading.value = false;
  advantageSection.value = { section_title: '', section_subtitle: '', image: '' };
  projectShowcase.value = { section_title: '', section_subtitle: '', featured_project_ids: [] };
  caseShowcase.value = { section_title: '', section_subtitle: '', featured_case_ids: [] };
  testimonialShowcase.value = { section_title: '', section_subtitle: '', featured_testimonial_ids: [] };
}, { immediate: true });
watch(canWrite, allowed => {
  if (!allowed) slideDialogVisible.value = advDialogVisible.value = trustDialogVisible.value = false;
});
</script>

<style scoped>
/* Homepage tabs wrapper */
.homepage-tabs-loading {
  position: relative;
  border-radius: var(--radius-md);
}

.homepage-tabs {
  background: var(--color-bg-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  overflow: hidden;
}

.homepage-tabs :deep(.el-tabs__header) {
  width: 176px;
  margin-right: 0;
  padding-top: 18px;
  background: var(--color-bg-surface-muted);
  border-right: 1px solid var(--color-border);
}

.homepage-tabs :deep(.el-tabs__nav-wrap::after) {
  display: none;
}

.homepage-tabs :deep(.el-tabs__item) {
  justify-content: flex-start;
  height: 42px;
  padding: 0 16px;
  color: var(--color-text-secondary);
  font-weight: 500;
  text-align: left;
}

.homepage-tabs :deep(.el-tabs__item.is-active) {
  color: var(--color-primary);
  background: #f0fdfa;
}

.homepage-tabs :deep(.el-tabs__active-bar) {
  width: 3px;
  background-color: var(--color-primary);
}

.homepage-tabs :deep(.el-tabs__content) {
  padding: 18px;
  min-width: 0;
}

@media (max-width: 767px) {
  .homepage-tabs {
    border-radius: var(--radius-sm);
  }

  .homepage-tabs :deep(.el-tabs__header) {
    width: 128px;
    padding-top: 12px;
  }

  .homepage-tabs :deep(.el-tabs__item) {
    padding: 0 10px;
    font-size: 12px;
  }

  .homepage-tabs :deep(.el-tabs__content) {
    padding: 12px;
  }

  .showcase-form :deep(.el-form-item) {
    flex-direction: column;
    align-items: stretch;
  }

  .showcase-form :deep(.el-form-item__label) {
    justify-content: flex-start;
    width: auto !important;
    height: auto;
    padding: 0 0 6px;
    line-height: 1.5;
  }

  .showcase-form :deep(.el-form-item__content) {
    min-width: 0;
    margin-left: 0 !important;
  }

  .showcase-form .featured-area {
    width: 100%;
    min-width: 0;
  }

  .showcase-form .config-item {
    flex-wrap: wrap;
    gap: 8px;
  }

  .showcase-form .config-item-name {
    min-width: 0;
    flex-basis: 100%;
    overflow-wrap: anywhere;
  }

  .showcase-form .config-item-actions {
    margin-left: auto;
  }
}

.sort-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

:global(.showcase-option-popper .el-select-dropdown__item) {
  height: auto;
  min-height: 34px;
  padding-block: 8px;
  line-height: 1.5;
  white-space: normal;
  overflow-wrap: anywhere;
}

/* 保留完整分页栏所需的宽度，同时让窄屏弹层保持在视口内。 */
:global(.el-select-dropdown.showcase-option-popper) {
  min-width: min(300px, calc(100vw - 24px));
}

.sort-icon.up {
  transform: rotate(-90deg);
}

.sort-icon.down {
  transform: rotate(90deg);
}

/* Empty hint override for homepage */
.admin-empty-hint {
  color: var(--color-text-muted);
  font-size: 14px;
  padding: 16px 0;
  text-align: center;
}
</style>
