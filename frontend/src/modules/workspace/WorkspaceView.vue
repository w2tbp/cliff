<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from "vue";
import { NButton, NInput, NModal } from "naive-ui";
import { useRouter } from "vue-router";
import AnalysisEditDialog from "./components/AnalysisEditDialog.vue";
import AnalysisPanel from "./components/AnalysisPanel.vue";
import ChapterList from "./components/ChapterList.vue";
import ImportPanel from "./components/ImportPanel.vue";
import PreparePanel from "./components/PreparePanel.vue";
import KnowledgePanel from "../knowledge/KnowledgePanel.vue";
import ReportPanel from "../report/ReportPanel.vue";
import StoryboardPanel from "../storyboard/StoryboardPanel.vue";
import { useAnalysisTask } from "./useAnalysisTask";
import { askConfirm } from "../../confirm";
import {
  ApiError,
  request,
  type Book,
  type Chapter,
  type ChapterAnalysis,
  type ChapterContent,
  type CleaningPreview,
  type SearchResult,
  type Source,
  type SplitSuggestion,
} from "../../api";
import { useBooksStore } from "../../stores/books";

const props = defineProps<{ bookId: string }>();
const router = useRouter();
const booksStore = useBooksStore();
const book = ref<Book | null>(null);

const source = ref<Source | null>(null);
const chapters = ref<Chapter[]>([]);
const current = ref<ChapterContent | null>(null);
const loading = ref(true);
const busy = ref(false);
const error = ref("");
const notice = ref("");
const cleaning = ref<CleaningPreview | null>(null);
const selectedLines = ref<Set<number>>(new Set());
const query = ref("");
const results = ref<SearchResult | null>(null);
const mergeIds = ref<Set<string>>(new Set());
const renameTarget = ref<Chapter | null>(null);
const renameTitle = ref("");
const renameOpen = ref(false);
const readerRef = ref<HTMLPreElement>();
const markRef = ref<HTMLElement>();
const splitCandidate = ref<number | null>(null);
const highlight = ref<{ start: number; end: number } | null>(null);
const readerCollapsed = ref(false);
const showBackToTop = ref(false);
const editView = ref<ChapterAnalysis | null>(null);
const knowledgePanel = ref<InstanceType<typeof KnowledgePanel>>();
const reportPanel = ref<InstanceType<typeof ReportPanel>>();
const storyboardPanel = ref<InstanceType<typeof StoryboardPanel>>();
const analysisPanel = ref<InstanceType<typeof AnalysisPanel>>();
const suggestions = ref<SplitSuggestion | null>(null);

const statusLabel = computed(() =>
  !source.value
    ? "待导入原文"
    : chapters.value.length === 0
      ? "待切章"
      : "可阅读",
);

