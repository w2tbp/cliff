<script setup lang="ts">
import {
  computed,
  nextTick,
  onMounted,
  onUnmounted,
  ref,
  watch,
} from "vue";
import { NInput, NModal } from "naive-ui";
import { useRouter } from "vue-router";
import { askConfirm } from "../../confirm";
import {
  ApiError,
  errorMessage,
  type Book,
  type Chapter,
  type ChapterContent,
  type CleaningPreview,
  type SourceView,
} from "../../api";
import { useBooksStore } from "../../stores/books";
import { deleteBook as removeBook, getBook } from "../library/books.api";
import AnalysisPanel from "../analysis/AnalysisPanel.vue";
import StoryboardPanel from "../storyboard/StoryboardPanel.vue";
import ChapterList from "./ChapterList.vue";
import ImportPanel from "./ImportPanel.vue";
import PreparePanel from "./PreparePanel.vue";
import ReaderPane from "./ReaderPane.vue";
import {
  applyCleaning,
  deleteChapter as removeChapter,
  getChapterContent,
  getSource,
  importSource,
  listChapters,
  mergeChapters,
  previewCleaning,
  renameChapter,
  reorderChapters,
  splitChapter,
  splitChapters,
} from "./manuscript.api";

const props = defineProps<{ bookId: string }>();
const router = useRouter();
const booksStore = useBooksStore();

const book = ref<Book | null>(null);
const source = ref<SourceView | null>(null);
const chapters = ref<Chapter[]>([]);
const current = ref<ChapterContent | null>(null);
const highlight = ref<{ start: number; end: number } | null>(null);
const readerCollapsed = ref(false);
const mergeIds = ref<Set<string>>(new Set());
const cleaning = ref<CleaningPreview | null>(null);
const selectedLines = ref<Set<number>>(new Set());
const loading = ref(true);
const busy = ref(false);
const error = ref("");
const notice = ref("");
const activeTab = ref<"read" | "analysis" | "storyboard">("read");
const importOpen = ref(false);
const renameOpen = ref(false);
const renameTarget = ref<Chapter | null>(null);
const renameTitle = ref("");
const showBackToTop = ref(false);

const statusLabel = computed(() =>
  !source.value
    ? "待导入原文"
    : chapters.value.length === 0
      ? "待切章"
      : "可阅读",
);
const currentIndex = computed(() =>
  current.value
    ? chapters.value.findIndex((chapter) => chapter.id === current.value!.chapter.id)
    : -1,
);

function report(cause: unknown) {
  error.value = errorMessage(cause);
}

