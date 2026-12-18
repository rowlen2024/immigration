<template>
  <header class="site-header" :class="{ 'is-scrolled': isScrolled }">
    <div class="header-gold-line"></div>
    <div class="header-container">
      <NuxtLink to="/" class="header-logo">
        <img v-if="siteConfig?.site_logo" :src="siteConfig.site_logo" :alt="siteConfig.site_name || '返回首页'" class="logo-img site-logo-image" />
        <template v-else>
          <span class="logo-shield">
            <span class="logo-shield-inner">M</span>
          </span>
          <span class="logo-text">{{ siteConfig?.site_name || '' }}</span>
        </template>
      </NuxtLink>

      <div class="nav-backdrop" :class="{ 'nav-open': mobileMenuOpen }" aria-hidden="true" @click="closeMobileMenu()" />
      <nav
        id="site-navigation"
        ref="navigation"
        class="header-nav"
        aria-label="主导航"
        tabindex="-1"
        :class="{ 'nav-open': mobileMenuOpen }"
        :inert="isDesktopViewport === false && !mobileMenuOpen"
        @touchstart="onNavTouchStart"
        @touchend="onNavTouchEnd"
        @click.self="closeMobileMenu()"
        @keydown.esc="closeMobileMenu()"
      >
        <ul class="nav-list">
          <li
            v-for="(item, index) in groupedNavItems"
            :key="item.id"
            class="nav-item"
            :class="{
              'has-children': item.children?.length,
              'is-active': isNavActive(item),
            }"
            @pointerenter="onNavPointerEnter(item, $event)"
            @pointerleave="onNavPointerLeave(item.id, $event)"
            @focusout="onNavFocusOut(item.id, $event)"
            @keydown.esc.stop="onNavEscape(item.id, $event)"
          >
            <span v-if="index > 0" class="nav-separator" aria-hidden="true">·</span>

            <NuxtLink v-if="item.link" :to="item.link" class="nav-link" @click="mobileMenuOpen = false">
              {{ item.label }}
            </NuxtLink>
            <button
              v-else-if="item.children?.length"
              type="button"
              class="nav-link nav-label-toggle"
              :aria-expanded="navExpanded(item.id)"
              @click="toggleNavExpand(item.id)"
            >
              {{ item.label }}
              <svg class="chevron-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"/></svg>
            </button>
            <span v-else class="nav-link">{{ item.label }}</span>

            <span v-if="isNavActive(item)" class="nav-active-line"></span>

            <button
              v-if="item.link && item.children?.length"
              type="button"
              class="mobile-expand-toggle nav-expand-toggle"
              :aria-expanded="navExpanded(item.id)"
              :aria-label="`${navExpanded(item.id) ? '收起' : '展开'}${item.label}`"
              @click.stop="toggleNavExpand(item.id)"
            >
              <span :class="{ rotated: navExpanded(item.id) }">
                <svg class="chevron-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>
              </span>
            </button>

            <!-- Mega Panel (desktop) -->
            <Transition name="mega">
              <div
                v-if="item.children?.length"
                v-show="activeMega === item.id"
                class="mega-panel"
                :inert="activeMega !== item.id"
                @mouseenter="openMega(item.id)"
              >
                <div class="mega-arrow"></div>
                <div class="mega-inner">
                  <div class="mega-glow-orb"></div>
                  <div class="mega-list">
                    <div
                      v-for="child in item.children"
                      :key="child.id"
                      class="mega-card"
                      :class="{ 'has-subs': child.children?.length }"
                    >
                      <NuxtLink v-if="child.link" :to="child.link" class="mega-card-title is-link">
                        <span class="mega-card-title-bar"></span>
                        {{ child.label }}
                      </NuxtLink>
                      <span v-else class="mega-card-title">
                        <span class="mega-card-title-bar"></span>
                        {{ child.label }}
                      </span>

                      <ul v-if="child.children?.length" class="mega-subitems">
                        <li v-for="sub in child.children" :key="sub.id">
                          <NuxtLink v-if="sub.link" :to="sub.link" class="mega-subitem is-link">
                            <span class="mega-subitem-dot"></span>{{ sub.label }}
                          </NuxtLink>
                          <span v-else class="mega-subitem">
                            <span class="mega-subitem-dot"></span>{{ sub.label }}
                          </span>
                        </li>
                      </ul>
                    </div>
                  </div>
                  <div class="mega-bottom-line"></div>
                </div>
              </div>
            </Transition>

            <!-- Mobile: expanded children -->
            <div
              v-if="item.children?.length"
              class="mobile-submenu public-disclosure"
              :class="{ 'is-expanded': mobileExpanded.has(item.id) }"
              :inert="!mobileExpanded.has(item.id)"
            >
              <div class="public-disclosure__body">
                <ul class="mobile-submenu-items">
                  <li
                    v-for="child in item.children"
                    :key="child.id"
                    class="mobile-subitem"
                    :class="{ 'has-subs': child.children?.length }"
                  >
                    <div class="mobile-subitem-row">
                      <NuxtLink
                        v-if="child.link"
                        :to="child.link"
                        class="mobile-subitem-label is-link"
                        @click="mobileMenuOpen = false"
                      >
                        {{ child.label }}
                      </NuxtLink>
                      <span v-else class="mobile-subitem-label">{{ child.label }}</span>

                      <button
                        v-if="child.children?.length && !child.regionGroup"
                        type="button"
                        class="mobile-expand-toggle sub"
                        @click.stop="toggleMobileExpand(child.id)"
                        :aria-expanded="mobileExpanded.has(child.id)"
                        :aria-label="mobileExpanded.has(child.id) ? '收起' : '展开'"
                      >
                        <span :class="{ rotated: mobileExpanded.has(child.id) }">
                          <svg class="chevron-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9"/></svg>
                        </span>
                      </button>
                    </div>

                    <div
                      v-if="child.children?.length"
                      class="mobile-submenu l3 public-disclosure"
                      :class="{ 'is-expanded': child.regionGroup || mobileExpanded.has(child.id) }"
                      :inert="!child.regionGroup && !mobileExpanded.has(child.id)"
                    >
                      <div class="public-disclosure__body">
                        <ul class="mobile-submenu-items">
                          <li v-for="sub in child.children" :key="sub.id" class="mobile-subitem l3">
                            <NuxtLink
                              v-if="sub.link"
                              :to="sub.link"
                              class="mobile-subitem-label l3 is-link"
                              @click="mobileMenuOpen = false"
                            >
                              {{ sub.label }}
                            </NuxtLink>
                            <span v-else class="mobile-subitem-label l3">{{ sub.label }}</span>
                          </li>
                        </ul>
                      </div>
                    </div>
                  </li>
                </ul>
              </div>
            </div>
          </li>
        </ul>
      </nav>

      <div class="header-actions">
        <a
          :href="`tel:${siteConfig?.contact_phone || '400-963-6933'}`"
          class="header-cta"
          :aria-label="`拨打全国咨询热线 ${siteConfig?.contact_phone || '400-963-6933'}`"
        >
          <svg class="header-cta-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M22 16.92v3a2 2 0 0 1-2.18 2 19.79 19.79 0 0 1-8.63-3.07 19.5 19.5 0 0 1-6-6 19.79 19.79 0 0 1-3.07-8.67A2 2 0 0 1 4.11 2h3a2 2 0 0 1 2 1.72 12.84 12.84 0 0 0 .7 2.81 2 2 0 0 1-.45 2.11L8.09 9.91a16 16 0 0 0 6 6l1.27-1.27a2 2 0 0 1 2.11-.45 12.84 12.84 0 0 0 2.81.7A2 2 0 0 1 22 16.92z"/>
          </svg>
          <span class="header-cta-text">
            <span class="header-cta-label">全国咨询热线：</span>
            <span class="header-cta-number">{{ siteConfig?.contact_phone || '400-963-6933' }}</span>
          </span>
        </a>

        <button
          ref="menuButton"
          type="button"
          class="hamburger"
          :class="{ active: mobileMenuOpen }"
          :aria-expanded="mobileMenuOpen"
          aria-controls="site-navigation"
          @click.stop="toggleMobileMenu"
          @keydown.esc="closeMobileMenu()"
          :aria-label="mobileMenuOpen ? '关闭导航菜单' : '打开导航菜单'"
        >
          <span class="hamburger-bar"></span>
          <span class="hamburger-bar"></span>
          <span class="hamburger-bar"></span>
        </button>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import type { NavItem } from '~/composables/useNavigation';

