<script setup lang="ts">
import { computed, onUnmounted, ref } from "vue";
import { NModal } from "naive-ui";
import StoryboardBoardView from "./components/StoryboardBoard.vue";
import { askConfirm } from "../../confirm";
import {
  request,
  type StoryboardEstimate,
  type StoryboardLane,
  type StoryboardScene,
  type StoryboardTask,
  type StoryboardView,
} from "../../api";

const props = defineProps<{ bookId: string; bookTitle: string }>();
const emit = defineEmits<{ locate: [chapterId: string] }>();

const show = ref(false);
const view = ref<StoryboardView | null>(null);
const estimate = ref<StoryboardEstimate | null>(null);
const loading = ref(false);
const busy = ref(false);
const savingScene = ref<number | null>(null);
const error = ref("");
const notice = ref("");
const budgetInput = ref<string | number>("");
const fullscreen = ref(false);
let pollTimer: number | undefined;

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
const lanes = computed(() => board.value?.lanes ?? []);
const scenes = computed(() => board.value?.scenes ?? []);
const progress = computed(() => {
  const current = task.value;
  if (!current || current.totalCalls === 0) return 0;
  return Math.round((current.doneCalls / current.totalCalls) * 100);
});
const canGenerate = computed(
  () => !!view.value?.ready && task.value?.status !== "running",
);
const canAddLane = computed(() => lanes.value.length < 8);

function laneName(id: string) {
  return lanes.value.find((lane) => lane.id === id)?.name ?? "未归线";
}

function report(cause: unknown) {
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
}

function open() {
  error.value = "";
  notice.value = "";
  estimate.value = null;
  fullscreen.value = false;
  window.clearTimeout(pollTimer);
  view.value = null;
  show.value = true;
  void (async () => {
    await load();
    await refreshEstimate();
  })();
}

function close() {
  show.value = false;
}

function onHidden() {
  window.clearTimeout(pollTimer);
  fullscreen.value = false;
}

