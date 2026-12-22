<template>
  <div class="homepage">
    <!-- Hero Carousel Section -->
    <section class="hero-section">
      <div class="hero-carousel" @touchstart="onHeroTouchStart" @touchend="onHeroTouchEnd">
        <div
          v-for="(slide, index) in heroSlides"
          :key="index"
          class="hero-slide"
          :class="{ active: currentSlide === index }"
        >
          <ResponsiveImage
            v-if="slide.image && (index === currentSlide || visitedSlides.has(index))"
            :src="slide.image"
            alt=""
            variant="lg"
            :variants="slide.image_variants"
            :loading="index === 0 ? 'eager' : 'lazy'"
            :fetchpriority="index === 0 ? 'high' : 'auto'"
            sizes="100vw"
            class="hero-slide-bg"
          />
          <div class="hero-slide-gradient"></div>
          <div class="hero-glow hero-glow--gold"></div>
          <div class="hero-glow hero-glow--blue"></div>
          <div class="hero-glow hero-glow--amber"></div>
          <div class="hero-glow hero-glow--deep-blue"></div>
        </div>

        <div class="hero-content container">
          <div class="hero-badge">
            <span>13 年 运 营 经 验 持 牌 移 民 机 构</span>
          </div>
          <!--
            H1 固定为品牌主词，不随轮播切换。
            历史实现把轮播标题拼进 H1，导致同一 URL 的 H1 文本在轮播切换时
            不断变化，搜索引擎抓到的页面主旨不稳定。
            文案本身来自后台「站点设置 → 首页首屏标题（H1）」，
            代码里不内置具体文案。
          -->
          <h1 class="hero-title">{{ heroTitle }}</h1>
          <div class="hero-copy">
            <template v-for="(slide, index) in heroSlides" :key="index">
              <p v-if="slide.subtitle" class="hero-subtitle" :aria-hidden="index !== currentSlide">{{ slide.subtitle }}</p>
              <p v-if="slide.title" class="hero-slide-caption" :aria-hidden="index !== currentSlide">{{ slide.title }}</p>
            </template>
          </div>
          <div class="hero-actions" :class="{ 'has-project-link': heroSlides.some(slide => slide.link) }">
            <NuxtLink v-if="activeHeroSlide?.link" :to="activeHeroSlide.link" class="btn-hero-primary">
              查看项目详情
            </NuxtLink>
            <NuxtLink to="/contact" class="btn-hero-secondary">
              免费咨询
            </NuxtLink>
          </div>
        </div>

        <template v-if="heroSlides.length > 1">
          <button class="carousel-arrow carousel-prev" @click="prevSlide" aria-label="Previous slide">
            <span v-html="getIconSvg('chevron-left', 20, 'rgba(255,255,255,0.8)')"></span>
          </button>
          <button class="carousel-arrow carousel-next" @click="nextSlide" aria-label="Next slide">
            <span v-html="getIconSvg('chevron-right', 20, 'rgba(255,255,255,0.8)')"></span>
          </button>

          <div class="carousel-dots">
            <button
              v-for="(slide, index) in heroSlides"
              :key="index"
              class="carousel-dot"
              :class="{ active: currentSlide === index }"
              @click="goToSlide(index)"
              :aria-label="'Go to slide ' + (index + 1)"
            ></button>
          </div>
        </template>
      </div>
    </section>

    <!-- Trust Bar Section -->
    <section v-if="trustItems.length > 0" ref="trustBarRef" class="trust-bar-section">
      <div class="trust-bar">
        <template v-for="(item, index) in trustItems" :key="index">
          <div class="trust-bar-item">
            <span class="trust-bar-number" :data-value="item.number">{{ animatedNumbers[index] ?? item.number }}</span>
            <span class="trust-bar-label">{{ item.label }}</span>
          </div>
          <div v-if="index < trustItems.length - 1" class="trust-bar-divider"></div>
        </template>
      </div>
    </section>

    <!-- Project Cards Section -->
    <section v-if="sectionTitle || sectionSubtitle || projectCards.length" class="section projects-section">
      <div class="container">
        <div class="section-header">
          <h2 v-if="sectionTitle">{{ sectionTitle }}</h2>
          <p v-if="sectionSubtitle">{{ sectionSubtitle }}</p>
        </div>

        <div v-if="pending.projects" class="page-skeleton-wrapper">
          <LazyPageSkeleton variant="cards" :count="3" />
        </div>
        <div v-else-if="error.projects" class="error-state">
          <div class="error-card">
            <span v-html="getIconSvg('alert-circle', 24, '#c0392b')"></span>
            <p>加载失败，请刷新重试</p>
          </div>
        </div>
        <div v-else-if="projectCards.length" class="project-cards">
          <ProjectCard
            v-for="(project, idx) in projectCards"
            :key="project.slug"
            :slug="project.slug"
            :title="project.title"
            :description="project.description"
            :image="project.image"
            :features="project.features"
            :link="project.link"
            :image-variant="idx"
            :image-variants="project.imageVariants"
          />
        </div>
        <div v-else class="empty-state">
          暂无精选项目
        </div>
        <div v-if="!pending.projects && projectCards.length > 0" class="section-more">
          <NuxtLink to="/projects" class="btn-outline">
            查看更多项目
            <span v-html="getIconSvg('chevron-right', 14, 'currentColor')"></span>
          </NuxtLink>
        </div>
      </div>
    </section>

    <!-- Cases Section -->
    <section class="section cases-section">
      <div class="container">
        <div class="section-header">
          <h2 v-if="caseTitle">{{ caseTitle }}</h2>
          <p v-if="caseSubtitle">{{ caseSubtitle }}</p>
        </div>

        <div v-if="pending.cases" class="page-skeleton-wrapper">
          <LazyPageSkeleton variant="cards" :count="3" />
        </div>
        <div v-else-if="error.cases" class="error-state">
          <div class="error-card">
            <span v-html="getIconSvg('alert-circle', 24, '#c0392b')"></span>
            <p>加载失败，请刷新重试</p>
          </div>
        </div>
        <div v-else class="cases-grid">
          <CaseCard
            v-for="item in featuredCases"
            :key="item.id"
            v-bind="toCaseCard(item)"
          />
        </div>

        <div v-if="!pending.cases && featuredCases.length > 0" class="section-more">
          <NuxtLink to="/cases" class="btn-outline">
            查看更多案例
            <span v-html="getIconSvg('chevron-right', 14, 'currentColor')"></span>
          </NuxtLink>
        </div>

        <div v-if="!pending.cases && featuredCases.length === 0" class="empty-state">
          暂无成功案例
        </div>
      </div>
    </section>

    <!-- Testimonials Section -->
    <section class="section testimonial-section">
      <div class="container">
        <div class="section-header">
          <h2 class="decorate-on" v-if="testimonialTitle">{{ testimonialTitle }}<i class="decorate"></i></h2>
          <p v-if="testimonialSubtitle">{{ testimonialSubtitle }}</p>
        </div>

        <LazyTestimonialCarousel v-if="featuredTestimonials.length > 0" :testimonials="featuredTestimonials" />
        <div v-else class="empty-state">暂无客户评价</div>
      </div>
    </section>

    <!-- Lawyer Team Section -->
    <section v-if="lawyers.length > 0" class="section lawyer-section">
      <div class="container">
        <div class="section-header">
          <h2>专业律师团队</h2>
          <p>美国移民局前副主任 <strong>Ricky Murray</strong> 领衔律师团</p>
        </div>
        <LawyerCarousel :lawyers="lawyers" />
      </div>
    </section>

    <!-- Advantages Section -->
    <section v-if="advantages.length || advantageSection?.image" class="section advantages-section">
      <div class="container">
        <div class="section-header">
          <h2 v-if="advantageTitle">{{ advantageTitle }}</h2>
          <p v-if="advantageSubtitle">{{ advantageSubtitle }}</p>
        </div>

        <div class="advantages-grid">
          <div v-for="(adv, index) in advantages" :key="index" class="advantage-card">
            <div class="advantage-icon">
              <span v-if="getIconByName(adv.icon)" v-html="getIconSvg(adv.icon, 22, '#C8963E')" class="advantage-svg"></span>
              <span v-else class="advantage-svg-fallback">
                <span v-html="getIconSvg('star', 22, '#C8963E')"></span>
              </span>
            </div>
            <h3 class="advantage-title">{{ adv.title }}</h3>
            <p class="advantage-desc">{{ adv.description }}</p>
          </div>
        </div>

        <div v-if="advantageSection?.image" class="advantage-banner">
          <ResponsiveImage :src="advantageSection.image" alt="" variant="lg" :variants="advantageSection.image_variants" sizes="100vw" loading="lazy" />
        </div>
      </div>
    </section>

    <!-- CTA Banner -->
    <section class="cta-section">
      <div class="cta-glow cta-glow--gold"></div>
      <div class="cta-glow cta-glow--blue"></div>
      <div class="container">
        <div class="cta-banner">
          <p class="cta-label">Start Your Journey</p>
          <h2 class="cta-title">开启您的移民之旅</h2>
          <p class="cta-desc">专业顾问一对一咨询，为您定制最佳移民方案。首次咨询不收取任何费用。</p>
          <NuxtLink to="/contact" class="btn-primary cta-button">免费咨询顾问</NuxtLink>
          <p v-if="siteConfig?.contact_phone" class="cta-phone">或拨打 {{ siteConfig.contact_phone }}</p>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { homeMetadata } from '~/utils/seo-display'