type MenuItem = Omit<NavItem, 'id' | 'children'> & {
  id: number | string;
  children: MenuItem[];
  regionGroup?: true;
};

interface ProjectRegion {
  project_id: number;
  region: { code: string; name: string } | null;
}

const route = useRoute();
const { siteConfig } = useMygoSiteConfig();
const { navItems, ready: navigationReady } = useNavigation();

const projectIdForRegion = (item: NavItem) =>
  item.link_type === 'project' && item.link && !item.children?.length ? item.project_id : undefined;

const projectIds = computed(() => {
  const ids = new Set<number>();
  for (const item of navItems.value) {
    for (const child of item.children ?? []) {
      const id = projectIdForRegion(child);
      if (id != null) ids.add(id);
    }
  }
  return Array.from(ids).sort((a, b) => a - b).join(',');
});

usePublicDataFreshness(['public:project-regions']);
const { data: projectRegions } = await useAsyncData('public:project-regions', async (_nuxtApp, { signal }) => {
  await navigationReady;
  if (!projectIds.value) return [];
  const result = await $fetch<{ data: ProjectRegion[] }>('/api/v1/project-regions', {
    query: { ids: projectIds.value },
    signal,
  });
  return Array.isArray(result.data) ? result.data : [];
}, { watch: [projectIds], default: () => [] });

