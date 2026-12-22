<script setup lang="ts">
import "lxgw-wenkai-screen-webfont/lxgwwenkaigbscreen.css";
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { NButton, NDatePicker, NInput, NModal, NSelect } from "naive-ui";
import { useRouter } from "vue-router";
import { ApiError, errorMessage, type Inspiration } from "../../api";
import AppFooter from "../../components/AppFooter.vue";
import { askConfirm } from "../../confirm";
import { message } from "../../notify";
import { useAuthStore } from "../../stores/auth";
import MarkdownEditor from "./MarkdownEditor.vue";
import { markdownExcerpt, renderMarkdown } from "./markdown";
import {
  createInspiration,
  deleteInspiration,
  listInspirations,
  updateInspiration,
} from "./inspiration.api";

const MAX_CONTENT = 5000;
const MAX_TAGS = 8;
const MAX_TAG_LENGTH = 16;

type TagMatchMode = "all" | "any";
type DatePreset = "all" | "7d" | "30d" | "custom";
type SortOption = "updated_desc" | "created_desc" | "created_asc";

const datePresetOptions: { label: string; value: DatePreset }[] = [
  { label: "全部时间", value: "all" },
  { label: "近 7 天更新", value: "7d" },
  { label: "近 30 天更新", value: "30d" },
  { label: "自定义日期", value: "custom" },
];

const sortOptions: { label: string; value: SortOption }[] = [
  { label: "最近更新", value: "updated_desc" },
  { label: "最新创建", value: "created_desc" },
  { label: "最早创建", value: "created_asc" },
];

const auth = useAuthStore();
const router = useRouter();
const items = ref<Inspiration[]>([]);
const loading = ref(true);
const error = ref("");
const query = ref("");
const selectedTags = ref<string[]>([]);
const tagMode = ref<TagMatchMode>("all");
const untaggedOnly = ref(false);
const datePreset = ref<DatePreset>("all");
const dateRange = ref<[number, number] | null>(null);
const sortBy = ref<SortOption>("updated_desc");

const draft = ref("");
const draftTags = ref("");
const saving = ref(false);
const captureEditor = ref<InstanceType<typeof MarkdownEditor> | null>(null);

const editOpen = ref(false);
const editTarget = ref<Inspiration | null>(null);
const editContent = ref("");
const editTags = ref("");
const editSaving = ref(false);

const viewOpen = ref(false);
const viewTarget = ref<Inspiration | null>(null);

const viewHtml = computed(() =>
  viewTarget.value ? renderMarkdown(viewTarget.value.content) : "",
);

const excerptMap = computed(() => {
  const map = new Map<string, string>();
  for (const item of items.value) {
    map.set(item.id, markdownExcerpt(item.content));
  }
  return map;
});

function excerptOf(item: Inspiration): string {
  return excerptMap.value.get(item.id) ?? "";
}

function cardLabel(item: Inspiration): string {
  const plain = excerptOf(item).replace(/\s+/g, " ").trim();
  const text = Array.from(plain).slice(0, 24).join("");
  return `查看碎片：${text}`;
}

let viewport: VisualViewport | null = null;

function syncViewportVars() {
  if (!viewport) return;
  const root = document.documentElement.style;
  root.setProperty("--vvh", `${Math.round(viewport.height)}px`);
  root.setProperty("--vv-offset-top", `${Math.round(viewport.offsetTop)}px`);
}

function trackViewport(active: boolean) {
  if (active) {
    if (viewport || !window.visualViewport) return;
    viewport = window.visualViewport;
    syncViewportVars();
    viewport.addEventListener("resize", syncViewportVars);
    viewport.addEventListener("scroll", syncViewportVars);
    return;
  }
  if (!viewport) return;
  viewport.removeEventListener("resize", syncViewportVars);
  viewport.removeEventListener("scroll", syncViewportVars);
  viewport = null;
  const root = document.documentElement.style;
  root.removeProperty("--vvh");
  root.removeProperty("--vv-offset-top");
}

watch(editOpen, (open) => trackViewport(open));
onBeforeUnmount(() => trackViewport(false));

