<template>
  <div class="rich-editor" :class="{ 'source-mode': sourceMode }">
    <!-- Toolbar -->
    <div v-if="editor && !sourceMode" class="editor-toolbar">
      <button
        v-for="(btn, i) in toolbarButtons"
        :key="i"
        type="button"
        class="toolbar-btn"
        :class="{ active: btn.isActive?.(editor) }"
        :title="btn.title"
        @click="btn.action(editor, $event)"
        v-html="btn.icon"
      />
      <el-button v-if="editor.isActive('image')" size="small" native-type="button" @click="editImageAlt">
        编辑图片说明
      </el-button>
      <span class="toolbar-divider" />
      <button type="button" class="toolbar-btn" title="源码" @click="openSource">
        &lt;/&gt;
      </button>
    </div>
    <div v-if="sourceMode" class="editor-toolbar">
      <el-button size="small" type="primary" native-type="button" @click="applySource">应用源码</el-button>
      <el-button size="small" native-type="button" @click="sourceMode = false">取消修改</el-button>
    </div>
    <div v-if="body && hasMainHeading" class="heading-hint" role="status">
      页面模板已有主标题。请将正文中的 H1 调整为 H2 或 H3。
    </div>

    <!-- Editor content -->
    <EditorContent v-show="!sourceMode" :editor="editor" class="editor-content" />

    <!-- Source mode textarea -->
    <textarea
      v-show="sourceMode"
      ref="sourceInput"
      v-model="sourceHtml"
      aria-label="正文源码"
      class="editor-source"
      rows="16"
    />

    <!-- Hidden file input for image upload -->
    <input
      ref="imageInput"
      type="file"
      accept=".jpg,.jpeg,.png,.webp,.gif,.svg"
      hidden
      @change="selectImage"
    />
    <el-dialog
      v-model="imageDialog.visible"
      title="图片说明"
      width="min(420px, 92vw)"
      append-to-body
      :close-on-click-modal="false"
      :close-on-press-escape="!imageDialog.saving"
      :show-close="!imageDialog.saving"
      @closed="imageDialog.file = null"
    >
      <el-input
        v-model="imageDialog.alt"
        aria-label="图片替代文本"
        placeholder="简要描述图片传达的信息"
        :disabled="imageDialog.decorative || imageDialog.saving"
        @keydown.enter.prevent="saveImage"
      />
      <el-checkbox v-model="imageDialog.decorative" :disabled="imageDialog.saving">
        装饰图，使用空替代文本
      </el-checkbox>
      <template #footer>
        <el-button :disabled="imageDialog.saving" @click="imageDialog.visible = false">取消</el-button>
        <el-button
          type="primary"
          :disabled="!imageDialog.decorative && !imageDialog.alt.trim()"
          :loading="imageDialog.saving"
          @click="saveImage"
        >{{ imageDialog.file ? '插入图片' : '应用说明' }}</el-button>
      </template>
    </el-dialog>

    <!-- Table size picker -->
    <div v-if="tablePicker.visible" class="table-picker-popup" :style="{ left: tablePicker.x + 'px', top: tablePicker.y + 'px' }">
      <div class="table-picker-grid" @mouseleave="tablePicker.visible = false">
        <template v-for="r in 6" :key="r">
          <div
            v-for="c in 6"
            :key="c"
            class="grid-cell"
            :class="{ selected: r <= tablePicker.rows && c <= tablePicker.cols }"
            @mouseenter="tablePicker.rows = r; tablePicker.cols = c"
            @click="insertTable(r, c)"
          />
        </template>
      </div>
      <div class="table-picker-label">{{ tablePicker.rows }} × {{ tablePicker.cols }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ElMessage } from 'element-plus';
