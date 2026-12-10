<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { NButton, NInput, NModal } from "naive-ui";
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

const auth = useAuthStore();
const router = useRouter();
const items = ref<Inspiration[]>([]);
const loading = ref(true);
const error = ref("");
const query = ref("");
const selectedTag = ref<string | null>(null);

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
  const text = Array.from(excerptOf(item)).slice(0, 24).join("");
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

const visibleItems = computed(() => {
  const keyword = query.value.trim().toLowerCase();
  return items.value.filter((item) => {
    if (selectedTag.value && !item.tags.includes(selectedTag.value))
      return false;
    if (!keyword) return true;
    return `${item.content} ${item.tags.join(" ")}`
      .toLowerCase()
      .includes(keyword);
  });
});

watch(allTags, (tags) => {
  if (
    selectedTag.value &&
    !tags.some((tag) => tag.name === selectedTag.value)
  )
    selectedTag.value = null;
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

function toggleTag(name: string) {
  selectedTag.value = selectedTag.value === name ? null : name;
}

function clearFilters() {
  query.value = "";
  selectedTag.value = null;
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
    query.value = "";
    selectedTag.value = null;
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
    items.value = items.value
      .map((item) => (item.id === updated.id ? updated : item))
      .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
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

    <div class="inspiration-toolbar">
      <h2>
        全部碎片 <span>{{ visibleItems.length }} / {{ items.length }}</span>
      </h2>
      <label class="search-box"
        ><span class="sr-only">搜索正文或标签</span
        ><NInput
          v-model:value="query"
          placeholder="搜索正文或标签"
          aria-label="搜索正文或标签"
          :input-props="{ type: 'search' }"
      /></label>
    </div>

    <div v-if="allTags.length" class="inspiration-filters">
      <button
        type="button"
        class="tag-filter"
        :class="{ active: !selectedTag }"
        @click="selectedTag = null"
      >
        全部<span>{{ items.length }}</span>
      </button>
      <button
        v-for="tag in allTags"
        :key="tag.name"
        type="button"
        class="tag-filter"
        :class="{ active: selectedTag === tag.name }"
        @click="toggleTag(tag.name)"
      >
        #{{ tag.name }}<span>{{ tag.count }}</span>
      </button>
    </div>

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
      <p class="muted">试试其他关键词或标签。</p>
      <button class="text-button" @click="clearFilters">清除筛选</button>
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
            @click.stop="toggleTag(tag)"
          >
            #{{ tag }}
          </button>
        </div>
        <footer class="inspiration-card-footer">
          <time class="inspiration-time" :datetime="item.updatedAt">{{
            date(item.updatedAt)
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