const { siteConfig } = useMygoSiteConfig();
// 搜索展示文字与工作台统一，首页 H1 仍按自身规则计算。
const metadata = computed(() => homeMetadata(siteConfig.value))

/**
 * 首页 SEO。
 *
 * title / description / H1 全部来自后台「站点设置」，
 * 代码里不内置中文文案 —— 运营改一次即可全站生效。
 */
useSeo({
  title: () => metadata.value.title,
  description: () => metadata.value.description,
  image: () => siteConfig.value?.og_image || '',
  imageAlt: () => siteConfig.value?.hero_title?.trim() || siteConfig.value?.seo_title?.trim() || '',
});

import { getIconByName, getIconSvg } from '~/composables/lucideIcons'
import type { ImageVariantInfo } from '~/utils/image'
import { toCaseCard, type CaseCardSource } from '~/utils/case-card'
import { toProjectCard, type ProjectCardSource } from '~/utils/project-card'


// Hero carousel
const currentSlide = ref(0);
const visitedSlides = reactive(new Set<number>([0])); // 首屏已在 DOM，标记已访问
let autoTimer: ReturnType<typeof setInterval> | null = null;
let heroTouchStartX = 0;

const onHeroTouchStart = (e: TouchEvent) => {
  heroTouchStartX = e.touches[0].clientX;
};

