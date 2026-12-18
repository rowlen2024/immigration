<template>
  <div class="image-input">
    <div class="input-row">
      <el-input :model-value="modelValue" :placeholder="placeholder" @input="setImage" />
      <el-upload
        :action="uploadUrl"
        :headers="uploadHeaders"
        accept=".jpg,.jpeg,.png,.webp"
        :show-file-list="false"
        :on-success="onUploadSuccess"
      >
        <el-button>上传</el-button>
      </el-upload>
      <el-button @click="pickerVisible = true">浏览</el-button>
    </div>
    <div v-if="modelValue" class="preview" :class="previewRatioClass">
      <ResponsiveImage
        v-show="!previewError"
        :src="modelValue"
        :variants="previewVariants"
        variant="sm"
        alt="预览"
        @error="previewError = true"
      />
    </div>
    <p v-if="sizeHint" class="size-hint">{{ sizeHint }}</p>

    <MediaPicker
      v-model="pickerVisible"
      :context="context"
      @select="setImage"
    />
  </div>
</template>

<script setup lang="ts">
import type { MediaItem } from '~/utils/image';
import MediaPicker from './MediaPicker.vue';

const props = defineProps<{
  modelValue: string;
  placeholder?: string;
  sizeHint?: string;
  previewRatio?: string;
  context?: string;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

const pickerVisible = ref(false);
const previewError = ref(false);
const preview = ref<Pick<MediaItem, 'url' | 'variants'>>();
const previewVariants = computed(() =>
  props.context !== 'favicon' && preview.value?.url === props.modelValue ? preview.value.variants : undefined,
);

const previewRatioClass = computed(() => {
  if (props.previewRatio === '1 / 1') return 'preview--square';
  if (props.previewRatio === '3 / 4') return 'preview--portrait';
  return 'preview--wide';
});

const uploadUrl = computed(() => {
  const ctx = props.context || 'general';
  return `/api/v1/admin/media/upload?context=${ctx}`;
});

const uploadHeaders = computed(() => {
  const token = import.meta.client ? localStorage.getItem('token') : null;
  return token ? { Authorization: `Bearer ${token}` } : {};
});

const setImage = (url: string, variants?: MediaItem['variants']) => {
  preview.value = { url, variants };
  previewError.value = false;
  emit('update:modelValue', url);
};

const onUploadSuccess = (res: Partial<MediaItem> & { data?: MediaItem }) => {
  const item = res.data ?? res;
  if (item.url) setImage(item.url, item.variants);
};

watch(() => props.modelValue, () => {
  previewError.value = false;
});
</script>

<style scoped>
.image-input {
  flex: 1;
  min-width: 0;
}

.input-row {
  display: flex;
  gap: 8px;
}

.input-row > .el-input {
  flex: 1;
}

.input-row > .el-button {
  flex-shrink: 0;
}

.preview {
  margin-top: 8px;
  width: 120px;
  border-radius: var(--radius-sm);
  overflow: hidden;
  background: var(--color-bg-app);
  border: 1px solid var(--color-border-light);
}

.preview--wide {
  aspect-ratio: 16 / 9;
}

.preview--square {
  aspect-ratio: 1;
}

.preview--portrait {
  aspect-ratio: 3 / 4;
}

.preview img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.size-hint {
  margin-top: 6px;
  font-size: 12px;
  color: var(--color-text-muted);
  line-height: 1.4;
}
</style>