const groupedNavItems = computed(() => {
  const regions = new Map(projectRegions.value.map(({ project_id, region }) => [project_id, region]));
  return navItems.value.map((item) => {
    const groups = new Map<string, MenuItem>();
    const children: MenuItem[] = [];
    for (const child of item.children ?? []) {
      const id = projectIdForRegion(child);
      const region = id == null ? undefined : regions.get(id);
      if (!region) {
        children.push(child);
        continue;
      }

      let group = groups.get(region.code);
      if (!group) {
        group = { id: `region-${item.id}-${region.code}`, label: region.name, link: null, children: [], status: true, regionGroup: true };
        groups.set(region.code, group);
        children.push(group);
      }
      group.children.push(child);
    }
    return { ...item, children };
  });
});

const mobileMenuOpen = useState('public-mobile-menu-open', () => false);
const navigation = ref<HTMLElement | null>(null);
const menuButton = ref<HTMLButtonElement | null>(null);
const isDesktopViewport = ref<boolean | null>(null);
const activeMega = ref<number | null>(null);
const mobileExpanded = ref<Set<MenuItem['id']>>(new Set());
const isScrolled = ref(false);

let megaCloseTimer: ReturnType<typeof setTimeout> | null = null;
let navTouchStartX = 0;
let desktopViewport: MediaQueryList | undefined;

onMounted(() => {
  if (import.meta.client) {
    window.addEventListener('scroll', onScroll, { passive: true });
    desktopViewport = window.matchMedia('(min-width: 1280px)');
    isDesktopViewport.value = desktopViewport.matches;
    desktopViewport.addEventListener('change', onNavigationViewportChange);
    isScrolled.value = window.scrollY > 50;
  }
});

onUnmounted(() => {
  if (import.meta.client) {
    window.removeEventListener('scroll', onScroll);
    desktopViewport?.removeEventListener('change', onNavigationViewportChange);
    if (megaCloseTimer) clearTimeout(megaCloseTimer);
    mobileMenuOpen.value = false;
  }
});

const onScroll = () => {
  isScrolled.value = window.scrollY > 50;
};

const isNavActive = (item: MenuItem): boolean => {
  const path = route.path;
  if (item.link && path === item.link) return true;
  if (item.children?.length) {
    return item.children.some((child) => {
      if (child.link && path === child.link) return true;
      return child.children?.some((sub) => sub.link && path === sub.link) ?? false;
    });
  }
  return false;
};

