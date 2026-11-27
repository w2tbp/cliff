<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import {
  ApiError,
  request,
  type Book,
  type Chapter,
  type ChapterContent,
  type CleaningPreview,
  type SearchResult,
  type Source,
} from "./api";

const props = defineProps<{ book: Book }>();
const emit = defineEmits<{ back: []; status: [status: Book["status"]] }>();

const source = ref<Source | null>(null);
const chapters = ref<Chapter[]>([]);
const current = ref<ChapterContent | null>(null);
const loading = ref(true);
const busy = ref(false);
const error = ref("");
const notice = ref("");
const encoding = ref("auto");
const fileInput = ref<HTMLInputElement>();
const cleaning = ref<CleaningPreview | null>(null);
const selectedLines = ref<Set<number>>(new Set());
const query = ref("");
const results = ref<SearchResult | null>(null);
const mergeIds = ref<Set<string>>(new Set());
const renameTarget = ref<Chapter | null>(null);
const renameTitle = ref("");
const renameDialog = ref<HTMLDialogElement>();
const readerRef = ref<HTMLPreElement>();
const markRef = ref<HTMLElement>();
const splitCandidate = ref<number | null>(null);
const highlight = ref<{ start: number; end: number } | null>(null);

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
};

function report(cause: unknown) {
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
}

