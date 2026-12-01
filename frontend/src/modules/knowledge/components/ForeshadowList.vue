<script setup lang="ts">
import StrengthMeter from "../../workspace/components/StrengthMeter.vue";
import type { Evidence, Foreshadow } from "../../../api";

defineProps<{
  items: Foreshadow[];
  busy: boolean;
}>();

const emit = defineEmits<{
  locate: [chapterId: string | null, evidence: Evidence | null];
  decide: [item: Foreshadow, decision: "confirmed" | "rejected"];
  edit: [item: Foreshadow];
  remove: [item: Foreshadow];
}>();

const statusLabel: Record<Foreshadow["status"], string> = {
  suspected: "疑似",
  confirmed: "已确认",
  rejected: "已否定",
};
</script>

<template>
  <ul class="knowledge-list">
    <li v-for="item in items" :key="item.id" class="knowledge-card">
      <div class="knowledge-card-head">
        <span
          class="badge"
          :class="{ vermilion: item.status === 'confirmed', warn: item.status === 'suspected' }"
          >{{ statusLabel[item.status] }}</span
        >
        <span class="badge">{{ item.origin === "model" ? "模型" : "人工" }}</span>
        <span v-if="item.stale" class="badge warn">待更新</span>
        <span v-if="item.unsupported" class="badge warn">无证据</span>
        <StrengthMeter :value="item.strength" />
      </div>
      <p>{{ item.content }}</p>
      <p class="muted">
        <template v-if="item.chapterId">{{ item.chapterTitle }}</template>
        <template v-else>未指定章节</template>
        <template v-if="item.quote"> · 「{{ item.quote }}」</template>
      </p>
      <div class="knowledge-actions">
        <button
          v-if="item.evidence"
          class="text-button evidence-link"
          @click="emit('locate', item.chapterId, item.evidence)"
        >
          原文
        </button>
        <button
          v-if="item.status !== 'confirmed'"
          class="text-button"
          :disabled="busy"
          @click="emit('decide', item, 'confirmed')"
        >
          确认
        </button>
        <button
          v-if="item.status !== 'rejected'"
          class="text-button"
          :disabled="busy"
          @click="emit('decide', item, 'rejected')"
        >
          否定
        </button>
        <button class="text-button" :disabled="busy" @click="emit('edit', item)">
          编辑
        </button>
        <button
          class="text-button danger"
          :disabled="busy"
          @click="emit('remove', item)"
        >
          删除
        </button>
      </div>
    </li>
  </ul>
</template>
