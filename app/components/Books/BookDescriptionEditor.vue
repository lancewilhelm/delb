<script setup lang="ts">
import { nextTick, ref, watch } from 'vue';
import Link from '@tiptap/extension-link';
import StarterKit from '@tiptap/starter-kit';
import { EditorContent, useEditor } from '@tiptap/vue-3';

const props = withDefaults(
  defineProps<{
    modelValue: string;
    placeholder?: string;
  }>(),
  {
    modelValue: '',
    placeholder: 'Description',
  },
);

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void;
}>();

type EditorMode = 'rich' | 'html';
type HtmlEditor = {
  getHTML: () => string;
  isEmpty: boolean;
};

const mode = ref<EditorMode>('rich');

function normalizeModelValue(value: string | null | undefined) {
  return (value ?? '').toString();
}

function getEditorHtml(editor: HtmlEditor | null | undefined) {
  if (!editor || editor.isEmpty) return '';
  return editor.getHTML();
}

function syncFromEditor(editor: HtmlEditor) {
  const html = getEditorHtml(editor);
  if (html === props.modelValue) return;
  emit('update:modelValue', html);
}

function normalizeLinkInput(input: string) {
  const value = input.trim();
  if (!value) return '';

  const lower = value.toLowerCase();
  if (lower.startsWith('javascript:') || lower.startsWith('data:')) return '';

  if (
    /^[a-z][a-z0-9+.-]*:/i.test(value) ||
    value.startsWith('/') ||
    value.startsWith('#')
  ) {
    return value;
  }

  return `https://${value}`;
}

const editor = useEditor({
  content: normalizeModelValue(props.modelValue),
  extensions: [
    StarterKit.configure({
      heading: {
        levels: [2, 3],
      },
      link: false,
    }),
    Link.configure({
      autolink: true,
      linkOnPaste: true,
      openOnClick: false,
    }),
  ],
  editorProps: {
    attributes: {
      class:
        'tiptap prose prose-sm max-w-none min-h-36 px-3 py-2 text-(--contrast-text-color) focus:outline-none',
    },
  },
  onUpdate: ({ editor }) => {
    syncFromEditor(editor);
  },
});

watch(
  () => props.modelValue,
  (value) => {
    const instance = editor.value;
    if (!instance) return;

    const next = normalizeModelValue(value);
    if (getEditorHtml(instance) === next) return;

    instance.commands.setContent(next, { emitUpdate: false });
  },
);

watch(mode, (nextMode) => {
  if (nextMode !== 'rich') return;
  const instance = editor.value;
  if (!instance) return;

  const next = normalizeModelValue(props.modelValue);
  if (getEditorHtml(instance) === next) return;

  instance.commands.setContent(next, { emitUpdate: false });
});

function setMode(nextMode: EditorMode) {
  mode.value = nextMode;
}

function isActive(name: string, attrs?: Record<string, unknown>) {
  return editor.value?.isActive(name, attrs) ?? false;
}

function focusEditor() {
  editor.value?.chain().focus().run();
}

function toggleParagraph() {
  editor.value?.chain().focus().setParagraph().run();
}

function toggleHeading(level: 2 | 3) {
  editor.value?.chain().focus().toggleHeading({ level }).run();
}

function toggleBold() {
  editor.value?.chain().focus().toggleBold().run();
}

function toggleItalic() {
  editor.value?.chain().focus().toggleItalic().run();
}

function toggleBulletList() {
  editor.value?.chain().focus().toggleBulletList().run();
}

function toggleOrderedList() {
  editor.value?.chain().focus().toggleOrderedList().run();
}

function toggleBlockquote() {
  editor.value?.chain().focus().toggleBlockquote().run();
}

const linkEditorOpen = ref(false);
const linkUrlDraft = ref('');
const linkUrlError = ref('');
const linkUrlInput = ref<HTMLInputElement | null>(null);

function editLink() {
  const instance = editor.value;
  if (!instance) return;

  const previousUrl = String(instance.getAttributes('link').href ?? '');
  linkUrlDraft.value = previousUrl || 'https://';
  linkUrlError.value = '';
  linkEditorOpen.value = true;
  void nextTick(() => {
    linkUrlInput.value?.focus();
    linkUrlInput.value?.select();
  });
}