import { EditorContent, useEditor } from '@tiptap/vue-3';
import { type Editor } from '@tiptap/core';
import { Blockquote } from '@tiptap/extension-blockquote';
import { Bold } from '@tiptap/extension-bold';
import { BulletList } from '@tiptap/extension-bullet-list';
import { Code } from '@tiptap/extension-code';
import { Document } from '@tiptap/extension-document';
import { HardBreak } from '@tiptap/extension-hard-break';
import { Heading } from '@tiptap/extension-heading';
import { Italic } from '@tiptap/extension-italic';
import { Link } from '@tiptap/extension-link';
import { ListItem } from '@tiptap/extension-list-item';
import { OrderedList } from '@tiptap/extension-ordered-list';
import { Paragraph } from '@tiptap/extension-paragraph';
import { Text } from '@tiptap/extension-text';
import { Table } from '@tiptap/extension-table';
import { TableRow } from '@tiptap/extension-table-row';
import { TableCell } from '@tiptap/extension-table-cell';
import { TableHeader } from '@tiptap/extension-table-header';
import { Image } from '@tiptap/extension-image';
import { TextStyle } from '@tiptap/extension-text-style';
import { Color } from '@tiptap/extension-color';
import { Highlight } from '@tiptap/extension-highlight';
import { TextAlign } from '@tiptap/extension-text-align';
import { Youtube } from '@tiptap/extension-youtube';
import { Underline } from '@tiptap/extension-underline';
import { CodeBlockLowlight } from '@tiptap/extension-code-block-lowlight';
import { UndoRedo } from '@tiptap/extensions';
import { common, createLowlight } from 'lowlight';
import { linkRelAttrs } from '~/utils/internal-link';
import { useNotify } from '~/composables/useNotify';

const lowlight = createLowlight(common);

const props = defineProps<{ modelValue: string; body?: boolean }>();
const emit = defineEmits<{ 'update:modelValue': [value: string] }>();

const notify = useNotify();
const imageInput = ref<HTMLInputElement>();
const sourceInput = ref<HTMLTextAreaElement>();
const sourceMode = ref(false);
const sourceHtml = ref('');
const mainHeadingTag = /<h1[\s/>]/i;
const hasMainHeading = computed(() => mainHeadingTag.test(sourceMode.value ? sourceHtml.value : props.modelValue));

const tablePicker = reactive({ visible: false, x: 0, y: 0, rows: 3, cols: 3 });

// 工具栏、粘贴、URL 自动识别和源码回读共用链接规则。保留 Tiptap 自带的 URI 校验。
const editorLink = Link.extend({
  addAttributes() {
    return { ...this.parent?.(), id: { default: null } };
  },
  renderHTML(args) {
    const attrs = args.HTMLAttributes;
    return this.parent!({ ...args, HTMLAttributes: { ...attrs, ...linkRelAttrs(attrs.href, attrs) } });
  },
}).configure({ HTMLAttributes: { target: null, rel: null } });

// 正文只能创建 H2、H3。单独识别旧 H1，避免打开或保存旧记录时丢失标题与锚点。
const levels: (1 | 2 | 3)[] = props.body ? [2, 3] : [1, 2, 3];
const bodyHeading = Heading.extend({
  addAttributes() {
    return { ...this.parent?.(), id: { default: null } };
  },
  parseHTML() {
    return [...(this.parent?.() ?? []), { tag: 'h1', attrs: { level: 1 } }];
  },
  renderHTML(args) {
    if (args.node.attrs.level === 1) return ['h1', args.HTMLAttributes, 0];
    return this.parent!(args);
  },
}).configure({ levels });

const editor = useEditor({
  content: props.modelValue,
  editorProps: {
    transformPastedHTML(html) {
      if (!props.body || !mainHeadingTag.test(html)) return html;
      const template = document.createElement('template');
      template.innerHTML = html;
      const headings = template.content.querySelectorAll('h1');
      for (const heading of headings) {
        const section = document.createElement('h2');
        for (const attribute of heading.attributes) section.setAttribute(attribute.name, attribute.value);
        section.append(...heading.childNodes);
        heading.replaceWith(section);
      }
      if (headings.length) ElMessage.info('已将粘贴内容的 H1 调整为 H2');
      return template.innerHTML;
    },
  },
  extensions: [
    Document,
    Paragraph,
    Text,
    Bold,
    Italic,
    editorLink,
    props.body ? bodyHeading : Heading.configure({ levels }),
    Blockquote,
    BulletList,
    OrderedList,
    ListItem,
    Code,
    HardBreak,
    UndoRedo,
    Underline,
    Table.configure({ resizable: true }),
    TableRow,
    TableCell,
    TableHeader,
    Image.configure({ allowBase64: false }),
    TextStyle,
    Color,
    Highlight.configure({ multicolor: true }),
    TextAlign.configure({ types: ['heading', 'paragraph'] }),
    Youtube.configure({ controls: true }),
    CodeBlockLowlight.configure({ lowlight }),
  ],
  onUpdate: ({ editor: ed }) => {
    emit('update:modelValue', ed.getHTML());
  },
});

