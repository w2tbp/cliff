import {
  request,
  type Chapter,
  type ChapterContent,
  type CleaningPreview,
  type SourceView,
} from "../../api";

export const getSource = (bookId: string) =>
  request<SourceView>(`/books/${bookId}/source`);

export const importSource = (
  bookId: string,
  file: File,
  encoding: string,
  replace: boolean,
) => {
  const form = new FormData();
  form.append("file", file);
  if (encoding !== "auto" && !file.name.toLowerCase().endsWith(".epub"))
    form.append("encoding", encoding);
  if (replace) form.append("replace", "true");
  return request<SourceView>(`/books/${bookId}/import`, {
    method: "POST",
    body: form,
    timeout: 120_000,
  });
};

export const previewCleaning = (bookId: string) =>
  request<CleaningPreview>(`/books/${bookId}/cleaning/preview`);

export const applyCleaning = (bookId: string, lines: number[]) =>
  request<{ removed: number; source: SourceView }>(
    `/books/${bookId}/cleaning/apply`,
    { method: "POST", body: { lines } },
  );

export const splitChapters = (bookId: string) =>
  request<{ count: number; chapters: Chapter[] }>(`/books/${bookId}/split`, {
    method: "POST",
  });

export const listChapters = (bookId: string) =>
  request<Chapter[]>(`/books/${bookId}/chapters`);

export const getChapterContent = (bookId: string, chapterId: string) =>
  request<ChapterContent>(`/books/${bookId}/chapters/${chapterId}`);

export const renameChapter = (
  bookId: string,
  chapterId: string,
  title: string,
) =>
  request<Chapter>(`/books/${bookId}/chapters/${chapterId}`, {
    method: "PATCH",
    body: { title },
  });

export const mergeChapters = (bookId: string, ids: string[]) =>
  request<Chapter[]>(`/books/${bookId}/chapters/merge`, {
    method: "POST",
    body: { ids },
  });

export const splitChapter = (
  bookId: string,
  chapterId: string,
  offset: number,
) =>
  request<Chapter[]>(`/books/${bookId}/chapters/${chapterId}/split`, {
    method: "POST",
    body: { offset },
  });

export const deleteChapter = (bookId: string, chapterId: string) =>
  request<Chapter[]>(`/books/${bookId}/chapters/${chapterId}`, {
    method: "DELETE",
  });

export const reorderChapters = (bookId: string, ids: string[]) =>
  request<Chapter[]>(`/books/${bookId}/chapters/reorder`, {
    method: "POST",
    body: { ids },
  });