function closeLinkEditor() {
  linkEditorOpen.value = false;
  linkUrlError.value = '';
  editor.value?.commands.focus();
}

function applyLink() {
  const instance = editor.value;
  if (!instance) return;

  const raw = linkUrlDraft.value;
  if (!raw.trim()) {
    instance.chain().focus().extendMarkRange('link').unsetLink().run();
    linkEditorOpen.value = false;
    linkUrlError.value = '';
    return;
  }

  const href = normalizeLinkInput(raw);
  if (!href) {
    linkUrlError.value =
      'Enter a valid link URL (javascript: and data: links are not allowed).';
    return;
  }

  instance.chain().focus().extendMarkRange('link').setLink({ href }).run();
  linkEditorOpen.value = false;
  linkUrlError.value = '';
}

function removeLink() {
  linkEditorOpen.value = false;
  linkUrlError.value = '';
  editor.value?.chain().focus().extendMarkRange('link').unsetLink().run();
}

function clearFormatting() {
  editor.value?.chain().focus().unsetAllMarks().clearNodes().run();
}
</script>

<template>
  <div class="desc-editor-frame">
    <div
      class="desc-toolbar"
      role="toolbar"
      aria-label="Description formatting"
    >
      <div v-if="mode === 'rich'" class="desc-toolbar-groups">
        <div class="desc-toolbar-group" role="group" aria-label="Text style">
          <button
            v-tooltip="'Paragraph'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('paragraph') }"
            title="Paragraph"
            aria-label="Paragraph"
            :aria-pressed="isActive('paragraph') ? 'true' : 'false'"
            @mousedown.prevent="toggleParagraph"
          >
            <Icon name="lucide:pilcrow" class="text-sm" aria-hidden="true" />
          </button>
          <button
            v-tooltip="'Heading 2'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('heading', { level: 2 }) }"
            title="Heading 2"
            aria-label="Heading 2"
            :aria-pressed="isActive('heading', { level: 2 }) ? 'true' : 'false'"
            @mousedown.prevent="toggleHeading(2)"
          >
            <Icon name="lucide:heading-2" class="text-sm" aria-hidden="true" />
          </button>
          <button
            v-tooltip="'Heading 3'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('heading', { level: 3 }) }"
            title="Heading 3"
            aria-label="Heading 3"
            :aria-pressed="isActive('heading', { level: 3 }) ? 'true' : 'false'"
            @mousedown.prevent="toggleHeading(3)"
          >
            <Icon name="lucide:heading-3" class="text-sm" aria-hidden="true" />
          </button>
        </div>

        <span class="desc-sep" aria-hidden="true" />

        <div class="desc-toolbar-group" role="group" aria-label="Formatting">
          <button
            v-tooltip="'Bold'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('bold') }"
            title="Bold"
            aria-label="Bold"
            :aria-pressed="isActive('bold') ? 'true' : 'false'"
            @mousedown.prevent="toggleBold"
          >
            <Icon name="lucide:bold" class="text-sm" aria-hidden="true" />
          </button>
          <button
            v-tooltip="'Italic'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('italic') }"
            title="Italic"
            aria-label="Italic"
            :aria-pressed="isActive('italic') ? 'true' : 'false'"
            @mousedown.prevent="toggleItalic"
          >
            <Icon name="lucide:italic" class="text-sm" aria-hidden="true" />
          </button>
        </div>

        <span class="desc-sep" aria-hidden="true" />

        <div
          class="desc-toolbar-group"
          role="group"
          aria-label="Lists and quote"
        >
          <button
            v-tooltip="'Bullet list'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('bulletList') }"
            title="Bullet list"
            aria-label="Bullet list"
            :aria-pressed="isActive('bulletList') ? 'true' : 'false'"
            @mousedown.prevent="toggleBulletList"
          >
            <Icon name="lucide:list" class="text-sm" aria-hidden="true" />
          </button>
          <button
            v-tooltip="'Numbered list'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('orderedList') }"
            title="Numbered list"
            aria-label="Numbered list"
            :aria-pressed="isActive('orderedList') ? 'true' : 'false'"
            @mousedown.prevent="toggleOrderedList"
          >
            <Icon
              name="lucide:list-ordered"
              class="text-sm"
              aria-hidden="true"
            />
          </button>
          <button
            v-tooltip="'Blockquote'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('blockquote') }"
            title="Blockquote"
            aria-label="Blockquote"
            :aria-pressed="isActive('blockquote') ? 'true' : 'false'"
            @mousedown.prevent="toggleBlockquote"
          >
            <Icon name="lucide:quote" class="text-sm" aria-hidden="true" />
          </button>
        </div>

        <span class="desc-sep" aria-hidden="true" />

        <div
          class="desc-toolbar-group"
          role="group"
          aria-label="Links and reset"
        >
          <button
            v-tooltip="'Add or edit link'"
            type="button"
            class="desc-tool-btn"
            :class="{ 'is-active': isActive('link') || linkEditorOpen }"
            title="Add or edit link"
            aria-label="Add or edit link"
            :aria-pressed="
              isActive('link') || linkEditorOpen ? 'true' : 'false'
            "
            @mousedown.prevent="editLink"
          >
            <Icon name="lucide:link" class="text-sm" aria-hidden="true" />
          </button>
          <button
            v-tooltip="'Remove link'"
            type="button"
            class="desc-tool-btn"
            title="Remove link"
            aria-label="Remove link"
            @mousedown.prevent="removeLink"
          >
            <Icon name="lucide:unlink" class="text-sm" aria-hidden="true" />
          </button>
          <button
            v-tooltip="'Clear formatting'"
            type="button"
            class="desc-tool-btn"
            title="Clear formatting"
            aria-label="Clear formatting"
            @mousedown.prevent="clearFormatting"
          >
            <Icon
              name="lucide:remove-formatting"
              class="text-sm"
              aria-hidden="true"
            />
          </button>
        </div>
      </div>

      <span v-else class="text-xs text-(--ui-muted) px-1.5">
        HTML source mode
      </span>

      <div
        class="desc-mode-switch"
        role="group"
        aria-label="Description editor mode"
      >
        <button
          type="button"
          class="desc-mode-btn"
          :class="{ 'is-active': mode === 'rich' }"
          :aria-pressed="mode === 'rich' ? 'true' : 'false'"
          @click="setMode('rich')"
        >
          Rich text
        </button>
        <button
          type="button"
          class="desc-mode-btn"
          :class="{ 'is-active': mode === 'html' }"
          :aria-pressed="mode === 'html' ? 'true' : 'false'"
          @click="setMode('html')"
        >
          HTML
        </button>
      </div>
    </div>

    <form
      v-if="mode === 'rich' && linkEditorOpen"
      class="desc-link-bar"
      @submit.prevent="applyLink"
      @keydown.esc.stop.prevent="closeLinkEditor"
    >
      <label class="sr-only" for="description-link-url">Link URL</label>
      <input
        id="description-link-url"
        ref="linkUrlInput"
        v-model="linkUrlDraft"
        type="text"
        inputmode="url"
        placeholder="https://example.com"
        class="ui-input flex-1 min-w-44"
        :aria-invalid="linkUrlError ? 'true' : undefined"
      />
      <button type="submit" class="ui-btn ui-btn--primary ui-btn--sm">
        Apply
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--secondary ui-btn--sm"
        @click="removeLink"
      >
        Remove
      </button>
      <button
        type="button"
        class="ui-btn ui-btn--quiet ui-btn--sm"
        @click="closeLinkEditor"
      >
        Cancel
      </button>
      <p
        v-if="linkUrlError"
        role="alert"
        class="w-full text-xs text-(--ui-error-ink)"
      >
        {{ linkUrlError }}
      </p>
    </form>

    <div
      v-if="mode === 'rich'"
      class="description-editor-shell overflow-y-auto"
      @click="focusEditor"
    >
      <EditorContent :editor="editor" />
    </div>

    <textarea
      v-else
      :value="modelValue"
      aria-label="Description HTML source"
      class="description-source w-full h-52 max-h-52 overflow-y-auto px-3 py-2.5 bg-transparent text-sm resize-y border-0 rounded-none"
      :placeholder="placeholder"
      @input="
        emit(
          'update:modelValue',
          ($event.target as HTMLTextAreaElement | null)?.value ?? '',
        )
      "
    />
  </div>