const onHeroTouchEnd = (e: TouchEvent) => {
  const diff = heroTouchStartX - e.changedTouches[0].clientX;
  if (Math.abs(diff) > 50) {
    if (diff > 0) {
      nextSlide();
    } else {
      prevSlide();
    }
  }
};

interface ApiHeroSlide {
  title?: string;
  desc?: string;
  image?: string;
  image_variants?: Record<string, ImageVariantInfo>;
  link?: string;
  gradient?: string;
  project_slug?: string;
}

interface HeroSlide {
  title: string;
  subtitle: string;
  image: string;
  image_variants?: Record<string, ImageVariantInfo>;
  link?: string;
  gradient?: string;
  project_slug?: string;
}

/**
 * 轮播默认数据。
 * 全部来自后台「首页配置 → 首屏轮播」；后台没配就是空数组，
 * 代码里不内置假轮播数据。
 */
const defaultSlides: HeroSlide[] = [];

/**
 * 首页首屏 H1 文案。
 *
 * 来自后台「站点设置 → 首页首屏标题（H1）」。
 * 后台未填写时回落到 SEO 标题的业务描述部分（剥离「{site_name} - 」前缀），
 * 再回落到站点名 —— 代码里不内置具体中文文案。
 */
const heroTitle = computed(() => {
  const configured = siteConfig.value?.hero_title?.trim();
  if (configured) return configured;

  const seoTitle = siteConfig.value?.seo_title?.trim();
  if (seoTitle) {
    // seo_title 是搜索结果标题，形如「{site_name} - 业务描述」，
    // 直接当 H1 用会又长又带品牌前缀，这里只取业务描述部分。
    const desc = seoTitle.replace(/^\{site_name\}\s*[-–—|｜]\s*/, '').trim();
    return desc || seoTitle;
  }

  return siteConfig.value?.site_name?.trim() || '';
});

const heroSlides = ref<HeroSlide[]>(defaultSlides);
const activeHeroSlide = computed(() => heroSlides.value[currentSlide.value] || defaultSlides[0] || null);

let trustObserver: IntersectionObserver | null = null;
let reducedMotion: MediaQueryList | undefined;

onMounted(() => {
  reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
  reducedMotion.addEventListener('change', resetAutoPlay);
  watch(() => heroSlides.value.length, resetAutoPlay, { immediate: true });
});

onUnmounted(() => {
  reducedMotion?.removeEventListener('change', resetAutoPlay);
  if (autoTimer) clearInterval(autoTimer);
  trustAnimationRun++;
  if (trustObserver) trustObserver.disconnect();
});

watch(currentSlide, (val) => {
  visitedSlides.add(val);
});

usePublicDataFreshness(['public:home', 'public:lawyers:list'])

// Fetch home config (now includes featured projects/cases/testimonials embedded)
const { data: homeConfig, pending: pendingHome, error: homeConfigError, refresh: refreshHome } = await useFetch('/api/v1/home-config', {
  key: 'public:home',
  onResponse: usePublicSnapshot('public:home'),
  onResponseError({ error: err }) {
    console.error('[首页] 获取首页配置失败:', err?.message ?? err)
  },
})

interface LawyerItem {
  id: number;
  photo_url: string;
  name: string;
  title: string;
  tags: string[];
}

const { data: lawyersData, refresh: refreshLawyers } = await useFetch<{ data?: LawyerItem[] }>('/api/v1/lawyers', {
  key: 'public:lawyers:list',
  onResponseError() {},
});

const lawyers = computed<LawyerItem[]>(() => {
  const raw = lawyersData.value as { data?: LawyerItem[] } | null;
  return raw?.data ?? [];
});

const pending = computed(() => ({
  projects: pendingHome.value,
  cases: pendingHome.value,
}));

const error = computed(() => ({
  projects: homeConfigError.value ? '加载失败，请刷新重试' : null as string | null,
  cases: homeConfigError.value ? '加载失败，请刷新重试' : null as string | null,
}));

// Override slides from API if available
function applyHomeConfigSlides(value: unknown) {
  const config = value as Record<string, unknown> | null;
  const data = config?.data as Record<string, unknown> | undefined;
  if (data && Array.isArray(data.hero_slides)) {
    heroSlides.value = (data.hero_slides as ApiHeroSlide[]).map((s) => ({
      title: s.title || '',
      subtitle: s.desc?.trim() || '',
      image: s.image || '',
      image_variants: s.image_variants,
      link: s.link || (s.project_slug ? `/projects/${s.project_slug}` : ''),
      gradient: s.gradient || '',
      project_slug: s.project_slug || '',
    }));
  } else {
    heroSlides.value = [];
  }
  if (currentSlide.value >= heroSlides.value.length) currentSlide.value = 0;
}
watch(homeConfig, applyHomeConfigSlides, { immediate: true })

