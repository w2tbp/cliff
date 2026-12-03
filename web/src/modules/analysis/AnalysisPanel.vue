<script setup lang="ts">
import {
  computed,
  onMounted,
  onUnmounted,
  reactive,
  ref,
  watch,
} from "vue";
import { NModal } from "naive-ui";
import { askConfirm } from "../../confirm";
import {
  errorMessage,
  type AnalysisEstimate,
  type AnalysisOverview,
  type AnalysisTask,
  type Chapter,
  type ChapterStatus,
  type SceneView,
} from "../../api";
import { getChapterContent } from "../workspace/manuscript.api";
import SceneDetail from "./SceneDetail.vue";
import SceneEditDialog from "./SceneEditDialog.vue";
import {
  cancelAnalysis,
  deleteSceneEdit,
  getEstimate,
  getOverview,
  getScenes,
  rerunChapter,
  retryAnalysis,
  startAnalysis,
} from "./analysis.api";

const props = defineProps<{ bookId: string; chapters: Chapter[] }>();
const emit = defineEmits<{
  locate: [chapterId: string, start: number, end: number];
}>();

const overview = ref<AnalysisOverview | null>(null);
const scenes = ref<SceneView[]>([]);
const warnings = ref<string[]>([]);
const estimate = ref<AnalysisEstimate | null>(null);
const selectedId = ref<string | null>(null);
const sources = reactive<Record<string, string>>({});
const loadingSources = ref(false);
const loading = ref(false);
const busy = ref(false);
const error = ref("");
const notice = ref("");
const budgetInput = ref<string | number>("");
const editScene = ref<SceneView | null>(null);
const rerunTarget = ref<ChapterStatus | null>(null);
const rerunFeedback = ref("");
const rerunOpen = ref(false);
const rerunBusy = ref(false);
const sourceRequests = new Set<string>();
let pollTimer: number | undefined;

function chapterNo(position: number) {
  return position + 1;
}

const taskStatusLabel: Record<AnalysisTask["status"], string> = {
  RUNNING: "拆解中",
  SUCCEEDED: "已完成",
  FAILED: "拆解失败",
  CANCELED: "已取消",
};
const chapterStatusLabel: Record<ChapterStatus["status"], string> = {
  PENDING: "待处理",
  RUNNING: "拆解中",
  SUCCEEDED: "已拆解",
  FAILED: "失败",
  CACHED: "缓存命中",
};

