<template>
  <img
    ref="image"
    v-bind="attrs"
    :sizes="attrs.srcset ? sizes : undefined"
    :loading="loading"
    :fetchpriority="fetchpriority"
    :decoding="loading === 'lazy' ? 'async' : 'sync'"
    :alt="alt"
    @error="onError"
  />
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { imageAttrs, type ResponsiveImageSource } from '~/utils/image'

const props = withDefaults(defineProps<ResponsiveImageSource & {
  alt?: string
  sizes?: string
  loading?: 'lazy' | 'eager'
  fetchpriority?: 'high' | 'low' | 'auto'
}>(), {
  alt: '',
  loading: 'lazy',
  sizes: '(max-width: 640px) 100vw, (max-width: 1024px) 50vw, 33vw',
})

const emit = defineEmits<{ error: [] }>()
const image = ref<HTMLImageElement>()
const failed = ref(false)
watch(() => [props.src, props.variant, props.variants], () => { failed.value = false })

const attrs = computed(() => imageAttrs(props, failed.value))

// 首图优先于脚本发现。与 img 共用候选和尺寸，避免手机先下载桌面图。
if (import.meta.server && props.loading === 'eager' && props.fetchpriority === 'high' && attrs.value.src) {
  const { src, srcset } = attrs.value
  useHead({
    link: [{
      rel: 'preload',
      as: 'image',
      fetchpriority: 'high',
      tagPriority: 'critical',
      ...(srcset ? { imagesrcset: srcset, imagesizes: props.sizes } : { href: src }),
    }],
  })
}

function onError() {
  if (!failed.value && (attrs.value.src !== props.src || attrs.value.srcset)) {
    failed.value = true
  } else {
    emit('error')
  }
}

// 首屏图片可能在 Vue 接管 SSR 之前已经加载失败。
onMounted(() => {
  const img = image.value
  if (img?.complete && img.currentSrc && !img.naturalWidth) onError()
})
</script>
