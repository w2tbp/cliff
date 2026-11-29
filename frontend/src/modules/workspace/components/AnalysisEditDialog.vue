<script setup lang="ts">
import { ref, watch } from "vue";
import { NModal } from "naive-ui";
import { askConfirm } from "../../../confirm";
import {
  request,
  type ChapterAnalysis,
  type ChapterAnalysisResult,
} from "../../../api";

const props = defineProps<{
  bookId: string;
  view: ChapterAnalysis | null;
}>();
const emit = defineEmits<{
  close: [];
  saved: [view: ChapterAnalysis];
}>();

const show = ref(false);
const busy = ref(false);
const error = ref("");
const draft = ref<ChapterAnalysisResult | null>(null);
const hasConflict = ref(false);
const hasHook = ref(false);

const functions = ["铺垫", "推进", "转折", "高潮", "收束", "过渡"];
const claimTypes = [
  { value: "fact", label: "事实" },
  { value: "inference", label: "推断" },
  { value: "evaluation", label: "评价" },
];

watch(
  () => props.view,
  (view) => {
    error.value = "";
    if (!view) {
      show.value = false;
      draft.value = null;
      return;
    }
    draft.value = JSON.parse(JSON.stringify(view.result)) as ChapterAnalysisResult;
    hasConflict.value = draft.value.conflict !== null;
    hasHook.value = draft.value.hook !== null;
    show.value = true;
  },
);

function onHidden() {
  if (props.view) emit("close");
}

function cancel() {
  emit("close");
}

function toggleConflict() {
  if (!draft.value) return;
  draft.value.conflict = hasConflict.value
    ? { content: "", claimType: "inference", quote: "" }
    : null;
}

function toggleHook() {
  if (!draft.value) return;
  draft.value.hook = hasHook.value
    ? { content: "", strength: 3, quote: "" }
    : null;
}

function addEvent() {
  draft.value?.events.push({ content: "", claimType: "fact", quote: "" });
}

async function removeEvent(index: number) {
  const event = draft.value?.events[index];
  if (!event) return;
  const content = (event.content ?? "").trim();
  if (
    content &&
    !(await askConfirm({
      title: "删除事件？",
      message: `「${content}」将从校正草稿中移除，保存后生效。`,
      confirmLabel: "删除事件",
      danger: true,
    }))
  )
    return;
  draft.value?.events.splice(index, 1);
}

function addCharacter() {
  draft.value?.characters.push({ name: "", note: "", quote: "" });
}

async function removeCharacter(index: number) {
  const person = draft.value?.characters[index];
  if (!person) return;
  const name = (person.name ?? "").trim();
  if (
    name &&
    !(await askConfirm({
      title: "删除人物？",
      message: `「${name}」将从校正草稿中移除，保存后生效。`,
      confirmLabel: "删除人物",
      danger: true,
    }))
  )
    return;
  draft.value?.characters.splice(index, 1);
}

