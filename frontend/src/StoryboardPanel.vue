<script setup lang="ts">
import { computed, onUnmounted, ref } from "vue";
import { askConfirm } from "./confirm";
import {
  request,
  type StoryboardEstimate,
  type StoryboardScene,
  type StoryboardTask,
  type StoryboardThread,
  type StoryboardView,
} from "./api";

const props = defineProps<{ bookId: string; bookTitle: string }>();
const emit = defineEmits<{ locate: [chapterId: string] }>();

const dialog = ref<HTMLDialogElement>();
const view = ref<StoryboardView | null>(null);
const estimate = ref<StoryboardEstimate | null>(null);
const loading = ref(false);
const busy = ref(false);
const savingScene = ref<number | null>(null);
const error = ref("");
const notice = ref("");
const budgetInput = ref<string | number>("");
let pollTimer: number | undefined;

const threads: StoryboardThread[] = ["main", "hidden", "sub"];
const threadMeta: Record<StoryboardThread, string> = {
  main: "主线",
  hidden: "暗线",
  sub: "次线",
};
const statusLabel: Record<StoryboardTask["status"], string> = {
  running: "生成中",
  completed: "已完成",
  failed: "生成失败",
  cancelled: "已取消",
  interrupted: "已中断",
  budget_stopped: "达预算上限",
};

const task = computed(() => view.value?.task ?? null);
const board = computed(() => view.value?.board ?? null);
const counts = computed<Record<StoryboardThread, number>>(() => {
  const result: Record<StoryboardThread, number> = { main: 0, hidden: 0, sub: 0 };
  for (const scene of board.value?.scenes ?? []) result[scene.thread] += 1;
  return result;
});
const progress = computed(() => {
  const current = task.value;
  if (!current || current.totalCalls === 0) return 0;
  return Math.round((current.doneCalls / current.totalCalls) * 100);
});
const canGenerate = computed(
  () => !!view.value?.ready && task.value?.status !== "running",
);

function report(cause: unknown) {
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
}

function formatTime(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? value
    : date.toLocaleString("zh-CN", { hour12: false });
}

function open() {
  error.value = "";
  notice.value = "";
  estimate.value = null;
  window.clearTimeout(pollTimer);
  view.value = null;
  dialog.value?.showModal();
  void (async () => {
    await load();
    await refreshEstimate();
  })();
}

function close() {
  window.clearTimeout(pollTimer);
  dialog.value?.close();
}

function schedulePoll() {
  window.clearTimeout(pollTimer);
  if (task.value?.status === "running") {
    pollTimer = window.setTimeout(() => void load(true), 2500);
  }
}

async function load(silent = false) {
  if (!silent) loading.value = true;
  const previous = task.value?.status;
  try {
    view.value = await request<StoryboardView>(
      `/books/${props.bookId}/storyboard`,
    );
    if (previous === "running" && task.value?.status !== "running") {
      notice.value =
        task.value?.status === "completed"
          ? "故事板已生成，可核对场景与线索"
          : "";
    }
    if (!silent) error.value = "";
  } catch (cause) {
    if (!silent) report(cause);
  } finally {
    loading.value = false;
  }
  schedulePoll();
}

async function refreshEstimate() {
  if (!view.value?.ready) return;
  try {
    estimate.value = await request<StoryboardEstimate>(
      `/books/${props.bookId}/storyboard/estimate`,
      { method: "POST" },
    );
  } catch (cause) {
    if (!estimate.value) report(cause);
  }
}

async function loadEstimate() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await refreshEstimate();
  } finally {
    busy.value = false;
  }
}

