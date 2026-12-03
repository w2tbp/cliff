<script setup lang="ts">
import { ref, watch } from "vue";
import { NModal } from "naive-ui";
import {
  errorMessage,
  type SceneFunction,
  type SceneOverrides,
  type SceneView,
} from "../../api";
import { updateSceneEdit } from "./analysis.api";

const props = defineProps<{ bookId: string; scene: SceneView | null }>();
const emit = defineEmits<{
  close: [];
  saved: [scene: SceneView];
}>();

interface EventDraft {
  content: string;
  claimType: string;
  quote: string | null;
}

interface CharacterDraft {
  name: string;
  note: string;
  quote: string | null;
}

interface Draft {
  title: string;
  summary: string;
  function: SceneFunction;
  viewpoint: string;
  conflictEnabled: boolean;
  conflict: string;
  emotionFrom: string;
  emotionTo: string;
  emotionTrigger: string;
  hookEnabled: boolean;
  hookContent: string;
  hookStrength: number;
  events: EventDraft[];
  characters: CharacterDraft[];
}

const show = ref(false);
const busy = ref(false);
const error = ref("");
const draft = ref<Draft | null>(null);

const functions: SceneFunction[] = [
  "铺垫",
  "推进",
  "转折",
  "高潮",
  "收束",
  "过渡",
];
const claimLabels: Record<string, string> = {
  fact: "事实",
  inference: "推断",
  evaluation: "评价",
};

watch(
  () => props.scene,
  (scene) => {
    error.value = "";
    if (!scene) {
      show.value = false;
      draft.value = null;
      return;
    }
    const analysis = scene.analysis;
    draft.value = {
      title: analysis.title,
      summary: analysis.summary,
      function: analysis.function,
      viewpoint: analysis.viewpoint,
      conflictEnabled: analysis.conflict !== null,
      conflict: analysis.conflict ?? "",
      emotionFrom: analysis.emotion.from,
      emotionTo: analysis.emotion.to,
      emotionTrigger: analysis.emotion.trigger,
      hookEnabled: analysis.hook !== null,
      hookContent: analysis.hook?.content ?? "",
      hookStrength: analysis.hook?.strength ?? 3,
      events: analysis.events.map((event) => ({ ...event })),
      characters: analysis.characters.map((person) => ({ ...person })),
    };
    show.value = true;
  },
);

function onHidden() {
  if (props.scene) emit("close");
}

function validate(): string {
  const value = draft.value;
  if (!value) return "校正草稿未就绪";
  const title = value.title.trim();
  if (!title || title.length > 20) return "场景标题需为 1–20 字";
  if (value.summary.length > 200) return "摘要不超过 200 字";
  if (value.conflictEnabled && value.conflict.length > 300)
    return "冲突描述不超过 300 字";
  if (value.emotionTrigger.length > 200) return "情感触发点不超过 200 字";
  if (value.hookEnabled) {
    if (!value.hookContent.trim()) return "请填写钩子内容，或取消勾选钩子";
    if (value.hookContent.length > 200) return "钩子描述不超过 200 字";
    if (value.hookStrength < 1 || value.hookStrength > 5)
      return "钩子强度需在 1–5";
  }
  if (value.events.some((event) => !event.content.trim()))
    return "事件内容不能为空";
  return "";
}

