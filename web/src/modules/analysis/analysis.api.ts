import {
  request,
  type AnalysisEstimate,
  type AnalysisOverview,
  type AnalysisTask,
  type SceneCatalog,
  type SceneEditInput,
  type SceneView,
} from "../../api";

const base = (bookId: string) => `/books/${bookId}/analysis`;

export const getOverview = (bookId: string) =>
  request<AnalysisOverview>(base(bookId));

export const getEstimate = (bookId: string) =>
  request<AnalysisEstimate>(`${base(bookId)}/estimate`, { method: "POST" });

export const startAnalysis = (bookId: string, budget: number | null) =>
  request<AnalysisTask>(`${base(bookId)}/start`, {
    method: "POST",
    body: { budget },
  });

export const cancelAnalysis = (bookId: string, taskId: string) =>
  request<AnalysisTask>(`${base(bookId)}/${taskId}/cancel`, {
    method: "POST",
  });

export const retryAnalysis = (bookId: string, taskId: string) =>
  request<AnalysisTask>(`${base(bookId)}/${taskId}/retry`, { method: "POST" });

export const rerunChapter = (
  bookId: string,
  chapterId: string,
  feedback: string,
) =>
  request<AnalysisTask>(
    `${base(bookId)}/chapters/${chapterId}/rerun`,
    { method: "POST", body: { feedback }, timeout: 300_000 },
  );

export const getScenes = (bookId: string) =>
  request<SceneCatalog>(`${base(bookId)}/scenes`);

export const getScene = (bookId: string, sceneId: string) =>
  request<SceneView>(`${base(bookId)}/scenes/${sceneId}`);

export const updateSceneEdit = (
  bookId: string,
  sceneId: string,
  input: SceneEditInput,
) =>
  request<SceneView>(`${base(bookId)}/scenes/${sceneId}/edit`, {
    method: "PUT",
    body: input,
  });

export const deleteSceneEdit = (bookId: string, sceneId: string) =>
  request<SceneView>(`${base(bookId)}/scenes/${sceneId}/edit`, {
    method: "DELETE",
  });
