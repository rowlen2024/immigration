<!--
//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目列表与分类页共用的已选项目对比栏。
//
//  Date: 2026-12-04
//  Author: mixlinker
-->
<template>
  <Transition name="compare-tray" @before-leave="el => el.setAttribute('inert', '')">
    <aside v-if="selection.length" ref="tray" class="compare-tray" aria-label="项目对比">
      <strong role="status">已选 {{ selection.length }} 个项目</strong>
      <ul class="compare-selection" aria-label="已选项目">
        <li v-for="project in selection" :key="project.slug">
          <button
            type="button"
            class="public-button compare-chip"
            :aria-label="`移除 ${project.title}`"
            @click="removeComparisonChoice(project.slug)"
          >
            {{ project.title }} <span aria-hidden="true">×</span>
          </button>
        </li>
      </ul>
      <NuxtLink v-if="isFull" :to="compareTo" class="public-button public-button--dark compare-link">
        去对比 <span aria-hidden="true">→</span>
      </NuxtLink>
      <span v-else class="compare-hint">再选 1 个项目</span>
    </aside>
  </Transition>
</template>

<script setup lang="ts">
/** 两个浏览页面及卡片共享的项目对比选择状态。 */
const { selection, isFull, remove, compareTo } = useCheckedProjectComparison()
/** 对比栏元素，用于移除项目后恢复键盘焦点。 */
const tray = ref<HTMLElement | null>(null)

/** 移除已选项目，并将焦点交还给对应卡片或仍存在的浏览控件。 */
async function removeComparisonChoice(slug: string) {
  // 最后一个项目移除后对比栏会卸载，提前保存当前列表的标题。
  const heading = tray.value?.closest('section')?.querySelector<HTMLElement>('h2[tabindex]')
  remove(slug)
  await nextTick()
  const choice = document.getElementById(`compare-choice-${slug}`)
    ?? tray.value?.querySelector<HTMLElement>('.compare-chip')
    ?? heading
  choice?.focus()
}
</script>

<style scoped>
.compare-tray {
  position: sticky;
  bottom: var(--public-contact-bar-height);
  z-index: 5;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 12px;
  margin-top: 20px;
  padding: 12px clamp(12px, 2vw, 20px);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  background: var(--color-bg-light);
}

.compare-tray-enter-active,
.compare-tray-leave-active {
  transition-property: opacity, transform;
}

.compare-tray-enter-active {
  transition-duration: var(--public-motion-medium);
  transition-timing-function: var(--ease-out);
}

.compare-tray-leave-active {
  transition-duration: var(--public-motion-fast);
  transition-timing-function: var(--ease-in);
}

.compare-tray-enter-from,
.compare-tray-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

.compare-selection {
  display: flex;
  flex: 1 1 16rem;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.compare-selection li {
  min-width: 0;
  max-width: 100%;
}

.compare-chip {
  justify-content: flex-start;
  max-width: 100%;
  padding: 4px 12px;
  border-radius: var(--radius-full);
  font: inherit;
  text-align: start;
  white-space: normal;
  overflow-wrap: anywhere;
}

.compare-link {
  margin-inline-start: auto;
}

.compare-hint {
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
}

@media (max-width: 767px) {
  /* 为页面右下角的回到顶部按钮留出操作空间。 */
  .compare-link {
    margin-inline-start: 0;
  }

  .compare-tray-enter-active {
    transition-duration: var(--public-motion-slow);
  }

  .compare-tray-leave-active {
    transition-duration: var(--public-motion-medium);
  }
}
</style>
