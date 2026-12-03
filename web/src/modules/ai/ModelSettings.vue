<script setup lang="ts">
import { computed, ref } from "vue";
import { NButton, NInput, NInputNumber, NModal, NSelect } from "naive-ui";
import { askConfirm } from "../../confirm";
import { message } from "../../notify";
import * as aiApi from "./ai.api";

const MODEL_OPTIONS = [
  { label: "deepseek-flash", value: "deepseek-flash" },
  { label: "deepseek-pro", value: "deepseek-pro" },
];

const MODEL_PRICES: Record<string, { input: number; output: number }> = {
  "deepseek-flash": { input: 2, output: 8 },
  "deepseek-pro": { input: 9, output: 27 },
};

const show = ref(false);
const busy = ref(false);
const testing = ref(false);
const error = ref("");
const baseUrl = ref("");
const model = ref("");
const inputPrice = ref<number | null>(2);
const outputPrice = ref<number | null>(8);
const apiKey = ref("");
const hasKey = ref(false);

const modelOptions = computed(() =>
  model.value && !MODEL_OPTIONS.some((item) => item.value === model.value)
    ? [...MODEL_OPTIONS, { label: model.value, value: model.value }]
    : MODEL_OPTIONS,
);

function onModelChange(value: string | null) {
  const price = value ? MODEL_PRICES[value] : undefined;
  if (price) {
    inputPrice.value = price.input;
    outputPrice.value = price.output;
  }
}

async function open() {
  error.value = "";
  apiKey.value = "";
  show.value = true;
  try {
    const settings = await aiApi.getSettings();
    baseUrl.value = settings.baseUrl;
    model.value = settings.model;
    inputPrice.value = settings.inputPrice;
    outputPrice.value = settings.outputPrice;
    hasKey.value = settings.hasKey;
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "读取模型设置失败";
  }
}

async function save() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    const settings = await aiApi.updateSettings({
      baseUrl: baseUrl.value.trim(),
      model: model.value.trim(),
      inputPrice: inputPrice.value ?? 0,
      outputPrice: outputPrice.value ?? 0,
      apiKey: apiKey.value.trim() || null,
    });
    hasKey.value = settings.hasKey;
    apiKey.value = "";
    message.success("模型设置已保存");
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "保存失败";
  } finally {
    busy.value = false;
  }
}

async function clearKey() {
  if (busy.value || !hasKey.value) return;
  if (
    !(await askConfirm({
      title: "清除已保存的 API Key？",
      message: "清除后需重新填写才能发起分析。",
      confirmLabel: "清除 Key",
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    const settings = await aiApi.clearKey();
    hasKey.value = settings.hasKey;
    message.success("API Key 已清除");
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "清除失败";
  } finally {
    busy.value = false;
  }
}

async function test() {
  if (testing.value) return;
  testing.value = true;
  error.value = "";
  try {
    const outcome = await aiApi.testConnection();
    message.success(`连接成功（${outcome.model} · ${outcome.elapsedMs} ms）`);
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "连接测试失败";
  } finally {
    testing.value = false;
  }
}

defineExpose({ open });
</script>

<template>
  <NModal
    v-model:show="show"
    :mask-closable="!busy"
    :close-on-esc="!busy"
    :auto-focus="false"
  >
    <div class="modal-panel" aria-labelledby="model-settings-title">
      <div class="dialog-heading">
        <p class="eyebrow">MODEL SETTINGS</p>
        <button
          class="close-button"
          aria-label="关闭模型设置"
          @click="show = false"
        >
          ×
        </button>
      </div>
      <h2 id="model-settings-title">模型设置</h2>
      <p class="muted">
        使用你自己的 DeepSeek API
        Key（BYOK）。Key 加密保存，任何接口都无法读回。
      </p>
      <form class="stack dialog-form" @submit.prevent="save">
        <label
          >Base URL
          <NInput
            v-model:value="baseUrl"
            placeholder="https://api.deepseek.com"
            :input-props="{ name: 'baseUrl', maxlength: 300 }"
            :disabled="busy"
          />
        </label>
        <label
          >模型
          <NSelect
            v-model:value="model"
            :options="modelOptions"
            :disabled="busy"
            style="width: 100%"
            @update:value="onModelChange"
          />
        </label>
        <div class="price-row">
          <label
            >输入单价（元/百万 token）
            <NInputNumber
              v-model:value="inputPrice"
              :min="0"
              :max="10000"
              :step="0.01"
              :disabled="busy"
              style="width: 100%"
            />
          </label>
          <label
            >输出单价（元/百万 token）
            <NInputNumber
              v-model:value="outputPrice"
              :min="0"
              :max="10000"
              :step="0.01"
              :disabled="busy"
              style="width: 100%"
            />
          </label>
        </div>
        <p class="muted">
          切换模型会按官方标准价预填（高峰时段、输入按缓存未命中），可按实际计费口径调整。
        </p>
        <label
          >API Key
          <span class="optional">{{
            hasKey ? "已保存，留空则不修改" : "必填"
          }}</span>
          <NInput
            v-model:value="apiKey"
            type="password"
            show-password-on="click"
            :placeholder="hasKey ? '••••••••（已加密保存）' : 'sk-…'"
            :input-props="{ name: 'apiKey', maxlength: 200, autocomplete: 'off' }"
            :disabled="busy"
          />
        </label>
        <p v-if="error" class="error-message" role="alert">{{ error }}</p>
        <div class="dialog-actions">
          <NButton :disabled="busy || !hasKey" @click="clearKey">
            清除 Key
          </NButton>
          <NButton :disabled="busy || testing || !hasKey" @click="test">
            {{ testing ? "测试中…" : "连接测试" }}
          </NButton>
          <NButton
            type="primary"
            attr-type="submit"
            :loading="busy"
            :disabled="busy || !baseUrl.trim() || !model.trim()"
          >
            保存设置
          </NButton>
        </div>
      </form>
    </div>
  </NModal>
</template>