function report(cause: unknown) {
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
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

const {
  showAnalysis,
  task: analysisTask,
  estimate,
  budget: budgetInput,
  chapterAnalysis,
  loadAnalysis,
  loadChapterAnalysis,
  loadEstimate,
  start,
  cancel,
  retry,
  revert,
  resetTask,
  stopPoll,
} = useAnalysisTask({
  bookId: props.bookId,
  current,
  run,
  report,
  error,
  notice,
});

function setStatus(status: Book["status"]) {
  booksStore.updateStatus(props.bookId, status);
  if (book.value) book.value = { ...book.value, status };
}

async function loadBook() {
  try {
    book.value = await request<Book>(`/books/${props.bookId}`);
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

function backToLibrary() {
  void router.push({ name: "library" });
}

async function load() {
  loading.value = true;
  error.value = "";
  try {
    try {
      source.value = await request<Source>(`/books/${props.bookId}/source`);
    } catch (cause) {
      if (!(cause instanceof ApiError && cause.code === "NO_SOURCE"))
        throw cause;
      source.value = null;
    }
    chapters.value = await request<Chapter[]>(`/books/${props.bookId}/chapters`);
  } catch (cause) {
    report(cause);
  } finally {
    loading.value = false;
  }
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
      message: "将替换现有原文，并清除全部章节与人工校正。此操作不可撤销。",
      confirmLabel: "重新导入",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    const form = new FormData();
    form.append("file", file);
    if (encoding !== "auto" && !file.name.toLowerCase().endsWith(".epub"))
      form.append("encoding", encoding);
    if (replace) form.append("replace", "true");
    source.value = await request<Source>(`/books/${props.bookId}/import`, {
      method: "POST",
      body: form,
    });
    chapters.value = [];
    current.value = null;
    cleaning.value = null;
    results.value = null;
    setStatus("imported");
    notice.value = `已导入 ${source.value.filename}（${source.value.encoding}），请核对下方开头内容`;
  });
}

async function previewCleaning() {
  await run(async () => {
    cleaning.value = await request<CleaningPreview>(
      `/books/${props.bookId}/cleaning/preview`,
    );
    selectedLines.value = new Set(cleaning.value.matches.map((m) => m.line));
  });
}

function toggleLine(line: number) {
  const next = new Set(selectedLines.value);
  if (next.has(line)) next.delete(line);
  else next.add(line);
  selectedLines.value = next;
}

async function applyCleaning() {
  await run(async () => {
    const outcome = await request<{ removed: number; source: Source }>(
      `/books/${props.bookId}/cleaning/apply`,
      {
        method: "POST",
        body: JSON.stringify({ lines: [...selectedLines.value] }),
      },
    );
    source.value = outcome.source;
    cleaning.value = null;
    notice.value = `清洗完成，移除 ${outcome.removed} 行；现在可以自动切章`;
  });
}

async function doSplit(resplit: boolean) {
  if (
    resplit &&
    !(await askConfirm({
      title: "重新切分章节？",
      message: "将丢弃全部人工校正（合并、拆分、改题、排序）。此操作不可撤销。",
      confirmLabel: "重新切分",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    const outcome = await request<{ count: number; chapters: Chapter[] }>(
      `/books/${props.bookId}/split`,
      { method: "POST" },
    );
    chapters.value = outcome.chapters;
    current.value = null;
    mergeIds.value = new Set();
    results.value = null;
    setStatus(chapters.value.length > 0 ? "ready" : "imported");
    notice.value = `切章完成，共 ${outcome.count} 章；低置信与异常章节建议人工核对`;
  });
}

async function openChapter(id: string, offset?: number, length?: number) {
  await run(() => loadChapter(id, offset, length));
}

async function loadChapter(id: string, offset?: number, length?: number) {
  current.value = await request<ChapterContent>(
    `/books/${props.bookId}/chapters/${id}/content`,
  );
  splitCandidate.value = null;
  highlight.value =
    offset !== undefined && length
      ? { start: offset, end: offset + length }
      : null;
  // 定位到证据/搜索命中时必须展开正文，否则看不到高亮
  if (highlight.value) readerCollapsed.value = false;
  await nextTick();
  if (highlight.value) scrollToHighlight();
  else readerRef.value?.scrollTo(0, 0);
}

function scrollToHighlight(force = true) {
  const content = readerRef.value;
  const mark = markRef.value;
  if (!mark || !content || readerCollapsed.value) return;
  const contentBox = content.getBoundingClientRect();
  const markBox = mark.getBoundingClientRect();
  const markTop = markBox.top - contentBox.top;
  if (!force && markTop >= 0 && markTop + markBox.height <= content.clientHeight)
    return;
  // 移动端阅读区不内滚，改由页面滚动定位
  if (content.scrollHeight > content.clientHeight + 1) {
    content.scrollTop += markTop - content.clientHeight / 2 + markBox.height / 2;
  } else {
    mark.scrollIntoView({ block: "center" });
  }
}

function toggleReader() {
  readerCollapsed.value = !readerCollapsed.value;
  if (readerCollapsed.value) splitCandidate.value = null;
}

function onWindowScroll() {
  showBackToTop.value = window.scrollY > 480;
}

function backToTop() {
  window.scrollTo({ top: 0, behavior: "smooth" });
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
    chapters.value = await request<Chapter[]>(
      `/books/${props.bookId}/chapters/merge`,
      {
        method: "POST",
        body: JSON.stringify({ ids }),
      },
    );
    mergeIds.value = new Set();
    if (
      current.value &&
      !chapters.value.some((c) => c.id === current.value!.chapter.id)
    )
      current.value = null;
    else if (current.value) await loadChapter(current.value.chapter.id);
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
    const updated = await request<Chapter>(
      `/books/${props.bookId}/chapters/${id}`,
      {
        method: "PATCH",
        body: JSON.stringify({ title: renameTitle.value.trim() }),
      },
    );
    chapters.value = chapters.value.map((c) => (c.id === id ? updated : c));
    if (current.value?.chapter.id === id)
      current.value = { ...current.value, chapter: updated };
    renameOpen.value = false;
  });
}

async function move(chapter: Chapter, direction: -1 | 1) {
  const index = chapters.value.findIndex((c) => c.id === chapter.id);
  const target = index + direction;
  if (target < 0 || target >= chapters.value.length) return;
  const ids = chapters.value.map((c) => c.id);
  [ids[index], ids[target]] = [ids[target], ids[index]];
  await run(async () => {
    chapters.value = await request<Chapter[]>(
      `/books/${props.bookId}/chapters/reorder`,
      { method: "POST", body: JSON.stringify({ ids }) },
    );
  });
}

async function deleteChapter(chapter: Chapter) {
  if (
    !(await askConfirm({
      title: `删除「${chapter.title}」？`,
      message: "对应原文会一并删除，且不可恢复。",
      confirmLabel: "删除章节",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    chapters.value = await request<Chapter[]>(
      `/books/${props.bookId}/chapters/${chapter.id}`,
      { method: "DELETE" },
    );
    if (current.value?.chapter.id === chapter.id) current.value = null;
    else if (current.value) await loadChapter(current.value.chapter.id);
    setStatus(chapters.value.length > 0 ? "ready" : "imported");
    notice.value = "章节已删除";
  });
}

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
  const offset = probe.toString().length;
  splitCandidate.value = offset > 0 ? offset : null;
}

async function splitAtSelection() {
  if (!current.value || splitCandidate.value === null) return;
  const id = current.value.chapter.id;
  const offset = splitCandidate.value;
  await run(async () => {
    chapters.value = await request<Chapter[]>(
      `/books/${props.bookId}/chapters/${id}/split`,
      { method: "POST", body: JSON.stringify({ offset }) },
    );
    notice.value = "已按选择位置拆分为两章";
    await loadChapter(id);
  });
}

async function doSearch() {
  if (!query.value.trim()) return;
  await run(async () => {
    results.value = await request<SearchResult>(
      `/books/${props.bookId}/search?q=${encodeURIComponent(query.value.trim())}`,
    );
  });
}

function step(direction: -1 | 1) {
  if (!current.value) return;
  const index = chapters.value.findIndex(
    (c) => c.id === current.value!.chapter.id,
  );
  const next = chapters.value[index + direction];
  if (next) void openChapter(next.id);
}

async function suggestSplit() {
  await run(async () => {
    suggestions.value = await request<SplitSuggestion>(
      `/books/${props.bookId}/split/suggest`,
      { method: "POST" },
    );
    notice.value = `模型给出 ${suggestions.value.proposals.length} 个章节边界，请核对后应用`;
  });
}

async function applySuggestions() {
  if (!suggestions.value) return;
  if (
    !(await askConfirm({
      title: "应用模型切章？",
      message: `将用 ${suggestions.value.proposals.length} 章方案替换现有章节，当前章节结构会被覆盖。`,
      confirmLabel: "应用切章",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    chapters.value = await request<Chapter[]>(
      `/books/${props.bookId}/split/apply`,
      {
        method: "POST",
        body: JSON.stringify({
          boundaries: suggestions.value!.proposals,
        }),
      },
    );
    suggestions.value = null;
    current.value = null;
    setStatus(chapters.value.length > 0 ? "ready" : "imported");
    notice.value = `模型切章完成，共 ${chapters.value.length} 章`;
  });
}

async function toggleAnalysis() {
  showAnalysis.value = !showAnalysis.value;
  if (showAnalysis.value) {
    await loadAnalysis();
    await loadChapterAnalysis();
  } else {
    stopPoll();
  }
  await nextTick();
  const panel = analysisPanel.value?.$el as HTMLElement | undefined;
  if (panel && panel.getBoundingClientRect().top > window.innerHeight) {
    panel.scrollIntoView({ block: "start" });
  }
  scrollToHighlight(false);
}

function openEvidence(item: { evidence?: { start: number; end: number } }) {
  if (!current.value || !item.evidence) return;
  void openChapter(
    current.value.chapter.id,
    item.evidence.start,
    item.evidence.end - item.evidence.start,
  );
}

function onEditSaved(view: ChapterAnalysis) {
  chapterAnalysis.value = view;
  editView.value = null;
  notice.value = "校正已保存，AI 原版保留可回退";
}

function locateFromKnowledge(chapterId: string, start: number, end: number) {
  void openChapter(chapterId, start, end - start);
}

async function deleteBook() {
  if (busy.value) return;
  if (
    !(await askConfirm({
      title: `删除《${book.value?.title ?? ""}》？`,
      message: "原文、分析结果与知识库会一并删除，且不可恢复。",
      confirmLabel: "删除书籍",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    await request(`/books/${props.bookId}`, { method: "DELETE" });
    void backToLibrary();
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

onMounted(() => {
  window.addEventListener("scroll", onWindowScroll, { passive: true });
  onWindowScroll();
});
onUnmounted(() => window.removeEventListener("scroll", onWindowScroll));

void loadBook();
load();
</script>

<template>
  <main class="workspace">
    <div v-if="!book" class="loading-state" aria-live="polite">
      <span class="loading-line"></span>正在加载书籍…
    </div>
    <section v-else class="book-workspace">
    <div class="workspace-heading">
      <div>
        <button class="text-button" @click="backToLibrary">← 返回书库</button>
        <h1>{{ book?.title }}</h1>
        <p class="muted">
          {{ book?.author || "作者未填写" }} · {{ statusLabel
          }}<template v-if="source">
            · {{ source.charCount.toLocaleString() }} 字</template
          >
        </p>
      </div>
      <button class="text-button" :disabled="busy" @click="deleteBook">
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
      :suggestions="suggestions"
      :cleaning="cleaning"
      :selected-lines="selectedLines"
      @preview-cleaning="previewCleaning"
      @suggest-split="suggestSplit"
      @split="doSplit(false)"
      @apply-suggestions="applySuggestions"
      @dismiss-suggestions="suggestions = null"
      @toggle-line="toggleLine"
      @apply-cleaning="applyCleaning"
      @dismiss-cleaning="cleaning = null"
      @import="(file, encoding) => doImport(file, encoding, true)"
    />

    <section v-else-if="!loading" class="reader-layout">
      <div class="reader-toolbar">
        <form class="search-box" @submit.prevent="doSearch">
          <input
            v-model="query"
            type="search"
            placeholder="书内全文搜索"
            aria-label="书内全文搜索"
            :disabled="busy"
          />
          <button class="secondary-button" type="submit" :disabled="busy">
            搜索
          </button>
        </form>
        <div class="reader-tools">
          <button
            class="secondary-button"
            :disabled="busy || mergeIds.size < 2"
            @click="mergeSelected"
          >
            合并所选（{{ mergeIds.size }}）
          </button>
          <button
            class="secondary-button"
            :class="{ active: showAnalysis }"
            @click="toggleAnalysis"
          >
            AI 拆解
          </button>
          <button class="secondary-button" @click="knowledgePanel?.open()">
            知识库
          </button>
          <button class="secondary-button" @click="storyboardPanel?.open()">
            故事板
          </button>
          <button class="secondary-button" @click="reportPanel?.open()">
            报告与导出
          </button>
          <button class="text-button" :disabled="busy" @click="doSplit(true)">
            重新切分
          </button>
        </div>
      </div>
      <div v-if="results" class="search-results">
        <h3>
          「{{ results.query }}」共 {{ results.total }} 处命中{{
            results.total > results.hits.length
              ? `，显示前 ${results.hits.length} 处`
              : ""
          }}
        </h3>
        <ul>
          <li v-for="(hit, index) in results.hits" :key="index">
            <button
              class="search-hit"
              @click="
                openChapter(hit.chapterId, hit.offset, results.query.length)
              "
            >
              <span class="hit-chapter">{{ hit.chapterTitle }}</span>
              <span class="hit-snippet"
                >{{ hit.snippet.slice(0, hit.matchStart)
                }}<mark>{{
                  hit.snippet.slice(hit.matchStart, hit.matchEnd)
                }}</mark
                >{{ hit.snippet.slice(hit.matchEnd) }}</span
              >
            </button>
          </li>
        </ul>
        <button class="text-button" @click="results = null">清除结果</button>
      </div>
      <div class="reader-columns" :class="{ 'with-analysis': showAnalysis }">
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
        <article class="reader" :class="{ collapsed: readerCollapsed }">
          <template v-if="current">
            <div class="reader-heading">
              <h3>{{ current.chapter.title }}</h3>
              <div class="reader-heading-meta">
                <span class="muted"
                  >{{ current.chapter.charCount.toLocaleString() }} 字</span
                >
                <button
                  class="text-button"
                  type="button"
                  :aria-expanded="!readerCollapsed"
                  @click="toggleReader"
                >
                  {{ readerCollapsed ? "展开正文" : "折叠正文" }}
                </button>
              </div>
            </div>
            <div class="reader-nav">
              <button class="text-button" :disabled="busy" @click="step(-1)">
                ← 上一章
              </button>
              <button
                class="secondary-button"
                :disabled="busy || splitCandidate === null"
                title="在正文中选中文字后，可在选择起点把本章拆成两章"
                @click="splitAtSelection"
              >
                在选择处拆分
              </button>
              <button class="text-button" :disabled="busy" @click="step(1)">
                下一章 →
              </button>
            </div>
            <pre
              ref="readerRef"
              class="reader-content"
              tabindex="0"
              @mouseup="captureSelection"
              @keyup="captureSelection"
            ><template v-if="highlight">{{ current.content.slice(0, highlight.start) }}<mark ref="markRef">{{ current.content.slice(highlight.start, highlight.end) }}</mark>{{ current.content.slice(highlight.end) }}</template><template v-else>{{ current.content }}</template></pre>
          </template>
          <div v-else class="reader-empty">
            <p class="eyebrow">READER</p>
            <h3>从左侧选择章节开始阅读</h3>
          </div>
        </article>
        <AnalysisPanel
          v-if="showAnalysis"
          ref="analysisPanel"
          :current="current"
          :task="analysisTask"
          :analysis="chapterAnalysis"
          :estimate="estimate"
          :budget="budgetInput"
          :busy="busy"
          @update:budget="budgetInput = $event"
          @collapse="toggleAnalysis"
          @cancel="cancel"
          @retry="retry"
          @reset="resetTask"
          @load-estimate="loadEstimate"
          @start="start"
          @edit="editView = chapterAnalysis"
          @revert="revert"
          @open-evidence="openEvidence"
        />
      </div>
    </section>

    <KnowledgePanel
      ref="knowledgePanel"
      :book-id="props.bookId"
      @locate="locateFromKnowledge"
    />
    <ReportPanel
      ref="reportPanel"
      :book-id="props.bookId"
      @locate="(id: string) => void openChapter(id)"
    />
    <StoryboardPanel
      ref="storyboardPanel"
      :book-id="props.bookId"
      :book-title="book?.title ?? ''"
      @locate="(id: string) => void openChapter(id)"
    />
    <AnalysisEditDialog
      :book-id="props.bookId"
      :view="editView"
      @close="editView = null"
      @saved="onEditSaved"
    />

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
            <NButton :disabled="busy" @click="renameOpen = false">
              取消
            </NButton>
            <NButton
              type="primary"
              attr-type="submit"
              :disabled="busy || !renameTitle.trim()"
            >
              保存
            </NButton>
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
