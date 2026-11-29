import { request, type ModelSettings } from "../../api";

export const getSettings = () => request<ModelSettings>("/ai/settings");

export const updateSettings = (body: {
  baseUrl: string;
  model: string;
  inputPrice: number;
  outputPrice: number;
  apiKey: string | null;
}) => request<ModelSettings>("/ai/settings", { method: "PUT", body });

export const clearKey = () =>
  request<ModelSettings>("/ai/key", { method: "DELETE" });

export const testConnection = () =>
  request<{ ok: boolean; elapsedMs: number }>("/ai/test", { method: "POST" });