const showcaseConfig = computed(() => {
  if (homeConfig.value) {
    const config = homeConfig.value as unknown as Record<string, unknown>;
    const data = config.data as Record<string, unknown> | undefined;
    if (data && data.project_showcase) {
      return data.project_showcase as {
        section_title?: string;
        section_subtitle?: string;
        featured_project_ids?: number[];
      };
    }
  }
  return null;
});

const caseShowcaseConfig = computed(() => {
  if (homeConfig.value) {
    const config = homeConfig.value as unknown as Record<string, unknown>;
    const data = config.data as Record<string, unknown> | undefined;
    if (data && data.case_showcase) {
      return data.case_showcase as {
        section_title?: string;
        section_subtitle?: string;
        featured_case_ids?: number[];
      };
    }
  }
  return null;
});

const caseTitle = computed(() => caseShowcaseConfig.value?.section_title || '');
const caseSubtitle = computed(() => caseShowcaseConfig.value?.section_subtitle || '');

const featuredCases = computed(() => {
  const config = homeConfig.value as unknown as Record<string, unknown> | null;
  const data = config?.data as Record<string, unknown> | undefined;
  const showcase = data?.case_showcase as { featured_cases?: CaseCardSource[] } | undefined;
  return showcase?.featured_cases ?? [];
});

const testimonialShowcaseConfig = computed(() => {
  if (homeConfig.value) {
    const config = homeConfig.value as unknown as Record<string, unknown>;
    const data = config.data as Record<string, unknown> | undefined;
    if (data && data.testimonial_showcase) {
      return data.testimonial_showcase as {
        section_title?: string;
        section_subtitle?: string;
        featured_testimonial_ids?: number[];
      };
    }
  }
  return null;
});

const testimonialTitle = computed(() => testimonialShowcaseConfig.value?.section_title || '');
const testimonialSubtitle = computed(() => testimonialShowcaseConfig.value?.section_subtitle || '');

interface FeaturedTestimonialData {
  id: number;
  nickname: string;
  avatar_url: string;
  rating: number;
  content: string;
  /** 评价关联的项目名称。 */
  project_name: string;
}

const featuredTestimonials = computed<FeaturedTestimonialData[]>(() => {
  const config = homeConfig.value as unknown as Record<string, unknown> | null;
  const data = config?.data as Record<string, unknown> | undefined;
  const showcase = data?.testimonial_showcase as { featured_testimonials?: FeaturedTestimonialData[] } | undefined;
  return showcase?.featured_testimonials ?? [];
});

const advantageSection = computed(() => {
  if (homeConfig.value) {
    const config = homeConfig.value as unknown as Record<string, unknown>;
    const data = config.data as Record<string, unknown> | undefined;
    if (data && data.advantage_section) {
      return data.advantage_section as { section_title?: string; section_subtitle?: string; image?: string; image_variants?: Record<string, ImageVariantInfo> };
    }
  }
  return null;
});

const trustItems = computed(() => {
  if (homeConfig.value) {
    const config = homeConfig.value as unknown as Record<string, unknown>;
    const data = config.data as Record<string, unknown> | undefined;
    if (data && Array.isArray(data.hero_trust)) {
      return data.hero_trust as Array<{ number: string; label: string }>;
    }
  }
  return [];
});

const trustBarRef = ref<HTMLElement | null>(null);
const animatedNumbers = ref<string[]>([]);
let trustAnimating = false;
let trustAnimationRun = 0;

const trustItemsSignature = computed(() => JSON.stringify(
  trustItems.value.map((item) => [item.number, item.label]),
));

function parseTrustNumber(raw: string): number {
  const match = raw.replace(/,/g, '').match(/([\d.]+)/);
  return match ? parseInt(match[1], 10) : 0;
}

