<script setup lang="ts">
import type { CharacterCard, Evidence } from "../../../api";

defineProps<{
  cards: CharacterCard[];
  busy: boolean;
  expanded: Set<string>;
  mergeTarget: Record<string, string>;
}>();

const emit = defineEmits<{
  "toggle-expanded": [id: string];
  confirm: [card: CharacterCard];
  edit: [card: CharacterCard];
  merge: [card: CharacterCard];
  remove: [card: CharacterCard];
  locate: [chapterId: string, evidence: Evidence | null];
  "set-merge-target": [id: string, value: string];
}>();

function onMergeTargetChange(id: string, event: Event) {
  emit("set-merge-target", id, (event.target as HTMLSelectElement).value);
}
</script>

<template>
  <ul class="knowledge-list">
    <li v-for="card in cards" :key="card.id" class="knowledge-card">
      <div class="knowledge-card-head">
        <strong>{{ card.name }}</strong>
        <span v-if="card.userConfirmed" class="badge vermilion">已确认</span>
        <span v-else class="badge">待确认</span>
        <span v-if="card.stale" class="badge warn">待更新</span>
        <span class="muted">出场 {{ card.appearances.length }} 章</span>
      </div>
      <p v-if="card.aliases.length" class="muted">
        别名：{{ card.aliases.join("、") }}
      </p>
      <p v-if="card.identity">{{ card.identity }}</p>
      <p v-if="card.firstAppearance" class="muted">
        首次：{{ card.firstAppearance.title }} · 最近：{{
          card.lastAppearance?.title
        }}
      </p>
      <div class="knowledge-actions">
        <button class="text-button" @click="emit('toggle-expanded', card.id)">
          {{ expanded.has(card.id) ? "收起出场" : "出场记录" }}
        </button>
        <button
          v-if="!card.userConfirmed"
          class="text-button"
          :disabled="busy"
          @click="emit('confirm', card)"
        >
          确认
        </button>
        <button
          class="text-button"
          :disabled="busy"
          @click="emit('edit', card)"
        >
          编辑
        </button>
        <select
          :value="mergeTarget[card.id]"
          :disabled="busy"
          @change="onMergeTargetChange(card.id, $event)"
        >
          <option value="">合并到…</option>
          <option
            v-for="other in cards.filter((item) => item.id !== card.id)"
            :key="other.id"
            :value="other.id"
          >
            {{ other.name }}
          </option>
        </select>
        <button
          class="text-button"
          :disabled="busy || !mergeTarget[card.id]"
          @click="emit('merge', card)"
        >
          合并
        </button>
        <button
          class="text-button danger"
          :disabled="busy"
          @click="emit('remove', card)"
        >
          删除
        </button>
      </div>
      <ul v-if="expanded.has(card.id)" class="claim-list">
        <li v-for="(appearance, index) in card.appearances" :key="index">
          <span class="badge">{{ appearance.title }}</span>
          <span v-if="appearance.stale" class="badge warn">待更新</span>
          <span>{{ appearance.note }}</span>
          <button
            v-if="appearance.evidence"
            class="text-button evidence-link"
            @click="emit('locate', appearance.chapterId, appearance.evidence)"
          >
            原文
          </button>
          <span v-else-if="appearance.unsupported" class="badge warn"
            >无证据</span
          >
        </li>
      </ul>
    </li>
  </ul>
</template>