function toggleFullscreen() {
  fullscreen.value = !fullscreen.value;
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
          ? "故事板已生成，可核对场景与剧情线"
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
        "将重新调用模型切分场景并命名剧情线，现有剧情线的人工校正会失效。",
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

function sceneAssignment() {
  const assignment = new Map<number, string>();
  for (const scene of scenes.value) assignment.set(scene.index, scene.lane);
  return assignment;
}

async function saveBoard(
  nextLanes: StoryboardLane[],
  assignment: Map<number, string>,
  success: string,
) {
  if (busy.value || !board.value) return;
  busy.value = true;
  error.value = "";
  try {
    view.value = await request<StoryboardView>(
      `/books/${props.bookId}/storyboard/edit`,
      {
        method: "PUT",
        body: JSON.stringify({
          lanes: nextLanes.map((lane) => ({ id: lane.id, name: lane.name })),
          scenes: scenes.value.map((scene) => ({
            index: scene.index,
            lane: assignment.get(scene.index) ?? scene.lane,
          })),
        }),
      },
    );
    notice.value = success;
  } catch (cause) {
    report(cause);
    await load(true);
  } finally {
    busy.value = false;
  }
}

async function renameLane(lane: StoryboardLane, event: Event) {
  if (busy.value) return;
  const input = event.target as HTMLInputElement;
  const name = input.value.trim();
  if (name === lane.name) {
    input.value = lane.name;
    return;
  }
  if (!name || name.length > 12) {
    error.value = "剧情线名称需为 1–12 个字";
    input.value = lane.name;
    return;
  }
  if (lanes.value.some((other) => other.id !== lane.id && other.name === name)) {
    error.value = "剧情线名称不能重复";
    input.value = lane.name;
    return;
  }
  const next = lanes.value.map((other) =>
    other.id === lane.id ? { ...other, name } : other,
  );
  await saveBoard(next, sceneAssignment(), `剧情线已改名为「${name}」`);
}

async function addLane() {
  if (busy.value || !canAddLane.value) return;
  let name = "新剧情线";
  let suffix = 2;
  while (lanes.value.some((lane) => lane.name === name)) {
    name = `新剧情线 ${suffix}`;
    suffix += 1;
  }
  const next = [...lanes.value, { id: `lane-${Date.now()}`, name }];
  await saveBoard(
    next,
    sceneAssignment(),
    `已新增「${name}」，可在场景卡片中把场景移入`,
  );
}

async function deleteLane(lane: StoryboardLane) {
  if (busy.value || lanes.value.length <= 1) return;
  const fallback = lanes.value.find((other) => other.id !== lane.id);
  if (!fallback) return;
  const affected = scenes.value.filter((scene) => scene.lane === lane.id);
  if (
    !(await askConfirm({
      title: "删除剧情线？",
      message: affected.length
        ? `「${lane.name}」中的 ${affected.length} 幕会并入「${fallback.name}」。`
        : `「${lane.name}」没有场景，删除后不可恢复。`,
      confirmLabel: "删除",
      danger: true,
    }))
  )
    return;
  const next = lanes.value.filter((other) => other.id !== lane.id);
  const assignment = sceneAssignment();
  for (const scene of affected) assignment.set(scene.index, fallback.id);
  await saveBoard(next, assignment, `已删除「${lane.name}」`);
}

async function changeSceneLane(scene: StoryboardScene, lane: string) {
  if (lane === scene.lane || busy.value) return;
  savingScene.value = scene.index;
  const assignment = sceneAssignment();
  assignment.set(scene.index, lane);
  await saveBoard(
    lanes.value,
    assignment,
    `「${scene.title}」已移入「${laneName(lane)}」`,
  );
  savingScene.value = null;
}

async function restore() {
  if (!board.value || busy.value) return;
  if (
    !(await askConfirm({
      title: "恢复自动标注？",
      message: "剧情线与场景归属会恢复到模型生成的结果，人工修改将被丢弃。",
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

onUnmounted(() => window.clearTimeout(pollTimer));

defineExpose({ open, close });
</script>

<template>
  <NModal
    v-model:show="show"
    :mask-closable="!busy && !fullscreen"
    :close-on-esc="!busy"
    :auto-focus="false"
    :style="fullscreen ? { width: '100vw', maxWidth: '100vw' } : undefined"
    @after-leave="onHidden"
  >
    <div
      class="modal-panel storyboard-dialog"
      :class="{ 'board-fullscreen': fullscreen }"
      aria-labelledby="storyboard-title"
    >
    <div class="dialog-heading">
      <p class="eyebrow">STORYBOARD · SWIMLANES</p>
      <div class="storyboard-head-actions">
        <button
          class="text-button fullscreen-button"
          :aria-pressed="fullscreen"
          @click="toggleFullscreen"
        >
          {{ fullscreen ? "退出全屏" : "全屏" }}
        </button>
        <button class="close-button" aria-label="关闭故事板" @click="close">
          ×
        </button>
      </div>
    </div>
    <h2 id="storyboard-title">《{{ bookTitle }}》故事板</h2>
    <p class="storyboard-sub">
      一条剧情线一条泳道，横向为故事顺序；一幕可以是一章中的一段，也可以跨越数章。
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
            >剧情线人工校正</span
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

      <StoryboardBoardView
        v-if="board"
        :board="board"
        :lanes="lanes"
        :scenes="scenes"
        :busy="busy"
        :saving-scene="savingScene"
        :can-add-lane="canAddLane"
        :rename-lane="renameLane"
        @add-lane="addLane"
        @restore="restore"
        @delete-lane="deleteLane"
        @change-lane="changeSceneLane"
        @jump="jump"
      />
      <section
        v-else-if="view.ready && task?.status !== 'running'"
        class="storyboard-empty"
      >
        <p class="eyebrow">NO BOARD YET</p>
        <p class="muted">尚未生成故事板；先预估成本，再开始结构分析。</p>
      </section>
    </template>
    </div>
  </NModal>
</template>