async function start() {
  if (busy.value || !canGenerate.value) return;
  const raw = String(budgetInput.value ?? "").trim();
  const budget = raw ? Number(raw) : null;
  if (budget !== null && (!Number.isFinite(budget) || budget <= 0)) {
    error.value = "预算需为正数（元）";
    return;
  }
  if (
    board.value &&
    !(await askConfirm({
      title: "重新生成故事板？",
      message:
        "将重新调用模型切分场景并标注线索，现有线索的人工校正会失效。",
      confirmLabel: "重新生成",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    await request<StoryboardTask>(`/books/${props.bookId}/storyboard/start`, {
      method: "POST",
      body: JSON.stringify({ budget }),
    });
    await load();
    if (task.value?.status === "running")
      notice.value = "故事板分析已启动，可离开页面，进度会持续保存";
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

async function cancel() {
  if (!task.value || busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await request<StoryboardTask>(
      `/books/${props.bookId}/storyboard/${task.value.id}/cancel`,
      { method: "POST" },
    );
    notice.value = "已取消生成";
    await load();
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

async function changeThread(scene: StoryboardScene, event: Event) {
  const thread = (event.target as HTMLSelectElement)
    .value as StoryboardThread;
  if (thread === scene.thread) return;
  savingScene.value = scene.index;
  error.value = "";
  try {
    view.value = await request<StoryboardView>(
      `/books/${props.bookId}/storyboard/edit`,
      {
        method: "PUT",
        body: JSON.stringify({ scenes: [{ index: scene.index, thread }] }),
      },
    );
    notice.value = `「${scene.title}」已改为${threadMeta[thread]}`;
  } catch (cause) {
    report(cause);
    await load(true);
  } finally {
    savingScene.value = null;
  }
}

async function restore() {
  if (!board.value || busy.value) return;
  if (
    !(await askConfirm({
      title: "恢复自动标注？",
      message: "场景线索会恢复到模型生成的结果，人工修改将被丢弃。",
      confirmLabel: "恢复自动标注",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    view.value = await request<StoryboardView>(
      `/books/${props.bookId}/storyboard/edit`,
      { method: "DELETE" },
    );
    notice.value = "已恢复模型自动标注";
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

function jump(scene: StoryboardScene) {
  if (!scene.firstChapterId) return;
  emit("locate", scene.firstChapterId);
  close();
}

function nextThread(index: number): StoryboardThread {
  return board.value?.scenes[index + 1]?.thread ?? "main";
}

onUnmounted(() => window.clearTimeout(pollTimer));

defineExpose({ open, close });
</script>

<template>
  <dialog
    ref="dialog"
    class="storyboard-dialog"
    aria-labelledby="storyboard-title"
  >
    <div class="dialog-heading">
      <p class="eyebrow">STORYBOARD · SCENE BOARD</p>
      <button class="close-button" aria-label="关闭故事板" @click="close">
        ×
      </button>
    </div>
    <h2 id="storyboard-title">《{{ bookTitle }}》故事板</h2>
    <p class="storyboard-sub">
      以场景为最小结构单位：一幕可以是一章中的一段，也可以跨越数章。
    </p>

    <p v-if="loading" class="muted">正在读取故事板…</p>
    <p v-else-if="error && !view" class="error-message" role="alert">
      {{ error }}
    </p>

    <template v-if="view">
      <section class="storyboard-controls">
        <div class="storyboard-status">
          <span
            v-if="task"
            class="badge"
            :class="{ ok: task.status === 'completed', warn: task.status !== 'completed' }"
            >{{ statusLabel[task.status] }}</span
          >
          <span v-else class="badge">尚未生成</span>
          <span class="muted"
            >全书 {{ view.totalChapters }} 章 · 已拆解
            {{ view.analyzedChapters }} 章</span
          >
          <span v-if="board?.editedAt" class="badge vermilion"
            >线索人工校正</span
          >
          <span v-if="board?.stale" class="badge warn">看板已过期</span>
        </div>

        <p v-if="!view.ready" class="blocked-note">
          {{ view.blockedReason }}
        </p>

        <template v-if="task?.status === 'running'">
          <div
            class="task-progress"
            role="progressbar"
            :aria-valuenow="progress"
            aria-valuemin="0"
            aria-valuemax="100"
            :aria-label="`故事板生成进度 ${progress}%`"
          >
            <i :style="{ width: progress + '%' }"></i>
          </div>
          <p class="muted">
            第 {{ task.doneCalls }}/{{ task.totalCalls }} 次模型调用 · 实际
            {{ task.cost.toFixed(4) }} 元 / 预估
            {{ task.estimate.toFixed(4) }} 元 · 输入
            {{ task.inputTokens.toLocaleString() }} / 输出
            {{ task.outputTokens.toLocaleString() }} token
          </p>
          <div class="prepare-actions">
            <button
              class="secondary-button"
              :disabled="busy"
              @click="cancel"
            >
              取消生成
            </button>
          </div>
        </template>
        <template v-else>
          <div class="storyboard-actions">
            <button
              class="secondary-button"
              :disabled="busy || !view.ready"
              @click="loadEstimate"
            >
              成本预估
            </button>
            <label class="budget-label"
              >费用上限（元，选填）<input
                v-model="budgetInput"
                type="number"
                min="0.01"
                step="0.01"
                placeholder="不限"
                :disabled="busy"
            /></label>
            <button
              class="primary-button"
              :disabled="busy || !canGenerate"
              @click="start"
            >
              {{ busy ? "处理中…" : board ? "重新生成" : "生成故事板" }}
            </button>
          </div>
          <p v-if="estimate" class="estimate-card">
            预估 {{ estimate.calls }} 次调用 · 输入
            {{ estimate.inputTokens.toLocaleString() }} / 输出
            {{ estimate.outputTokens.toLocaleString() }} token · 约
            <strong>{{ estimate.cost.toFixed(4) }}</strong> 元（{{
              estimate.model
            }}）
          </p>
          <p v-if="task?.error" class="error-message" role="alert">
            {{ task.error }}
          </p>
          <p v-if="board?.stale" class="stale-note">
            生成后章节或拆解发生了变化，当前看板可能过期；请重新生成。
          </p>
        </template>
      </section>

      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <p v-if="notice" class="success-message" role="status">{{ notice }}</p>

      <section v-if="board" class="storyboard-board">
        <div class="storyboard-legend">
          <span
            v-for="thread in threads"
            :key="thread"
            class="legend-chip"
            :class="thread"
          >
            <i aria-hidden="true"></i>{{ threadMeta[thread] }}
            <b>{{ counts[thread] }}</b>
          </span>
          <span class="legend-spacer"></span>
          <span class="legend-count"
            >共 {{ board.scenes.length }} 幕 · 横向滚动</span
          >
          <button
            v-if="board.editedAt"
            class="text-button"
            :disabled="busy"
            @click="restore"
          >
            恢复自动标注
          </button>
        </div>
        <div class="scene-track" role="list" aria-label="场景卡片">
          <div
            v-for="(scene, index) in board.scenes"
            :key="scene.index"
            class="scene-step"
            role="listitem"
          >
            <article
              class="scene-card"
              :class="['thread-' + scene.thread, { 'no-jump': !scene.firstChapterId }]"
              @click="jump(scene)"
            >
              <header>
                <span class="scene-no"
                  >S{{ String(scene.index + 1).padStart(2, "0") }}</span
                >
                <span class="scene-range"
                  >第{{ scene.fromChapter
                  }}<template v-if="scene.toChapter !== scene.fromChapter"
                    >–{{ scene.toChapter }}</template
                  >章</span
                >
                <span class="thread-tag" :class="scene.thread">{{
                  threadMeta[scene.thread]
                }}</span>
              </header>
              <h3>{{ scene.title }}</h3>
              <dl class="scene-fields">
                <div>
                  <dt>冲突</dt>
                  <dd>{{ scene.conflict || "未标注" }}</dd>
                </div>
                <div>
                  <dt>情感</dt>
                  <dd class="scene-emotion">
                    <span>{{ scene.emotion.from || "—" }}</span>
                    <i aria-hidden="true">→</i>
                    <span>{{ scene.emotion.to || "—" }}</span>
                  </dd>
                </div>
              </dl>
              <p v-if="scene.emotion.trigger" class="scene-trigger">
                触发 · {{ scene.emotion.trigger }}
              </p>
              <footer>
                <label class="thread-picker" @click.stop>
                  <span>线索</span>
                  <select
                    :value="scene.thread"
                    :disabled="savingScene !== null || busy"
                    :aria-label="`修改「${scene.title}」的线索归属`"
                    @change="changeThread(scene, $event)"
                  >
                    <option value="main">主线</option>
                    <option value="hidden">暗线</option>
                    <option value="sub">次线</option>
                  </select>
                </label>
                <button
                  class="text-button scene-jump"
                  :disabled="!scene.firstChapterId"
                  @click.stop="jump(scene)"
                >
                  第{{ scene.fromChapter }}章 ↗
                </button>
              </footer>
            </article>
            <span
              v-if="index < board.scenes.length - 1"
              class="scene-link"
              :class="'to-' + nextThread(index)"
              aria-hidden="true"
            ></span>
          </div>
        </div>
        <p class="board-foot">
          生成于 {{ formatTime(board.generatedAt) }} · {{ board.model
          }}<template v-if="board.editedAt">
            · 人工校正于 {{ formatTime(board.editedAt) }}</template
          >
        </p>
      </section>
      <section
        v-else-if="view.ready && task?.status !== 'running'"
        class="storyboard-empty"
      >
        <p class="eyebrow">NO BOARD YET</p>
        <p class="muted">尚未生成故事板；先预估成本，再开始结构分析。</p>
      </section>
    </template>
  </dialog>
</template>
