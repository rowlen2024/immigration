<template>
  <!--
    只渲染「相关移民项目」。
    「相关文章」由页面右侧栏渲染（news-sidebar 里的 related-panel），
    此处不再重复输出同一组文章链接 —— 否则移动端（≤1024px 侧栏变为单列堆叠）
    同一组文章会出现两遍。
  -->
  <section v-if="projects.length" class="related-links" aria-label="相关移民项目">
    <div class="related-block">
      <div class="related-heading">
        <span>相关移民项目</span>
        <small>PROJECTS</small>
      </div>
      <div class="related-grid">
        <NuxtLink
          v-for="project in projects"
          :key="project.slug"
          :to="`/projects/${project.slug}`"
          class="related-card"
        >
          <strong>{{ project.name }}</strong>
          <span>查看项目详情与办理流程</span>
        </NuxtLink>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
interface RelatedProject {
  id?: number
  name: string
  slug: string
}

const props = defineProps<{
  projects?: RelatedProject[]
  /** 保留入参以兼容调用方，但「相关文章」改由侧栏渲染，此处不再使用。 */
  relatedPages?: unknown[]
}>()

const projects = computed(() => (props.projects ?? []).filter(p => p?.name && p?.slug))
</script>

<style scoped>
.related-links {
  margin-top: 48px;
  padding-top: 32px;
  border-top: 1px solid var(--color-border, #e5e9f0);
  display: flex;
  flex-direction: column;
  gap: 36px;
}

.related-heading {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-bottom: 18px;
}

.related-heading span {
  font-family: var(--font-serif);
  font-size: 20px;
  font-weight: 700;
  color: var(--text-primary);
}

.related-heading small {
  font-size: 11px;
  letter-spacing: 0.18em;
  color: var(--color-primary);
  opacity: 0.55;
}

.related-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 14px;
}

.related-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 18px 20px;
  border: 1px solid var(--color-border, #e5e9f0);
  border-radius: 8px;
  text-decoration: none;
  transition: border-color 0.2s ease, transform 0.2s ease;
}

.related-card:hover {
  border-color: var(--color-primary);
  transform: translateY(-2px);
}

.related-card strong {
  font-size: 16px;
  color: var(--text-primary);
  line-height: 1.5;
}

.related-card span {
  font-size: 13px;
  color: var(--text-secondary);
}
</style>