const openMega = (id: number) => {
  if (megaCloseTimer) {
    clearTimeout(megaCloseTimer);
    megaCloseTimer = null;
  }
  activeMega.value = id;
};

const closeMega = () => {
  if (megaCloseTimer) clearTimeout(megaCloseTimer);
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    activeMega.value = null;
    megaCloseTimer = null;
    return;
  }
  megaCloseTimer = setTimeout(() => {
    activeMega.value = null;
    megaCloseTimer = null;
  }, 150);
};

const onNavPointerEnter = (item: Omit<NavItem, 'children'> & { children: MenuItem[] }, event: PointerEvent) => {
  if (isDesktopViewport.value && event.pointerType === 'mouse' && item.children?.length) openMega(item.id);
};

const onNavPointerLeave = (id: number, event: PointerEvent) => {
  if (event.pointerType !== 'mouse' || activeMega.value !== id) return;
  if (!(event.currentTarget as HTMLElement).contains(document.activeElement)) closeMega();
};

const onNavFocusOut = (id: number, event: FocusEvent) => {
  const item = event.currentTarget as HTMLElement;
  if (activeMega.value === id && !item.contains(event.relatedTarget as Node | null)) {
    activeMega.value = null;
  }
};

const toggleMobileExpand = (id: MenuItem['id']) => {
  const next = new Set(mobileExpanded.value);
  if (next.has(id)) {
    next.delete(id);
  } else {
    next.add(id);
  }
  mobileExpanded.value = next;
};

const toggleMobileMenu = () => {
  if (mobileMenuOpen.value) {
    closeMobileMenu();
    return;
  }
  activeMega.value = null;
  mobileMenuOpen.value = true;
  nextTick(focusOpenedMenu);
};

function focusOpenedMenu() {
  if (!mobileMenuOpen.value) return;
  const nav = navigation.value;
  const firstLink = nav?.querySelector<HTMLElement>('.nav-item > :is(a, button).nav-link');
  const target = firstLink && getComputedStyle(firstLink).visibility === 'visible' ? firstLink : nav;
  target?.focus({ preventScroll: true });
}

function closeMobileMenu() {
  if (!mobileMenuOpen.value) return;
  mobileMenuOpen.value = false;
  menuButton.value?.focus({ preventScroll: true });
}

function onNavigationViewportChange(event: MediaQueryListEvent) {
  isDesktopViewport.value = event.matches;
  if (event.matches) mobileMenuOpen.value = false;
  activeMega.value = null;
}

const navExpanded = (id: number) => mobileMenuOpen.value
  ? mobileExpanded.value.has(id)
  : activeMega.value === id;

const toggleNavExpand = (id: number) => {
  if (mobileMenuOpen.value) {
    toggleMobileExpand(id);
  } else if (activeMega.value === id) {
    activeMega.value = null;
  } else {
    openMega(id);
  }
};

const onNavEscape = (id: number, event: KeyboardEvent) => {
  if (!navExpanded(id)) {
    closeMobileMenu();
    return;
  }
  toggleNavExpand(id);
  (event.currentTarget as HTMLElement).querySelector<HTMLButtonElement>('.nav-expand-toggle, .nav-label-toggle')?.focus();
};

const onNavTouchStart = (e: TouchEvent) => {
  navTouchStartX = e.touches[0].clientX;
};

const onNavTouchEnd = (e: TouchEvent) => {
  const diff = e.changedTouches[0].clientX - navTouchStartX;
  if (diff > 60) {
    closeMobileMenu();
  }
};

watch(mobileMenuOpen, (open) => {
  if (!open) {
    mobileExpanded.value = new Set();
  }
});

watch(() => route.path, () => {
  mobileMenuOpen.value = false;
  activeMega.value = null;
});
</script>

<style scoped>
/* ==================== Header Base ==================== */

.site-header {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  z-index: 100;
  height: var(--header-height);
  background: linear-gradient(180deg, rgba(15, 30, 61, 0.97) 0%, rgba(21, 41, 77, 0.95) 100%);
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border-bottom: 1px solid rgba(200, 150, 62, 0.12);
  transition: height var(--public-motion-medium) var(--ease-out),
              border-color var(--public-motion-fast) var(--ease-out),
              box-shadow var(--public-motion-fast) var(--ease-out);
}