function startTrustCountUp(items: Array<{ number: string }>) {
  if (trustAnimating || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  trustAnimating = true;
  const runId = ++trustAnimationRun;

  const targets = items.map((item) => parseTrustNumber(item.number));
  const suffixes = items.map((item) => {
    const num = parseTrustNumber(item.number);
    const raw = item.number.replace(/,/g, '');
    return raw.replace(String(num), '').replace(/^\d+/, '');
  });

  const duration = 800;
  const start = performance.now();

  function step(timestamp: number) {
    if (runId !== trustAnimationRun) return;
    const elapsed = timestamp - start;
    const progress = Math.min(elapsed / duration, 1);
    const eased = progress === 1 ? 1 : 1 - Math.pow(2, -10 * progress);

    animatedNumbers.value = targets.map((t, i) => {
      const val = Math.floor(eased * t);
      return (items[i].number.includes(',') ? val.toLocaleString('en-US') : String(val)) + suffixes[i];
    });

    if (progress < 1) {
      requestAnimationFrame(step);
    }
  }

  requestAnimationFrame(step);
}

watch(trustItemsSignature, () => {
  trustAnimationRun++;
  animatedNumbers.value = [];
  trustAnimating = false;
  trustObserver?.disconnect();
}, { flush: 'sync' });

// 各 section 的标题/副标题全部来自后台「首页配置」，
// 后台没配就是空字符串，代码里不内置业务文案。
const advantageTitle = computed(() => advantageSection.value?.section_title || '');
const advantageSubtitle = computed(() => advantageSection.value?.section_subtitle || '');

const sectionTitle = computed(() => showcaseConfig.value?.section_title || '');
const sectionSubtitle = computed(() => showcaseConfig.value?.section_subtitle || '');

const projectCards = computed(() => {
  const config = homeConfig.value as unknown as Record<string, unknown> | null;
  const data = config?.data as Record<string, unknown> | undefined;
  const showcase = data?.project_showcase as { featured_projects?: ProjectCardSource[] } | undefined;
  return (showcase?.featured_projects ?? []).map(toProjectCard);
});

const advantages = computed(() => {
  if (homeConfig.value) {
    const config = homeConfig.value as unknown as Record<string, unknown>;
    const data = config.data as Record<string, unknown> | undefined;
    if (data && Array.isArray(data.advantage_items)) {
      return (data.advantage_items as Array<Record<string, string>>).map((a) => ({
        icon: a.icon || '',
        iconType: a.icon_type || '',
        title: a.title || '',
        description: a.description || '',
      }));
    }
  }

  // 优势项完全来自后台「首页配置 → 服务优势」。
  // 后台没配就是空列表，代码里不内置假优势数据。
  return [];
});

// Carousel logic
const nextSlide = () => {
  if (!heroSlides.value.length) return;
  currentSlide.value = (currentSlide.value + 1) % heroSlides.value.length;
  resetAutoPlay();
};

const prevSlide = () => {
  if (!heroSlides.value.length) return;
  currentSlide.value =
    (currentSlide.value - 1 + heroSlides.value.length) % heroSlides.value.length;
  resetAutoPlay();
};

const goToSlide = (index: number) => {
  currentSlide.value = index;
  resetAutoPlay();
};

const resetAutoPlay = () => {
  if (autoTimer) clearInterval(autoTimer);
  if (heroSlides.value.length < 2 || reducedMotion?.matches) return;
  autoTimer = setInterval(() => {
    if (heroSlides.value.length) currentSlide.value = (currentSlide.value + 1) % heroSlides.value.length;
  }, 5000);
};

// Trust bar count-up observer
watch([trustBarRef, trustItems], ([el, items]) => {
  if (el && items.length > 0 && !trustAnimating) {
    trustObserver?.disconnect();
    trustObserver = new IntersectionObserver(
      (entries) => {
        if (entries[0]?.isIntersecting) {
          startTrustCountUp(items);
          trustObserver?.disconnect();
        }
      },
      { threshold: 0.3 }
    );
    trustObserver.observe(el as HTMLElement);
  }
});
</script>

<style scoped>
/* Hero Section */
.hero-section {
  /* hero starts below fixed header via .main-content margin-top */
}

.hero-carousel {
  position: relative;
  height: 560px;
  overflow: hidden;
  background: linear-gradient(135deg, #080E1A 0%, #0F1E3D 35%, #15294D 65%, #1A3A5C 100%);
}

.hero-slide {
  position: absolute;
  inset: 0;
  opacity: 0;
  transition: opacity 0.6s ease-in-out;
}

.hero-slide-bg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center;
}

.hero-slide.active {
  opacity: 1;
}

.hero-slide-gradient {
  position: absolute;
  inset: 0;
  background: linear-gradient(135deg, rgba(8, 14, 26, 0.7) 0%, rgba(21, 41, 77, 0.4) 50%, rgba(26, 58, 92, 0.6) 100%);
}

.hero-glow {
  position: absolute;
  border-radius: 50%;
  pointer-events: none;
  filter: blur(60px);
  will-change: transform, opacity, border-radius;
}

.hero-glow--gold {
  top: -120px;
  right: -80px;
  width: 520px;
  height: 520px;
  background: radial-gradient(circle, rgba(200, 150, 62, 0.15) 0%, rgba(200, 150, 62, 0.04) 30%, transparent 65%);
  animation: blobFloat1 12s ease-in-out infinite alternate,
             blobPulse 8s ease-in-out infinite,
             blobMorph 14s ease-in-out infinite;
  animation-delay: 0s, 0s, 0s;
}

.hero-glow--blue {
  bottom: -100px;
  left: -60px;
  width: 380px;
  height: 380px;
  background: radial-gradient(circle, rgba(30, 80, 160, 0.5) 0%, rgba(30, 58, 110, 0.15) 40%, transparent 70%);
  animation: blobFloat2 14s ease-in-out infinite alternate,
             blobPulse 10s ease-in-out infinite 2s,
             blobMorph 16s ease-in-out infinite 3s;
}

.hero-glow--amber {
  top: 50%;
  right: -40px;
  width: 300px;
  height: 300px;
  background: radial-gradient(circle, rgba(220, 170, 70, 0.18) 0%, rgba(200, 140, 50, 0.05) 30%, transparent 65%);
  animation: blobFloat3 16s ease-in-out infinite alternate,
             blobPulse 9s ease-in-out infinite 4s,
             blobMorph 18s ease-in-out infinite 1s;
}

.hero-glow--deep-blue {
  top: -40px;
  left: 20%;
  width: 240px;
  height: 240px;
  background: radial-gradient(circle, rgba(20, 40, 80, 0.6) 0%, rgba(15, 30, 60, 0.2) 35%, transparent 65%);
  animation: blobFloat4 15s ease-in-out infinite alternate,
             blobPulse 11s ease-in-out infinite 1s,
             blobMorph 13s ease-in-out infinite 5s;
}

/* ── Ambient Light Blob Keyframes ── */

@keyframes blobFloat1 {
  0%   { transform: translate(0, 0) rotate(0deg); }
  33%  { transform: translate(30px, -20px) rotate(120deg); }
  66%  { transform: translate(-15px, 25px) rotate(240deg); }
  100% { transform: translate(20px, -10px) rotate(360deg); }
}

@keyframes blobFloat2 {
  0%   { transform: translate(0, 0) rotate(0deg); }
  33%  { transform: translate(-25px, -15px) rotate(120deg); }
  66%  { transform: translate(20px, 20px) rotate(240deg); }
  100% { transform: translate(-10px, -25px) rotate(360deg); }
}

@keyframes blobFloat3 {
  0%   { transform: translate(0, 0) rotate(0deg); }
  33%  { transform: translate(-20px, 25px) rotate(140deg); }
  66%  { transform: translate(25px, -15px) rotate(260deg); }
  100% { transform: translate(-15px, 10px) rotate(380deg); }
}

@keyframes blobFloat4 {
  0%   { transform: translate(0, 0) rotate(0deg); }
  33%  { transform: translate(15px, -30px) rotate(100deg); }
  66%  { transform: translate(-25px, -10px) rotate(220deg); }
  100% { transform: translate(10px, 20px) rotate(340deg); }
}

@keyframes blobPulse {
  0%, 100% { opacity: 0.5; }
  50%      { opacity: 0.9; }
}

@keyframes blobMorph {
  0%   { border-radius: 50% 50% 50% 50%; }
  25%  { border-radius: 45% 55% 48% 52%; }
  50%  { border-radius: 55% 45% 52% 48%; }
  75%  { border-radius: 48% 52% 55% 45%; }
  100% { border-radius: 50% 50% 50% 50%; }
}

.hero-content {
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  height: 100%;
  color: var(--bg-white);
}

.hero-badge {
  margin-bottom: 20px;
}

.hero-badge span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 14px;
  background: rgba(200, 150, 62, 0.08);
  border: 1px solid rgba(200, 150, 62, 0.15);
  border-radius: 20px;
  color: var(--accent);
  font-size: 12px;
  letter-spacing: 2px;
}

