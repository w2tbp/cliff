<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from "vue";
import { NButton, NInput, NModal } from "naive-ui";
import { useRouter } from "vue-router";
import AnalysisEditDialog from "./components/AnalysisEditDialog.vue";
import KnowledgePanel from "../knowledge/KnowledgePanel.vue";
import ReportPanel from "../report/ReportPanel.vue";
import StoryboardPanel from "../storyboard/StoryboardPanel.vue";
import StrengthMeter from "./components/StrengthMeter.vue";
import { askConfirm } from "../../confirm";
import {
  ApiError,
  request,
  type AnalysisChapterRow,
  type AnalysisEstimate,
  type AnalysisTask,
  type Book,
  type Chapter,
  type ChapterAnalysis,
  type ChapterContent,
  type ClaimItem,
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
const encoding = ref("auto");
const fileInput = ref<HTMLInputElement>();
const pickedName = ref("");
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
const showAnalysis = ref(false);
const analysisTask = ref<AnalysisTask | null>(null);
const analysisRows = ref<AnalysisChapterRow[]>([]);
const estimate = ref<AnalysisEstimate | null>(null);
const budgetInput = ref<string | number>("");
const chapterAnalysis = ref<ChapterAnalysis | null>(null);
const editView = ref<ChapterAnalysis | null>(null);
const knowledgePanel = ref<InstanceType<typeof KnowledgePanel>>();
const reportPanel = ref<InstanceType<typeof ReportPanel>>();
const storyboardPanel = ref<InstanceType<typeof StoryboardPanel>>();
const analysisPanel = ref<HTMLElement>();
const suggestions = ref<SplitSuggestion | null>(null);
let pollTimer: number | undefined;

const statusLabel = computed(() =>
  !source.value
    ? "待导入原文"
    : chapters.value.length === 0
      ? "待切章"
      : "可阅读",
);
const confidenceLabel: Record<Chapter["confidence"], string> = {
  high: "高置信",
  medium: "中置信",
  low: "低置信",
  manual: "已校正",
  model: "模型切章",
};
const taskStatusLabel: Record<AnalysisTask["status"], string> = {
  running: "运行中",
  completed: "已完成",
  partial_failed: "部分失败",
  cancelled: "已取消",
  interrupted: "已中断",
  budget_stopped: "达预算上限",
};
const claimTypeLabel: Record<string, string> = {
  fact: "事实",
  inference: "推断",
  evaluation: "评价",
};
const functionClassMap: Record<string, string> = {
  铺垫: "fn-setup",
  升级: "fn-rise",
  推进: "fn-rise",
  转折: "fn-turn",
  高潮: "fn-climax",
  过渡: "fn-bridge",
  收束: "fn-payoff",
  回收: "fn-payoff",
};
const functionCodeMap: Record<string, string> = {
  铺垫: "SETUP",
  升级: "RISE",
  推进: "PUSH",
  转折: "TURN",
  高潮: "CLIMAX",
  过渡: "BRIDGE",
  收束: "CLOSE",
  回收: "PAYOFF",
};

function functionClass(value: string): string {
  return functionClassMap[value] ?? "fn-default";
}

function functionCode(value: string): string {
  return functionCodeMap[value] ?? "NOTE";
}

function claimClass(item: ClaimItem): string {
  return item.unsupported ? "unsupported" : (item.claimType ?? "fact");
}

const taskProgress = computed(() => {
  const task = analysisTask.value;
  if (!task || task.totalChapters === 0) return 0;
  return Math.round((task.doneChapters / task.totalChapters) * 100);
});

function report(cause: unknown) {
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
}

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

function onPickFile() {
  pickedName.value = fileInput.value?.files?.[0]?.name ?? "";
}

function pickedFile(): File | null {
  const file = fileInput.value?.files?.[0];
  if (!file) {
    error.value = "请先选择 .txt、.md 或 .epub 文件";
    return null;
  }
  return file;
}

async function doImport(replace: boolean) {
  const file = pickedFile();
  if (!file) return;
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
    if (encoding.value !== "auto" && !file.name.toLowerCase().endsWith(".epub"))
      form.append("encoding", encoding.value);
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
  await nextTick();
  if (highlight.value) scrollToHighlight();
  else readerRef.value?.scrollTo(0, 0);
}

function scrollToHighlight(force = true) {
  const content = readerRef.value;
  const mark = markRef.value;
  if (!mark || !content) return;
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

function schedulePoll() {
  window.clearTimeout(pollTimer);
  if (analysisTask.value?.status === "running") {
    pollTimer = window.setTimeout(() => void loadAnalysis(true), 3000);
  }
}

async function loadAnalysis(silent = false) {
  const previousStatus = analysisTask.value?.status;
  try {
    const data = await request<{
      task: AnalysisTask | null;
      chapters: AnalysisChapterRow[];
    }>(`/books/${props.bookId}/analysis`);
    analysisTask.value = data.task;
    analysisRows.value = data.chapters;
    if (
      previousStatus === "running" &&
      analysisTask.value?.status !== "running"
    )
      await loadChapterAnalysis();
  } catch (cause) {
    if (!silent) report(cause);
  }
  schedulePoll();
}

async function loadChapterAnalysis() {
  chapterAnalysis.value = null;
  if (!showAnalysis.value || !current.value) return;
  try {
    chapterAnalysis.value = await request<ChapterAnalysis>(
      `/books/${props.bookId}/analysis/chapters/${current.value.chapter.id}`,
    );
  } catch (cause) {
    if (!(cause instanceof ApiError && cause.code === "ANALYSIS_NOT_FOUND"))
      report(cause);
  }
}

async function toggleAnalysis() {
  showAnalysis.value = !showAnalysis.value;
  if (showAnalysis.value) {
    await loadAnalysis();
    await loadChapterAnalysis();
  } else {
    window.clearTimeout(pollTimer);
  }
  await nextTick();
  const panel = analysisPanel.value;
  if (panel && panel.getBoundingClientRect().top > window.innerHeight) {
    panel.scrollIntoView({ block: "start" });
  }
  scrollToHighlight(false);
}

async function loadEstimate() {
  await run(async () => {
    estimate.value = await request<AnalysisEstimate>(
      `/books/${props.bookId}/analysis/estimate`,
      { method: "POST" },
    );
  });
}

async function startAnalysis() {
  const raw = String(budgetInput.value ?? "").trim();
  const budget = raw ? Number(raw) : null;
  if (budget !== null && (!Number.isFinite(budget) || budget <= 0)) {
    error.value = "预算需为正数（元）";
    return;
  }
  await run(async () => {
    analysisTask.value = await request<AnalysisTask>(
      `/books/${props.bookId}/analysis/start`,
      { method: "POST", body: JSON.stringify({ budget }) },
    );
    notice.value = "分析任务已启动，可离开页面，进度会持续保存";
    await loadAnalysis();
  });
}

async function cancelAnalysis() {
  if (!analysisTask.value) return;
  await run(async () => {
    analysisTask.value = await request<AnalysisTask>(
      `/books/${props.bookId}/analysis/${analysisTask.value!.id}/cancel`,
      { method: "POST" },
    );
    notice.value = "任务已取消，已完成结果保留";
    await loadAnalysis();
  });
}

async function retryAnalysis() {
  if (!analysisTask.value) return;
  await run(async () => {
    analysisTask.value = await request<AnalysisTask>(
      `/books/${props.bookId}/analysis/${analysisTask.value!.id}/retry`,
      { method: "POST" },
    );
    notice.value = "已重新执行未完成章节";
    await loadAnalysis();
  });
}

function openEvidence(item: { evidence?: { start: number; end: number } }) {
  if (!current.value || !item.evidence) return;
  void openChapter(
    current.value.chapter.id,
    item.evidence.start,
    item.evidence.end - item.evidence.start,
  );
}

async function revertEdit() {
  if (!current.value) return;
  if (
    !(await askConfirm({
      title: "回退人工校正？",
      message: "本章将恢复为 AI 原版结果，当前人工修改会丢失。",
      confirmLabel: "回退校正",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    await request(
      `/books/${props.bookId}/analysis/chapters/${current.value!.chapter.id}/edit`,
      { method: "DELETE" },
    );
    notice.value = "已回退到 AI 原版结果";
    await loadChapterAnalysis();
  });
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

watch(
  () => current.value?.chapter.id,
  () => void loadChapterAnalysis(),
);

onUnmounted(() => window.clearTimeout(pollTimer));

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

    <section v-if="!loading && !source" class="import-panel">
      <p class="eyebrow">IMPORT MANUSCRIPT</p>
      <h2>导入原文</h2>
      <p class="muted">支持 .txt / .md / .epub，最大 20 MiB，编码自动识别。</p>
      <div class="import-controls">
        <label class="file-picker" :class="{ disabled: busy }">
          <input
            ref="fileInput"
            type="file"
            accept=".txt,.md,.epub"
            aria-label="选择原文文件"
            :disabled="busy"
            @change="onPickFile"
          />
          <span class="file-picker-button" aria-hidden="true">选择文件</span>
          <span class="file-picker-name">{{
            pickedName || "支持 .txt / .md / .epub"
          }}</span>
        </label>
        <label class="encoding-select"
          >编码<select v-model="encoding" :disabled="busy">
            <option value="auto">自动识别</option>
            <option value="UTF-8">UTF-8</option>
            <option value="GB18030">GB18030</option>
            <option value="GBK">GBK</option>
          </select></label
        >
        <button
          class="primary-button"
          :disabled="busy"
          @click="doImport(false)"
        >
          {{ busy ? "正在导入…" : "导入文件" }}
        </button>
      </div>
    </section>

    <section
      v-else-if="!loading && chapters.length === 0"
      class="prepare-panel"
    >
      <div class="source-card">
        <p class="eyebrow">SOURCE READY</p>
        <h2>核对与切章</h2>
        <p class="muted">
          {{ source!.filename }} · {{ source!.encoding }} ·
          {{ source!.charCount.toLocaleString() }} 字
          {{ source!.cleaned ? "· 已清洗" : "· 未清洗" }}
        </p>
        <pre class="source-preview">{{ source!.preview }}</pre>
        <div class="prepare-actions">
          <button
            class="secondary-button"
            :disabled="busy"
            @click="previewCleaning"
          >
            清洗预览
          </button>
          <button
            class="secondary-button"
            :disabled="busy"
            @click="suggestSplit"
          >
            模型兜底切章
          </button>
          <button
            class="primary-button"
            :disabled="busy"
            @click="doSplit(false)"
          >
            自动切章
          </button>
        </div>
        <div v-if="suggestions" class="suggestion-panel">
          <h3>模型切章建议（{{ suggestions.proposals.length }} 章）</h3>
          <p class="muted">
            本次调用
            {{ suggestions.inputTokens + suggestions.outputTokens }} token，约
            {{ suggestions.cost.toFixed(4) }}
            元。请核对标题与位置后应用。
          </p>
          <ul class="suggestion-list">
            <li v-for="(proposal, index) in suggestions.proposals" :key="index">
              <span class="cleaning-line-no">{{ index + 1 }}</span>
              <span>{{ proposal.title }}</span>
              <span class="muted">偏移 {{ proposal.start }}</span>
            </li>
          </ul>
          <div class="prepare-actions">
            <button
              class="primary-button"
              :disabled="busy"
              @click="applySuggestions"
            >
              应用模型切章（{{ suggestions.proposals.length }} 章）
            </button>
            <button
              class="text-button"
              :disabled="busy"
              @click="suggestions = null"
            >
              放弃建议
            </button>
          </div>
        </div>
        <details class="reimport">
          <summary>编码不对？重新导入</summary>
          <div class="import-controls">
            <label class="file-picker" :class="{ disabled: busy }">
              <input
                ref="fileInput"
                type="file"
                accept=".txt,.md,.epub"
                aria-label="选择原文文件"
                :disabled="busy"
                @change="onPickFile"
              />
              <span class="file-picker-button" aria-hidden="true">选择文件</span>
              <span class="file-picker-name">{{
                pickedName || "支持 .txt / .md / .epub"
              }}</span>
            </label>
            <label class="encoding-select"
              >编码<select v-model="encoding" :disabled="busy">
                <option value="auto">自动识别</option>
                <option value="UTF-8">UTF-8</option>
                <option value="GB18030">GB18030</option>
                <option value="GBK">GBK</option>
              </select></label
            >
            <button
              class="secondary-button"
              :disabled="busy"
              @click="doImport(true)"
            >
              替换导入
            </button>
          </div>
        </details>
      </div>
      <div v-if="cleaning" class="cleaning-panel">
        <h3 :title="cleaning.rules.map((r) => r.description).join('、')">
          清洗预览（{{ cleaning.matches.length }} 行命中）
        </h3>
        <p class="muted">取消勾选可保留该行；应用后需重新切章。</p>
        <ul class="cleaning-list">
          <li v-for="match in cleaning.matches" :key="match.line">
            <label
              ><input
                v-model="selectedLines"
                type="checkbox"
                :value="match.line"
                :disabled="busy"
              /><span class="cleaning-line-no">第 {{ match.line }} 行</span
              ><span class="cleaning-text">{{ match.text }}</span></label
            >
          </li>
        </ul>
        <div class="prepare-actions">
          <button
            class="primary-button"
            :disabled="busy || selectedLines.size === 0"
            @click="applyCleaning"
          >
            应用清洗（{{ selectedLines.size }} 行）
          </button>
          <button class="text-button" :disabled="busy" @click="cleaning = null">
            收起预览
          </button>
        </div>
      </div>
    </section>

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
        <aside class="chapter-list" aria-label="章节列表">
          <h3>章节 {{ chapters.length }}</h3>
          <ul>
            <li
              v-for="(chapter, index) in chapters"
              :key="chapter.id"
              :class="{ active: current?.chapter.id === chapter.id }"
            >
              <input
                type="checkbox"
                :checked="mergeIds.has(chapter.id)"
                :aria-label="`选择 ${chapter.title} 用于合并`"
                @change="toggleMerge(chapter.id)"
              />
              <button class="chapter-open" @click="openChapter(chapter.id)">
                <span class="chapter-title">{{ chapter.title }}</span>
                <span class="chapter-meta"
                  >{{ chapter.charCount.toLocaleString() }} 字
                  <em v-if="chapter.abnormal" class="badge warn">{{
                    chapter.abnormal === "TOO_SHORT" ? "过短" : "过长"
                  }}</em>
                  <em
                    v-if="
                      chapter.confidence === 'low' ||
                      chapter.confidence === 'medium'
                    "
                    class="badge"
                    >{{ confidenceLabel[chapter.confidence] }}</em
                  >
                  <em
                    v-else-if="chapter.confidence === 'manual'"
                    class="badge ok"
                    >已校正</em
                  >
                  <em
                    v-else-if="chapter.confidence === 'model'"
                    class="badge ok"
                    >模型切章</em
                  >
                </span>
              </button>
              <span class="chapter-actions">
                <button
                  class="text-button"
                  :disabled="busy || index === 0"
                  aria-label="上移"
                  @click="move(chapter, -1)"
                >
                  ↑
                </button>
                <button
                  class="text-button"
                  :disabled="busy || index === chapters.length - 1"
                  aria-label="下移"
                  @click="move(chapter, 1)"
                >
                  ↓
                </button>
                <button
                  class="text-button"
                  :disabled="busy"
                  @click="startRename(chapter)"
                >
                  改题
                </button>
                <button
                  class="text-button danger"
                  :disabled="busy"
                  @click="deleteChapter(chapter)"
                >
                  删除
                </button>
              </span>
            </li>
          </ul>
        </aside>
        <article class="reader">
          <template v-if="current">
            <div class="reader-heading">
              <h3>{{ current.chapter.title }}</h3>
              <span class="muted"
                >{{ current.chapter.charCount.toLocaleString() }} 字</span
              >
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
        <aside
          v-if="showAnalysis"
          ref="analysisPanel"
          class="analysis-panel"
          aria-label="AI 拆解"
        >
          <div class="analysis-heading">
            <div>
              <p class="sheet-kicker">ANALYSIS SHEET</p>
              <h3>拆解单</h3>
            </div>
            <button class="text-button" @click="toggleAnalysis">收起</button>
          </div>
          <section class="task-card">
            <template v-if="analysisTask">
              <p>
                <span
                  class="badge"
                  :class="{
                    ok: analysisTask.status === 'completed',
                    warn: analysisTask.status !== 'completed',
                  }"
                  >{{ taskStatusLabel[analysisTask.status] }}</span
                >
                <span class="muted">
                  {{ analysisTask.doneChapters }}/{{
                    analysisTask.totalChapters
                  }}
                  章<template v-if="analysisTask.failedChapters > 0">
                    · 失败 {{ analysisTask.failedChapters }}</template
                  >
                </span>
              </p>
              <div
                class="task-progress"
                role="progressbar"
                :aria-valuenow="taskProgress"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-label="`分析进度 ${taskProgress}%`"
              >
                <i
                  :style="{ width: taskProgress + '%' }"
                  :class="{ failed: analysisTask.failedChapters > 0 }"
                ></i>
              </div>
              <p class="muted">
                实际 {{ analysisTask.cost.toFixed(4) }} 元 / 预估
                {{ analysisTask.estimate.toFixed(4) }} 元<template
                  v-if="analysisTask.budget !== null"
                >
                  · 上限 {{ analysisTask.budget }} 元</template
                >
              </p>
              <p class="muted">
                token：输入 {{ analysisTask.inputTokens.toLocaleString() }} /
                输出 {{ analysisTask.outputTokens.toLocaleString() }}
              </p>
              <p v-if="analysisTask.error" class="error-message">
                {{ analysisTask.error }}
              </p>
              <div class="prepare-actions">
                <button
                  v-if="analysisTask.status === 'running'"
                  class="secondary-button"
                  :disabled="busy"
                  @click="cancelAnalysis"
                >
                  取消任务
                </button>
                <button
                  v-if="
                    ['partial_failed', 'interrupted', 'cancelled'].includes(
                      analysisTask.status,
                    )
                  "
                  class="secondary-button"
                  :disabled="busy"
                  @click="retryAnalysis"
                >
                  续跑未完成章节
                </button>
                <button
                  v-if="analysisTask.status === 'budget_stopped'"
                  class="secondary-button"
                  :disabled="busy"
                  @click="
                    analysisTask = null;
                    estimate = null;
                  "
                >
                  调整预算并发起新任务
                </button>
              </div>
            </template>
            <template v-else>
              <p class="muted">需先在右上角「模型设置」填写 Key。</p>
              <div v-if="estimate" class="estimate-card">
                <p>
                  预估：{{ estimate.chapters }} 章 · 输入
                  {{ estimate.inputTokens.toLocaleString() }} token · 输出
                  {{ estimate.outputTokens.toLocaleString() }} token
                </p>
                <p>
                  约 <strong>{{ estimate.cost.toFixed(4) }}</strong> 元（{{
                    estimate.model
                  }}）
                </p>
              </div>
              <label class="budget-label"
                >费用上限（元，选填）<input
                  v-model="budgetInput"
                  type="number"
                  min="0.01"
                  step="0.01"
                  placeholder="不限"
                  :disabled="busy"
              /></label>
              <div class="prepare-actions">
                <button
                  class="secondary-button"
                  :disabled="busy"
                  @click="loadEstimate"
                >
                  成本预估
                </button>
                <button
                  class="primary-button"
                  :disabled="busy"
                  @click="startAnalysis"
                >
                  启动分析
                </button>
              </div>
            </template>
          </section>
          <section
            v-if="current"
            :key="current.chapter.id"
            class="chapter-analysis"
          >
            <template v-if="chapterAnalysis">
              <header class="analysis-sheet-head">
                <div class="sheet-id">
                  <p class="sheet-kicker">CHAPTER ASSAY</p>
                  <h4>{{ current.chapter.title }}</h4>
                  <p class="analysis-meta">
                    <span
                      class="badge"
                      :class="{ vermilion: chapterAnalysis.source === 'user' }"
                      >{{
                        chapterAnalysis.source === "user"
                          ? "人工校正"
                          : "AI 原版"
                      }}</span
                    >
                    <span v-if="chapterAnalysis.stale" class="badge warn"
                      >待更新：章节文本已变化</span
                    >
                    <button
                      class="text-button"
                      :disabled="busy"
                      @click="editView = chapterAnalysis"
                    >
                      校正
                    </button>
                    <button
                      v-if="chapterAnalysis.source === 'user'"
                      class="text-button"
                      :disabled="busy"
                      @click="revertEdit"
                    >
                      回退 AI 原版
                    </button>
                  </p>
                </div>
                <dl class="readout" aria-label="本章读数">
                  <div class="readout-cell">
                    <dt>功能</dt>
                    <dd>
                      <span
                        class="function-stamp"
                        :class="functionClass(chapterAnalysis.result.function)"
                        >{{ chapterAnalysis.result.function
                        }}<em>{{ functionCode(chapterAnalysis.result.function) }}</em></span
                      >
                    </dd>
                  </div>
                  <div class="readout-cell">
                    <dt>视角</dt>
                    <dd>{{ chapterAnalysis.result.viewpoint }}</dd>
                  </div>
                  <div class="readout-cell">
                    <dt>事件</dt>
                    <dd class="readout-num">
                      {{ chapterAnalysis.result.events.length }}
                    </dd>
                  </div>
                  <div class="readout-cell">
                    <dt>钩子</dt>
                    <dd class="readout-num">
                      {{ chapterAnalysis.result.hook?.strength ?? "—"
                      }}<small v-if="chapterAnalysis.result.hook">/5</small>
                    </dd>
                  </div>
                </dl>
              </header>
              <p class="analysis-summary">
                {{ chapterAnalysis.result.summary }}
              </p>
              <section class="sheet-block">
                <div class="sheet-label">
                  <h5>事件</h5>
                  <span>EVENTS</span><i></i
                  ><b>{{ chapterAnalysis.result.events.length }}</b>
                </div>
                <div class="claim-legend" aria-hidden="true">
                  <span><i class="claim-dot fact"></i>事实</span>
                  <span><i class="claim-dot inference"></i>推断</span>
                  <span><i class="claim-dot evaluation"></i>评价</span>
                </div>
                <ol class="event-rail">
                  <li
                    v-for="(event, index) in chapterAnalysis.result.events"
                    :key="index"
                  >
                    <span
                      class="event-tick"
                      :class="claimClass(event)"
                      aria-hidden="true"
                    ></span>
                    <span class="event-index" aria-hidden="true">{{
                      String(index + 1).padStart(2, "0")
                    }}</span>
                    <div class="event-body">
                      <p class="event-content">{{ event.content }}</p>
                      <div class="event-meta">
                        <span class="claim-tag" :class="claimClass(event)">{{
                          event.unsupported
                            ? "无证据"
                            : claimTypeLabel[event.claimType ?? "fact"]
                        }}</span>
                        <button
                          v-if="event.evidence"
                          class="text-button evidence-link"
                          @click="openEvidence(event)"
                        >
                          原文 ↗
                        </button>
                      </div>
                    </div>
                  </li>
                </ol>
                <p v-if="chapterAnalysis.result.events.length === 0" class="muted">
                  本章未提取到事件。
                </p>
              </section>
              <section class="sheet-block">
                <div class="sheet-label">
                  <h5>人物</h5>
                  <span>CAST</span><i></i
                  ><b>{{ chapterAnalysis.result.characters.length }}</b>
                </div>
                <ul class="cast-table">
                  <li
                    v-for="(person, index) in chapterAnalysis.result.characters"
                    :key="index"
                  >
                    <span class="cast-initial" aria-hidden="true">{{
                      (person.name ?? "？").slice(0, 1)
                    }}</span>
                    <div class="cast-body">
                      <strong>{{ person.name }}</strong>
                      <span>{{ person.note }}</span>
                    </div>
                    <button
                      v-if="person.evidence"
                      class="text-button evidence-link"
                      @click="openEvidence(person)"
                    >
                      原文 ↗
                    </button>
                  </li>
                </ul>
              </section>
              <section v-if="chapterAnalysis.result.conflict" class="sheet-block">
                <div class="sheet-label">
                  <h5>冲突</h5>
                  <span>CONFLICT</span><i></i>
                </div>
                <div class="conflict-card">
                  <p>{{ chapterAnalysis.result.conflict.content }}</p>
                  <button
                    v-if="chapterAnalysis.result.conflict.evidence"
                    class="text-button evidence-link"
                    @click="openEvidence(chapterAnalysis.result.conflict)"
                  >
                    原文 ↗
                  </button>
                </div>
              </section>
              <section class="sheet-block">
                <div class="sheet-label">
                  <h5>情绪</h5>
                  <span>EMOTION</span><i></i>
                </div>
                <div class="emotion-scale">
                  <div class="emotion-ends">
                    <span class="emotion-state"
                      ><em>起</em>{{ chapterAnalysis.result.emotion.from }}</span
                    >
                    <span class="emotion-arrow" aria-hidden="true">→</span>
                    <span class="emotion-state to"
                      ><em>落</em>{{ chapterAnalysis.result.emotion.to }}</span
                    >
                  </div>
                  <div class="emotion-bar" aria-hidden="true">
                    <i v-for="tick in 24" :key="tick"></i>
                  </div>
                  <p
                    v-if="chapterAnalysis.result.emotion.trigger"
                    class="emotion-trigger"
                  >
                    <span>触发</span>{{ chapterAnalysis.result.emotion.trigger }}
                    <button
                      v-if="chapterAnalysis.result.emotion.evidence"
                      class="text-button evidence-link"
                      @click="openEvidence(chapterAnalysis.result.emotion)"
                    >
                      原文 ↗
                    </button>
                  </p>
                </div>
              </section>
              <section v-if="chapterAnalysis.result.hook" class="sheet-block">
                <div class="sheet-label">
                  <h5>章末钩子</h5>
                  <span>HOOK</span><i></i>
                </div>
                <div class="hook-card">
                  <div class="hook-readout">
                    <strong>{{ chapterAnalysis.result.hook.strength }}</strong
                    ><span>/ 5</span>
                    <p>强度读数</p>
                  </div>
                  <div class="hook-body">
                    <StrengthMeter
                      :value="chapterAnalysis.result.hook.strength"
                    />
                    <p>{{ chapterAnalysis.result.hook.content }}</p>
                    <button
                      v-if="chapterAnalysis.result.hook.evidence"
                      class="text-button evidence-link"
                      @click="openEvidence(chapterAnalysis.result.hook)"
                    >
                      原文 ↗
                    </button>
                  </div>
                </div>
              </section>
            </template>
            <p v-else class="muted">本章暂无分析结果；启动任务后按章生成。</p>
          </section>
          <p v-else class="muted">选择章节后在此查看拆解结果。</p>
        </aside>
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
  </main>
</template>
