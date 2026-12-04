import { request, type Inspiration } from "../../api";

export const listInspirations = () =>
  request<Inspiration[]>("/inspirations");

export const createInspiration = (content: string, tags: string[]) =>
  request<Inspiration>("/inspirations", {
    method: "POST",
    body: { content, tags },
  });

export const updateInspiration = (id: string, content: string, tags: string[]) =>
  request<Inspiration>(`/inspirations/${id}`, {
    method: "PUT",
    body: { content, tags },
  });

export const deleteInspiration = (id: string) =>
  request<void>(`/inspirations/${id}`, { method: "DELETE" });
