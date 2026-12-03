import {
  request,
  type ModelOption,
  type ModelOptionList,
  type ModelSettingsView,
  type ModelTestResult,
} from "../../api";

export const getSettings = () =>
  request<ModelSettingsView>("/ai/settings");

export const updateSettings = (body: {
  baseUrl: string;
  model: string;
  inputPrice: number;
  outputPrice: number;
  apiKey: string | null;
}) => request<ModelSettingsView>("/ai/settings", { method: "PUT", body });

export const clearKey = () =>
  request<ModelSettingsView>("/ai/key", { method: "DELETE" });

export const testConnection = () =>
  request<ModelTestResult>("/ai/test", { method: "POST" });

export const listModels = () => request<ModelOptionList>("/ai/models");

export const addModel = (body: ModelOption) =>
  request<ModelOptionList>("/ai/models", { method: "POST", body });

export const deleteModel = (model: string) =>
  request<ModelOptionList>(`/ai/models/${encodeURIComponent(model)}`, {
    method: "DELETE",
  });
