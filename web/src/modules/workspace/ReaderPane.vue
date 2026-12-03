<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import type { ChapterContent } from "../../api";

const props = defineProps<{
  view: ChapterContent | null;
  highlight: { start: number; end: number } | null;
  collapsed: boolean;
  busy: boolean;
  hasPrev: boolean;
  hasNext: boolean;
}>();

const emit = defineEmits<{
  prev: [];
  next: [];
  "toggle-collapse": [];
  "split-at": [offset: number];
}>();

const readerRef = ref<HTMLPreElement>();
const markRef = ref<HTMLElement>();
const splitCandidate = ref<number | null>(null);

const parts = computed(() => {
  const view = props.view;
  if (!view) return null;
  const range = props.highlight;
  if (!range) return { before: view.content, mark: "", after: "" };
  const chars = Array.from(view.content);
  const start = Math.max(0, Math.min(range.start, chars.length));
  const end = Math.max(start, Math.min(range.end, chars.length));
  return {
    before: chars.slice(0, start).join(""),
    mark: chars.slice(start, end).join(""),
    after: chars.slice(end).join(""),
  };
});

function scrollToHighlight(force = true) {
  const content = readerRef.value;
  const mark = markRef.value;
  if (!mark || !content || props.collapsed) return;
  const contentBox = content.getBoundingClientRect();
  const markBox = mark.getBoundingClientRect();
  const markTop = markBox.top - contentBox.top;
  if (!force && markTop >= 0 && markTop + markBox.height <= content.clientHeight)
    return;
  if (content.scrollHeight > content.clientHeight + 1) {
    content.scrollTop += markTop - content.clientHeight / 2 + markBox.height / 2;
  } else {
    mark.scrollIntoView({ block: "center" });
  }
}

watch(
  () => props.view?.chapter.id,
  async () => {
    splitCandidate.value = null;
    await nextTick();
    if (props.highlight) scrollToHighlight();
    else readerRef.value?.scrollTo(0, 0);
  },
);

watch(
  () => props.highlight,
  async () => {
    await nextTick();
    if (props.highlight) scrollToHighlight();
  },
);

function captureSelection() {
  const selection = window.getSelection();
  const pre = readerRef.value;
  if (
    !selection ||
    selection.isCollapsed ||
    selection.rangeCount === 0 ||
    !pre
  ) {
    splitCandidate.value = null;
    return;
  }
  const range = selection.getRangeAt(0);
  if (!pre.contains(range.startContainer)) {
    splitCandidate.value = null;
    return;
  }
  const probe = document.createRange();
  probe.selectNodeContents(pre);
  probe.setEnd(range.startContainer, range.startOffset);
  const offset = Array.from(probe.toString()).length;
  splitCandidate.value = offset > 0 ? offset : null;
}

function splitAtSelection() {
  if (splitCandidate.value === null) return;
  emit("split-at", splitCandidate.value);
  splitCandidate.value = null;
}

function toggle() {
  emit("toggle-collapse");
}
</script>

<template>
  <article class="reader" :class="{ collapsed }">
    <template v-if="view">
      <div class="reader-heading">
        <h3>{{ view.chapter.title }}</h3>
        <div class="reader-heading-meta">
          <span class="muted"
            >{{ view.chapter.charCount.toLocaleString() }} 字</span
          >
          <button
            class="text-button"
            type="button"
            :aria-expanded="!collapsed"
            @click="toggle"
          >
            {{ collapsed ? "展开正文" : "折叠正文" }}
          </button>
        </div>
      </div>
      <div class="reader-nav">
        <button class="text-button" :disabled="busy || !hasPrev" @click="emit('prev')">
          ← 上一章
        </button>
        <button
          class="secondary-button"
          :disabled="busy || splitCandidate === null || collapsed"
          title="在正文中选中文字后，可在选择起点把本章拆成两章"
          @click="splitAtSelection"
        >
          在选择处拆分
        </button>
        <button class="text-button" :disabled="busy || !hasNext" @click="emit('next')">
          下一章 →
        </button>
      </div>
      <pre
        ref="readerRef"
        class="reader-content"
        tabindex="0"
        @mouseup="captureSelection"
        @keyup="captureSelection"
      ><template v-if="parts"><template v-if="highlight">{{ parts.before }}<mark ref="markRef">{{ parts.mark }}</mark>{{ parts.after }}</template><template v-else>{{ parts.before }}</template></template></pre>
    </template>
    <div v-else class="reader-empty">
      <p class="eyebrow">READER</p>
      <h3>从左侧选择章节开始阅读</h3>
    </div>
  </article>
</template>
