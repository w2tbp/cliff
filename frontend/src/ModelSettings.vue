<script setup lang="ts">
import { ref } from "vue";
import { askConfirm } from "./confirm";
import { request, type ModelSettings } from "./api";

const dialog = ref<HTMLDialogElement>();
const busy = ref(false);
const testing = ref(false);
const error = ref("");
const notice = ref("");
const baseUrl = ref("");
const model = ref("");
const inputPrice = ref(2);
const outputPrice = ref(8);
const apiKey = ref("");
const hasKey = ref(false);

async function open() {
  error.value = "";
  notice.value = "";
  apiKey.value = "";
  dialog.value?.showModal();
  try {
    const settings = await request<ModelSettings>("/model/settings");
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
  notice.value = "";
  try {
    const settings = await request<ModelSettings>("/model/settings", {
      method: "PUT",
      body: JSON.stringify({
        baseUrl: baseUrl.value.trim(),
        model: model.value.trim(),
        inputPrice: inputPrice.value,
        outputPrice: outputPrice.value,
        apiKey: apiKey.value.trim() || null,
      }),
    });
    hasKey.value = settings.hasKey;
    apiKey.value = "";
    notice.value = "模型设置已保存";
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
  notice.value = "";
  try {
    const settings = await request<ModelSettings>("/model/key", {
      method: "DELETE",
    });
    hasKey.value = settings.hasKey;
    notice.value = "API Key 已清除";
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
  notice.value = "";
  try {
    const outcome = await request<{ ok: boolean; elapsedMs: number }>(
      "/model/test",
      { method: "POST" },
    );
    notice.value = `连接成功（${outcome.elapsedMs} ms）`;
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "连接测试失败";
  } finally {
    testing.value = false;
  }
}

defineExpose({ open });
</script>

<template>
  <dialog ref="dialog" aria-labelledby="model-settings-title">
    <div class="dialog-heading">
      <p class="eyebrow">MODEL SETTINGS</p>
      <button
        class="close-button"
        aria-label="关闭模型设置"
        @click="dialog?.close()"
      >
        ×
      </button>
    </div>
    <h2 id="model-settings-title">模型设置</h2>
    <p class="muted">
      使用你自己的 DeepSeek API Key（BYOK）。Key 加密保存，任何接口都无法读回。
    </p>
    <form class="stack dialog-form" @submit.prevent="save">
      <label
        >Base URL<input
          v-model="baseUrl"
          name="baseUrl"
          maxlength="300"
          required
          placeholder="https://api.deepseek.com"
          :disabled="busy"
      /></label>
      <label
        >模型<input
          v-model="model"
          name="model"
          maxlength="64"
          required
          placeholder="deepseek-chat"
          :disabled="busy"
      /></label>
      <div class="price-row">
        <label
          >输入单价（元/百万 token）<input
            v-model.number="inputPrice"
            name="inputPrice"
            type="number"
            min="0"
            max="10000"
            step="0.01"
            required
            :disabled="busy"
        /></label>
        <label
          >输出单价（元/百万 token）<input
            v-model.number="outputPrice"
            name="outputPrice"
            type="number"
            min="0"
            max="10000"
            step="0.01"
            required
            :disabled="busy"
        /></label>
      </div>
      <label
        >API Key
        <span class="optional">{{
          hasKey ? "已保存，留空则不修改" : "必填"
        }}</span><input
          v-model="apiKey"
          name="apiKey"
          type="password"
          maxlength="200"
          autocomplete="off"
          :placeholder="hasKey ? '••••••••（已加密保存）' : 'sk-…'"
          :disabled="busy"
      /></label>
      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <p v-if="notice" class="success-message" role="status">{{ notice }}</p>
      <div class="dialog-actions">
        <button
          type="button"
          class="secondary-button"
          :disabled="busy || !hasKey"
          @click="clearKey"
        >
          清除 Key</button
        ><button
          type="button"
          class="secondary-button"
          :disabled="busy || testing || !hasKey"
          @click="test"
        >
          {{ testing ? "测试中…" : "连接测试" }}</button
        ><button
          class="primary-button"
          type="submit"
          :disabled="busy || !baseUrl.trim() || !model.trim()"
        >
          {{ busy ? "正在保存…" : "保存设置" }}
        </button>
      </div>
    </form>
  </dialog>
</template>
