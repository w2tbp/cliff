<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { NButton, NInput, NModal } from "naive-ui";
import { useRouter } from "vue-router";
import { ApiError, type Book } from "../../api";
import { message } from "../../notify";
import { useAuthStore } from "../../stores/auth";
import { useBooksStore } from "../../stores/books";

const auth = useAuthStore();
const books = useBooksStore();
const router = useRouter();
const query = ref("");
const error = ref("");
const createOpen = ref(false);
const creating = ref(false);
const title = ref("");
const author = ref("");
const statusLabels: Record<Book["status"], string> = {
  empty: "待导入原文",
  imported: "待切章",
  ready: "可阅读",
};
const visibleBooks = computed(() =>
  books.books.filter((book) =>
    `${book.title} ${book.author}`
      .toLowerCase()
      .includes(query.value.trim().toLowerCase()),
  ),
);
const date = (value: string) =>
  new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" }).format(
    new Date(value),
  );

function report(cause: unknown) {
  if (cause instanceof ApiError && cause.status === 401) {
    auth.clear();
    void router.replace({ name: "login" });
    error.value = "登录已过期，请重新登录";
    return;
  }
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
}

async function load() {
  error.value = "";
  try {
    await books.load();
  } catch (cause) {
    report(cause);
  }
}

function openCreate() {
  title.value = "";
  author.value = "";
  createOpen.value = true;
}

async function createBook() {
  if (creating.value || !title.value.trim()) return;
  creating.value = true;
  error.value = "";
  try {
    const book = await books.create(title.value.trim(), author.value.trim());
    query.value = "";
    createOpen.value = false;
    message.success(`已创建《${book.title}》，书籍信息已保存`);
  } catch (cause) {
    report(cause);
  } finally {
    creating.value = false;
  }
}

function openBook(id: string) {
  void router.push({ name: "workspace", params: { bookId: id } });
}

onMounted(load);
</script>

<template>
  <main class="workspace">
    <div class="workspace-heading">
      <div>
        <p class="eyebrow">YOUR READING, RECONSTRUCTED</p>
        <h1>我的书库<span class="book-count">{{ books.total }}</span></h1>
        <p class="muted">留住每一次阅读，建立自己的创作参考。</p>
      </div>
      <NButton type="primary" size="large" @click="openCreate">
        <span class="plus" aria-hidden="true">+</span>新建书籍
      </NButton>
    </div>
    <div class="library-toolbar">
      <h2>全部书籍 <span>{{ books.total }}</span></h2>
      <label class="search-box"
        ><span class="sr-only">搜索书名或作者</span
        ><NInput
          v-model:value="query"
          placeholder="搜索书名或作者"
          aria-label="搜索书名或作者"
          :input-props="{ type: 'search' }"
      /></label>
    </div>
    <p v-if="error" class="error-message" role="alert">{{ error }}</p>
    <section v-if="books.loading && !books.loaded" class="empty-library">
      <span class="loading-line"></span>
      <p class="muted">正在读取书库…</p>
    </section>
    <section v-else-if="books.total === 0" class="empty-library">
      <div class="empty-book" aria-hidden="true"><span>C</span></div>
      <p class="eyebrow">A NEW CHAPTER STARTS HERE</p>
      <h2>每个创作知识库，<br />都从一本书开始。</h2>
      <p class="muted">先为它留一个位置，之后再逐章深入。</p>
      <NButton class="secondary-button" @click="openCreate">
        创建第一本书 →
      </NButton>
    </section>
    <section v-else-if="visibleBooks.length === 0" class="empty-search">
      <h2>没有找到匹配的书籍</h2>
      <p class="muted">试试其他书名或作者。</p>
      <button class="text-button" @click="query = ''">清除搜索</button>
    </section>
    <section v-else class="book-grid" aria-label="书籍列表">
      <button
        v-for="(book, index) in visibleBooks"
        :key="book.id"
        class="book-card"
        @click="openBook(book.id)"
      >
        <div class="book-cover" :class="`cover-${index % 4}`">
          <span class="cover-series">SPECIMEN / CLIFF</span
          ><span class="cover-title">{{ book.title }}</span
          ><span class="cover-author">{{ book.author || "作者未填写" }}</span
          ><span class="cover-line"></span>
          <span class="cover-index" aria-hidden="true">{{
            String(index + 1).padStart(2, "0")
          }}</span>
        </div>
        <div class="book-info">
          <span class="book-status" :class="`status-${book.status}`">{{
            statusLabels[book.status]
          }}</span>
          <h3>{{ book.title }}</h3>
          <p>
            {{ book.author || "作者未填写"
            }}<span>{{ date(book.createdAt) }}</span>
          </p>
        </div>
      </button>
    </section>
    <footer class="workspace-footer">
      <span>CLIFF · 看见故事背后的结构</span><span>仅自己可见</span>
    </footer>

    <NModal
      v-model:show="createOpen"
      :mask-closable="!creating"
      :close-on-esc="!creating"
      :auto-focus="false"
    >
      <div class="modal-panel" aria-labelledby="create-title">
        <div class="dialog-heading">
          <p class="eyebrow">NEW BOOK</p>
          <button
            class="close-button"
            aria-label="关闭新建书籍"
            :disabled="creating"
            @click="createOpen = false"
          >
            ×
          </button>
        </div>
        <h2 id="create-title">为一本书留个位置</h2>
        <p class="muted">先保存基本信息，创建后即可导入原文。</p>
        <form class="stack dialog-form" @submit.prevent="createBook">
          <label
            >书名
            <NInput
              v-model:value="title"
              placeholder="输入书名"
              :input-props="{ name: 'title', maxlength: 120, required: true }"
              :disabled="creating"
            />
          </label>
          <label
            >作者 <span class="optional">选填</span>
            <NInput
              v-model:value="author"
              placeholder="输入作者姓名"
              :input-props="{ name: 'author', maxlength: 80 }"
              :disabled="creating"
            />
          </label>
          <div class="dialog-actions">
            <NButton :disabled="creating" @click="createOpen = false">
              取消
            </NButton>
            <NButton
              type="primary"
              attr-type="submit"
              :loading="creating"
              :disabled="creating || !title.trim()"
            >
              {{ creating ? "正在保存…" : "创建书籍" }}
            </NButton>
          </div>
        </form>
      </div>
    </NModal>
  </main>
</template>
