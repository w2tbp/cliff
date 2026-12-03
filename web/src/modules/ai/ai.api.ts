import {
  request,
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
