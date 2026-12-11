import {
  request,
  type TrinovelIdea,
  type TrinovelNovel,
  type TrinovelNovelInput,
} from "../../api";

export const drawTrinovelIdea = () =>
  request<TrinovelIdea>("/trinovel/ideas", {
    method: "POST",
    timeout: 120_000,
  });

export const listTrinovelNovels = () => request<TrinovelNovel[]>("/trinovel/novels");

export const createTrinovelNovel = (input: TrinovelNovelInput) =>
  request<TrinovelNovel>("/trinovel/novels", {
    method: "POST",
    body: input,
  });

export const updateTrinovelNovel = (id: string, content: string) =>
  request<TrinovelNovel>(`/trinovel/novels/${id}`, {
    method: "PUT",
    body: { content },
  });

export const deleteTrinovelNovel = (id: string) =>
  request<void>(`/trinovel/novels/${id}`, { method: "DELETE" });