</template>

<style scoped>
.desc-editor-frame {
  border: 1px solid var(--ui-edge);
  border-radius: var(--ui-radius-ctl);
  background: var(--ui-well);
  box-shadow: var(--ui-well-shadow);
  overflow: hidden;
  transition: border-color 120ms var(--ui-ease);
}

.desc-editor-frame:focus-within {
  border-color: var(--ui-edge-strong);
}

.desc-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 5px 7px;
  background: var(--ui-foot);
  border-bottom: 1px solid var(--ui-rule);
}

.desc-toolbar-groups {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
}

.desc-toolbar-group {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}

.desc-sep {
  width: 1px;
  height: 18px;
  margin: 0 4px;
  background: var(--ui-rule);
}

.desc-tool-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 6px;
  background: transparent;
  color: var(--ui-muted);
  cursor: pointer;
  transition:
    background-color 120ms var(--ui-ease),
    border-color 120ms var(--ui-ease),
    color 120ms var(--ui-ease);
}

.desc-tool-btn:hover {
  background: var(--ui-well);
  color: var(--ui-text);
}

.desc-tool-btn.is-active {
  background: var(--ui-sheet);
  border-color: var(--ui-edge);
  color: var(--ui-main);
  box-shadow: var(--ui-lift);
}

.desc-mode-switch {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
  padding: 2px;
  border: 1px solid var(--ui-edge-soft);
  border-radius: 7px;
  background: var(--ui-well);
}