const task = computed(() => overview.value?.task ?? null);
const progress = computed(() => {
  const current = task.value;
  if (!current || current.totalChapters === 0) return 0;
  return Math.round((current.doneChapters / current.totalChapters) * 100);
});
const selected = computed(
  () => scenes.value.find((scene) => scene.id === selectedId.value) ?? null,
);
const canStart = computed(
  () => !!overview.value && overview.value.chapters.length > 0 && task.value?.status !== "RUNNING",
);
const canRerun = computed(
  () => task.value?.status !== "RUNNING" && task.value !== null,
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

function schedulePoll() {
  window.clearTimeout(pollTimer);
  if (task.value?.status === "RUNNING")
    pollTimer = window.setTimeout(() => void load(true), 2500);
}

async function refreshEstimate() {
  try {
    estimate.value = await getEstimate(props.bookId);
  } catch (cause) {
    if (!estimate.value) report(cause);
  }
}

async function loadScenes() {
  try {
    const catalog = await getScenes(props.bookId);
    scenes.value = catalog.scenes;
    warnings.value = catalog.warnings;
    if (
      selectedId.value &&
      !scenes.value.some((scene) => scene.id === selectedId.value)
    )
      selectedId.value = null;
  } catch (cause) {
    report(cause);
  }
}

async function load(silent = false) {
  if (!silent) loading.value = true;
  const previous = task.value?.status;
  try {
    const data = await getOverview(props.bookId);
    overview.value = data;
    if (!silent) error.value = "";
    const current = data.task?.status;
    const finished = previous === "RUNNING" && current !== undefined && current !== "RUNNING";
    if (current !== "RUNNING") {
      await loadScenes();
      if (finished) {
        notice.value =
          current === "SUCCEEDED"
            ? "全书场景拆解已完成，可逐场核对与校正"
            : current === "FAILED"
              ? "分析任务失败，请查看任务错误或重试"
              : "";
        await refreshEstimate();
      }
    }
  } catch (cause) {
    if (!silent) report(cause);
  } finally {
    loading.value = false;
    schedulePoll();
  }
}

async function ensureSources(ids: string[]) {
  const missing = [...new Set(ids)].filter(
    (id) => !(id in sources) && !sourceRequests.has(id),
  );
  if (missing.length === 0) return;
  loadingSources.value = true;
  await Promise.all(
    missing.map(async (id) => {
      sourceRequests.add(id);
      try {
        const view = await getChapterContent(props.bookId, id);
        sources[id] = view.content;
      } catch {
        sources[id] = "";
      } finally {
        sourceRequests.delete(id);
      }
    }),
  );
  loadingSources.value = false;
}

watch(selected, (scene) => {
  if (!scene) return;
  void ensureSources(
    scene.segments.filter((segment) => segment.linked).map((s) => s.chapterId),
  );
});

function parseBudget(): number | null | "invalid" {
  const raw = String(budgetInput.value ?? "").trim();
  if (!raw) return null;
  const value = Number(raw);
  if (!Number.isFinite(value) || value <= 0 || value > 10000)
    return "invalid";
  return value;
}

async function start() {
  if (busy.value || !canStart.value) return;
  const budget = parseBudget();
  if (budget === "invalid") {
    error.value = "预算需在 0–10000 元之间";
    return;
  }
  if (
    task.value &&
    !(await askConfirm({
      title: "重新执行全书拆解？",
      message:
        "将再次按章调用模型（未变更的章节会命中缓存）。重新生成后，旧的场景校正可能失效。",
      confirmLabel: "开始拆解",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    await startAnalysis(props.bookId, budget);
    await load();
    if (task.value?.status === "RUNNING")
      notice.value = "场景拆解已启动，可离开页面，进度会持续保存";
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

async function cancel() {
  if (!task.value || busy.value) return;
  await run(async () => {
    await cancelAnalysis(props.bookId, task.value!.id);
    notice.value = "已取消拆解";
    await load();
  });
}

async function retry() {
  if (!task.value || busy.value) return;
  await run(async () => {
    await retryAnalysis(props.bookId, task.value!.id);
    notice.value = "已重新启动拆解";
    await load();
  });
}

function openRerun(row: ChapterStatus) {
  rerunTarget.value = row;
  rerunFeedback.value = "";
  rerunOpen.value = true;
}

async function submitRerun() {
  if (!rerunTarget.value || rerunBusy.value) return;
  rerunBusy.value = true;
  error.value = "";
  notice.value = "";
  try {
    await rerunChapter(
      props.bookId,
      rerunTarget.value.chapterId,
      rerunFeedback.value.trim(),
    );
    rerunOpen.value = false;
    notice.value = `「${rerunTarget.value.title}」已按反馈重新拆解`;
    await load();
    await refreshEstimate();
  } catch (cause) {
    report(cause);
  } finally {
    rerunBusy.value = false;
  }
}

function replaceScene(updated: SceneView) {
  scenes.value = scenes.value.map((scene) =>
    scene.id === updated.id ? updated : scene,
  );
}

function onEditSaved(updated: SceneView) {
  replaceScene(updated);
  editScene.value = null;
  notice.value = "场景校正已保存，AI 原版保留可回退";
}

async function revert() {
  const scene = selected.value;
  if (!scene || busy.value) return;
  if (
    !(await askConfirm({
      title: "回退到 AI 原版？",
      message: "当前场景的人工校正会被删除，AI 拆解重新生效。",
      confirmLabel: "回退 AI 版本",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    const updated = await deleteSceneEdit(props.bookId, scene.id);
    replaceScene(updated);
    notice.value = "已回退到 AI 原版";
  });
}

onMounted(() => {
  void load();
});

onUnmounted(() => window.clearTimeout(pollTimer));
</script>

<template>
  <section class="analysis-panel-view">
    <section class="analysis-control">
      <div class="analysis-control-head">
        <div>
          <p class="eyebrow">SCENE ANALYSIS</p>
          <h2>场景拆解</h2>
        </div>
        <div class="analysis-badges">
          <span
            v-if="task"
            class="badge"
            :class="{
              ok: task.status === 'SUCCEEDED',
              warn: task.status === 'FAILED' || task.status === 'RUNNING',
            }"
            >{{ taskStatusLabel[task.status] }}</span
          >
          <span v-else class="badge">尚未拆解</span>
          <span v-if="overview?.ready" class="badge ok">全部章节已拆解</span>
          <span v-if="overview?.stale" class="badge warn"
            >{{ overview.stale }} 章原文已变更</span
          >
          <span v-if="overview?.unanalyzed" class="badge"
            >{{ overview.unanalyzed }} 章未拆解</span
          >
        </div>
      </div>

      <p class="muted analysis-intro">
        以场景为单位拆解全书：每个场景包含事件、冲突、情感与钩子；卡片由有效拆解确定性聚合，不额外调用模型。
      </p>

      <template v-if="task?.status === 'RUNNING'">
        <div
          class="task-progress"
          role="progressbar"
          :aria-valuenow="progress"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-label="`场景拆解进度 ${progress}%`"
        >
          <i :style="{ width: progress + '%' }"></i>
        </div>
        <p class="analysis-task-meta">
          {{ task.doneChapters }}/{{ task.totalChapters }} 章 · 失败
          {{ task.failedChapters }} 章 · 实际 {{ task.cost.toFixed(4) }} 元 /
          预估 {{ task.estimate.toFixed(4) }} 元 · 输入
          {{ task.inputTokens.toLocaleString() }} / 输出
          {{ task.outputTokens.toLocaleString() }} token
        </p>
        <div class="prepare-actions">
          <button class="secondary-button" :disabled="busy" @click="cancel">
            取消拆解
          </button>
        </div>
      </template>
      <template v-else>
        <div class="analysis-actions">
          <button
            class="secondary-button"
            :disabled="busy || !overview?.chapters.length"
            @click="run(refreshEstimate)"
          >
            成本预估
          </button>
          <label class="budget-label"
            >费用上限（元，选填）<input
              v-model="budgetInput"
              type="number"
              min="0.01"
              max="10000"
              step="0.01"
              placeholder="不限"
              :disabled="busy"
          /></label>
          <button
            class="primary-button"
            :disabled="busy || !canStart"
            @click="start"
          >
            {{ busy ? "处理中…" : task ? "重新拆解" : "开始拆解" }}
          </button>
          <button
            v-if="task?.status === 'FAILED'"
            class="secondary-button"
            :disabled="busy"
            @click="retry"
          >
            重试任务
          </button>
        </div>
        <p v-if="estimate" class="estimate-card">
          预估 {{ estimate.chapters }} 章 · {{ estimate.calls }} 次调用 · 输入
          {{ estimate.inputTokens.toLocaleString() }} / 输出
          {{ estimate.outputTokens.toLocaleString() }} token · 约
          <strong>{{ estimate.cost.toFixed(4) }}</strong> 元
        </p>
        <p v-if="task?.error" class="error-message" role="alert">
          {{ task.error }}
        </p>
        <p v-if="overview && overview.stale > 0" class="stale-note">
          有 {{ overview.stale }} 章原文在拆解后发生变化，旧场景已失效；请重新拆解后再生成故事板。
        </p>
      </template>

      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <p v-if="notice" class="success-message" role="status">{{ notice }}</p>
    </section>

    <details class="chapter-status-card" open>
      <summary>
        按章进度 <span class="muted">{{ props.chapters.length }} 章</span>
      </summary>
      <ul class="chapter-status-list">
        <li
          v-for="row in overview?.chapters ?? []"
          :key="row.chapterId"
        >
          <span class="chapter-status-order">{{
            String(chapterNo(row.position)).padStart(2, "0")
          }}</span>
          <div class="chapter-status-main">
            <strong>{{ row.title }}</strong>
            <span class="chapter-status-meta">
              <em
                class="badge"
                :class="{
                  ok: row.status === 'SUCCEEDED' || row.status === 'CACHED',
                  warn: row.status === 'FAILED' || row.status === 'RUNNING',
                }"
                >{{ chapterStatusLabel[row.status] }}</em
              >
              <em v-if="row.cached" class="badge">缓存</em>
              <em v-if="row.stale" class="badge warn">原文已变更</em>
              <span v-if="row.inputTokens"
                >{{ (row.inputTokens + row.outputTokens).toLocaleString() }}
                token</span
              >
              <span v-if="row.elapsedMs">{{
                (row.elapsedMs / 1000).toFixed(1)
              }}s</span>
              <span v-if="row.attempts > 1">第 {{ row.attempts }} 次</span>
            </span>
            <span v-if="row.error" class="chapter-status-error">{{
              row.error
            }}</span>
          </div>
          <button
            v-if="
              canRerun &&
              (row.status === 'SUCCEEDED' || row.status === 'CACHED')
            "
            class="text-button"
            :disabled="busy"
            @click="openRerun(row)"
          >
            反馈重跑
          </button>
        </li>
      </ul>
      <p v-if="loading && !overview" class="muted">正在读取拆解状态…</p>
    </details>

    <section class="scene-catalog">
      <div class="scene-catalog-head">
        <h2>场景目录 <span>{{ scenes.length }}</span></h2>
        <span class="board-hint">点击场景卡片查看拆解详情</span>
      </div>
      <ul v-if="warnings.length" class="scene-warnings">
        <li v-for="(warning, index) in warnings" :key="index">
          {{ warning }}
        </li>
      </ul>
      <div v-if="scenes.length" class="scene-grid">
        <button
          v-for="scene in scenes"
          :key="scene.id"
          class="scene-item"
          :class="{ active: scene.id === selectedId }"
          @click="selectedId = scene.id"
        >
          <header>
            <span class="scene-item-no"
              >S{{ String(scene.ordinal).padStart(2, "0") }}</span
            >
            <span class="scene-item-range"
              ><template v-if="scene.segments.length"
                >第{{ chapterNo(scene.segments[0].position)
                }}<template
                  v-if="
                    scene.segments[scene.segments.length - 1].position !==
                    scene.segments[0].position
                  "
                  >–{{
                    chapterNo(scene.segments[scene.segments.length - 1].position)
                  }}</template
                >章</template
              ><template v-else>—</template></span
            >
            <span v-if="scene.edited" class="scene-item-flag">校正</span>
            <span v-if="scene.editStale" class="scene-item-flag warn"
              >旧基线</span
            >
          </header>
          <h3>{{ scene.analysis.title }}</h3>
          <p>{{ scene.analysis.summary }}</p>
          <footer>
            <span>{{ scene.analysis.function }}</span>
            <span>{{ scene.analysis.events.length }} 事件</span>
          </footer>
        </button>
      </div>
      <div v-else class="scene-empty">
        <p class="eyebrow">NO SCENES YET</p>
        <p class="muted">
          {{
            task?.status === "RUNNING"
              ? "拆解进行中，完成后场景会出现在这里。"
              : "尚未产生场景；先完成全书拆解，再逐场核对。"
          }}
        </p>
      </div>
    </section>

    <aside v-if="selected" class="scene-detail">
      <SceneDetail
        :scene="selected"
        :sources="sources"
        :loading-sources="loadingSources"
        @close="selectedId = null"
        @edit="editScene = selected"
        @revert="revert"
        @locate="
          (chapterId, start, end) => emit('locate', chapterId, start, end)
        "
      />
    </aside>

    <SceneEditDialog
      :book-id="props.bookId"
      :scene="editScene"
      @close="editScene = null"
      @saved="onEditSaved"
    />

    <NModal
      v-model:show="rerunOpen"
      :mask-closable="!rerunBusy"
      :close-on-esc="!rerunBusy"
      :auto-focus="false"
    >
      <div class="modal-panel" aria-labelledby="rerun-title">
        <div class="dialog-heading">
          <p class="eyebrow">RERUN CHAPTER</p>
          <button
            class="close-button"
            aria-label="关闭反馈重跑"
            :disabled="rerunBusy"
            @click="rerunOpen = false"
          >
            ×
          </button>
        </div>
        <h2 id="rerun-title">反馈重跑本章</h2>
        <p class="muted">
          {{ rerunTarget?.title }} · 反馈会与上一版结果一起提交，仅重跑本章；旧版本会保留在历史中。
        </p>
        <form class="stack dialog-form" @submit.prevent="submitRerun">
          <label
            >反馈（选填，≤500 字）<textarea
              v-model="rerunFeedback"
              maxlength="500"
              rows="4"
              placeholder="例如：场景边界应落在「他推开门」之前；第二个事件属于推断而非事实。"
              :disabled="rerunBusy"
            ></textarea>
          </label>
          <div class="dialog-actions">
            <button
              type="button"
              class="secondary-button"
              :disabled="rerunBusy"
              @click="rerunOpen = false"
            >
              取消</button
            ><button class="primary-button" type="submit" :disabled="rerunBusy">
              {{ rerunBusy ? "正在重跑…" : "开始重跑" }}
            </button>
          </div>
        </form>
      </div>
    </NModal>
  </section>
</template>
