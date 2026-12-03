<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { NModal } from "naive-ui";
import { askConfirm } from "../../confirm";
import {
  errorMessage,
  type StoryboardEstimate,
  type StoryboardGroup,
  type StoryboardLane,
  type StoryboardScene,
  type StoryboardTask,
  type StoryboardView,
} from "../../api";
import StoryboardBoardView from "./StoryboardBoard.vue";
import {
  cancelStoryboard,
  deleteEdit,
  editBoard,
  getEstimate,
  getView,
  retryStoryboard,
  startStoryboard,
} from "./storyboard.api";

const props = defineProps<{ bookId: string; bookTitle: string }>();
const emit = defineEmits<{ locate: [chapterId: string] }>();

const view = ref<StoryboardView | null>(null);
const estimate = ref<StoryboardEstimate | null>(null);
const loading = ref(false);
const busy = ref(false);
const savingScene = ref<string | null>(null);
const error = ref("");
const notice = ref("");
const budgetInput = ref<string | number>("");
const feedback = ref("");
const selectedIds = ref<Set<string>>(new Set());
const groupOpen = ref(false);
const groupBusy = ref(false);
const groupMode = ref<"create" | "edit">("create");
const groupDraftId = ref("");
const groupDraftName = ref("");
const groupDraftSceneIds = ref<string[]>([]);
let pollTimer: number | undefined;

const statusLabel: Record<StoryboardTask["status"], string> = {
  RUNNING: "生成中",
  SUCCEEDED: "已完成",
  FAILED: "生成失败",
  CANCELED: "已取消",
};

const task = computed(() => view.value?.task ?? null);
const board = computed(() => view.value?.board ?? null);
const lanes = computed(() => board.value?.lanes ?? []);
const scenes = computed(() => board.value?.scenes ?? []);
const groups = computed(() => board.value?.groups ?? []);
const progress = computed(() => {
  const current = task.value;
  if (!current || current.totalScenes === 0) return 0;
  return Math.round((current.doneScenes / current.totalScenes) * 100);
});
const canGenerate = computed(
  () => !!view.value?.ready && task.value?.status !== "RUNNING",
);
const canAddLane = computed(() => lanes.value.length < 8);

function laneName(id: string) {
  return lanes.value.find((lane) => lane.id === id)?.name ?? "未归线";
}

function report(cause: unknown) {
  error.value = errorMessage(cause);
}

function schedulePoll() {
  window.clearTimeout(pollTimer);
  if (task.value?.status === "RUNNING")
    pollTimer = window.setTimeout(() => void load(true), 2500);
}

async function refreshEstimate() {
  if (!view.value?.ready) return;
  try {
    estimate.value = await getEstimate(props.bookId);
  } catch (cause) {
    if (!estimate.value) report(cause);
  }
}

async function load(silent = false) {
  if (!silent) loading.value = true;
  const previous = task.value?.status;
  try {
    const data = await getView(props.bookId);
    view.value = data;
    if (!silent) error.value = "";
    if (previous === "RUNNING" && task.value?.status !== "RUNNING") {
      notice.value =
        task.value?.status === "SUCCEEDED"
          ? "故事板已生成，可核对场景、剧情线与分组"
          : "";
      selectedIds.value = new Set();
      await refreshEstimate();
    }
  } catch (cause) {
    if (!silent) report(cause);
  } finally {
    loading.value = false;
    schedulePoll();
  }
}

function sceneAssignment() {
  const assignment = new Map<string, string>();
  for (const scene of scenes.value) assignment.set(scene.id, scene.lane);
  return assignment;
}

async function saveBoard(
  nextLanes: StoryboardLane[],
  assignment: Map<string, string>,
  nextGroups: StoryboardGroup[],
  success: string,
) {
  if (busy.value || !board.value) return;
  busy.value = true;
  error.value = "";
  try {
    view.value = await editBoard(props.bookId, {
      lanes: nextLanes.map((lane) => ({ id: lane.id, name: lane.name })),
      assignments: scenes.value.map((scene) => ({
        sceneId: scene.id,
        lane: assignment.get(scene.id) ?? scene.lane,
      })),
      groups: nextGroups.map((group) => ({
        id: group.id,
        name: group.name,
        sceneIds: group.sceneIds,
      })),
    });
    notice.value = success;
  } catch (cause) {
    report(cause);
    await load(true);
  } finally {
    busy.value = false;
  }
}

