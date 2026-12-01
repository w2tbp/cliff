<script setup lang="ts">
import type { Chapter } from "../../../api";

defineProps<{
  chapters: Chapter[];
  currentId: string | null;
  busy: boolean;
  mergeIds: Set<string>;
}>();

const emit = defineEmits<{
  open: [id: string];
  "toggle-merge": [id: string];
  move: [chapter: Chapter, direction: -1 | 1];
  rename: [chapter: Chapter];
  remove: [chapter: Chapter];
}>();

const confidenceLabel: Record<Chapter["confidence"], string> = {
  high: "高置信",
  medium: "中置信",
  low: "低置信",
  manual: "已校正",
  model: "模型切章",
};
</script>

<template>
  <aside class="chapter-list" aria-label="章节列表">
    <h3>章节 {{ chapters.length }}</h3>
    <ul>
      <li
        v-for="(chapter, index) in chapters"
        :key="chapter.id"
        :class="{ active: currentId === chapter.id }"
      >
        <input
          type="checkbox"
          :checked="mergeIds.has(chapter.id)"
          :aria-label="`选择 ${chapter.title} 用于合并`"
          @change="emit('toggle-merge', chapter.id)"
        />
        <button class="chapter-open" @click="emit('open', chapter.id)">
          <span class="chapter-title">{{ chapter.title }}</span>
          <span class="chapter-meta"
            >{{ chapter.charCount.toLocaleString() }} 字
            <em v-if="chapter.abnormal" class="badge warn">{{
              chapter.abnormal === "TOO_SHORT" ? "过短" : "过长"
            }}</em>
            <em
              v-if="
                chapter.confidence === 'low' || chapter.confidence === 'medium'
              "
              class="badge"
              >{{ confidenceLabel[chapter.confidence] }}</em
            >
            <em v-else-if="chapter.confidence === 'manual'" class="badge ok"
              >已校正</em
            >
            <em v-else-if="chapter.confidence === 'model'" class="badge ok"
              >模型切章</em
            >
          </span>
        </button>
        <span class="chapter-actions">
          <button
            class="text-button"
            :disabled="busy || index === 0"
            aria-label="上移"
            @click="emit('move', chapter, -1)"
          >
            ↑
          </button>
          <button
            class="text-button"
            :disabled="busy || index === chapters.length - 1"
            aria-label="下移"
            @click="emit('move', chapter, 1)"
          >
            ↓
          </button>
          <button
            class="text-button"
            :disabled="busy"
            @click="emit('rename', chapter)"
          >
            改题
          </button>
          <button
            class="text-button danger"
            :disabled="busy"
            @click="emit('remove', chapter)"
          >
            删除
          </button>
        </span>
      </li>
    </ul>
  </aside>
</template>