.hero-title {
  font-family: var(--font-serif);
  font-size: 44px;
  font-weight: 700;
  line-height: 1.2;
  margin-bottom: 16px;
  max-width: 520px;
}

/* 同行叠放文案，按最长的一条占位，切换时不推动下方按钮和内容。 */
.hero-copy {
  display: grid;
  overflow-wrap: anywhere;
}

.hero-copy [aria-hidden="true"] {
  visibility: hidden;
}

.hero-subtitle {
  grid-area: 1 / 1;
  font-size: 16px;
  opacity: 0.65;
  line-height: 1.7;
  margin-bottom: 32px;
  max-width: 420px;
}

/* 轮播项目名：原 H1 的动态部分降级为普通段落，保持 H1 文本稳定 */
.hero-slide-caption {
  grid-area: 2 / 1;
  font-size: 15px;
  opacity: 0.55;
  line-height: 1.6;
  margin-bottom: 20px;
  max-width: 420px;
}

.hero-actions {
  display: flex;
  gap: 12px;
  margin-bottom: 40px;
}

.btn-hero-primary {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  position: relative;
  padding: 13px 32px;
  background: linear-gradient(135deg, var(--accent), var(--accent-dark));
  color: var(--bg-white);
  border: none;
  border-radius: var(--radius-md);
  font-size: 15px;
  font-weight: 600;
  cursor: pointer;
  box-shadow: var(--shadow-gold);
  transition: all 0.2s ease;
  overflow: hidden;
}

.btn-hero-primary::after {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  width: 60%;
  height: 100%;
  background: linear-gradient(90deg, transparent, rgba(255, 255, 255, 0.15), transparent);
  transform: translateX(-170%) skewX(-25deg);
  animation: shimmer 3s ease-in-out infinite 1s;
}

.btn-hero-primary:hover {
  box-shadow: 0 6px 24px rgba(200, 150, 62, 0.4);
  transform: translateY(-1px);
}

.btn-hero-primary:hover::after {
  animation-duration: 1.5s;
}

@keyframes shimmer {
  to { transform: translateX(250%) skewX(-25deg); }
}

.btn-hero-secondary {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 13px 28px;
  background: rgba(255, 255, 255, 0.06);
  color: var(--bg-white);
  border: 1px solid rgba(255, 255, 255, 0.2);
  border-radius: var(--radius-md);
  font-size: 15px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.2s ease;
}

.btn-hero-secondary:hover {
  background: rgba(255, 255, 255, 0.12);
  border-color: rgba(255, 255, 255, 0.35);
}

/* Trust Bar Section */
.trust-bar-section {
  background: rgba(15, 27, 45, 0.82);
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border-top: 1px solid rgba(255, 255, 255, 0.06);
  border-bottom: 1px solid rgba(255, 255, 255, 0.06);
}