async function run(action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  notice.value = "";
  try {
    await action();
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

function setStatus(status: Book["status"]) {
  booksStore.updateStatus(props.bookId, status);
  if (book.value) book.value = { ...book.value, status };
}

async function loadBook() {
  try {
    book.value = await getBook(props.bookId);
    booksStore.replace(book.value);
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 401) {
      void router.replace({ name: "login" });
      return;
    }
    if (cause instanceof ApiError && cause.status === 404) {
      void router.replace({ name: "library" });
      return;
    }
    report(cause);
  }
}

async function loadChapter(id: string, offset?: number, length?: number) {
  const view = await getChapterContent(props.bookId, id);
  current.value = view;
  highlight.value =
    offset !== undefined && length ? { start: offset, end: offset + length } : null;
  if (highlight.value) readerCollapsed.value = false;
}

async function openChapter(id: string, offset?: number, length?: number) {
  await run(() => loadChapter(id, offset, length));
}

async function locateInReader(chapterId: string, start: number, end: number) {
  activeTab.value = "read";
  await nextTick();
  await openChapter(chapterId, start, end - start);
}

async function openFromTab(chapterId: string) {
  activeTab.value = "read";
  await nextTick();
  await openChapter(chapterId);
}

async function load() {
  loading.value = true;
  error.value = "";
  try {
    try {
      source.value = await getSource(props.bookId);
    } catch (cause) {
      if (!(cause instanceof ApiError && cause.code === "NO_SOURCE")) throw cause;
      source.value = null;
    }
    chapters.value = await listChapters(props.bookId);
    if (chapters.value.length > 0) await loadChapter(chapters.value[0].id);
  } catch (cause) {
    report(cause);
  } finally {
    loading.value = false;
  }
}

async function initialize() {
  book.value = null;
  source.value = null;
  chapters.value = [];
  current.value = null;
  highlight.value = null;
  cleaning.value = null;
  mergeIds.value = new Set();
  activeTab.value = "read";
  await loadBook();
  await load();
}

async function doImport(file: File | null, encoding: string, replace: boolean) {
  if (!file) {
    error.value = "请先选择 .txt、.md 或 .epub 文件";
    return;
  }
  if (
    replace &&
    !(await askConfirm({
      title: "重新导入原文？",
      message: "将替换现有原文，并清除全部章节、场景拆解与故事板。此操作不可撤销。",
      confirmLabel: "重新导入",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    source.value = await importSource(props.bookId, file, encoding, replace);
    chapters.value = [];
    current.value = null;
    highlight.value = null;
    cleaning.value = null;
    mergeIds.value = new Set();
    importOpen.value = false;
    activeTab.value = "read";
    setStatus("imported");
    notice.value = `已导入 ${source.value.filename}（${source.value.encoding}），请核对开头内容并切章`;
  });
}

async function doPreviewCleaning() {
  await run(async () => {
    cleaning.value = await previewCleaning(props.bookId);
    selectedLines.value = new Set(cleaning.value.matches.map((m) => m.line));
  });
}

function toggleLine(line: number) {
  const next = new Set(selectedLines.value);
  if (next.has(line)) next.delete(line);
  else next.add(line);
  selectedLines.value = next;
}

async function doApplyCleaning() {
  await run(async () => {
    const outcome = await applyCleaning(props.bookId, [...selectedLines.value]);
    source.value = outcome.source;
    chapters.value = [];
    current.value = null;
    highlight.value = null;
    cleaning.value = null;
    activeTab.value = "read";
    setStatus("imported");
    notice.value = `清洗完成，移除 ${outcome.removed} 行；章节已清空，请重新切章`;
  });
}

async function doSplit(resplit: boolean) {
  if (
    resplit &&
    !(await askConfirm({
      title: "重新切分章节？",
      message: "将丢弃全部章节与人工校正，并导致场景拆解和故事板失效。此操作不可撤销。",
      confirmLabel: "重新切分",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    const outcome = await splitChapters(props.bookId);
    chapters.value = outcome.chapters;
    current.value = null;
    highlight.value = null;
    mergeIds.value = new Set();
    activeTab.value = "read";
    setStatus(chapters.value.length > 0 ? "ready" : "imported");
    notice.value = `切章完成，共 ${outcome.count} 章；低置信与异常章节建议人工核对`;
    if (chapters.value.length > 0) await loadChapter(chapters.value[0].id);
  });
}

function toggleMerge(id: string) {
  const next = new Set(mergeIds.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  mergeIds.value = next;
}

async function mergeSelected() {
  const ids = chapters.value
    .filter((chapter) => mergeIds.value.has(chapter.id))
    .map((chapter) => chapter.id);
  await run(async () => {
    chapters.value = await mergeChapters(props.bookId, ids);
    mergeIds.value = new Set();
    if (
      current.value &&
      !chapters.value.some((chapter) => chapter.id === current.value!.chapter.id)
    )
      current.value = null;
    else if (current.value) await loadChapter(current.value.chapter.id);
    setStatus("ready");
    notice.value = "已合并所选章节";
  });
}

function startRename(chapter: Chapter) {
  renameTarget.value = chapter;
  renameTitle.value = chapter.title;
  renameOpen.value = true;
}

async function submitRename() {
  if (!renameTarget.value || !renameTitle.value.trim()) return;
  const id = renameTarget.value.id;
  await run(async () => {
    const updated = await renameChapter(props.bookId, id, renameTitle.value.trim());
    chapters.value = chapters.value.map((chapter) =>
      chapter.id === id ? updated : chapter,
    );
    if (current.value?.chapter.id === id)
      current.value = { ...current.value, chapter: updated };
    renameOpen.value = false;
  });
}

async function move(chapter: Chapter, direction: -1 | 1) {
  const index = chapters.value.findIndex((item) => item.id === chapter.id);
  const target = index + direction;
  if (target < 0 || target >= chapters.value.length) return;
  const ids = chapters.value.map((item) => item.id);
  [ids[index], ids[target]] = [ids[target], ids[index]];
  await run(async () => {
    chapters.value = await reorderChapters(props.bookId, ids);
  });
}

async function deleteChapter(chapter: Chapter) {
  if (
    !(await askConfirm({
      title: `删除「${chapter.title}」？`,
      message: "对应原文会一并删除，且不可恢复；该章的场景拆解与故事板将失效。",
      confirmLabel: "删除章节",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    chapters.value = await removeChapter(props.bookId, chapter.id);
    if (current.value?.chapter.id === chapter.id) current.value = null;
    else if (current.value) await loadChapter(current.value.chapter.id);
    if (chapters.value.length === 0) {
      activeTab.value = "read";
      setStatus("imported");
    }
    notice.value = "章节已删除";
  });
}

async function splitAt(offset: number) {
  if (!current.value) return;
  const id = current.value.chapter.id;
  await run(async () => {
    chapters.value = await splitChapter(props.bookId, id, offset);
    setStatus("ready");
    notice.value = "已按选择位置拆分为两章";
    await loadChapter(id);
  });
}

function step(direction: -1 | 1) {
  const index = currentIndex.value;
  if (index < 0) return;
  const next = chapters.value[index + direction];
  if (next) void openChapter(next.id);
}

function toggleReader() {
  readerCollapsed.value = !readerCollapsed.value;
}

async function switchTab(tab: "read" | "analysis" | "storyboard") {
  activeTab.value = tab;
  if (tab === "read" && !current.value && chapters.value.length > 0)
    await openChapter(chapters.value[0].id);
}

async function deleteBook() {
  if (busy.value) return;
  if (
    !(await askConfirm({
      title: `删除《${book.value?.title ?? ""}》？`,
      message: "原文、章节、场景拆解与故事板会一并删除，且不可恢复。",
      confirmLabel: "删除书籍",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    await removeBook(props.bookId);
    booksStore.reset();
    void router.push({ name: "library" });
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

function onWindowScroll() {
  showBackToTop.value = window.scrollY > 480;
}

function backToTop() {
  window.scrollTo({ top: 0, behavior: "smooth" });
}

watch(
  () => props.bookId,
  () => void initialize(),
);

onMounted(() => {
  window.addEventListener("scroll", onWindowScroll, { passive: true });
  onWindowScroll();
  void initialize();
});

onUnmounted(() => window.removeEventListener("scroll", onWindowScroll));
</script>

<template>
  <main class="workspace">
    <div v-if="!book" class="loading-state" aria-live="polite">
      <span class="loading-line"></span>正在加载书籍…
    </div>
    <section v-else class="book-workspace">
      <div class="workspace-heading">
        <div>
          <button class="text-button" @click="router.push({ name: 'library' })">
            ← 返回书库
          </button>
          <h1>{{ book.title }}</h1>
          <p class="muted">
            {{ book.author || "作者未填写" }} · {{ statusLabel
            }}<template v-if="source">
              · {{ source.charCount.toLocaleString() }} 字{{
                source.cleaned ? " · 已清洗" : ""
              }}</template
            >
          </p>
        </div>
        <button class="text-button danger" :disabled="busy" @click="deleteBook">
          删除书籍
        </button>
      </div>

      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <p v-if="notice" class="success-message" role="status">{{ notice }}</p>
      <p v-if="loading" class="muted" aria-live="polite">正在加载书籍…</p>

      <ImportPanel
        v-if="!loading && !source"
        :busy="busy"
        @import="(file, encoding) => doImport(file, encoding, false)"
      />

      <PreparePanel
        v-else-if="!loading && chapters.length === 0"
        :busy="busy"
        :source="source!"
        :cleaning="cleaning"
        :selected-lines="selectedLines"
        @preview-cleaning="doPreviewCleaning"
        @split="doSplit(false)"
        @toggle-line="toggleLine"
        @apply-cleaning="doApplyCleaning"
        @dismiss-cleaning="cleaning = null"
        @import="(file, encoding) => doImport(file, encoding, true)"
      />

      <template v-else-if="!loading">
        <nav class="workspace-tabs" role="tablist" aria-label="工作台视图">
          <button
            class="workspace-tab"
            role="tab"
            :aria-selected="activeTab === 'read'"
            :class="{ active: activeTab === 'read' }"
            @click="switchTab('read')"
          >
            阅读
          </button>
          <button
            class="workspace-tab"
            role="tab"
            :aria-selected="activeTab === 'analysis'"
            :class="{ active: activeTab === 'analysis' }"
            @click="switchTab('analysis')"
          >
            场景分析
          </button>
          <button
            class="workspace-tab"
            role="tab"
            :aria-selected="activeTab === 'storyboard'"
            :class="{ active: activeTab === 'storyboard' }"
            @click="switchTab('storyboard')"
          >
            故事板
          </button>
          <span class="toolbar-spacer"></span>
          <span class="workspace-tab-actions">
            <button
              class="text-button"
              :disabled="busy"
              @click="importOpen = true"
            >
              重新导入
            </button>
            <button class="text-button" :disabled="busy" @click="doSplit(true)">
              重新切分
            </button>
          </span>
        </nav>

        <div v-if="activeTab === 'read'" class="reader-layout">
          <div class="reader-toolbar">
            <div class="reader-tools">
              <button
                class="secondary-button"
                :disabled="busy || mergeIds.size < 2"
                @click="mergeSelected"
              >
                合并所选（{{ mergeIds.size }}）
              </button>
            </div>
            <span class="board-hint"
              >勾选相邻章节可合并；在正文中选中文字可在选择处拆分</span
            >
          </div>
          <div class="reader-columns">
            <ChapterList
              :chapters="chapters"
              :current-id="current?.chapter.id ?? null"
              :busy="busy"
              :merge-ids="mergeIds"
              @open="openChapter"
              @toggle-merge="toggleMerge"
              @move="move"
              @rename="startRename"
              @remove="deleteChapter"
            />
            <ReaderPane
              :view="current"
              :highlight="highlight"
              :collapsed="readerCollapsed"
              :busy="busy"
              :has-prev="currentIndex > 0"
              :has-next="currentIndex >= 0 && currentIndex < chapters.length - 1"
              @prev="step(-1)"
              @next="step(1)"
              @toggle-collapse="toggleReader"
              @split-at="splitAt"
            />
          </div>
        </div>

        <AnalysisPanel
          v-else-if="activeTab === 'analysis'"
          :book-id="props.bookId"
          :chapters="chapters"
          @locate="locateInReader"
        />

        <StoryboardPanel
          v-else
          :book-id="props.bookId"
          :book-title="book.title"
          @locate="openFromTab"
        />
      </template>

      <NModal
        v-model:show="importOpen"
        :mask-closable="!busy"
        :close-on-esc="!busy"
        :auto-focus="false"
      >
        <div class="modal-panel reimport-dialog" aria-labelledby="reimport-title">
          <div class="dialog-heading">
            <p class="eyebrow">REIMPORT MANUSCRIPT</p>
            <button
              class="close-button"
              aria-label="关闭重新导入"
              :disabled="busy"
              @click="importOpen = false"
            >
              ×
            </button>
          </div>
          <h2 id="reimport-title">重新导入原文</h2>
          <p class="muted">
            替换原文会清除全部章节、场景拆解与故事板，请确认已无需要保留的校正。
          </p>
          <ImportPanel
            :busy="busy"
            @import="(file, encoding) => doImport(file, encoding, true)"
          />
        </div>
      </NModal>

      <NModal
        v-model:show="renameOpen"
        :mask-closable="!busy"
        :close-on-esc="!busy"
        :auto-focus="false"
      >
        <div class="modal-panel" aria-labelledby="rename-title">
          <div class="dialog-heading">
            <p class="eyebrow">RENAME CHAPTER</p>
            <button
              class="close-button"
              aria-label="关闭改题"
              :disabled="busy"
              @click="renameOpen = false"
            >
              ×
            </button>
          </div>
          <h2 id="rename-title">修改章节标题</h2>
          <form class="stack dialog-form" @submit.prevent="submitRename">
            <label
              >标题
              <NInput
                v-model:value="renameTitle"
                :input-props="{ maxlength: 120, required: true }"
                :disabled="busy"
              />
            </label>
            <div class="dialog-actions">
              <button
                type="button"
                class="secondary-button"
                :disabled="busy"
                @click="renameOpen = false"
              >
                取消</button
              ><button
                class="primary-button"
                type="submit"
                :disabled="busy || !renameTitle.trim()"
              >
                保存
              </button>
            </div>
          </form>
        </div>
      </NModal>
    </section>
    <button
      v-if="showBackToTop"
      class="back-to-top"
      type="button"
      aria-label="返回顶部"
      @click="backToTop"
    >
      ↑
    </button>
  </main>
</template>
