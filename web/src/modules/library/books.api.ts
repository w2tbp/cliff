import { request, type Book } from "../../api";

export const listBooks = () => request<Book[]>("/books");

export const getBook = (id: string) => request<Book>(`/books/${id}`);

export const createBook = (title: string, author: string) =>
  request<Book>("/books", { method: "POST", body: { title, author } });

export const deleteBook = (id: string) =>
  request<void>(`/books/${id}`, { method: "DELETE" });
