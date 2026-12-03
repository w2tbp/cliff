<script setup lang="ts">
import { computed, ref } from "vue";
import { NButton, NInput, NInputNumber, NModal, NSelect } from "naive-ui";
import type { ModelOption } from "../../api";
import { askConfirm } from "../../confirm";
import { message } from "../../notify";
import * as aiApi from "./ai.api";

const show = ref(false);
const busy = ref(false);
const testing = ref(false);
const modelsBusy = ref(false);
const adding = ref(false);
const error = ref("");
const baseUrl = ref("");
const model = ref("");
const inputPrice = ref<number | null>(2);
const outputPrice = ref<number | null>(8);
const apiKey = ref("");
const hasKey = ref(false);
const models = ref<ModelOption[]>([]);
const newModel = ref("");
const newInput = ref<number | null>(2);
const newOutput = ref<number | null>(8);

const modelOptions = computed(() => {
  const options = models.value.map((item) => ({
    label: item.model,
    value: item.model,
  }));
  if (model.value && !options.some((item) => item.value === model.value))
    options.unshift({ label: `${model.value}（不在列表中）`, value: model.value });
  return options;
});

function onModelChange(value: string | null) {
  const option = models.value.find((item) => item.model === value);
  if (option) {
    inputPrice.value = option.inputPrice;
    outputPrice.value = option.outputPrice;
  }
}

async function open() {
  error.value = "";
  apiKey.value = "";
  adding.value = false;
  show.value = true;
  try {
    const [settings, list] = await Promise.all([
      aiApi.getSettings(),
      aiApi.listModels(),
    ]);
    models.value = list.models;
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

function startAdd() {
  adding.value = true;
  error.value = "";
  newModel.value = "";
  newInput.value = 2;
  newOutput.value = 8;
}

function cancelAdd() {
  adding.value = false;
  newModel.value = "";
}

async function addModelOption() {
  const name = newModel.value.trim();
  if (!name || modelsBusy.value) return;
  modelsBusy.value = true;
  error.value = "";
  try {
    const list = await aiApi.addModel({
      model: name,
      inputPrice: newInput.value ?? 0,
      outputPrice: newOutput.value ?? 0,
    });
    models.value = list.models;
    model.value = name;
    inputPrice.value = newInput.value ?? 0;
    outputPrice.value = newOutput.value ?? 0;
    adding.value = false;
    newModel.value = "";
    message.success(`已添加模型 ${name}`);
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "添加模型失败";
  } finally {
    modelsBusy.value = false;
  }
}

async function removeModelOption() {
  const name = model.value.trim();
  if (!name || modelsBusy.value) return;
  if (
    !(await askConfirm({
      title: `从列表删除 ${name}？`,
      message: "只影响候选列表，已保存的模型设置不会被修改。",
      confirmLabel: "删除",
    }))
  )
    return;
  modelsBusy.value = true;
  error.value = "";
  try {
    const list = await aiApi.deleteModel(name);
    models.value = list.models;
    const next = models.value[0];
    model.value = next?.model ?? "";
    if (next) {
      inputPrice.value = next.inputPrice;
      outputPrice.value = next.outputPrice;
    }
    message.success("已从列表删除");
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "删除模型失败";
  } finally {
    modelsBusy.value = false;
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
            :disabled="busy || modelsBusy"
            style="width: 100%"
            @update:value="onModelChange"
          />
        </label>
        <div class="model-tools">
          <NButton size="small" :disabled="busy || modelsBusy" @click="startAdd">
            新增模型
          </NButton>
          <NButton
            size="small"
            :disabled="busy || modelsBusy || !model.trim()"
            @click="removeModelOption"
          >
            删除当前模型
          </NButton>
        </div>
        <div v-if="adding" class="model-add">
          <p class="muted">新增候选模型</p>
          <label
            >模型名
            <NInput
              v-model:value="newModel"
              placeholder="deepseek-chat"
              :input-props="{ name: 'newModel', maxlength: 64 }"
              :disabled="modelsBusy"
            />
          </label>
          <div class="price-row">
            <label
              >输入单价（元/百万 token）
              <NInputNumber
                v-model:value="newInput"
                :min="0"
                :max="10000"
                :step="0.01"
                :disabled="modelsBusy"
                style="width: 100%"
              />
            </label>
            <label
              >输出单价（元/百万 token）
              <NInputNumber
                v-model:value="newOutput"
                :min="0"
                :max="10000"
                :step="0.01"
                :disabled="modelsBusy"
                style="width: 100%"
              />
            </label>
          </div>
          <div class="model-add-actions">
            <NButton size="small" :disabled="modelsBusy" @click="cancelAdd">
              取消
            </NButton>
            <NButton
              size="small"
              type="primary"
              :loading="modelsBusy"
              :disabled="modelsBusy || !newModel.trim()"
              @click="addModelOption"
            >
              添加
            </NButton>
          </div>
        </div>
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
          模型列表按账号维护，可自行增删。切换模型会按列表单价预填（官方高峰时段、输入按缓存未命中），可按实际计费口径调整。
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