.site-header.is-scrolled {
  height: var(--header-scrolled-height);
  background: rgba(10, 22, 40, 0.98);
  box-shadow: 0 4px 24px rgba(0, 0, 0, 0.35);
  border-bottom-color: rgba(200, 150, 62, 0.18);
}

/* Top gold line */
.header-gold-line {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 2px;
  background: linear-gradient(90deg, transparent 5%, var(--accent) 50%, transparent 95%);
  opacity: 0.7;
}

.header-container {
  width: 100%;
  max-width: 1600px;
  margin: 0 auto;
  padding: 0 24px;
  height: 100%;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: center;
}

/* ==================== Logo ==================== */

.header-logo {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-self: start;
  gap: 10px;
  text-decoration: none;
}

.logo-shield {
  width: 34px;
  height: 34px;
  background: linear-gradient(135deg, var(--accent), var(--accent-dark));
  border-radius: 6px;
  transform: rotate(45deg);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  box-shadow: 0 0 14px rgba(200, 150, 62, 0.25);
}

.logo-shield-inner {
  transform: rotate(-45deg);
  color: #fff;
  font-weight: 800;
  font-size: 15px;
  line-height: 1;
}

.logo-text {
  font-size: 19px;
  font-weight: 700;
  color: var(--bg-white);
  letter-spacing: 2px;
  line-height: 1.2;
}

.logo-img {
  height: 32px;
  width: auto;
}

/* ==================== Nav ==================== */

.header-nav {
  display: flex;
  justify-self: center;
}

.nav-backdrop,
.mobile-submenu {
  display: none;
}

.nav-list {
  display: flex;
  align-items: center;
}

.nav-item {
  position: relative;
  display: flex;
  align-items: center;
}

.nav-separator {
  color: rgba(200, 150, 62, 0.25);
  font-size: 13px;
  margin: 0 1px;
  user-select: none;
  pointer-events: none;
}

.nav-link {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 8px 12px;
  color: rgba(255, 255, 255, 0.78);
  font-size: 14px;
  font-weight: 500;
  border-radius: 6px;
  transition: color var(--public-motion-fast) var(--ease-out),
              background-color var(--public-motion-fast) var(--ease-out);
  white-space: nowrap;
  cursor: default;
  position: relative;
}

a.nav-link, .nav-label-toggle {
  cursor: pointer;
}

.nav-label-toggle {
  border: 0;
  background: transparent;
  font-family: inherit;
}

.nav-label-toggle .chevron-icon {
  opacity: 0.65;
  transition: transform var(--public-motion-medium) var(--ease-in);
}

.nav-label-toggle[aria-expanded='true'] .chevron-icon {
  transform: rotate(180deg);
  transition-timing-function: var(--ease-out);
}

.nav-link:hover {
  color: #fff;
  background-color: rgba(200, 150, 62, 0.1);
}

.nav-item.is-active .nav-link {
  color: #fff;
}

/* Active indicator underline */
.nav-active-line {
  position: absolute;
  bottom: -1px;
  left: 50%;
  width: calc(100% - 24px);
  height: 2px;
  background: var(--accent);
  border-radius: 1px;
  transform: translateX(-50%);
}

.chevron-icon {
  display: block;
}

/* ==================== Mega Panel ==================== */

.mega-panel {
  position: absolute;
  top: 100%;
  left: 50%;
  transform: translateX(-50%);
  padding-top: 12px;
  min-width: 520px;
  max-width: 680px;
  z-index: 101;
}

.mega-enter-active {
  transition: opacity var(--public-motion-medium) var(--ease-out),
              transform var(--public-motion-medium) var(--ease-out);
}

.mega-leave-active {
  transition: opacity var(--public-motion-fast) var(--ease-in),
              transform var(--public-motion-fast) var(--ease-in);
}

.mega-enter-from,
.mega-leave-to {
  opacity: 0;
  transform: translate(-50%, -6px);
}