async function save() {
  if (!draft.value || !props.view) return;
  busy.value = true;
  error.value = "";
  try {
    const saved = await request<ChapterAnalysis>(
      `/books/${props.bookId}/analysis/chapters/${props.view.chapterId}/edit`,
      { method: "PUT", body: JSON.stringify({ result: draft.value }) },
    );
    emit("saved", saved);
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "保存失败，请重试";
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
    <div class="modal-panel edit-dialog" aria-labelledby="edit-title">
    <div class="dialog-heading">
      <p class="eyebrow">EDIT ANALYSIS</p>
      <button class="close-button" aria-label="关闭校正" :disabled="busy" @click="cancel">
        ×
      </button>
    </div>
    <h2 id="edit-title">校正章节分析</h2>
    <p v-if="view" class="muted">
      保存后作为覆盖层生效，AI 原版保留可回退；引用将按当前原文重新校验。
    </p>
    <p v-if="error" class="error-message">{{ error }}</p>
    <form v-if="draft" class="stack dialog-form edit-form" @submit.prevent="save">
      <label
        >摘要<textarea
          v-model="draft.summary"
          maxlength="300"
          rows="3"
          required
          :disabled="busy"
        ></textarea>
      </label>
      <div class="edit-row">
        <label
          >章节功能<select v-model="draft.function" :disabled="busy">
            <option v-for="item in functions" :key="item" :value="item">
              {{ item }}
            </option>
          </select></label
        >
        <label
          >叙事视角<input
            v-model="draft.viewpoint"
            maxlength="40"
            required
            :disabled="busy"
        /></label>
      </div>
      <fieldset>
        <legend>事件（{{ draft.events.length }}）</legend>
        <div v-for="(event, index) in draft.events" :key="index" class="edit-item">
          <input
            v-model="event.content"
            maxlength="120"
            placeholder="事件内容"
            required
            :disabled="busy"
          />
          <select v-model="event.claimType" :disabled="busy">
            <option v-for="item in claimTypes" :key="item.value" :value="item.value">
              {{ item.label }}
            </option>
          </select>
          <input
            v-model="event.quote"
            maxlength="50"
            placeholder="原文引用 ≤50 字"
            :disabled="busy"
          />
          <button
            type="button"
            class="text-button danger"
            :disabled="busy"
            @click="removeEvent(index)"
          >
            删除
          </button>
        </div>
        <button type="button" class="text-button" :disabled="busy" @click="addEvent">
          + 添加事件
        </button>
      </fieldset>
      <fieldset>
        <legend>人物（{{ draft.characters.length }}）</legend>
        <div v-for="(person, index) in draft.characters" :key="index" class="edit-item">
          <input
            v-model="person.name"
            maxlength="30"
            placeholder="姓名"
            required
            :disabled="busy"
          />
          <input
            v-model="person.note"
            maxlength="80"
            placeholder="出场说明"
            :disabled="busy"
          />
          <input
            v-model="person.quote"
            maxlength="50"
            placeholder="原文引用 ≤50 字"
            :disabled="busy"
          />
          <button
            type="button"
            class="text-button danger"
            :disabled="busy"
            @click="removeCharacter(index)"
          >
            删除
          </button>
        </div>
        <button
          type="button"
          class="text-button"
          :disabled="busy"
          @click="addCharacter"
        >
          + 添加人物
        </button>
      </fieldset>
      <fieldset>
        <legend>
          <label class="check-label"
            ><input
              v-model="hasConflict"
              type="checkbox"
              :disabled="busy"
              @change="toggleConflict"
            />冲突</label
          >
        </legend>
        <div v-if="draft.conflict" class="edit-item">
          <input
            v-model="draft.conflict.content"
            maxlength="120"
            placeholder="冲突内容"
            required
            :disabled="busy"
          />
          <select v-model="draft.conflict.claimType" :disabled="busy">
            <option v-for="item in claimTypes" :key="item.value" :value="item.value">
              {{ item.label }}
            </option>
          </select>
          <input
            v-model="draft.conflict.quote"
            maxlength="50"
            placeholder="原文引用 ≤50 字"
            :disabled="busy"
          />
        </div>
      </fieldset>
      <fieldset>
        <legend>情绪</legend>
        <div class="edit-item">
          <input
            v-model="draft.emotion.from"
            maxlength="20"
            placeholder="起始情绪"
            required
            :disabled="busy"
          />
          <input
            v-model="draft.emotion.to"
            maxlength="20"
            placeholder="结束情绪"
            required
            :disabled="busy"
          />
          <input
            v-model="draft.emotion.trigger"
            maxlength="60"
            placeholder="触发点"
            :disabled="busy"
          />
          <input
            v-model="draft.emotion.quote"
            maxlength="50"
            placeholder="原文引用 ≤50 字"
            :disabled="busy"
          />
        </div>
      </fieldset>
      <fieldset>
        <legend>
          <label class="check-label"
            ><input
              v-model="hasHook"
              type="checkbox"
              :disabled="busy"
              @change="toggleHook"
            />章末钩子</label
          >
        </legend>
        <div v-if="draft.hook" class="edit-item">
          <input
            v-model="draft.hook.content"
            maxlength="100"
            placeholder="钩子内容"
            required
            :disabled="busy"
          />
          <select v-model.number="draft.hook.strength" :disabled="busy">
            <option v-for="level in 5" :key="level" :value="level">
              强度 {{ level }}
            </option>
          </select>
          <input
            v-model="draft.hook.quote"
            maxlength="50"
            placeholder="原文引用 ≤50 字"
            :disabled="busy"
          />
        </div>
      </fieldset>
      <div class="dialog-actions">
        <button
          type="button"
          class="secondary-button"
          :disabled="busy"
          @click="cancel"
        >
          取消</button
        ><button class="primary-button" type="submit" :disabled="busy">
          保存校正
        </button>
      </div>
    </form>
    </div>
  </NModal>
</template>