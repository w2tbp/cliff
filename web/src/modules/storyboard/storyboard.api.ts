import {
  request,
  type StoryboardEditInput,
  type StoryboardEstimate,
  type StoryboardTask,
  type StoryboardView,
} from "../../api";

const base = (bookId: string) => `/books/${bookId}/storyboard`;

export const getView = (bookId: string) => request<StoryboardView>(base(bookId));

export const getEstimate = (bookId: string) =>
  request<StoryboardEstimate>(`${base(bookId)}/estimate`, { method: "POST" });

export const startStoryboard = (
  bookId: string,
  budget: number | null,
  feedback: string,
) =>
  request<StoryboardTask>(`${base(bookId)}/start`, {
    method: "POST",
    body: { budget, feedback },
  });

export const cancelStoryboard = (bookId: string, taskId: string) =>
  request<StoryboardTask>(`${base(bookId)}/${taskId}/cancel`, {
    method: "POST",
  });

export const retryStoryboard = (
  bookId: string,
  taskId: string,
  feedback: string,
) =>
  request<StoryboardTask>(`${base(bookId)}/${taskId}/retry`, {
    method: "POST",
    body: { feedback },
  });

export const editBoard = (bookId: string, input: StoryboardEditInput) =>
  request<StoryboardView>(`${base(bookId)}/edit`, {
    method: "PUT",
    body: input,
  });

export const deleteEdit = (bookId: string) =>
  request<StoryboardView>(`${base(bookId)}/edit`, { method: "DELETE" });
