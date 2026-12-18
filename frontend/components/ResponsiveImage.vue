<template>
  <img
    :src="resolvedSrc"
    :srcset="srcsetAttr"
    :sizes="sizesAttr"
    :loading="loading"
    :fetchpriority="fetchpriority"
    :decoding="loading === 'lazy' ? 'async' : 'sync'"
    v-bind="$attrs"
    @error="onError"
  />
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  getSrcset,
  getVariantFromData,
  type ImageVariant,
  type ImageVariantInfo,
} from '~/utils/image'

const props = withDefaults(defineProps<{
  src: string | null | undefined
  variant: ImageVariant
  variants?: Record<string, ImageVariantInfo> | null
  sizes?: string
  loading?: 'lazy' | 'eager'
  fetchpriority?: 'high' | 'low' | 'auto'
}>(), {
  loading: 'lazy',
})

const failed = ref(false)
watch(() => [props.src, props.variant, props.variants], () => { failed.value = false })

const resolvedSrc = computed(() => {
  if (failed.value || !props.src) return props.src ?? ''
  return getVariantFromData(props.variants, props.variant, props.src)
})

const srcsetAttr = computed(() => {
  if (failed.value) return undefined
  return getSrcset(props.variants) || undefined
})

const sizesAttr = computed(() => {
  return props.sizes ?? '(max-width: 640px) 100vw, (max-width: 1024px) 50vw, 33vw'
})

function onError() {
  if (!failed.value) {
    failed.value = true
  }
}
</script>
