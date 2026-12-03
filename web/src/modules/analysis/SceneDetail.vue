<script setup lang="ts">
import { computed } from "vue";
import type { SceneView } from "../../api";
import StrengthMeter from "../../components/StrengthMeter.vue";

const props = defineProps<{
  scene: SceneView;
  sources: Record<string, string>;
  loadingSources: boolean;
}>();

const emit = defineEmits<{
  close: [];
  edit: [];
  revert: [];
  locate: [chapterId: string, start: number, end: number];
}>();

const typeLabels: Record<SceneView["type"], string> = {
  normal: "常规",
  flashback: "闪回",
  dream: "梦境",
  letter: "书信",
  retelling: "转述",
  embedded: "嵌套",
};
const claimLabels: Record<string, string> = {
  fact: "事实",
  inference: "推断",
  evaluation: "评价",
};

const chapterChars = computed(() => {
  const map: Record<string, string[]> = {};
  for (const [id, text] of Object.entries(props.sources))
    map[id] = Array.from(text);
  return map;
});

const segmentText = computed(() =>
  props.scene.segments.map((segment) => {
    const chars = chapterChars.value[segment.chapterId];
    if (!chars) return "";
    return chars.slice(segment.startOffset, segment.endOffset).join("");
  }),
);

const chapterRange = computed(() => {
  const segments = props.scene.segments;
  if (segments.length === 0) return "—";
  const first = segments[0];
  const last = segments[segments.length - 1];
  return first.chapterId === last.chapterId ||
    first.position === last.position
    ? `第${first.position + 1}章`
    : `第${first.position + 1}–${last.position + 1}章`;
});
</script>

<template>
  <div class="scene-detail-inner">
    <header class="scene-detail-head">
      <div>
        <p class="eyebrow">
          SCENE S{{ String(scene.ordinal).padStart(2, "0") }} ·
          {{ typeLabels[scene.type] }}
        </p>
        <h3>{{ scene.analysis.title }}</h3>
      </div>
      <button
        class="close-button"
        aria-label="收起场景详情"
        @click="emit('close')"
      >
        ×
      </button>
    </header>

    <div class="scene-detail-badges">
      <span v-if="scene.edited" class="badge vermilion">人工校正生效</span>
      <span v-if="scene.editStale" class="badge warn">校正基于旧原文</span>
      <span class="badge">{{ chapterRange }}</span>
      <span class="badge">{{ scene.analysis.function }}</span>
    </div>

    <div class="scene-detail-actions">
      <button class="secondary-button" @click="emit('edit')">编辑校正</button>
      <button
        v-if="scene.edited"
        class="text-button"
        @click="emit('revert')"
      >
        回退 AI 版本
      </button>
    </div>

    <section class="scene-segment-list">
      <div
        v-for="(segment, index) in scene.segments"
        :key="segment.chapterId + '-' + index"
        class="scene-segment"
      >
        <div class="scene-segment-head">
          <span class="scene-segment-index">SEG {{ index + 1 }}</span>
          <span>{{ segment.chapterTitle || "章节已删除" }}</span>
          <span class="muted"
            >第 {{ segment.startOffset }}–{{ segment.endOffset }} 字 ·
            {{ segment.charCount.toLocaleString() }} 字</span
          >
          <button
            class="text-button scene-jump"
            :disabled="!segment.linked"
            @click="
              emit('locate', segment.chapterId, segment.startOffset, segment.endOffset)
            "
          >
            阅读原文 ↗
          </button>
        </div>
        <pre v-if="segmentText[index]" class="scene-source-text">{{
          segmentText[index]
        }}</pre>
        <p v-else-if="loadingSources" class="muted">正在读取原文…</p>
        <p v-else class="muted">原文不可用（章节可能已被删除）。</p>
      </div>
    </section>

    <div class="chapter-analysis scene-analysis-sheet">
      <section class="sheet-block">
        <div class="sheet-label">
          <h5>摘要</h5>
          <span>SUMMARY</span>
          <i></i>
        </div>
        <p class="analysis-summary">{{ scene.analysis.summary }}</p>
        <p class="scene-viewpoint">叙事视角 · {{ scene.analysis.viewpoint }}</p>
      </section>

      <section v-if="scene.analysis.conflict" class="sheet-block">
        <div class="sheet-label">
          <h5>冲突</h5>
          <span>CONFLICT</span>
          <i></i>
        </div>
        <div class="conflict-card">
          <p>{{ scene.analysis.conflict }}</p>
        </div>
      </section>

      <section class="sheet-block">
        <div class="sheet-label">
          <h5>情感</h5>
          <span>EMOTION</span>
          <i></i>
        </div>
        <div class="emotion-scale">
          <div class="emotion-ends">
            <span class="emotion-state"
              ><em>FROM</em>{{ scene.analysis.emotion.from || "—" }}</span
            >
            <span class="emotion-arrow" aria-hidden="true">→</span>
            <span class="emotion-state to"
              ><em>TO</em>{{ scene.analysis.emotion.to || "—" }}</span
            >
          </div>
          <div class="emotion-bar" aria-hidden="true">
            <i></i><i></i><i></i><i></i><i></i><i></i>
          </div>
          <p class="emotion-trigger">
            <span>TRIGGER</span>{{ scene.analysis.emotion.trigger || "未标注" }}
          </p>
        </div>
      </section>

      <section v-if="scene.analysis.hook" class="sheet-block">
        <div class="sheet-label">
          <h5>钩子</h5>
          <span>HOOK</span>
          <i></i>
        </div>
        <div class="hook-card">
          <div class="hook-readout">
            <strong>{{ scene.analysis.hook.strength }}</strong>
            <span>/ 5</span>
            <p>STRENGTH</p>
          </div>
          <div class="hook-body">
            <StrengthMeter :value="scene.analysis.hook.strength" />
            <p>{{ scene.analysis.hook.content }}</p>
          </div>
        </div>
      </section>

      <section class="sheet-block">
        <div class="sheet-label">
          <h5>事件</h5>
          <span>EVENTS</span>
          <i></i>
          <b>{{ scene.analysis.events.length }}</b>
        </div>
        <ul class="event-rail">
          <li v-for="(event, index) in scene.analysis.events" :key="index">
            <span class="event-tick" :class="event.claimType"></span>
            <span class="event-index">E{{ index + 1 }}</span>
            <div class="event-body">
              <p class="event-content">{{ event.content }}</p>
              <div class="event-meta">
                <span class="claim-tag" :class="event.claimType">{{
                  claimLabels[event.claimType] ?? event.claimType
                }}</span>
                <span v-if="event.quote" class="scene-quote"
                  >「{{ event.quote }}」</span
                >
              </div>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="scene.analysis.characters.length" class="sheet-block">
        <div class="sheet-label">
          <h5>人物</h5>
          <span>CHARACTERS</span>
          <i></i>
          <b>{{ scene.analysis.characters.length }}</b>
        </div>
        <ul class="cast-table">
          <li
            v-for="(person, index) in scene.analysis.characters"
            :key="index"
          >
            <span class="cast-initial">{{ person.name.slice(0, 1) }}</span>
            <div class="cast-body">
              <strong>{{ person.name }}</strong>
              <span>{{ person.note || "未标注出场说明" }}</span>
              <span v-if="person.quote" class="scene-quote"
                >「{{ person.quote }}」</span
              >
            </div>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>
