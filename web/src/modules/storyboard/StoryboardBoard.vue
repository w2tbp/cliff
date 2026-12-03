<script setup lang="ts">
import { computed } from "vue";
import type {
  StoryboardBoard,
  StoryboardGroup,
  StoryboardLane,
  StoryboardScene,
} from "../../api";

const props = defineProps<{
  board: StoryboardBoard;
  lanes: StoryboardLane[];
  scenes: StoryboardScene[];
  groups: StoryboardGroup[];
  busy: boolean;
  savingScene: string | null;
  selectedIds: Set<string>;
  canAddLane: boolean;
}>();

const emit = defineEmits<{
  "add-lane": [];
  restore: [];
  "delete-lane": [lane: StoryboardLane];
  "rename-lane": [lane: StoryboardLane, name: string];
  "change-lane": [scene: StoryboardScene, lane: string];
  jump: [scene: StoryboardScene];
  "toggle-select": [sceneId: string];
  "open-group": [groupId: string];
}>();

const laneColors = [
  "var(--pine)",
  "var(--inference)",
  "var(--amber-deep)",
  "#7a5c8e",
  "#3f6f8a",
  "#8a5a44",
  "#5b7a4a",
  "#8a6a3a",
];
const laneTints = [
  "#dbe6e4",
  "#e2e5ec",
  "#f0e6d4",
  "#e8e1ee",
  "#dde7ee",
  "#efe2db",
  "#e1ead9",
  "#f0e7d3",
];

const sceneCounts = computed(() => {
  const counts: Record<string, number> = {};
  for (const lane of props.lanes) counts[lane.id] = 0;
  for (const scene of props.scenes)
    counts[scene.lane] = (counts[scene.lane] ?? 0) + 1;
  return counts;
});
const sceneByLane = computed(() => {
  const map = new Map<string, Set<string>>();
  for (const lane of props.lanes) map.set(lane.id, new Set());
  for (const scene of props.scenes) {
    if (!map.has(scene.lane)) map.set(scene.lane, new Set());
    map.get(scene.lane)!.add(scene.id);
  }
  return map;
});
const gridStyle = computed(() => ({
  gridTemplateColumns: `200px repeat(${props.scenes.length}, 248px)`,
}));

type GroupCell =
  | { kind: "group"; group: StoryboardGroup; span: number }
  | { kind: "skip" }
  | { kind: "empty" };

const groupCells = computed<GroupCell[]>(() => {
  const groupOf = new Map<string, StoryboardGroup>();
  for (const group of props.groups)
    for (const id of group.sceneIds) groupOf.set(id, group);
  return props.scenes.map((scene) => {
    const group = groupOf.get(scene.id);
    if (!group) return { kind: "empty" };
    if (group.sceneIds[0] === scene.id)
      return { kind: "group", group, span: group.sceneIds.length };
    return { kind: "skip" };
  });
});

function laneStyle(index: number) {
  return {
    "--lane-color": laneColors[index % laneColors.length],
    "--lane-tint": laneTints[index % laneTints.length],
  } as Record<string, string>;
}

function pad(value: number) {
  return String(value).padStart(2, "0");
}

function chapterNo(position: number) {
  return position + 1;
}

function formatTime(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? value
    : date.toLocaleString("zh-CN", { hour12: false });
}

function blurInput(event: Event) {
  (event.target as HTMLInputElement).blur();
}

function onSceneLaneChange(scene: StoryboardScene, event: Event) {
  emit("change-lane", scene, (event.target as HTMLSelectElement).value);
}

function onLaneNameChange(lane: StoryboardLane, event: Event) {
  emit("rename-lane", lane, (event.target as HTMLInputElement).value);
}
</script>