/* Arrow pointer */
.mega-arrow {
  position: absolute;
  top: 4px;
  left: 50%;
  transform: translateX(-50%);
  width: 0;
  height: 0;
  border-left: 7px solid transparent;
  border-right: 7px solid transparent;
  border-bottom: 7px solid var(--accent);
  filter: drop-shadow(0 -1px 2px rgba(0,0,0,0.06));
}

.mega-inner {
  position: relative;
  background-color: #FAFBFC;
  border-radius: var(--radius-xl);
  box-shadow: 0 16px 48px rgba(0, 0, 0, 0.12), 0 0 0 1px rgba(200, 150, 62, 0.06);
  padding: 16px;
  overflow: hidden;
}

/* Decorative glow orb */
.mega-glow-orb {
  position: absolute;
  top: -40px;
  right: -40px;
  width: 120px;
  height: 120px;
  border-radius: 50%;
  background: radial-gradient(circle, rgba(200, 150, 62, 0.06) 0%, transparent 70%);
  pointer-events: none;
}

.mega-list {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  position: relative;
  z-index: 1;
}

/* Card-style group */
.mega-card {
  background: #fff;
  border: 1px solid rgba(200, 150, 62, 0.08);
  border-radius: 10px;
  padding: 10px 12px 8px;
  transition: border-color var(--public-motion-fast) var(--ease-out),
              box-shadow var(--public-motion-fast) var(--ease-out);
}

.mega-card:hover {
  border-color: rgba(200, 150, 62, 0.2);
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.04);
}

.mega-card-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  font-weight: 600;
  color: var(--text-primary);
  padding: 4px 0 6px;
  transition: color var(--public-motion-fast) var(--ease-out);
}

.mega-card-title-bar {
  width: 3px;
  height: 14px;
  background: rgba(200, 150, 62, 0.3);
  border-radius: 2px;
  flex-shrink: 0;
  transition: background-color var(--public-motion-fast) var(--ease-out);
}

.mega-card-title.is-link {
  cursor: pointer;
}

.mega-card-title.is-link:hover {
  color: var(--primary);
}

.mega-card-title.is-link:hover .mega-card-title-bar {
  background: var(--accent);
}

.mega-card.has-subs .mega-card-title {
  border-bottom: 1px solid rgba(200, 150, 62, 0.08);
  padding-bottom: 8px;
  margin-bottom: 4px;
}

.mega-subitems {
  padding-top: 2px;
}

.mega-subitem {
  display: flex;
  align-items: center;
  font-size: 13px;
  color: var(--text-secondary);
  padding: 6px 10px 6px 11px;
  border-radius: 6px;
  transition: color var(--public-motion-fast) var(--ease-out),
              background-color var(--public-motion-fast) var(--ease-out);
  cursor: default;
}

.mega-subitem.is-link {
  cursor: pointer;
}

.mega-subitem.is-link:hover {
  background-color: rgba(200, 150, 62, 0.06);
  color: var(--primary);
}

.mega-subitem-dot {
  width: 4px;
  height: 4px;
  background: rgba(200, 150, 62, 0.4);
  border-radius: 50%;
  margin-right: 8px;
  flex-shrink: 0;
  transition: background-color var(--public-motion-fast) var(--ease-out);
}

.mega-subitem.is-link:hover .mega-subitem-dot {
  background: var(--accent);
}

/* Bottom decorative line */
.mega-bottom-line {
  height: 1px;
  margin-top: 14px;
  background: linear-gradient(90deg, transparent, rgba(200, 150, 62, 0.15), transparent);
}

/* ==================== Header Actions (CTA + Hamburger) ==================== */

.header-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  justify-self: end;
}

/* ==================== CTA Button ==================== */

.header-cta {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 9px 20px;
  background: linear-gradient(135deg, var(--accent), var(--accent-dark));
  border-radius: 6px;
  color: #fff;
  font-size: 13px;
  font-weight: 600;
  text-decoration: none;
  white-space: nowrap;
  letter-spacing: 0.3px;
  box-shadow: 0 2px 12px rgba(200, 150, 62, 0.25);
  transition: color var(--public-motion-fast) var(--ease-out),
              box-shadow var(--public-motion-fast) var(--ease-out);
  flex-shrink: 0;
}

.header-cta-icon {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
}