.trust-bar {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: 64px;
  padding: 36px 40px;
  max-width: 960px;
  margin: 0 auto;
}

.trust-bar-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}

.trust-bar-number {
  text-align: center;
  font-family: var(--font-serif);
  font-size: 36px;
  font-weight: 700;
  color: var(--color-accent);
  letter-spacing: -0.5px;
  font-variant-numeric: tabular-nums;
}

/* 按最终数字占位，计数过程中不挤动相邻指标。 */
.trust-bar-number::before {
  content: attr(data-value);
  display: block;
  height: 0;
  visibility: hidden;
}

.trust-bar-label {
  font-size: 13px;
  color: rgba(255, 255, 255, 0.5);
  letter-spacing: 1px;
}

.trust-bar-divider {
  width: 1px;
  height: 40px;
  background: linear-gradient(180deg, transparent, rgba(200, 150, 62, 0.3), transparent);
}

@media (max-width: 767px) {
  .trust-bar {
    flex-direction: row;
    gap: 8px;
    padding: 20px 12px;
    flex-wrap: wrap;
    justify-content: space-around;
  }

  .trust-bar-item {
    flex: 0 0 auto;
    min-width: 0;
  }

  .trust-bar-number {
    font-size: 28px;
  }

  .trust-bar-label {
    font-size: 11px;
    letter-spacing: 0.5px;
  }

  .trust-bar-divider {
    width: 1px;
    height: 36px;
  }
}

.carousel-arrow {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  width: 40px;
  height: 40px;
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(255, 255, 255, 0.12);
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  backdrop-filter: blur(4px);
  transition: all 0.2s ease;
  z-index: 2;
  padding: 0;
}

.carousel-arrow:hover {
  background: rgba(255, 255, 255, 0.15);
  border-color: rgba(255, 255, 255, 0.25);
}

.carousel-prev {
  left: 24px;
}

.carousel-next {
  right: 24px;
}

.carousel-dots {
  position: absolute;
  bottom: 28px;
  left: 50%;
  transform: translateX(-50%);
  display: flex;
  gap: 20px;
  z-index: 2;
}

.carousel-dot {
  width: 24px;
  height: 2px;
  border-radius: 1px;
  border: none;
  background: rgba(255, 255, 255, 0.2);
  cursor: pointer;
  padding: 0;
  transition: all 0.25s ease-out;
  position: relative;
}

.carousel-dot::after {
  content: '';
  position: absolute;
  top: -20px;
  left: -10px;
  right: -10px;
  bottom: -20px;
}

.carousel-dot.active {
  background: var(--accent);
  width: 32px;
}

@media (max-width: 1023px) {
  .hero-carousel {
    height: 480px;
  }

  .hero-title {
    font-size: 36px;
    max-width: 440px;
  }
}

@media (max-width: 767px) {
  .hero-carousel {
    height: auto;
    min-height: 400px;
  }

  .hero-content {
    height: auto;
    padding-top: 24px;
    /* 预留轮播指示器的点击区，长标题换行时也不遮挡咨询按钮。 */
    padding-bottom: 56px;
  }

  .hero-badge {
    margin-bottom: 14px;
  }

  .hero-badge span {
    font-size: 11px;
    padding: 4px 10px;
    letter-spacing: 1px;
  }

  .hero-title {
    font-size: 28px;
    max-width: 100%;
  }

  .hero-title,
  .hero-subtitle {
    text-wrap: balance;
  }

  .hero-subtitle {
    font-size: 15px;
    max-width: 100%;
    margin-bottom: 16px;
  }

  .hero-actions {
    flex-direction: column;
    margin-bottom: 0;
  }

  .hero-actions.has-project-link {
    min-height: 114px;
    justify-content: flex-end;
  }

  .btn-hero-primary,
  .btn-hero-secondary {
    width: 100%;
    justify-content: center;
  }

  .carousel-arrow {
    display: none;
  }

  .carousel-dot {
    width: 16px;
  }

  .carousel-dot.active {
    width: 24px;
  }
}

/* Sections */
.section {
  padding: var(--section-gap) 0;
}

.section-header {
  text-align: center;
  margin-bottom: 48px;
}

.section-header h2 {
  font-family: var(--font-serif);
  font-size: 32px;
  font-weight: 700;
  color: var(--text-primary);
  margin-bottom: 10px;
}

.section-header p {
  font-size: 16px;
  color: var(--text-light);
  margin-bottom: 0;
}

.section-header::after {
  content: '';
  display: block;
  width: 48px;
  height: 2px;
  margin: 16px auto 0;
  background: linear-gradient(90deg, transparent, var(--accent), transparent);
}

.section-more {
  text-align: center;
  margin-top: 32px;
}

/* Project Cards */
.project-cards {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 24px;
}

@media (max-width: 1023px) {
  .project-cards {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 767px) {
  .project-cards {
    grid-template-columns: 1fr;
  }
}

/* Advantages */
.advantages-section {
  background-color: var(--bg-light);
}

.advantages-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 20px;
}

.advantage-card {
  text-align: center;
  padding: 28px 20px;
  background-color: var(--bg-white);
  border-radius: var(--radius-lg);
  border: 1px solid var(--border-color);
  box-shadow: var(--shadow-sm);
  position: relative;
  overflow: hidden;
  transition: box-shadow 0.3s ease, border-color 0.3s ease;
}

