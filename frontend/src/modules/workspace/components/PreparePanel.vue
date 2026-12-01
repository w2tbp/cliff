<script setup lang="ts">
import { ref } from "vue";
import type {
  CleaningPreview,
  Source,
  SplitSuggestion,
} from "../../../api";

defineProps<{
  busy: boolean;
  source: Source;
  suggestions: SplitSuggestion | null;
  cleaning: CleaningPreview | null;
  selectedLines: Set<number>;
}>();

const emit = defineEmits<{
  "preview-cleaning": [];
  "suggest-split": [];
  split: [];
  "apply-suggestions": [];
  "dismiss-suggestions": [];
  "toggle-line": [line: number];
  "apply-cleaning": [];
  "dismiss-cleaning": [];
  import: [file: File | null, encoding: string];
}>();

const fileInput = ref<HTMLInputElement>();
const encoding = ref("auto");
const pickedName = ref("");

function onPickFile() {
  pickedName.value = fileInput.value?.files?.[0]?.name ?? "";
}

function submitImport() {
  emit("import", fileInput.value?.files?.[0] ?? null, encoding.value);
}
</script>

<template>
  <section class="prepare-panel">
    <div class="source-card">
      <p class="eyebrow">SOURCE READY</p>
      <h2>核对与切章</h2>
      <p class="muted">
        {{ source.filename }} · {{ source.encoding }} ·
        {{ source.charCount.toLocaleString() }} 字
        {{ source.cleaned ? "· 已清洗" : "· 未清洗" }}
      </p>
      <pre class="source-preview">{{ source.preview }}</pre>
      <div class="prepare-actions">
        <button
          class="secondary-button"
          :disabled="busy"
          @click="emit('preview-cleaning')"
        >
          清洗预览
        </button>
        <button
          class="secondary-button"
          :disabled="busy"
          @click="emit('suggest-split')"
        >
          模型兜底切章
        </button>
        <button class="primary-button" :disabled="busy" @click="emit('split')">
          自动切章
        </button>
      </div>
      <div v-if="suggestions" class="suggestion-panel">
        <h3>模型切章建议（{{ suggestions.proposals.length }} 章）</h3>
        <p class="muted">
          本次调用
          {{ suggestions.inputTokens + suggestions.outputTokens }} token，约
          {{ suggestions.cost.toFixed(4) }}
          元。请核对标题与位置后应用。
        </p>
        <ul class="suggestion-list">
          <li v-for="(proposal, index) in suggestions.proposals" :key="index">
            <span class="cleaning-line-no">{{ index + 1 }}</span>
            <span>{{ proposal.title }}</span>
            <span class="muted">偏移 {{ proposal.start }}</span>
          </li>
        </ul>
        <div class="prepare-actions">
          <button
            class="primary-button"
            :disabled="busy"
            @click="emit('apply-suggestions')"
          >
            应用模型切章（{{ suggestions.proposals.length }} 章）
          </button>
          <button
            class="text-button"
            :disabled="busy"
            @click="emit('dismiss-suggestions')"
          >
            放弃建议
          </button>
        </div>
      </div>
      <details class="reimport">
        <summary>编码不对？重新导入</summary>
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
          <button
            class="secondary-button"
            :disabled="busy"
            @click="submitImport"
          >
            替换导入
          </button>
        </div>
      </details>
    </div>
    <div v-if="cleaning" class="cleaning-panel">
      <h3 :title="cleaning.rules.map((r) => r.description).join('、')">
        清洗预览（{{ cleaning.matches.length }} 行命中）
      </h3>
      <p class="muted">取消勾选可保留该行；应用后需重新切章。</p>
      <ul class="cleaning-list">
        <li v-for="match in cleaning.matches" :key="match.line">
          <label
            ><input
              type="checkbox"
              :checked="selectedLines.has(match.line)"
              :disabled="busy"
              @change="emit('toggle-line', match.line)"
            /><span class="cleaning-line-no">第 {{ match.line }} 行</span
            ><span class="cleaning-text">{{ match.text }}</span></label
          >
        </li>
      </ul>
      <div class="prepare-actions">
        <button
          class="primary-button"
          :disabled="busy || selectedLines.size === 0"
          @click="emit('apply-cleaning')"
        >
          应用清洗（{{ selectedLines.size }} 行）
        </button>
        <button
          class="text-button"
          :disabled="busy"
          @click="emit('dismiss-cleaning')"
        >
          收起预览
        </button>
      </div>
    </div>
  </section>
</template>