.header-cta:hover {
  box-shadow: 0 4px 20px rgba(200, 150, 62, 0.4);
}

/* ==================== Hamburger ==================== */

.hamburger {
  display: none;
  flex-direction: column;
  gap: 5px;
  background: none;
  border: none;
  cursor: pointer;
  padding: 4px;
  z-index: 101;
}

.hamburger-bar {
  width: 24px;
  height: 2.5px;
  background-color: var(--bg-white);
  border-radius: 1px;
  transition: transform var(--public-motion-medium) var(--ease-in),
              opacity var(--public-motion-medium) var(--ease-in);
}

.hamburger.active .hamburger-bar {
  transition-duration: var(--public-motion-slow);
  transition-timing-function: var(--ease-out);
}

/* ==================== Mobile expand toggle ==================== */

.mobile-expand-toggle {
  display: none;
  background: none;
  border: none;
  color: rgba(255, 255, 255, 0.65);
  padding: 4px 8px;
  cursor: pointer;
  transition: color var(--public-motion-fast) var(--ease-out);
}

.mobile-expand-toggle:hover {
  color: #fff;
}

.mobile-expand-toggle span {
  display: inline-flex;
  align-items: center;
  transition: transform var(--public-motion-medium) var(--ease-in);
}

.mobile-expand-toggle span.rotated {
  transform: rotate(180deg);
  transition-timing-function: var(--ease-out);
}

@media (min-width: 1280px) {
  .header-container {
    grid-template-columns: auto minmax(0, 1fr) auto;
    column-gap: 12px;
  }

  .nav-expand-toggle {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 36px;
    margin-left: -6px;
    flex-shrink: 0;
  }

  .nav-expand-toggle span:not(.rotated),
  .nav-label-toggle[aria-expanded='false'] .chevron-icon {
    transition-duration: var(--public-motion-fast);
  }
}

/* ==================== Compact Desktop ==================== */

@media (min-width: 1280px) and (max-width: 1599px) {
  .header-container {
    padding: 0 16px;
  }

  .nav-separator {
    display: none;
  }

  .nav-link {
    padding-right: 6px;
    padding-left: 6px;
  }

  .header-cta {
    padding-right: 14px;
    padding-left: 14px;
  }

  .header-cta-label {
    display: none;
  }
}

/* ==================== Collapsed Navigation ==================== */