async function load() {
  loading.value = true;
  error.value = "";
  try {
    try {
      source.value = await request<Source>(`/books/${props.book.id}/source`);
    } catch (cause) {
      if (!(cause instanceof ApiError && cause.code === "NO_SOURCE"))
        throw cause;
      source.value = null;
    }
    chapters.value = await request<Chapter[]>(
      `/books/${props.book.id}/chapters`,
    );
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

function pickedFile(): File | null {
  const file = fileInput.value?.files?.[0];
  if (!file) {
    error.value = "请先选择 .txt 或 .md 文件";
    return null;
  }
  return file;
}

async function doImport(replace: boolean) {
  const file = pickedFile();
  if (!file) return;
  if (
    replace &&
    !window.confirm("重新导入会替换现有原文并清除全部章节与校正，确定继续？")
  )
    return;
  await run(async () => {
    const form = new FormData();
    form.append("file", file);
    if (encoding.value !== "auto") form.append("encoding", encoding.value);
    if (replace) form.append("replace", "true");
    source.value = await request<Source>(`/books/${props.book.id}/import`, {
      method: "POST",
      body: form,
    });
    chapters.value = [];
    current.value = null;
    cleaning.value = null;
    results.value = null;
    emit("status", "imported");
    notice.value = `已导入 ${source.value.filename}（${source.value.encoding}），请核对下方开头内容`;
  });
}

async function previewCleaning() {
  await run(async () => {
    cleaning.value = await request<CleaningPreview>(
      `/books/${props.book.id}/cleaning/preview`,
    );
    selectedLines.value = new Set(cleaning.value.matches.map((m) => m.line));
  });
}

async function applyCleaning() {
  await run(async () => {
    const outcome = await request<{ removed: number; source: Source }>(
      `/books/${props.book.id}/cleaning/apply`,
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
    !window.confirm(
      "重新切分会丢弃全部人工校正（合并、拆分、改题、排序），确定继续？",
    )
  )
    return;
  await run(async () => {
    const outcome = await request<{ count: number; chapters: Chapter[] }>(
      `/books/${props.book.id}/split`,
      { method: "POST" },
    );
    chapters.value = outcome.chapters;
    current.value = null;
    mergeIds.value = new Set();
    results.value = null;
    emit("status", chapters.value.length > 0 ? "ready" : "imported");
    notice.value = `切章完成，共 ${outcome.count} 章；低置信与异常章节建议人工核对`;
  });
}

async function openChapter(id: string, offset?: number, length?: number) {
  await run(() => loadChapter(id, offset, length));
}

async function loadChapter(id: string, offset?: number, length?: number) {
  current.value = await request<ChapterContent>(
    `/books/${props.book.id}/chapters/${id}/content`,
  );
  splitCandidate.value = null;
  highlight.value =
    offset !== undefined && length
      ? { start: offset, end: offset + length }
      : null;
  await nextTick();
  if (highlight.value) markRef.value?.scrollIntoView({ block: "center" });
  else readerRef.value?.scrollTo(0, 0);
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
      `/books/${props.book.id}/chapters/merge`,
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
  renameDialog.value?.showModal();
}

async function submitRename() {
  if (!renameTarget.value || !renameTitle.value.trim()) return;
  const id = renameTarget.value.id;
  await run(async () => {
    const updated = await request<Chapter>(
      `/books/${props.book.id}/chapters/${id}`,
      {
        method: "PATCH",
        body: JSON.stringify({ title: renameTitle.value.trim() }),
      },
    );
    chapters.value = chapters.value.map((c) => (c.id === id ? updated : c));
    if (current.value?.chapter.id === id)
      current.value = { ...current.value, chapter: updated };
    renameDialog.value?.close();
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
      `/books/${props.book.id}/chapters/reorder`,
      { method: "POST", body: JSON.stringify({ ids }) },
    );
  });
}

async function deleteChapter(chapter: Chapter) {
  if (
    !window.confirm(
      `删除「${chapter.title}」会同时删除对应原文，且不可恢复，确定继续？`,
    )
  )
    return;
  await run(async () => {
    chapters.value = await request<Chapter[]>(
      `/books/${props.book.id}/chapters/${chapter.id}`,
      { method: "DELETE" },
    );
    if (current.value?.chapter.id === chapter.id) current.value = null;
    else if (current.value) await loadChapter(current.value.chapter.id);
    emit("status", chapters.value.length > 0 ? "ready" : "imported");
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
      `/books/${props.book.id}/chapters/${id}/split`,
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
      `/books/${props.book.id}/search?q=${encodeURIComponent(query.value.trim())}`,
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

load();
</script>

<template>
  <section class="book-workspace">
    <div class="workspace-heading">
      <div>
        <button class="text-button" @click="emit('back')">← 返回书库</button>
        <h1>{{ book.title }}</h1>
        <p class="muted">
          {{ book.author || "作者未填写" }} · {{ statusLabel
          }}<template v-if="source">
            · {{ source.charCount.toLocaleString() }} 字</template
          >
        </p>
      </div>
    </div>
    <p v-if="error" class="error-message" role="alert">{{ error }}</p>
    <p v-if="notice" class="success-message" role="status">{{ notice }}</p>
    <p v-if="loading" class="muted" aria-live="polite">正在加载书籍…</p>

    <section v-if="!loading && !source" class="import-panel">
      <p class="eyebrow">IMPORT MANUSCRIPT</p>
      <h2>导入原文</h2>
      <p class="muted">
        支持 .txt / .md，最大 20 MiB；自动识别 UTF-8 与 GBK/GB18030。
      </p>
      <div class="import-controls">
        <input ref="fileInput" type="file" accept=".txt,.md" :disabled="busy" />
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
            class="primary-button"
            :disabled="busy"
            @click="doSplit(false)"
          >
            自动切章
          </button>
        </div>
        <details class="reimport">
          <summary>编码不对？重新导入</summary>
          <div class="import-controls">
            <input
              ref="fileInput"
              type="file"
              accept=".txt,.md"
              :disabled="busy"
            />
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
        <h3>清洗预览（{{ cleaning.matches.length }} 行命中）</h3>
        <p class="muted">
          规则：{{ cleaning.rules.map((r) => r.description).join("、") }}。
          取消勾选可保留该行；应用后需重新切章。
        </p>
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
      <div class="reader-columns">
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
                @click="splitAtSelection"
              >
                在选择处拆分
              </button>
              <button class="text-button" :disabled="busy" @click="step(1)">
                下一章 →
              </button>
            </div>
            <p class="muted reader-tip">
              在正文中选中文字后，可在选择起点把本章拆成两章。
            </p>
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
            <p class="muted">
              支持全文搜索定位、章节合并、拆分、改题、排序与删除。
            </p>
          </div>
        </article>
      </div>
    </section>

    <dialog ref="renameDialog" aria-labelledby="rename-title">
      <div class="dialog-heading">
        <p class="eyebrow">RENAME CHAPTER</p>
        <button
          class="close-button"
          aria-label="关闭改题"
          :disabled="busy"
          @click="renameDialog?.close()"
        >
          ×
        </button>
      </div>
      <h2 id="rename-title">修改章节标题</h2>
      <form class="stack dialog-form" @submit.prevent="submitRename">
        <label
          >标题<input
            v-model="renameTitle"
            maxlength="120"
            required
            :disabled="busy"
        /></label>
        <div class="dialog-actions">
          <button
            type="button"
            class="secondary-button"
            :disabled="busy"
            @click="renameDialog?.close()"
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
    </dialog>
  </section>
</template>
