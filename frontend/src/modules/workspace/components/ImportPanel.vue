<script setup lang="ts">
import { ref } from "vue";

defineProps<{ busy: boolean }>();

const emit = defineEmits<{ import: [file: File | null, encoding: string] }>();

const fileInput = ref<HTMLInputElement>();
const encoding = ref("auto");
const pickedName = ref("");

function onPickFile() {
  pickedName.value = fileInput.value?.files?.[0]?.name ?? "";
}

function submit() {
  emit("import", fileInput.value?.files?.[0] ?? null, encoding.value);
}
</script>

<template>
  <section class="import-panel">
    <p class="eyebrow">IMPORT MANUSCRIPT</p>
    <h2>导入原文</h2>
    <p class="muted">支持 .txt / .md / .epub，最大 20 MiB，编码自动识别。</p>
    <div class="import-controls">
      <label class="file-picker" :class="{ disabled: busy }">
        <input
          ref="fileInput"
          type="file"
          accept=".txt,.md,.epub"
          aria-label="选择原文文件"
          :disabled="busy"
          @change="onPickFile"
        />
        <span class="file-picker-button" aria-hidden="true">选择文件</span>
        <span class="file-picker-name">{{
          pickedName || "支持 .txt / .md / .epub"
        }}</span>
      </label>
      <label class="encoding-select"
        >编码<select v-model="encoding" :disabled="busy">
          <option value="auto">自动识别</option>
          <option value="UTF-8">UTF-8</option>
          <option value="GB18030">GB18030</option>
          <option value="GBK">GBK</option>
        </select></label
      >
      <button class="primary-button" :disabled="busy" @click="submit">
        {{ busy ? "正在导入…" : "导入文件" }}
      </button>
    </div>
  </section>
</template>
