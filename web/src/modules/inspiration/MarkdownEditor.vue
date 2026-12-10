<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import { NInput, type InputInst } from "naive-ui";
import { message } from "../../notify";
import { renderMarkdown } from "./markdown";

const props = withDefaults(
  defineProps<{
    modelValue: string;
    placeholder?: string;
    disabled?: boolean;
    maxlength?: number;
    textareaId?: string;
    ariaLabel?: string;
    autosize?: boolean | { minRows?: number; maxRows?: number };
  }>(),
  {
    placeholder: "",
    disabled: false,
    maxlength: 5000,
    textareaId: undefined,
    ariaLabel: undefined,
    autosize: false,
  },
);

const emit = defineEmits<{ "update:modelValue": [value: string] }>();

type Mode = "write" | "preview";
type ToolKey = "bold" | "italic" | "link" | "list" | "quote";

const mode = ref<Mode>("write");
const inputRef = ref<InputInst | null>(null);

const value = computed({
  get: () => props.modelValue,
  set: (next: string) => emit("update:modelValue", next),
});

const previewHtml = computed(() => renderMarkdown(props.modelValue));
const count = computed(() => [...props.modelValue].length);

const tools: { key: ToolKey; label: string; title: string }[] = [
  { key: "bold", label: "B", title: "加粗" },
  { key: "italic", label: "I", title: "斜体" },
  { key: "link", label: "链接", title: "插入链接" },
  { key: "list", label: "列表", title: "无序列表" },
  { key: "quote", label: "引用", title: "引用" },
];

const inputProps = computed(() => {
  const attrs: Record<string, string> = {};
  if (props.textareaId) attrs.id = props.textareaId;
  if (props.ariaLabel) attrs["aria-label"] = props.ariaLabel;
  return Object.keys(attrs).length ? attrs : undefined;
});

function textarea(): HTMLTextAreaElement | null {
  return inputRef.value?.textareaElRef ?? null;
}

async function applyTool(tool: ToolKey) {
  const el = textarea();
  if (!el || props.disabled || mode.value !== "write") return;
  const source = props.modelValue;
  const start = el.selectionStart ?? source.length;
  const end = el.selectionEnd ?? start;
  const selected = source.slice(start, end);

  let nextValue: string;
  let selectStart: number;
  let selectEnd: number;

  if (tool === "list" || tool === "quote") {
    const prefix = tool === "list" ? "- " : "> ";
    const blockStart = source.lastIndexOf("\n", Math.max(0, start - 1)) + 1;
    const nextBreak = source.indexOf("\n", end);
    const blockEnd = nextBreak === -1 ? source.length : nextBreak;
    const block = source
      .slice(blockStart, blockEnd)
      .split("\n")
      .map((line) => (line.trim() ? `${prefix}${line}` : line))
      .join("\n");
    nextValue = source.slice(0, blockStart) + block + source.slice(blockEnd);
    selectStart = blockStart;
    selectEnd = blockStart + block.length;
  } else if (tool === "link") {
    const label = selected || "链接文字";
    const inserted = `[${label}](url)`;
    nextValue = source.slice(0, start) + inserted + source.slice(end);
    selectStart = start + label.length + 3;
    selectEnd = selectStart + 3;
  } else {
    const mark = tool === "bold" ? "**" : "*";
    const inner = selected || "文字";
    const inserted = `${mark}${inner}${mark}`;
    nextValue = source.slice(0, start) + inserted + source.slice(end);
    if (selected) {
      selectStart = start + inserted.length;
      selectEnd = selectStart;
    } else {
      selectStart = start + mark.length;
      selectEnd = selectStart + inner.length;
    }
  }

  if ([...nextValue].length > props.maxlength) {
    message.warning(`正文不能超过 ${props.maxlength} 字`);
    return;
  }
  value.value = nextValue;
  await nextTick();
  const focused = textarea();
  if (!focused) return;
  focused.focus();
  focused.setSelectionRange(selectStart, selectEnd);
}

function focusWrite() {
  mode.value = "write";
  void nextTick(() => textarea()?.focus());
}

defineExpose({ focusWrite });
</script>

<template>
  <div class="markdown-editor">
    <div class="markdown-editor-bar">
      <div class="markdown-editor-tools" role="toolbar" aria-label="Markdown 快捷工具">
        <button
          v-for="tool in tools"
          :key="tool.key"
          type="button"
          class="markdown-tool"
          :class="`markdown-tool-${tool.key}`"
          :title="tool.title"
          :aria-label="tool.title"
          :disabled="disabled || mode === 'preview'"
          @mousedown.prevent
          @click="applyTool(tool.key)"
        >
          {{ tool.label }}
        </button>
      </div>
      <div class="markdown-editor-modes">
        <button
          type="button"
          class="markdown-mode"
          :class="{ active: mode === 'write' }"
          :aria-pressed="mode === 'write'"
          @click="mode = 'write'"
        >
          编辑
        </button>
        <button
          type="button"
          class="markdown-mode"
          :class="{ active: mode === 'preview' }"
          :aria-pressed="mode === 'preview'"
          @click="mode = 'preview'"
        >
          预览
        </button>
      </div>
    </div>
    <NInput
      v-show="mode === 'write'"
      ref="inputRef"
      v-model:value="value"
      class="markdown-editor-input"
      type="textarea"
      :placeholder="placeholder"
      :autosize="autosize"
      :maxlength="maxlength"
      :input-props="inputProps"
      :resizable="false"
      show-count
      :disabled="disabled"
    />
    <div
      v-show="mode === 'preview'"
      class="markdown-editor-preview inspiration-md"
    >
      <div v-if="!modelValue.trim()" class="markdown-editor-empty">
        还没有内容可预览
      </div>
      <div v-else v-html="previewHtml"></div>
    </div>
    <p class="markdown-editor-hint">
      <span>
        支持 Markdown：<code>**加粗**</code> <code>- 列表</code>
        <code>&gt; 引用</code>，URL 粘贴后自动可点击
      </span>
      <span v-if="mode === 'preview'"
        >{{ count }} / {{ maxlength }}</span
      >
    </p>
  </div>
</template>