<template>
  <section class="storyboard-board">
    <div class="board-toolbar">
      <span class="board-hint">泳道 = 剧情线 · 横向为故事顺序 →</span>
      <span class="legend-count"
        >共 {{ board.scenes.length }} 幕 · {{ lanes.length }} 条剧情线 ·
        {{ groups.length }} 个分组</span
      >
      <span class="toolbar-spacer"></span>
      <button
        class="text-button"
        :disabled="busy || !canAddLane"
        :title="canAddLane ? '' : '最多 8 条剧情线'"
        @click="emit('add-lane')"
      >
        ＋ 新增剧情线
      </button>
      <button
        v-if="board.editedAt"
        class="text-button"
        :disabled="busy"
        @click="emit('restore')"
      >
        恢复自动标注
      </button>
    </div>

    <div class="lane-scroll">
      <div
        class="lane-grid"
        :style="gridStyle"
        role="table"
        aria-label="剧情线泳道看板"
      >
        <div class="lane-axis-head" role="columnheader">剧情线 \ 场景</div>
        <div
          v-for="scene in scenes"
          :key="'axis-' + scene.id"
          class="scene-axis-head"
          role="columnheader"
        >
          <span>S{{ pad(scene.ordinal) }}</span>
          <span
            >第{{ chapterNo(scene.fromChapter)
            }}<template v-if="scene.toChapter !== scene.fromChapter"
              >–{{ chapterNo(scene.toChapter) }}</template
            >章</span
          >
        </div>

        <template v-if="groups.length">
          <div class="lane-axis-head group-axis-head" role="rowheader">
            分组
          </div>
          <template v-for="(cell, index) in groupCells" :key="'group-' + index">
            <div
              v-if="cell.kind === 'group'"
              class="group-band"
              :style="{ gridColumn: `span ${cell.span}` }"
              role="cell"
            >
              <button
                class="group-chip"
                :title="`编辑分组「${cell.group.name}」`"
                @click="emit('open-group', cell.group.id)"
              >
                <span class="group-chip-name">{{ cell.group.name }}</span>
                <span class="group-chip-count"
                  >{{ cell.group.sceneIds.length }} 幕</span
                >
                <span aria-hidden="true">✎</span>
              </button>
            </div>
            <div
              v-else-if="cell.kind === 'empty'"
              class="group-placeholder"
              role="cell"
            ></div>
          </template>
        </template>

        <template v-for="(lane, laneIndex) in lanes" :key="lane.id">
          <div class="lane-head" :style="laneStyle(laneIndex)" role="rowheader">
            <div class="lane-head-main">
              <input
                class="lane-name"
                :value="lane.name"
                maxlength="12"
                :disabled="busy"
                :aria-label="`剧情线名称：${lane.name}`"
                @change="onLaneNameChange(lane, $event)"
                @keydown.enter="blurInput"
              />
              <span class="lane-count">{{ sceneCounts[lane.id] ?? 0 }} 幕</span>
            </div>
            <button
              class="lane-delete"
              :disabled="busy || lanes.length <= 1"
              :title="
                lanes.length <= 1 ? '至少保留一条剧情线' : `删除「${lane.name}」`
              "
              :aria-label="`删除剧情线 ${lane.name}`"
              @click="emit('delete-lane', lane)"
            >
              ×
            </button>
          </div>

          <div
            v-for="scene in scenes"
            :key="lane.id + '-' + scene.id"
            class="lane-cell"
            :style="laneStyle(laneIndex)"
            role="cell"
          >
            <article
              v-if="sceneByLane.get(lane.id)?.has(scene.id)"
              class="scene-card"
              :class="{
                'no-jump': !scene.firstChapterId,
                selected: selectedIds.has(scene.id),
              }"
              @click="emit('jump', scene)"
            >
              <header>
                <span class="scene-no">S{{ pad(scene.ordinal) }}</span>
                <span class="scene-range"
                  >第{{ chapterNo(scene.fromChapter)
                  }}<template v-if="scene.toChapter !== scene.fromChapter"
                    >–{{ chapterNo(scene.toChapter) }}</template
                  >章</span
                >
                <label class="scene-select" title="选择场景用于创建分组" @click.stop>
                  <input
                    type="checkbox"
                    :checked="selectedIds.has(scene.id)"
                    :aria-label="`选择「${scene.title}」用于分组`"
                    @change="emit('toggle-select', scene.id)"
                  />
                </label>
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
                <label class="lane-picker" @click.stop>
                  <select
                    :value="scene.lane"
                    :disabled="busy || savingScene === scene.id"
                    :aria-label="`修改「${scene.title}」的剧情线`"
                    @change="onSceneLaneChange(scene, $event)"
                  >
                    <option
                      v-for="option in lanes"
                      :key="option.id"
                      :value="option.id"
                    >
                      {{ option.name }}
                    </option>
                  </select>
                </label>
                <button
                  class="text-button scene-jump"
                  :disabled="!scene.firstChapterId"
                  @click.stop="emit('jump', scene)"
                >
                  第{{ chapterNo(scene.fromChapter) }}章 ↗
                </button>
              </footer>
            </article>
          </div>
        </template>
      </div>
    </div>
    <p class="board-foot">
      生成于 {{ formatTime(board.generatedAt) }} · {{ board.model
      }}<template v-if="board.editedAt">
        · 人工校正于 {{ formatTime(board.editedAt) }}</template
      >
    </p>
  </section>
</template>