.advantage-card::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 2px;
  background: linear-gradient(90deg, transparent, var(--accent), transparent);
}

.advantage-card:hover {
  box-shadow: var(--shadow-md);
  border-color: rgba(200, 150, 62, 0.15);
}

.advantage-icon {
  width: 52px;
  height: 52px;
  margin: 0 auto 14px;
  background: linear-gradient(135deg, rgba(21, 41, 77, 0.06), rgba(21, 41, 77, 0.02));
  border-radius: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.advantage-svg {
  display: flex;
  align-items: center;
  justify-content: center;
}

.advantage-svg-fallback {
  display: flex;
  align-items: center;
  justify-content: center;
}

.advantage-title {
  font-size: 16px;
  font-weight: 700;
  color: var(--text-primary);
  margin-bottom: 8px;
}

.advantage-desc {
  font-size: 13px;
  color: var(--text-secondary);
  line-height: 1.6;
}

.advantage-banner {
  margin-top: 32px;
  border-radius: var(--radius-lg);
  overflow: hidden;
}

.advantage-banner img {
  width: 100%;
  max-height: 500px;
  object-fit: cover;
  display: block;
  border-radius: var(--radius-lg);
}

@media (max-width: 1023px) {
  .advantages-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 767px) {
  .advantages-grid {
    grid-template-columns: 1fr;
  }
}

/* Cases Section */
.cases-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 32px;
}

.empty-state {
  text-align: center;
  padding: 60px 20px;
  color: var(--text-light);
  font-size: 15px;
}

/* Testimonial Section */
/* Testimonial Carousel */
.testimonial-section {
  background: var(--bg-white);
}

.section-header .decorate-on {
  position: relative;
  display: inline-block;
}

.section-header .decorate {
  display: block;
  width: 48px;
  height: 3px;
  background: var(--primary);
  margin: 10px auto 0;
  border-radius: 2px;
}

/* CTA Section */
.cta-section {
  padding: 72px 0;
  position: relative;
  overflow: hidden;
  background: linear-gradient(135deg, #0F1E3D 0%, #15294D 40%, #1A3A5C 100%);
}

.cta-glow {
  position: absolute;
  border-radius: 50%;
  pointer-events: none;
}

.cta-glow--gold {
  top: 0;
  left: 30%;
  width: 500px;
  height: 500px;
  background: radial-gradient(ellipse, rgba(200, 150, 62, 0.06) 0%, transparent 60%);
  transform: translateY(-50%);
}

.cta-glow--blue {
  bottom: 0;
  right: 20%;
  width: 400px;
  height: 400px;
  background: radial-gradient(ellipse, rgba(30, 58, 110, 0.5) 0%, transparent 50%);
  transform: translateY(50%);
}

.cta-banner {
  text-align: center;
  color: var(--bg-white);
  position: relative;
  z-index: 1;
}

.cta-label {
  font-size: 13px;
  color: var(--accent);
  letter-spacing: 3px;
  text-transform: uppercase;
  margin-bottom: 12px;
}

.cta-title {
  font-family: var(--font-serif);
  font-size: 34px;
  font-weight: 700;
  margin-bottom: 12px;
}

.cta-desc {
  font-size: 15px;
  opacity: 0.65;
  margin-bottom: 32px;
  max-width: 420px;
  margin-left: auto;
  margin-right: auto;
}

.cta-button {
  font-size: 16px;
  padding: 14px 36px;
  background: linear-gradient(135deg, var(--accent), var(--accent-dark));
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-gold);
  transition: all 0.2s ease;
}

.cta-button:hover {
  box-shadow: 0 6px 24px rgba(200, 150, 62, 0.4);
  transform: translateY(-1px);
}

.cta-phone {
  font-size: 13px;
  opacity: 0.45;
  margin-top: 14px;
}

.loading-state {
  text-align: center;
  padding: 40px;
}

.error-state {
  text-align: center;
  padding: 40px;
}

.error-card {
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 28px 40px;
  background: var(--bg-white);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  color: var(--text-light);
  font-size: 15px;
}

.error-card span {
  display: flex;
}

/* Responsive */
@media (max-width: 1023px) {
  .section {
    padding: var(--section-gap-mobile) 0;
  }

  .section-header {
    margin-bottom: 32px;
  }

  .section-header h2 {
    font-size: 28px;
  }

  .project-cards {
    grid-template-columns: repeat(2, 1fr);
  }

  .cases-grid {
    grid-template-columns: repeat(2, 1fr);
  }



  .advantages-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 767px) {
  .section {
    padding: var(--section-gap-mobile) 0;
  }

  .section-header h2 {
    font-size: 24px;
  }

  .hero-glow--gold {
    animation: blobPulse 12s ease-in-out infinite;
  }

  .hero-glow--blue {
    animation: blobPulse 14s ease-in-out infinite 2s;
  }

  .hero-glow--amber {
    animation: blobPulse 10s ease-in-out infinite 4s;
  }

  .hero-glow--deep-blue {
    animation: blobPulse 16s ease-in-out infinite 1s;
  }

  .project-cards,
  .cases-grid,
  .advantages-grid {
    grid-template-columns: 1fr;
  }


}

</style>
