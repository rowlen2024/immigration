<template>
  <div class="limit-list">
    <section v-for="group in groups" :key="group.name">
      <strong v-if="group.name">{{ group.name }} · {{ group.texts.length }}</strong>
      <ul><li v-for="(text, index) in group.texts" :key="index">{{ text }}</li></ul>
    </section>
  </div>
</template>

<script setup lang="ts">
const props = defineProps<{ limits: string[] }>();

// 旧报告和没有标记的写回说明原样展示，不按正文关键词推测原因。
const groups = computed(() => {
  const buckets = new Map<string, string[]>();
  for (const note of props.limits) {
    const tag = /^【(原文未读|复核未完成|依据不足|官方资料冲突|引用校验|改句校验|脱敏保护|写回校验)】(.+)$/s.exec(note);
    const name = tag?.[1] || '';
    const texts = buckets.get(name) || [];
    texts.push(tag?.[2] || note);
    buckets.set(name, texts);
  }
  return Array.from(buckets, ([name, texts]) => ({ name, texts }));
});
</script>

<style scoped>
.limit-list { overflow-wrap: anywhere; line-height: 1.65; }
.limit-list section { margin-block: 10px; }
.limit-list strong { font-weight: 600; }
.limit-list ul { padding-inline-start: 1.4em; margin: 4px 0; }
.limit-list li + li { margin-top: 6px; }
</style>
