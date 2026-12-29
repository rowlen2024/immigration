<template>
  <div class="public-search-select">
    <label :for="controlId" class="public-control-label">{{ label }}</label>
    <button
      :id="controlId"
      ref="trigger"
      class="public-control public-select"
      type="button"
      :disabled="disabled || loading || !!error"
      :aria-describedby="error ? `${controlId}-value ${controlId}-error` : `${controlId}-value`"
      :aria-expanded="open"
      :aria-controls="panelId"
      aria-haspopup="dialog"
      @click="open = true"
    >
      <span :id="`${controlId}-value`" :class="{ 'public-select-placeholder': !selectedLabel }">
        {{ loading ? '正在加载选项…' : selectedLabel || placeholder }}
      </span>
    </button>
    <div v-if="error" :id="`${controlId}-error`" class="public-picker-error">
      <span role="status">{{ error }}</span>
      <button type="button" @click="$emit('retry')">重试</button>
    </div>

    <PublicDialog :id="panelId" v-model:open="open" :anchor="trigger" :title="label">
      <div>
        <label :for="`${controlId}-search`" class="public-control-label">{{ searchLabel }}</label>
        <input
          :id="`${controlId}-search`"
          v-model="keyword"
          class="public-control public-picker-search"
          type="search"
          :placeholder="searchPlaceholder"
          autocomplete="off"
          autofocus
          @keydown.enter="!$event.isComposing && $event.preventDefault()"
        >
      </div>
      <p v-if="remote && (searching || remote.pending)" class="public-picker-empty" role="status">正在加载选项…</p>
      <div v-else-if="remote?.failed" class="public-picker-error">
        <span role="status">选项加载失败</span>
        <button type="button" @click="emit('changePage', remote.page)">重试</button>
      </div>
      <div v-else-if="filteredOptions.length" :key="remote?.page" class="public-picker-options">
        <button
          v-for="option in filteredOptions"
          :key="option.value"
          class="public-picker-option"
          type="button"
          :aria-pressed="model === option.value"
          @click="select(option.value)"
        >
          <span>{{ option.label }}</span>
          <span v-if="model === option.value" aria-hidden="true">✓</span>
        </button>
      </div>
      <p v-else class="public-picker-empty" role="status">
        {{ keyword || options.length ? '未找到相关选项' : '暂无可用选项' }}
      </p>
      <nav v-if="remote && (remote.page > 1 || remote.pages > 1)" class="picker-pages" aria-label="选项分页">
        <button type="button" class="public-button" :disabled="searching || remote.pending || remote.page <= 1"
          @click="emit('changePage', remote.page - 1)">上一页</button>
        <span aria-live="polite">{{ remote.pages ? remote.page + ' / ' + remote.pages : '第 ' + remote.page + ' 页' }}</span>
        <button type="button" class="public-button" :disabled="searching || remote.pending || remote.page >= remote.pages"
          @click="emit('changePage', remote.page + 1)">下一页</button>
      </nav>
    </PublicDialog>
  </div>
</template>

<script setup lang="ts" generic="T extends string | number">
const props = withDefaults(defineProps<{
  id?: string
  label: string
  options: readonly { value: T; label: string }[]
  placeholder?: string
  searchLabel?: string
  searchPlaceholder?: string
  disabled?: boolean
  loading?: boolean
  error?: string | null
  /** 提供远程状态时，只展示调用方返回的当前页。 */
  remote?: {
    /** 当前选中项的名称，不依赖搜索页。 */
    selectedLabel?: string
    /** 当前页码。 */
    page: number
    /** 筛选后的总页数。 */
    pages: number
    /** 当前页是否正在加载。 */
    pending: boolean
    /** 当前页是否加载失败。 */
    failed: boolean
  }
}>(), {
  placeholder: '请选择',
  searchLabel: '搜索选项',
})

/** 搜索词为 null 表示关闭弹窗，释放本次分页查询。 */
const emit = defineEmits<{
  /** 重试加载选中项。 */
  retry: []
  /** 打开或输入时从首屏重新检索。 */
  search: [keyword: string | null]
  /** 翻页或重试当前页。 */
  changePage: [page: number]
}>()

const model = defineModel<T>({ required: true })
const controlId = props.id || useId()
const panelId = `${controlId}-options`
const trigger = ref<HTMLButtonElement | null>(null)
const open = ref(false)
const keyword = ref('')

const selectedLabel = computed(() => model.value !== ''
  ? props.remote?.selectedLabel ?? props.options.find(option => option.value === model.value)?.label
  : undefined,
)
const filteredOptions = computed(() => {
  if (props.remote) return props.options
  const search = keyword.value.trim().toLowerCase()
  if (!search) return props.options
  return props.options.filter(option =>
    option.label.toLowerCase().includes(search) || String(option.value).toLowerCase().includes(search),
  )
})

/** 输入防抖期间隐藏旧结果，避免选中上次的匹配项。 */
const searching = ref(false)
watch(open, value => {
  keyword.value = ''
  if (props.remote) emit('search', value ? '' : null)
})
watch([keyword, open], ([value, visible], [, wasVisible], onCleanup) => {
  // 首次展开已立即读取第一页，关闭时同时取消仍在等待的搜索。
  if (!props.remote || !visible || !wasVisible) return
  searching.value = true
  const timer = setTimeout(() => {
    emit('search', value)
    searching.value = false
  }, 250)
  onCleanup(() => {
    clearTimeout(timer)
    searching.value = false
  })
})

function select(value: T) {
  model.value = value
  open.value = false
}
</script>

<style scoped>
.picker-pages {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 14px;
}

.picker-pages button {
  min-height: 44px;
  padding: 6px 12px;
}
</style>