async function save() {
  if (!draft.value || !props.scene || busy.value) return;
  const problem = validate();
  if (problem) {
    error.value = problem;
    return;
  }
  const value = draft.value;
  const overrides: SceneOverrides = {
    title: value.title.trim(),
    summary: value.summary,
    function: value.function,
    conflict: value.conflictEnabled ? value.conflict : null,
    emotion: {
      from: value.emotionFrom,
      to: value.emotionTo,
      trigger: value.emotionTrigger,
    },
    hook: value.hookEnabled
      ? { content: value.hookContent, strength: value.hookStrength }
      : null,
    events: value.events.map((event) => ({ content: event.content })),
    characters: value.characters.map((person) => ({ note: person.note })),
  };
  busy.value = true;
  error.value = "";
  try {
    const saved = await updateSceneEdit(props.bookId, props.scene.id, {
      baseSourceSha: props.scene.sourceSha,
      overrides,
    });
    emit("saved", saved);
  } catch (cause) {
    error.value = errorMessage(cause, "保存校正失败，请重试");
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <NModal
    v-model:show="show"
    :mask-closable="!busy"
    :close-on-esc="!busy"
    :auto-focus="false"
    @after-leave="onHidden"
  >
    <div class="modal-panel edit-dialog" aria-labelledby="scene-edit-title">
      <div class="dialog-heading">
        <p class="eyebrow">EDIT SCENE</p>
        <button
          class="close-button"
          aria-label="关闭场景校正"
          :disabled="busy"
          @click="emit('close')"
        >
          ×
        </button>
      </div>
      <h2 id="scene-edit-title">校正场景拆解</h2>
      <p v-if="scene" class="muted">
        第 {{ scene.ordinal }} 场 · 保存后作为覆盖层生效，AI 原版保留可回退；类型、边界与引用只读。
      </p>
      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <form v-if="draft" class="stack dialog-form edit-form" @submit.prevent="save">
        <label
          >场景标题<input
            v-model="draft.title"
            maxlength="20"
            required
            :disabled="busy"
          />
        </label>
        <label
          >摘要<textarea
            v-model="draft.summary"
            maxlength="200"
            rows="3"
            :disabled="busy"
          ></textarea>
        </label>
        <div class="edit-row">
          <label
            >场景功能<select v-model="draft.function" :disabled="busy">
              <option v-for="item in functions" :key="item" :value="item">
                {{ item }}
              </option>
            </select></label
          >
          <label
            >叙事视角 <span class="optional">只读</span
            ><input :value="draft.viewpoint" readonly disabled />
          </label>
        </div>
        <fieldset>
          <legend>
            <label class="check-label"
              ><input
                v-model="draft.conflictEnabled"
                type="checkbox"
                :disabled="busy"
              />冲突</label
            >
          </legend>
          <label v-if="draft.conflictEnabled"
            >冲突描述<textarea
              v-model="draft.conflict"
              maxlength="300"
              rows="2"
              :disabled="busy"
            ></textarea>
          </label>
        </fieldset>
        <fieldset>
          <legend>情感</legend>
          <div class="edit-row">
            <label
              >起始情绪<input
                v-model="draft.emotionFrom"
                maxlength="20"
                :disabled="busy"
            /></label>
            <label
              >结束情绪<input
                v-model="draft.emotionTo"
                maxlength="20"
                :disabled="busy"
            /></label>
          </div>
          <label
            >触发点<input
              v-model="draft.emotionTrigger"
              maxlength="200"
              :disabled="busy"
          /></label>
        </fieldset>
        <fieldset>
          <legend>
            <label class="check-label"
              ><input
                v-model="draft.hookEnabled"
                type="checkbox"
                :disabled="busy"
              />场景钩子</label
            >
          </legend>
          <template v-if="draft.hookEnabled">
            <label
              >钩子描述<textarea
                v-model="draft.hookContent"
                maxlength="200"
                rows="2"
                :disabled="busy"
              ></textarea>
            </label>
            <label
              >强度
              <select v-model.number="draft.hookStrength" :disabled="busy">
                <option v-for="level in 5" :key="level" :value="level">
                  {{ level }}
                </option>
              </select>
            </label>
          </template>
        </fieldset>
        <fieldset>
          <legend>事件（{{ draft.events.length }}）</legend>
          <div class="edit-event-list">
            <div
              v-for="(event, index) in draft.events"
              :key="index"
              class="edit-event"
            >
              <span class="edit-event-no">E{{ index + 1 }}</span>
              <textarea
                v-model="event.content"
                rows="2"
                maxlength="300"
                :disabled="busy"
              ></textarea>
              <div class="edit-event-meta">
                <span class="claim-tag" :class="event.claimType">{{
                  claimLabels[event.claimType] ?? event.claimType
                }}</span>
                <span v-if="event.quote" class="edit-quote"
                  >「{{ event.quote }}」</span
                >
              </div>
            </div>
          </div>
        </fieldset>
        <fieldset>
          <legend>人物（{{ draft.characters.length }}）</legend>
          <div class="edit-character-list">
            <div
              v-for="(person, index) in draft.characters"
              :key="index"
              class="edit-character"
            >
              <strong>{{ person.name }}</strong>
              <input
                v-model="person.note"
                maxlength="200"
                placeholder="人物说明"
                :disabled="busy"
              />
              <span v-if="person.quote" class="edit-quote"
                >「{{ person.quote }}」</span
              >
            </div>
          </div>
        </fieldset>
        <p class="muted">
          事件与人物条目数量由 AI 拆解固定，只能校正内容，不能增删。
        </p>
        <div class="dialog-actions">
          <button
            type="button"
            class="secondary-button"
            :disabled="busy"
            @click="emit('close')"
          >
            取消</button
          ><button class="primary-button" type="submit" :disabled="busy">
            {{ busy ? "正在保存…" : "保存校正" }}
          </button>
        </div>
      </form>
    </div>
  </NModal>
</template>
