import { defineStore } from "pinia";
import { computed, ref } from "vue";
import type { Book } from "../api";
import * as booksApi from "../modules/library/books.api";

export const useBooksStore = defineStore("books", () => {
  const books = ref<Book[]>([]);
  const loaded = ref(false);
  const loading = ref(false);
  const total = computed(() => books.value.length);

  async function load() {
    loading.value = true;
    try {
      books.value = await booksApi.listBooks();
      loaded.value = true;
    } finally {
      loading.value = false;
    }
  }

  async function create(title: string, author: string) {
    const book = await booksApi.createBook(title, author);
    books.value = [book, ...books.value];
    return book;
  }

  function updateStatus(id: string, status: Book["status"]) {
    books.value = books.value.map((book) =>
      book.id === id ? { ...book, status } : book,
    );
  }

  function replace(book: Book) {
    books.value = books.value.map((item) =>
      item.id === book.id ? book : item,
    );
  }

  function reset() {
    books.value = [];
    loaded.value = false;
  }

  return { books, loaded, loading, total, load, create, updateStatus, replace, reset };
});