watch(
  () => props.modelValue,
  (val) => {
    if (editor.value && editor.value.getHTML() !== val) {
      editor.value.commands.setContent(val, { emitUpdate: false });
    }
  }
);

const getToken = () => {
  if (import.meta.client) {
    return localStorage.getItem('token') || '';
  }
  return '';
};

const imageDialog = reactive({
  visible: false, saving: false, file: null as File | null, alt: '', decorative: false,
});

const selectImage = (event: Event) => {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  Object.assign(imageDialog, { visible: true, file, alt: '', decorative: false });
};

const editImageAlt = () => {
  const alt = editor.value?.getAttributes('image').alt;
  Object.assign(imageDialog, { visible: true, file: null, alt: alt ?? '', decorative: alt === '' });
};

const saveImage = async () => {
  const { file, decorative, saving } = imageDialog;
  const alt = decorative ? '' : imageDialog.alt.trim();
  if (saving || (!decorative && !alt)) return;
  if (!file) {
    editor.value?.chain().focus().updateAttributes('image', { alt }).run();
    imageDialog.visible = false;
    return;
  }
  // 确认说明后才上传。正文只保存主图和作者填写的说明，变体随展示环境选择。
  imageDialog.saving = true;
  const form = new FormData();
  form.append('file', file);
  try {
    const { data } = await $fetch<{ data: { url: string; width?: number; height?: number } }>('/api/v1/admin/media/upload', {
      method: 'POST',
      headers: { Authorization: `Bearer ${getToken()}` },
      body: form,
    });
    if (!data?.url) throw new Error('缺少图片地址');
    editor.value?.chain().focus().setImage({ src: data.url, alt, width: data.width, height: data.height }).run();
    imageDialog.visible = false;
  } catch {
    ElMessage.error('图片上传失败，请重试');
  } finally {
    imageDialog.saving = false;
  }
};

const openImageUpload = () => {
  imageInput.value?.click();
};

const openLinkDialog = () => {
  const href = window.prompt('链接地址 (https://...)')?.trim();
  if (href) editor.value?.chain().focus().setLink({ href }).run();
};

const openYoutubeDialog = () => {
  const url = window.prompt('YouTube 视频链接');
  if (url) {
    editor.value?.chain().focus().setYoutubeVideo({ src: url }).run();
  }
};

const openTablePicker = (e: MouseEvent) => {
  const btn = e.currentTarget as HTMLElement;
  const rect = btn.getBoundingClientRect();
  tablePicker.x = rect.left;
  tablePicker.y = rect.bottom + 4;
  tablePicker.visible = true;
  tablePicker.rows = 3;
  tablePicker.cols = 3;
};

const insertTable = (rows: number, cols: number) => {
  editor.value?.chain().focus().insertTable({ rows, cols, withHeaderRow: true }).run();
  tablePicker.visible = false;
};

const openSource = async () => {
  sourceHtml.value = editor.value?.getHTML() ?? '';
  sourceMode.value = true;
  await nextTick();
  sourceInput.value?.focus();
};

const applySource = () => {
  const ed = editor.value;
  if (!ed) return;
  if (ed.getHTML() === sourceHtml.value) {
    sourceMode.value = false;
    return;
  }
  if (props.body && hasMainHeading.value) {
    const template = document.createElement('template');
    template.innerHTML = sourceHtml.value;
    if (template.content.querySelectorAll('h1').length > ed.view.dom.querySelectorAll('h1').length) {
      ElMessage.warning('正文不能新增 H1，请改用 H2 或 H3');
      sourceInput.value?.focus();
      return;
    }
  }
  ed.commands.setContent(sourceHtml.value, { emitUpdate: false });
  emit('update:modelValue', ed.getHTML());
  sourceMode.value = false;
};