const allTags = computed<{ name: string; count: number }[]>(() => {
  const counts = new Map<string, number>();
  for (const item of items.value) {
    for (const tag of item.tags) counts.set(tag, (counts.get(tag) ?? 0) + 1);
  }
  return [...counts.entries()]
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name, "zh-CN"));
});

const untaggedCount = computed(
  () => items.value.filter((item) => item.tags.length === 0).length,
);

const keywords = computed(() =>
  query.value
    .trim()
    .split(/\s+/)
    .filter(Boolean),
);

function startOfLocalDay(ms: number): number {
  const d = new Date(ms);
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

function endOfLocalDay(ms: number): number {
  const d = new Date(ms);
  return new Date(
    d.getFullYear(),
    d.getMonth(),
    d.getDate(),
    23,
    59,
    59,
    999,
  ).getTime();
}

function formatDay(ms: number): string {
  const d = new Date(ms);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

const activeDateBounds = computed<{ start: number; end: number } | null>(() => {
  if (datePreset.value === "all") return null;
  const now = Date.now();
  if (datePreset.value === "7d") {
    return {
      start: startOfLocalDay(now - 6 * 86_400_000),
      end: endOfLocalDay(now),
    };
  }
  if (datePreset.value === "30d") {
    return {
      start: startOfLocalDay(now - 29 * 86_400_000),
      end: endOfLocalDay(now),
    };
  }
  if (!dateRange.value) return null;
  const [from, to] = dateRange.value;
  const lo = Math.min(from, to);
  const hi = Math.max(from, to);
  return { start: startOfLocalDay(lo), end: endOfLocalDay(hi) };
});

const dateFilterLabel = computed(() => {
  if (datePreset.value === "7d") return "近 7 天更新";
  if (datePreset.value === "30d") return "近 30 天更新";
  if (datePreset.value === "custom" && dateRange.value) {
    const [from, to] = dateRange.value;
    const lo = Math.min(from, to);
    const hi = Math.max(from, to);
    return `${formatDay(lo)} ~ ${formatDay(hi)}`;
  }
  return "";
});

const hasActiveFilters = computed(
  () =>
    keywords.value.length > 0 ||
    selectedTags.value.length > 0 ||
    untaggedOnly.value ||
    activeDateBounds.value !== null,
);

const visibleItems = computed(() => {
  const lowerKeywords = keywords.value.map((word) => word.toLowerCase());
  const bounds = activeDateBounds.value;

  const filtered = items.value.filter((item) => {
    if (untaggedOnly.value) {
      if (item.tags.length > 0) return false;
    } else if (selectedTags.value.length > 0) {
      if (tagMode.value === "all") {
        if (!selectedTags.value.every((tag) => item.tags.includes(tag))) {
          return false;
        }
      } else if (!selectedTags.value.some((tag) => item.tags.includes(tag))) {
        return false;
      }
    }

    if (bounds) {
      const updatedMs = new Date(item.updatedAt).getTime();
      if (
        Number.isNaN(updatedMs) ||
        updatedMs < bounds.start ||
        updatedMs > bounds.end
      ) {
        return false;
      }
    }

    if (lowerKeywords.length > 0) {
      const haystack = `${item.content} ${item.tags.join(" ")}`.toLowerCase();
      if (!lowerKeywords.every((word) => haystack.includes(word))) {
        return false;
      }
    }

    return true;
  });

  if (sortBy.value === "updated_desc") {
    return [...filtered].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  }
  if (sortBy.value === "created_desc") {
    return [...filtered].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  }
  return [...filtered].sort((a, b) => a.createdAt.localeCompare(b.createdAt));
});

watch(allTags, (tags) => {
  if (selectedTags.value.length === 0) return;
  const available = new Set(tags.map((tag) => tag.name));
  const next = selectedTags.value.filter((tag) => available.has(tag));
  if (next.length !== selectedTags.value.length) {
    selectedTags.value = next;
  }
});

watch(datePreset, (preset) => {
  if (preset !== "custom") {
    dateRange.value = null;
  }
});

function parseTags(value: string): string[] {
  const tags: string[] = [];
  const seen = new Set<string>();
  for (const part of value.split(/[，,]/)) {
    const tag = part.trim();
    if (!tag || seen.has(tag)) continue;
    seen.add(tag);
    tags.push(tag);
  }
  return tags;
}

function validateTags(tags: string[]): boolean {
  if (tags.length > MAX_TAGS) {
    message.error(`标签最多 ${MAX_TAGS} 个`);
    return false;
  }
  const tooLong = tags.find((tag) => [...tag].length > MAX_TAG_LENGTH);
  if (tooLong) {
    message.error(`标签「${tooLong}」不能超过 ${MAX_TAG_LENGTH} 字`);
    return false;
  }
  return true;
}

function redirectIfUnauthorized(cause: unknown): boolean {
  if (cause instanceof ApiError && cause.status === 401) {
    auth.clear();
    void router.replace({ name: "login" });
    return true;
  }
  return false;
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" }).format(
    new Date(value),
  );
}

function cardTime(item: Inspiration): { datetime: string; text: string } {
  if (sortBy.value === "created_desc" || sortBy.value === "created_asc") {
    return { datetime: item.createdAt, text: `创建于 ${date(item.createdAt)}` };
  }
  return { datetime: item.updatedAt, text: date(item.updatedAt) };
}

function isTagSelected(name: string): boolean {
  return selectedTags.value.includes(name);
}

function selectAllTags() {
  selectedTags.value = [];
  tagMode.value = "all";
  untaggedOnly.value = false;
}

function toggleUntagged() {
  if (untaggedOnly.value) {
    untaggedOnly.value = false;
    return;
  }
  selectedTags.value = [];
  untaggedOnly.value = true;
}

function toggleTag(name: string) {
  untaggedOnly.value = false;
  if (selectedTags.value.includes(name)) {
    selectedTags.value = selectedTags.value.filter((tag) => tag !== name);
  } else {
    selectedTags.value = [...selectedTags.value, name];
  }
}

function removeKeyword(word: string) {
  const next = keywords.value.filter((entry) => entry !== word);
  query.value = next.join(" ");
}

function clearDateFilter() {
  datePreset.value = "all";
  dateRange.value = null;
}

function clearFilters() {
  query.value = "";
  selectedTags.value = [];
  tagMode.value = "all";
  untaggedOnly.value = false;
  datePreset.value = "all";
  dateRange.value = null;
}

async function load() {
  error.value = "";
  try {
    items.value = await listInspirations();
  } catch (cause) {
    if (redirectIfUnauthorized(cause)) {
      error.value = "登录已过期，请重新登录";
      return;
    }
    error.value = errorMessage(cause);
  } finally {
    loading.value = false;
  }
}

async function capture() {
  if (saving.value) return;
  const content = draft.value.trim();
  if (!content) return;
  if ([...content].length > MAX_CONTENT) {
    message.error(`正文不能超过 ${MAX_CONTENT} 字`);
    return;
  }
  const tags = parseTags(draftTags.value);
  if (!validateTags(tags)) return;
  saving.value = true;
  try {
    const item = await createInspiration(content, tags);
    items.value = [item, ...items.value];
    draft.value = "";
    draftTags.value = "";
    clearFilters();
    if (sortBy.value === "created_asc") {
      sortBy.value = "updated_desc";
    }
    captureEditor.value?.focusWrite();
    message.success("已收进堆肥堆");
  } catch (cause) {
    if (!redirectIfUnauthorized(cause)) message.error(errorMessage(cause));
  } finally {
    saving.value = false;
  }
}

function openView(item: Inspiration) {
  viewTarget.value = item;
  viewOpen.value = true;
}

function openEdit(item: Inspiration) {
  editTarget.value = item;
  editContent.value = item.content;
  editTags.value = item.tags.join("，");
  editOpen.value = true;
}

function editFromView() {
  const target = viewTarget.value;
  if (!target) return;
  viewOpen.value = false;
  openEdit(target);
}

async function saveEdit() {
  const target = editTarget.value;
  if (!target || editSaving.value) return;
  const content = editContent.value.trim();
  if (!content) return;
  if ([...content].length > MAX_CONTENT) {
    message.error(`正文不能超过 ${MAX_CONTENT} 字`);
    return;
  }
  const tags = parseTags(editTags.value);
  if (!validateTags(tags)) return;
  editSaving.value = true;
  try {
    const updated = await updateInspiration(target.id, content, tags);
    items.value = items.value.map((item) =>
      item.id === updated.id ? updated : item,
    );
    editOpen.value = false;
    message.success("碎片已更新");
  } catch (cause) {
    if (!redirectIfUnauthorized(cause)) message.error(errorMessage(cause));
  } finally {
    editSaving.value = false;
  }
}

async function remove(item: Inspiration) {
  if (
    !(await askConfirm({
      title: "删除这条灵感碎片？",
      message: "删除后不可恢复，请确认不再需要这段记录。",
      confirmLabel: "删除",
      danger: true,
    }))
  )
    return;
  try {
    await deleteInspiration(item.id);
    items.value = items.value.filter((entry) => entry.id !== item.id);
    message.success("碎片已删除");
  } catch (cause) {
    if (!redirectIfUnauthorized(cause)) message.error(errorMessage(cause));
  }
}

onMounted(load);
</script>

<template>
  <main class="workspace inspiration-workspace">
    <div class="workspace-heading inspiration-heading">
      <div>
        <p class="eyebrow">COMPOST / FRAGMENTS</p>
        <h1>灵感碎片<span class="book-count">{{ items.length }}</span></h1>
        <p class="muted">把闪念丢进堆肥堆，让它们在暗处慢慢发酵。</p>
      </div>
    </div>

    <form class="inspiration-capture" @submit.prevent="capture">
      <div class="capture-head">
        <p class="eyebrow">CAPTURE A FLASH</p>
        <span class="capture-hint">一句对话，一个画面，一段情绪</span>
      </div>
      <label class="sr-only" for="fragment-content">灵感正文</label>
      <MarkdownEditor
        ref="captureEditor"
        v-model="draft"
        class="capture-editor"
        placeholder="记下一个念头、一句对话、一个还没成形的画面…"
        :autosize="{ minRows: 3, maxRows: 8 }"
        :maxlength="MAX_CONTENT"
        textarea-id="fragment-content"
        aria-label="灵感正文"
        :disabled="saving"
      />
      <div class="capture-row">
        <NInput
          v-model:value="draftTags"
          placeholder="标签，用逗号分隔（最多 8 个）"
          :maxlength="120"
          :disabled="saving"
          aria-label="标签，用逗号分隔"
        />
        <NButton
          type="primary"
          attr-type="submit"
          :loading="saving"
          :disabled="saving || !draft.trim()"
        >
          收进堆肥堆
        </NButton>
      </div>
    </form>

    <section class="inspiration-query-panel" aria-label="筛选与排序">
      <div class="inspiration-toolbar">
        <h2>
          全部碎片 <span>{{ visibleItems.length }} / {{ items.length }}</span>
        </h2>
        <div class="inspiration-controls">
          <label class="search-box inspiration-search">
            <span class="sr-only">搜索正文或标签，空格分隔多个关键词</span>
            <NInput
              v-model:value="query"
              clearable
              placeholder="搜索正文或标签（空格分隔多词）"
              aria-label="搜索正文或标签"
              :input-props="{ type: 'search' }"
            />
          </label>
          <div class="inspiration-select-group">
            <NSelect
              v-model:value="datePreset"
              class="inspiration-filter-select"
              :options="datePresetOptions"
              aria-label="按时间范围筛选"
            />
            <NSelect
              v-model:value="sortBy"
              class="inspiration-filter-select"
              :options="sortOptions"
              aria-label="排序方式"
            />
          </div>
        </div>
      </div>

      <div v-if="datePreset === 'custom'" class="inspiration-date-row">
        <span class="filter-label">更新时间范围</span>
        <NDatePicker
          v-model:value="dateRange"
          type="daterange"
          clearable
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          class="inspiration-date-picker"
        />
      </div>

      <div
        v-if="allTags.length || untaggedCount > 0 || untaggedOnly"
        class="inspiration-filters"
      >
        <button
          type="button"
          class="tag-filter"
          :class="{ active: selectedTags.length === 0 && !untaggedOnly }"
          @click="selectAllTags"
        >
          全部<span>{{ items.length }}</span>
        </button>
        <button
          v-if="untaggedCount > 0 || untaggedOnly"
          type="button"
          class="tag-filter"
          :class="{ active: untaggedOnly }"
          @click="toggleUntagged"
        >
          无标签<span>{{ untaggedCount }}</span>
        </button>
        <button
          v-for="tag in allTags"
          :key="tag.name"
          type="button"
          class="tag-filter"
          :class="{ active: isTagSelected(tag.name) }"
          :aria-pressed="isTagSelected(tag.name)"
          @click="toggleTag(tag.name)"
        >
          #{{ tag.name }}<span>{{ tag.count }}</span>
        </button>

        <div
          v-if="selectedTags.length >= 2"
          class="tag-mode-switch"
          role="group"
          aria-label="多标签匹配方式"
        >
          <button
            type="button"
            class="tag-mode-button"
            :class="{ active: tagMode === 'all' }"
            :aria-pressed="tagMode === 'all'"
            @click="tagMode = 'all'"
          >
            同时包含
          </button>
          <button
            type="button"
            class="tag-mode-button"
            :class="{ active: tagMode === 'any' }"
            :aria-pressed="tagMode === 'any'"
            @click="tagMode = 'any'"
          >
            满足任一
          </button>
        </div>
      </div>

      <div v-if="hasActiveFilters" class="inspiration-active-filters">
        <span class="filter-label">已选条件</span>
        <div class="active-filter-chips">
          <button
            v-for="word in keywords"
            :key="`kw-${word}`"
            type="button"
            class="active-filter-chip"
            @click="removeKeyword(word)"
          >
            词：{{ word }} <span aria-hidden="true">×</span>
          </button>
          <button
            v-if="untaggedOnly"
            type="button"
            class="active-filter-chip"
            @click="untaggedOnly = false"
          >
            无标签 <span aria-hidden="true">×</span>
          </button>
          <button
            v-for="tag in selectedTags"
            :key="`tag-${tag}`"
            type="button"
            class="active-filter-chip"
            @click="toggleTag(tag)"
          >
            #{{ tag }} <span aria-hidden="true">×</span>
          </button>
          <span v-if="selectedTags.length >= 2" class="active-filter-mode">
            {{ tagMode === "all" ? "同时包含" : "满足任一" }}
          </span>
          <button
            v-if="dateFilterLabel"
            type="button"
            class="active-filter-chip"
            @click="clearDateFilter"
          >
            {{ dateFilterLabel }} <span aria-hidden="true">×</span>
          </button>
        </div>
        <button
          type="button"
          class="text-button active-filter-clear"
          @click="clearFilters"
        >
          清除全部
        </button>
      </div>
    </section>

    <p v-if="error" class="error-message" role="alert">{{ error }}</p>

    <section v-if="loading" class="empty-library">
      <span class="loading-line"></span>
      <p class="muted">正在翻开堆肥堆…</p>
    </section>
    <section v-else-if="items.length === 0" class="empty-fragments">
      <div class="empty-compost" aria-hidden="true"><span>❖</span></div>
      <p class="eyebrow">NOTHING ROTS, EVERYTHING COMPOSTS</p>
      <h2>把第一个闪念<br />丢进堆肥堆。</h2>
      <p class="muted">
        它可以是一句对话、一个画面，或一段没来由的情绪。先记下来，意义可以以后再长出来。
      </p>
    </section>
    <section v-else-if="visibleItems.length === 0" class="empty-search">
      <h2>没有找到匹配的碎片</h2>
      <p class="muted">试试调整关键词、标签或时间范围。</p>
      <button type="button" class="text-button" @click="clearFilters">
        清除全部筛选
      </button>
    </section>
    <section v-else class="inspiration-grid" aria-label="灵感碎片列表">
      <article
        v-for="(item, index) in visibleItems"
        :key="item.id"
        class="inspiration-card inspiration-card-open"
        role="button"
        tabindex="0"
        :aria-label="cardLabel(item)"
        @click="openView(item)"
        @keydown.enter.self.prevent="openView(item)"
        @keydown.space.self.prevent="openView(item)"
      >
        <div class="inspiration-card-head">
          <span class="inspiration-serial"
            >FRAGMENT / {{ String(index + 1).padStart(2, "0") }}</span
          >
        </div>
        <p class="inspiration-content">{{ excerptOf(item) }}</p>
        <div v-if="item.tags.length" class="inspiration-card-tags">
          <button
            v-for="tag in item.tags"
            :key="tag"
            type="button"
            class="inspiration-tag"
            :class="{ active: isTagSelected(tag) }"
            @click.stop="toggleTag(tag)"
          >
            #{{ tag }}
          </button>
        </div>
        <footer class="inspiration-card-footer">
          <time class="inspiration-time" :datetime="cardTime(item).datetime">{{
            cardTime(item).text
          }}</time>
          <div class="inspiration-actions">
            <button
              type="button"
              class="text-button"
              @click.stop="openEdit(item)"
            >
              编辑
            </button>
            <button
              type="button"
              class="text-button inspiration-delete"
              @click.stop="remove(item)"
            >
              删除
            </button>
          </div>
        </footer>
      </article>
    </section>

    <AppFooter note="闪念也会腐熟成养分" />

    <NModal v-model:show="viewOpen" :auto-focus="false">
      <div
        class="modal-panel inspiration-view-dialog"
        aria-labelledby="view-fragment-title"
      >
        <div class="dialog-heading">
          <p class="eyebrow">FRAGMENT IN THE COMPOST</p>
          <button
            class="close-button"
            aria-label="关闭碎片详情"
            @click="viewOpen = false"
          >
            ×
          </button>
        </div>
        <h2 id="view-fragment-title" class="sr-only">灵感碎片详情</h2>
        <template v-if="viewTarget">
          <div
            class="inspiration-view-content inspiration-md"
            v-html="viewHtml"
          ></div>
          <div
            v-if="viewTarget.tags.length"
            class="inspiration-card-tags inspiration-view-tags"
          >
            <span
              v-for="tag in viewTarget.tags"
              :key="tag"
              class="inspiration-tag"
              >#{{ tag }}</span
            >
          </div>
          <footer class="inspiration-view-footer">
            <time class="inspiration-time" :datetime="viewTarget.updatedAt"
              >更新于 {{ date(viewTarget.updatedAt) }}</time
            >
            <NButton type="primary" size="small" @click="editFromView">
              去编辑
            </NButton>
          </footer>
        </template>
      </div>
    </NModal>

    <NModal
      v-model:show="editOpen"
      :mask-closable="!editSaving"
      :close-on-esc="!editSaving"
      :auto-focus="false"
    >
      <div
        class="modal-panel inspiration-edit-dialog"
        aria-labelledby="edit-fragment-title"
      >
        <div class="dialog-heading">
          <p class="eyebrow">EDIT FRAGMENT</p>
          <button
            class="close-button"
            aria-label="关闭编辑"
            :disabled="editSaving"
            @click="editOpen = false"
          >
            ×
          </button>
        </div>
        <h2 id="edit-fragment-title">修改这条碎片</h2>
        <form class="stack dialog-form" @submit.prevent="saveEdit">
          <div class="edit-field">
            <span class="edit-field-label">正文</span>
            <MarkdownEditor
              v-model="editContent"
              class="dialog-editor"
              placeholder="修改这条碎片，支持 Markdown 语法…"
              :maxlength="MAX_CONTENT"
              aria-label="碎片正文"
              :disabled="editSaving"
            />
          </div>
          <label>
            标签 <span class="optional">用逗号分隔</span>
            <NInput
              v-model:value="editTags"
              placeholder="最多 8 个，每个不超过 16 字"
              :maxlength="120"
              :disabled="editSaving"
            />
          </label>
          <div class="dialog-actions">
            <NButton :disabled="editSaving" @click="editOpen = false">
              取消
            </NButton>
            <NButton
              type="primary"
              attr-type="submit"
              :loading="editSaving"
              :disabled="editSaving || !editContent.trim()"
            >
              {{ editSaving ? "正在保存…" : "保存修改" }}
            </NButton>
          </div>
        </form>
      </div>
    </NModal>
  </main>
</template>