async function renameLane(lane: StoryboardLane, raw: string) {
  if (busy.value) return;
  const name = raw.trim();
  if (name === lane.name) return;
  if (!name || name.length > 12) {
    error.value = "剧情线名称需为 1–12 个字";
    await load(true);
    return;
  }
  if (lanes.value.some((other) => other.id !== lane.id && other.name === name)) {
    error.value = "剧情线名称不能重复";
    await load(true);
    return;
  }
  const next = lanes.value.map((other) =>
    other.id === lane.id ? { ...other, name } : other,
  );
  await saveBoard(next, sceneAssignment(), groups.value, `剧情线已改名为「${name}」`);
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
    groups.value,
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
  for (const scene of affected) assignment.set(scene.id, fallback.id);
  await saveBoard(next, assignment, groups.value, `已删除「${lane.name}」`);
}

async function changeSceneLane(scene: StoryboardScene, lane: string) {
  if (lane === scene.lane || busy.value) return;
  savingScene.value = scene.id;
  const assignment = sceneAssignment();
  assignment.set(scene.id, lane);
  await saveBoard(
    lanes.value,
    assignment,
    groups.value,
    `「${scene.title}」已移入「${laneName(lane)}」`,
  );
  savingScene.value = null;
}

async function restore() {
  if (!board.value || busy.value) return;
  if (
    !(await askConfirm({
      title: "恢复自动标注？",
      message: "剧情线、场景归属与分组会恢复到模型生成的结果，人工修改将被丢弃。",
      confirmLabel: "恢复自动标注",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    view.value = await deleteEdit(props.bookId);
    selectedIds.value = new Set();
    notice.value = "已恢复模型自动标注";
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

function toggleSelect(sceneId: string) {
  const next = new Set(selectedIds.value);
  if (next.has(sceneId)) next.delete(sceneId);
  else next.add(sceneId);
  selectedIds.value = next;
}

function selectedSceneIds(): string[] {
  return scenes.value
    .filter((scene) => selectedIds.value.has(scene.id))
    .map((scene) => scene.id);
}

function contiguous(ids: string[]): boolean {
  const order = new Map(scenes.value.map((scene, index) => [scene.id, index]));
  const indexes = ids
    .map((id) => order.get(id) ?? -1)
    .filter((index) => index >= 0)
    .sort((a, b) => a - b);
  for (let i = 1; i < indexes.length; i += 1)
    if (indexes[i] !== indexes[i - 1] + 1) return false;
  return indexes.length === ids.length;
}

function openCreateGroup() {
  const ids = selectedSceneIds();
  if (ids.length < 2) {
    error.value = "请先勾选至少两个连续场景，再创建分组";
    return;
  }
  if (!contiguous(ids)) {
    error.value = "分组只允许连续场景；请调整勾选后重试";
    return;
  }
  const overlapping = groups.value.filter((group) =>
    group.sceneIds.some((id) => ids.includes(id)),
  );
  if (overlapping.length) {
    error.value = "所选场景与现有分组重叠，请先编辑或删除重叠分组";
    return;
  }
  let name = "新分组";
  let suffix = 2;
  while (groups.value.some((group) => group.name === name)) {
    name = `新分组 ${suffix}`;
    suffix += 1;
  }
  groupMode.value = "create";
  groupDraftId.value = `group-${Date.now()}`;
  groupDraftName.value = name;
  groupDraftSceneIds.value = ids;
  groupOpen.value = true;
}

function openGroup(groupId: string) {
  const group = groups.value.find((item) => item.id === groupId);
  if (!group) return;
  groupMode.value = "edit";
  groupDraftId.value = group.id;
  groupDraftName.value = group.name;
  groupDraftSceneIds.value = [...group.sceneIds];
  groupOpen.value = true;
}

function groupNameConflict(): boolean {
  const name = groupDraftName.value.trim();
  return groups.value.some(
    (group) => group.id !== groupDraftId.value && group.name === name,
  );
}

async function saveGroup() {
  if (groupBusy.value) return;
  const name = groupDraftName.value.trim();
  if (!name || name.length > 20) {
    error.value = "分组名称需为 1–20 个字";
    return;
  }
  if (groupNameConflict()) {
    error.value = "分组名称不能重复";
    return;
  }
  const nextGroups =
    groupMode.value === "create"
      ? [
          ...groups.value,
          {
            id: groupDraftId.value,
            name,
            sceneIds: groupDraftSceneIds.value,
          },
        ]
      : groups.value.map((group) =>
          group.id === groupDraftId.value ? { ...group, name } : group,
        );
  groupBusy.value = true;
  await saveBoard(
    lanes.value,
    sceneAssignment(),
    nextGroups,
    groupMode.value === "create" ? `已创建分组「${name}」` : `分组已改名为「${name}」`,
  );
  groupBusy.value = false;
  if (!error.value) {
    groupOpen.value = false;
    selectedIds.value = new Set();
  }
}

async function deleteGroup() {
  if (groupBusy.value || groupMode.value !== "edit") return;
  if (
    !(await askConfirm({
      title: "删除分组？",
      message: "只会移除分组标记，场景、剧情线与拆解数据不受影响。",
      confirmLabel: "删除分组",
      danger: true,
    }))
  )
    return;
  const nextGroups = groups.value.filter(
    (group) => group.id !== groupDraftId.value,
  );
  groupBusy.value = true;
  await saveBoard(lanes.value, sceneAssignment(), nextGroups, "分组已删除");
  groupBusy.value = false;
  if (!error.value) groupOpen.value = false;
}

function parseBudget(): number | null | "invalid" {
  const raw = String(budgetInput.value ?? "").trim();
  if (!raw) return null;
  const value = Number(raw);
  if (!Number.isFinite(value) || value <= 0 || value > 10000)
    return "invalid";
  return value;
}

async function start() {
  if (busy.value || !canGenerate.value) return;
  const budget = parseBudget();
  if (budget === "invalid") {
    error.value = "预算需在 0–10000 元之间";
    return;
  }
  if (
    board.value &&
    !(await askConfirm({
      title: "重新生成故事板？",
      message:
        "将重新调用模型切分场景并命名剧情线，现有剧情线与分组的人工校正会失效。",
      confirmLabel: "重新生成",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    await startStoryboard(props.bookId, budget, feedback.value.trim());
    await load();
    if (task.value?.status === "RUNNING")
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
    await cancelStoryboard(props.bookId, task.value.id);
    notice.value = "已取消生成";
    await load();
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

async function retry() {
  if (!task.value || busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    await retryStoryboard(props.bookId, task.value.id, feedback.value.trim());
    notice.value = "已重新启动故事板生成";
    await load();
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

function jump(scene: StoryboardScene) {
  if (!scene.firstChapterId) return;
  emit("locate", scene.firstChapterId);
}

onMounted(() => {
  void (async () => {
    await load();
    await refreshEstimate();
  })();
});

onUnmounted(() => window.clearTimeout(pollTimer));
</script>

<template>
  <section class="storyboard-view">
    <section class="storyboard-controls">
      <div class="storyboard-control-head">
        <div>
          <p class="eyebrow">STORYBOARD · SWIMLANES</p>
          <h2>《{{ props.bookTitle }}》故事板</h2>
          <p class="storyboard-sub">
            一条剧情线一条泳道，横向为故事顺序；一幕可以是一章中的一段，也可以跨越数章。
          </p>
        </div>
        <div class="storyboard-status">
          <span
            v-if="task"
            class="badge"
            :class="{
              ok: task.status === 'SUCCEEDED',
              warn: task.status !== 'SUCCEEDED' && task.status !== 'CANCELED',
            }"
            >{{ statusLabel[task.status] }}</span
          >
          <span v-else class="badge">尚未生成</span>
          <span class="muted"
            >全书 {{ view?.totalChapters ?? 0 }} 章 · 已拆解
            {{ view?.analyzedChapters ?? 0 }} 章 · {{ view?.sceneCount ?? 0 }}
            幕</span
          >
          <span v-if="board?.editedAt" class="badge vermilion"
            >人工校正</span
          >
          <span v-if="board?.stale" class="badge warn">看板已过期</span>
          <span v-if="view && !view.ready && view.missingAnalyses"
            class="badge warn"
            >{{ view.missingAnalyses }} 章待拆解</span
          >
          <span v-if="view && !view.ready && view.staleAnalyses"
            class="badge warn"
            >{{ view.staleAnalyses }} 章分析过期</span
          >
        </div>
      </div>

      <p v-if="view && !view.ready" class="blocked-note">
        {{ view.blockedReason }}
      </p>

      <template v-if="task?.status === 'RUNNING'">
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
          第 {{ task.doneScenes }}/{{ task.totalScenes }} 幕 · 实际
          {{ task.cost.toFixed(4) }} 元 / 预估 {{ task.estimate.toFixed(4) }} 元
          · 输入 {{ task.inputTokens.toLocaleString() }} / 输出
          {{ task.outputTokens.toLocaleString() }} token
        </p>
        <div class="prepare-actions">
          <button class="secondary-button" :disabled="busy" @click="cancel">
            取消生成
          </button>
        </div>
      </template>
      <template v-else>
        <div class="storyboard-actions">
          <button
            class="secondary-button"
            :disabled="busy || !view?.ready"
            @click="refreshEstimate"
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
            :disabled="busy || !canGenerate"
            @click="start"
          >
            {{ busy ? "处理中…" : board ? "重新生成" : "生成故事板" }}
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
        <details class="storyboard-feedback">
          <summary>生成反馈（选填，≤500 字）</summary>
          <textarea
            v-model="feedback"
            maxlength="500"
            rows="3"
            placeholder="例如：把「身世线索」单独作为一条剧情线；第 3–5 幕合并为同一分组。"
            :disabled="busy"
          ></textarea>
        </details>
        <p v-if="estimate" class="estimate-card">
          预估 {{ estimate.sceneCount }} 幕 · {{ estimate.calls }} 次调用 · 输入
          {{ estimate.inputTokens.toLocaleString() }} / 输出
          {{ estimate.outputTokens.toLocaleString() }} token · 约
          <strong>{{ estimate.cost.toFixed(4) }}</strong> 元
        </p>
        <p v-if="task?.error" class="error-message" role="alert">
          {{ task.error }}
        </p>
        <p v-if="board?.stale" class="stale-note">
          生成后章节或拆解发生了变化，当前看板可能过期；请重新生成。
        </p>
      </template>

      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <p v-if="notice" class="success-message" role="status">{{ notice }}</p>
    </section>

    <template v-if="board">
      <div class="group-toolbar">
        <span class="board-hint"
          >勾选连续场景可创建分组；点击分组条可改名或删除</span
        >
        <span class="muted">已选 {{ selectedIds.size }} 幕</span>
        <button
          class="secondary-button"
          :disabled="busy || selectedIds.size < 2"
          @click="openCreateGroup"
        >
          创建分组（{{ selectedIds.size }}）
        </button>
        <button
          class="text-button"
          :disabled="selectedIds.size === 0"
          @click="selectedIds = new Set()"
        >
          清除选择
        </button>
      </div>
      <StoryboardBoardView
        :board="board"
        :lanes="lanes"
        :scenes="scenes"
        :groups="groups"
        :busy="busy"
        :saving-scene="savingScene"
        :selected-ids="selectedIds"
        :can-add-lane="canAddLane"
        @add-lane="addLane"
        @restore="restore"
        @delete-lane="deleteLane"
        @rename-lane="renameLane"
        @change-lane="changeSceneLane"
        @jump="jump"
        @toggle-select="toggleSelect"
        @open-group="openGroup"
      />
    </template>
    <section
      v-else-if="view?.ready && task?.status !== 'RUNNING'"
      class="storyboard-empty"
    >
      <p class="eyebrow">NO BOARD YET</p>
      <p class="muted">尚未生成故事板；先预估成本，再开始结构分析。</p>
    </section>
    <p v-else-if="loading" class="muted">正在读取故事板…</p>

    <NModal
      v-model:show="groupOpen"
      :mask-closable="!groupBusy"
      :close-on-esc="!groupBusy"
      :auto-focus="false"
    >
      <div class="modal-panel" aria-labelledby="group-title">
        <div class="dialog-heading">
          <p class="eyebrow">SCENE GROUP</p>
          <button
            class="close-button"
            aria-label="关闭分组编辑"
            :disabled="groupBusy"
            @click="groupOpen = false"
          >
            ×
          </button>
        </div>
        <h2 id="group-title">
          {{ groupMode === "create" ? "创建场景分组" : "编辑场景分组" }}
        </h2>
        <p class="muted">
          分组覆盖 {{ groupDraftSceneIds.length }} 幕连续场景，仅用于故事板呈现，不修改分析数据。
        </p>
        <form class="stack dialog-form" @submit.prevent="saveGroup">
          <label
            >分组名称<input
              v-model="groupDraftName"
              maxlength="20"
              placeholder="例如：身世线索"
              required
              :disabled="groupBusy"
          /></label>
          <div class="dialog-actions">
            <button
              v-if="groupMode === 'edit'"
              type="button"
              class="text-button danger"
              :disabled="groupBusy"
              @click="deleteGroup"
            >
              删除分组
            </button>
            <button
              type="button"
              class="secondary-button"
              :disabled="groupBusy"
              @click="groupOpen = false"
            >
              取消</button
            ><button class="primary-button" type="submit" :disabled="groupBusy">
              {{ groupBusy ? "正在保存…" : "保存分组" }}
            </button>
          </div>
        </form>
      </div>
    </NModal>
  </section>
</template>