const confirmSave = async () => {
  if (sourceMode.value) {
    ElMessage.warning('请先应用或取消源码修改');
    sourceInput.value?.focus();
    return false;
  }
  if (!props.body || !hasMainHeading.value) return true;
  return notify.confirm('正文中仍有 H1，确定保留并保存吗？', '检查正文标题').then(() => true, () => false);
};

const editableBody = () => props.body && !sourceMode.value && !editor.value?.isDestroyed ? editor.value : undefined;
defineExpose({ confirmSave, isSourceMode: () => sourceMode.value, editableBody });

type EditorInstance = Editor | undefined;

type ToolbarButton = {
  title: string;
  icon: string;
  action: (editor: EditorInstance, event: MouseEvent) => void;
  isActive?: (editor: EditorInstance) => boolean;
};

const toolbarButtons: ToolbarButton[] = [
  {
    title: '加粗',
    icon: '<b>B</b>',
    action: (e) => e?.chain().focus().toggleBold().run(),
    isActive: (e) => e?.isActive('bold') ?? false,
  },
  {
    title: '斜体',
    icon: '<i>I</i>',
    action: (e) => e?.chain().focus().toggleItalic().run(),
    isActive: (e) => e?.isActive('italic') ?? false,
  },
  {
    title: '下划线',
    icon: '<u>U</u>',
    action: (e) => e?.chain().focus().toggleUnderline().run(),
    isActive: (e) => e?.isActive('underline') ?? false,
  },
  ...levels.map<ToolbarButton>(level => ({
    title: '标题' + level,
    icon: 'H' + level,
    action: (e) => e?.chain().focus().toggleHeading({ level }).run(),
    isActive: (e) => e?.isActive('heading', { level }) ?? false,
  })),
  {
    title: '引用',
    icon: '❝',
    action: (e) => e?.chain().focus().toggleBlockquote().run(),
    isActive: (e) => e?.isActive('blockquote') ?? false,
  },
  {
    title: '无序列表',
    icon: '•',
    action: (e) => e?.chain().focus().toggleBulletList().run(),
    isActive: (e) => e?.isActive('bulletList') ?? false,
  },
  {
    title: '有序列表',
    icon: '1.',
    action: (e) => e?.chain().focus().toggleOrderedList().run(),
    isActive: (e) => e?.isActive('orderedList') ?? false,
  },
  {
    title: '代码块',
    icon: '&lt;&gt;',
    action: (e) => e?.chain().focus().toggleCodeBlock().run(),
    isActive: (e) => e?.isActive('codeBlock') ?? false,
  },
  {
    title: '链接',
    icon: '🔗',
    action: () => openLinkDialog(),
    isActive: (e) => e?.isActive('link') ?? false,
  },
  {
    title: '图片',
    icon: '🖼',
    action: () => openImageUpload(),
  },
  {
    title: '表格',
    icon: '⊞',
    action: (_e, event) => openTablePicker(event),
  },
  {
    title: 'YouTube',
    icon: '▶',
    action: () => openYoutubeDialog(),
  },
  {
    title: '文字颜色',
    icon: '🎨',
    action: (e) => {
      const color = window.prompt('文字颜色 (例如 #e74c3c 或 red)');
      if (color) e?.chain().focus().setColor(color).run();
    },
  },
  {
    title: '高亮',
    icon: '🖍',
    action: (e) => e?.chain().focus().toggleHighlight().run(),
    isActive: (e) => e?.isActive('highlight') ?? false,
  },
  {
    title: '左对齐',
    icon: '⫷',
    action: (e) => e?.chain().focus().setTextAlign('left').run(),
    isActive: (e) => e?.isActive({ textAlign: 'left' }) ?? false,
  },
  {
    title: '居中',
    icon: '≣',
    action: (e) => e?.chain().focus().setTextAlign('center').run(),
    isActive: (e) => e?.isActive({ textAlign: 'center' }) ?? false,
  },
  {
    title: '右对齐',
    icon: '⫸',
    action: (e) => e?.chain().focus().setTextAlign('right').run(),
    isActive: (e) => e?.isActive({ textAlign: 'right' }) ?? false,
  },
  {
    title: '撤销',
    icon: '↩',
    action: (e) => e?.chain().focus().undo().run(),
  },
  {
    title: '重做',
    icon: '↪',
    action: (e) => e?.chain().focus().redo().run(),
  },
];
</script>