@media (max-width: 1279px) {
  .site-header {
    z-index: 1003;
  }

  .header-container {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .header-actions {
    grid-column: 2;
  }

  .logo-text {
    font-size: 16px;
    letter-spacing: 1px;
  }

  .logo-shield {
    width: 28px;
    height: 28px;
  }

  .logo-shield-inner {
    font-size: 13px;
  }

  .nav-separator {
    display: none;
  }

  .hamburger {
    display: flex;
  }

  .hamburger.active .hamburger-bar:nth-child(1) {
    transform: rotate(45deg) translate(5px, 5px);
  }

  .hamburger.active .hamburger-bar:nth-child(2) {
    opacity: 0;
  }

  .hamburger.active .hamburger-bar:nth-child(3) {
    transform: rotate(-45deg) translate(5px, -5px);
  }

  .nav-backdrop,
  .header-nav {
    position: fixed;
    top: 0;
    left: 0;
    width: 100%;
    height: 100vh;
    height: 100dvh;
  }

  .nav-backdrop {
    display: block;
    z-index: 99;
    background: rgba(10, 20, 37, 0.35);
    opacity: 0;
    pointer-events: none;
    transition: opacity var(--public-motion-medium) var(--ease-in);
  }

  .nav-backdrop.nav-open {
    opacity: 1;
    pointer-events: auto;
    transition: opacity var(--public-motion-slow) var(--ease-out);
  }

  .header-nav {
    background: rgba(10, 20, 37, 0.92);
    backdrop-filter: blur(24px);
    -webkit-backdrop-filter: blur(24px);
    flex-direction: column;
    align-items: center;
    justify-content: flex-start;
    padding-top: 80px;
    visibility: hidden;
    transform: translateX(100%);
    transition: transform var(--public-motion-medium) var(--ease-in),
                visibility 0s var(--public-motion-medium);
    z-index: 100;
    overflow-y: auto;
    overscroll-behavior: contain;
  }

  .header-nav.nav-open {
    visibility: visible;
    transform: translateX(0);
    transition: transform var(--public-motion-slow) var(--ease-out),
                visibility 0s;
  }

  /* Mobile gold accent line at top of nav overlay */
  .header-nav.nav-open::before {
    content: '';
    position: absolute;
    top: 0;
    left: 10%;
    right: 10%;
    height: 1px;
    background: linear-gradient(90deg, transparent, rgba(200, 150, 62, 0.4), transparent);
  }

  .nav-list {
    flex-direction: column;
    align-items: center;
    gap: 0;
    width: 100%;
    max-width: 320px;
  }

  .nav-item {
    width: 100%;
    border-bottom: 1px solid rgba(255, 255, 255, 0.08);
    flex-wrap: wrap;
    justify-content: center;
  }

  .nav-item.has-children {
    display: flex;
    cursor: pointer;
  }

  .nav-link {
    font-size: 17px;
    font-weight: 500;
    padding: 14px 20px 14px 44px;
    justify-content: flex-start;
    width: 100%;
    border-radius: 0;
  }

  .nav-label-toggle .chevron-icon {
    position: absolute;
    left: 16px;
  }

  .nav-item.is-active .nav-link {
    color: var(--accent);
  }

  .nav-active-line {
    display: none;
  }

  .mega-panel {
    display: none;
  }

  .mobile-expand-toggle {
    display: flex;
    align-items: center;
    justify-content: center;
    position: absolute;
    left: 0;
    top: 14px;
    width: 44px;
    height: 44px;
  }

  .mobile-submenu {
    display: grid;
    width: 100%;
    background: rgba(255, 255, 255, 0.03);
    border-radius: 0 0 8px 8px;
    border-left: 1px solid rgba(200, 150, 62, 0.15);
    margin-left: 12px;
  }

  .mobile-submenu-items {
    padding: 4px 0 8px;
  }

  .mobile-submenu.l3 > .public-disclosure__body > .mobile-submenu-items {
    padding: 0 0 6px 20px;
  }

  .mobile-subitem {
    width: 100%;
  }

  .mobile-subitem-row {
    display: flex;
    align-items: center;
    width: 100%;
    position: relative;
  }

  .mobile-subitem-label {
    display: block;
    padding: 10px 16px 10px 36px;
    color: rgba(255, 255, 255, 0.7);
    font-size: 15px;
    text-align: left;
    width: 100%;
    transition: color var(--public-motion-fast) var(--ease-out);
  }

  .mobile-subitem-label.is-link:active {
    color: var(--bg-white);
  }

  .mobile-expand-toggle.sub {
    position: absolute;
    left: 4px;
    top: 6px;
    width: 32px;
    height: 32px;
  }

  .mobile-submenu.l3 {
    margin-left: 0;
    background: rgba(255, 255, 255, 0.015);
    border-left: 1px solid rgba(200, 150, 62, 0.08);
    width: 100%;
  }

  .mobile-subitem.l3 {
    border-bottom: none;
  }

  .mobile-subitem-label.l3 {
    font-size: 14px;
    padding: 8px 16px 8px 44px;
    color: rgba(255, 255, 255, 0.5);
    text-align: left;
  }

  .mobile-subitem-label.l3.is-link:active {
    color: rgba(255, 255, 255, 0.75);
  }

  .header-cta {
    padding: 6px;
    gap: 0;
    border-radius: 6px;
    width: 34px;
    height: 34px;
    justify-content: center;
    margin-left: 6px;
    background: transparent;
    box-shadow: none;
    color: var(--bg-white);
  }

  .header-cta-text {
    display: none;
  }

  .header-cta:hover {
    box-shadow: none;
    color: var(--accent-light);
  }

  .header-cta-icon {
    width: 20px;
    height: 20px;
  }
}

@media (max-width: 1279px) and (prefers-reduced-motion: reduce) {
  .header-nav,
  .header-nav.nav-open,
  .nav-backdrop,
  .nav-backdrop.nav-open {
    transition: none;
  }
}
</style>