.desc-mode-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 24px;
  padding: 0 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--ui-muted);
  font-size: 0.75rem;
  font-weight: 500;
  cursor: pointer;
  transition:
    background-color 120ms var(--ui-ease),
    color 120ms var(--ui-ease);
}

.desc-mode-btn:hover {
  color: var(--ui-text);
}

.desc-mode-btn.is-active {
  background: var(--ui-sheet);
  color: var(--ui-text);
  box-shadow: var(--ui-lift);
}

:global([data-kindle]) .desc-tool-btn.is-active,
:global([data-kindle]) .desc-mode-btn.is-active {
  background: var(--ui-text);
  border-color: var(--ui-text);
  color: var(--bg-color);
  box-shadow: none;
}

.desc-link-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  background: var(--ui-sheet);
  border-bottom: 1px solid var(--ui-rule);
}

.description-source {
  font-family: 'Paper Mono', var(--font-mono);
}

.description-source:focus:not(:focus-visible) {
  outline: none;
}

.description-editor-shell {
  max-height: 14rem;
}

:deep(.tiptap) {
  min-height: 9rem;
  white-space: pre-wrap;
}

:deep(.tiptap),
:deep(.tiptap p),
:deep(.tiptap li),
:deep(.tiptap blockquote) {
  font-weight: 400;
  line-height: 1.55;
}

:deep(.tiptap p),
:deep(.tiptap ul),
:deep(.tiptap ol),
:deep(.tiptap blockquote) {
  margin: 0.75rem 0;
}

:deep(.tiptap > :first-child) {
  margin-top: 0;
}

:deep(.tiptap > :last-child) {
  margin-bottom: 0;
}

:deep(.tiptap h2) {
  font-size: 1.35rem;
  font-weight: 700;
  line-height: 1.3;
  margin: 1rem 0 0.5rem;
}

:deep(.tiptap h3) {
  font-size: 1.12rem;
  font-weight: 700;
  line-height: 1.35;
  margin: 0.9rem 0 0.5rem;
}

:deep(.tiptap ul),
:deep(.tiptap ol) {
  padding-left: 1.5rem;
}

:deep(.tiptap ul) {
  list-style: disc;
}

:deep(.tiptap ol) {
  list-style: decimal;
}

:deep(.tiptap blockquote) {
  border-left: 3px solid
    color-mix(in srgb, var(--main-color) 40%, var(--contrast-border-color));
  opacity: 0.85;
  padding-left: 0.9rem;
}

:deep(.tiptap strong) {
  color: color-mix(in srgb, var(--contrast-text-color) 92%, black);
  font-weight: 800;
}

:deep(.tiptap em) {
  font-style: italic;
}

:deep(.tiptap a) {
  color: var(--contrast-main-color);
  text-decoration: underline;
}

:deep(.tiptap:focus) {
  outline: none;
}
</style>