<style scoped>
.rich-editor {
  width: 100%;
  min-width: 0;
  border: 1px solid var(--el-border-color);
  border-radius: var(--el-border-radius-base);
  overflow: hidden;
  background: var(--el-bg-color);
}

.editor-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  padding: 6px 8px;
  border-bottom: 1px solid var(--el-border-color-lighter);
  background: var(--el-fill-color-light);
}

.heading-hint {
  padding: 6px 12px;
  color: var(--el-color-warning-dark-2);
  background: var(--el-color-warning-light-9);
  font-size: 13px;
}

.toolbar-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--el-text-color-regular);
  font-size: 13px;
  cursor: pointer;
  transition: all 0.15s;
}

.toolbar-btn:hover {
  background: var(--el-fill-color);
  border-color: var(--el-border-color);
}

.toolbar-btn.active {
  background: var(--el-color-primary-light-9);
  border-color: var(--el-color-primary-light-5);
  color: var(--el-color-primary);
}

.toolbar-divider {
  display: inline-block;
  width: 1px;
  height: 22px;
  margin: 4px 4px 0;
  background: var(--el-border-color);
  align-self: center;
}

.editor-content {
  padding: 12px 16px;
  min-height: 240px;
  max-height: 480px;
  overflow-y: auto;
  font-size: 14px;
  line-height: 1.75;
  color: var(--el-text-color-regular);
}

.editor-content :deep(.ProseMirror) {
  outline: none;
  min-height: 220px;
}

.editor-content :deep(.ProseMirror p.is-editor-empty:first-child::before) {
  content: attr(data-placeholder);
  color: var(--el-text-color-placeholder);
  pointer-events: none;
  float: left;
  height: 0;
}

.editor-content :deep(table) {
  border-collapse: collapse;
  width: 100%;
  margin: 12px 0;
}

.editor-content :deep(th),
.editor-content :deep(td) {
  border: 1px solid var(--el-border-color);
  padding: 8px 12px;
  text-align: left;
  min-width: 60px;
}

.editor-content :deep(th) {
  background: var(--el-fill-color-light);
  font-weight: 600;
}

.editor-content :deep(img) {
  max-width: 100%;
  height: auto;
  border-radius: 4px;
}

.editor-content :deep(blockquote) {
  border-left: 3px solid var(--el-border-color-dark);
  padding-left: 16px;
  color: var(--el-text-color-secondary);
}

.editor-content :deep(pre) {
  background: #1e1e1e;
  color: #d4d4d4;
  border-radius: 6px;
  padding: 16px;
  overflow-x: auto;
}

.editor-content :deep(pre code) {
  background: none;
  color: inherit;
  font-size: 13px;
  font-family: 'Consolas', 'Monaco', 'Courier New', monospace;
}

.editor-source {
  width: 100%;
  min-height: 320px;
  padding: 12px 16px;
  border: none;
  outline: none;
  font-family: 'Consolas', 'Monaco', 'Courier New', monospace;
  font-size: 13px;
  line-height: 1.6;
  color: var(--el-text-color-regular);
  background: var(--el-bg-color);
  resize: vertical;
}

.table-picker-popup {
  position: fixed;
  z-index: 3000;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color);
  border-radius: 6px;
  padding: 8px;
  box-shadow: var(--el-box-shadow-light);
}

.table-picker-grid {
  display: grid;
  grid-template-columns: repeat(6, 24px);
  grid-template-rows: repeat(6, 24px);
  gap: 2px;
}

.grid-cell {
  width: 24px;
  height: 24px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 2px;
  cursor: pointer;
}

.grid-cell.selected {
  background: var(--el-color-primary-light-7);
  border-color: var(--el-color-primary-light-3);
}

.table-picker-label {
  text-align: center;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-top: 4px;
}
</style>
