<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { ApiError, refreshCsrf, request, type Account, type Book } from "./api";
import BookWorkspace from "./BookWorkspace.vue";
import ConfirmDialog from "./ConfirmDialog.vue";
import ModelSettings from "./ModelSettings.vue";

const account = ref<Account | null>(null);
let authEpoch = 0;
const books = ref<Book[]>([]);
const loading = ref(true);
const busy = ref(false);
const registrationAllowed = ref(false);
const mode = ref<"login" | "register">("login");
const username = ref("");
const password = ref("");
const confirmation = ref("");
const error = ref("");
const notice = ref("");
const query = ref("");
const title = ref("");
const author = ref("");
const selected = ref<Book | null>(null);
const createDialog = ref<HTMLDialogElement>();
const modelSettings = ref<InstanceType<typeof ModelSettings>>();
const statusLabels: Record<Book["status"], string> = {
  empty: "待导入原文",
  imported: "待切章",
  ready: "可阅读",
};
const visibleBooks = computed(() =>
  books.value.filter((book) =>
    `${book.title} ${book.author}`
      .toLowerCase()
      .includes(query.value.trim().toLowerCase()),
  ),
);
const date = (value: string) =>
  new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" }).format(
    new Date(value),
  );

function clearAccount() {
  authEpoch++;
  account.value = null;
  books.value = [];
  selected.value = null;
  query.value = "";
  title.value = "";
  author.value = "";
  notice.value = "";
  mode.value = "login";
  createDialog.value?.close();
}

function report(cause: unknown) {
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
  if (cause instanceof ApiError && cause.status === 401 && account.value) {
    clearAccount();
    error.value = "登录已过期，请重新登录";
  }
}

async function loadStatus() {
  const status = await request<{ registrationAllowed: boolean }>(
    "/auth/status",
  );
  registrationAllowed.value = status.registrationAllowed;
}

async function initialize() {
  loading.value = true;
  error.value = "";
  try {
    await Promise.all([refreshCsrf(), loadStatus()]);
    try {
      account.value = await request<Account>("/auth/me");
      books.value = await request<Book[]>("/books");
    } catch (cause) {
      if (!(cause instanceof ApiError && cause.status === 401)) throw cause;
      account.value = null;
    }
    mode.value = registrationAllowed.value ? "register" : "login";
  } catch (cause) {
    report(cause);
  } finally {
    loading.value = false;
  }
}

function switchMode() {
  mode.value = mode.value === "login" ? "register" : "login";
  password.value = "";
  confirmation.value = "";
  error.value = "";
}

async function authenticate() {
  if (busy.value) return;
  error.value = "";
  notice.value = "";
  if (mode.value === "register" && password.value !== confirmation.value) {
    error.value = "两次输入的密码不一致";
    return;
  }
  busy.value = true;
  try {
    await refreshCsrf();
    account.value = await request<Account>(`/auth/${mode.value}`, {
      method: "POST",
      body: JSON.stringify({
        username: username.value.trim(),
        password: password.value,
      }),
    });
    authEpoch++;
    password.value = "";
    confirmation.value = "";
    await refreshCsrf();
    books.value = await request<Book[]>("/books");
    await loadStatus();
  } catch (cause) {
    report(cause);
    if (cause instanceof ApiError && cause.code === "REGISTRATION_CLOSED") {
      registrationAllowed.value = false;
      mode.value = "login";
    }
  } finally {
    busy.value = false;
  }
}

async function logout() {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    authEpoch++;
    await request("/auth/logout", { method: "POST" });
    clearAccount();
    await Promise.all([refreshCsrf(), loadStatus()]);
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

function openCreate() {
  title.value = "";
  author.value = "";
  error.value = "";
  createDialog.value?.showModal();
}

async function createBook() {
  if (busy.value || !title.value.trim()) return;
  busy.value = true;
  error.value = "";
  try {
    const book = await request<Book>("/books", {
      method: "POST",
      body: JSON.stringify({
        title: title.value.trim(),
        author: author.value.trim(),
      }),
    });
    books.value.unshift(book);
    query.value = "";
    createDialog.value?.close();
    notice.value = `已创建《${book.title}》，书籍信息已保存`;
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

async function openBook(id: string) {
  if (busy.value || !account.value) return;
  const epoch = authEpoch;
  error.value = "";
  try {
    const book = await request<Book>(`/books/${id}`);
    if (epoch !== authEpoch || !account.value) return;
    selected.value = book;
  } catch (cause) {
    if (epoch === authEpoch) report(cause);
  }
}

function backToLibrary() {
  selected.value = null;
  void refreshBooks();
}

async function refreshBooks() {
  const epoch = authEpoch;
  try {
    const latest = await request<Book[]>("/books");
    if (epoch === authEpoch && account.value) books.value = latest;
  } catch (cause) {
    if (epoch === authEpoch) report(cause);
  }
}

function updateStatus(status: Book["status"]) {
  if (!selected.value) return;
  selected.value = { ...selected.value, status };
  books.value = books.value.map((book) =>
    book.id === selected.value!.id ? { ...book, status } : book,
  );
}

onMounted(initialize);
</script>

<template>
  <div class="app-shell">
    <header class="topbar">
      <a class="brand" href="/" aria-label="Cliff 首页"
        ><span class="brand-mark" aria-hidden="true">C</span
        ><span>CLIFF<span class="brand-sub">拆书工作台</span></span></a
      >
      <div class="topbar-right">
        <span class="private-label">私有工作空间</span
        ><template v-if="account"
          ><span class="username">{{ account.username }}</span
          ><button
            class="text-button"
            :disabled="busy"
            @click="modelSettings?.open()"
          >
            模型设置</button
          ><button class="text-button" :disabled="busy" @click="logout">
            退出登录
          </button></template
        ><span v-else class="edition">PERSONAL EDITION</span>
      </div>
    </header>

    <main v-if="loading" class="loading-state" aria-live="polite">
      <span class="loading-line"></span>正在连接你的书库…
    </main>

    <main v-else-if="!account" class="auth-layout">
      <section class="auth-story">
        <p class="eyebrow light">READ BEYOND THE STORY</p>
        <h1>读懂故事，<br />也读懂<span>写法。</span></h1>
        <p class="story-intro">
          不止记住一本书讲了什么。<br />把阅读里的发现，留给下一次创作。
        </p>
        <div class="book-drawing" aria-hidden="true">
          <div class="draw-page left-page"><i></i><i></i><i></i><i></i></div>
          <div class="draw-page right-page">
            <i></i><i></i><i></i><b>每个好故事<br />都有迹可循。</b>
          </div>
        </div>
        <div class="story-footer">
          <span>你的原文 · 你的笔记 · 你的知识库</span><span>01 / 起点</span>
        </div>
      </section>
      <section class="auth-form-panel">
        <div class="auth-form-content">
          <p class="eyebrow">WELCOME TO CLIFF</p>
          <h2>
            {{ mode === "register" ? "建立你的工作空间" : "回到你的书库" }}
          </h2>
          <p class="muted form-intro">
            {{
              mode === "register"
                ? "创建账号，从第一本值得拆解的书开始。"
                : "登录后，继续积累属于你的创作知识。"
            }}
          </p>
          <form class="stack" @submit.prevent="authenticate">
            <label
              >用户名<input
                v-model="username"
                name="username"
                autocomplete="username"
                placeholder="3–32 位字母、数字或下划线"
                pattern="[A-Za-z0-9_]{3,32}"
                minlength="3"
                maxlength="32"
                required
                :disabled="busy"
            /></label>
            <label
              >密码<input
                v-model="password"
                name="password"
                type="password"
                :autocomplete="
                  mode === 'register' ? 'new-password' : 'current-password'
                "
                placeholder="至少 8 位，建议使用长口令"
                minlength="8"
                maxlength="128"
                required
                :disabled="busy"
            /></label>
            <label v-if="mode === 'register'"
              >确认密码<input
                v-model="confirmation"
                name="confirmation"
                type="password"
                autocomplete="new-password"
                placeholder="再次输入密码"
                minlength="8"
                maxlength="128"
                required
                :disabled="busy"
            /></label>
            <p v-if="error" class="error-message" role="alert">{{ error }}</p>
            <button
              class="primary-button full-width"
              type="submit"
              :disabled="busy"
            >
              {{
                busy
                  ? "正在处理…"
                  : mode === "register"
                    ? "创建账号并进入"
                    : "登录工作空间"
              }}<span aria-hidden="true">→</span>
            </button>
          </form>
          <p v-if="registrationAllowed" class="switch-auth">
            {{ mode === "register" ? "已有账号？" : "还没有账号？"
            }}<button class="text-button" :disabled="busy" @click="switchMode">
              {{ mode === "register" ? "登录" : "注册" }}
            </button>
          </p>
          <p v-else class="security-note">
            此工作空间已关闭注册，仅已有账号可登录。
          </p>
          <div class="auth-footnote">
            <span class="small-rule"></span>内容私有保存，不设公开分享入口
          </div>
          <button
            v-if="error"
            class="text-button retry-button"
            :disabled="busy"
            @click="initialize"
          >
            重新连接服务
          </button>
        </div>
      </section>
    </main>

    <main v-else-if="selected" class="workspace">
      <BookWorkspace
        :book="selected"
        @back="backToLibrary"
        @status="updateStatus"
      />
    </main>

    <main v-else class="workspace">
      <div class="workspace-heading">
        <div>
          <p class="eyebrow">YOUR READING, RECONSTRUCTED</p>
          <h1>
            我的书库<span class="book-count">{{ books.length }}</span>
          </h1>
          <p class="muted">留住每一次阅读，建立自己的创作参考。</p>
        </div>
        <button class="primary-button" @click="openCreate">
          <span class="plus" aria-hidden="true">+</span>新建书籍
        </button>
      </div>
      <div class="library-toolbar">
        <h2>
          全部书籍 <span>{{ books.length }}</span>
        </h2>
        <label class="search-box"
          ><span class="sr-only">搜索书名或作者</span
          ><input
            v-model="query"
            type="search"
            placeholder="搜索书名或作者"
            aria-label="搜索书名或作者"
        /></label>
      </div>
      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <p v-if="notice" class="success-message" role="status">{{ notice }}</p>
      <section v-if="books.length === 0" class="empty-library">
        <div class="empty-book" aria-hidden="true"><span>C</span></div>
        <p class="eyebrow">A NEW CHAPTER STARTS HERE</p>
        <h2>每个创作知识库，<br />都从一本书开始。</h2>
        <p class="muted">先为它留一个位置，之后再逐章深入。</p>
        <button class="secondary-button" @click="openCreate">
          创建第一本书 <span aria-hidden="true">→</span>
        </button>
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
    </main>

    <dialog
      ref="createDialog"
      aria-labelledby="create-title"
      @cancel="error = ''"
    >
      <div class="dialog-heading">
        <p class="eyebrow">NEW BOOK</p>
        <button
          class="close-button"
          aria-label="关闭新建书籍"
          :disabled="busy"
          @click="createDialog?.close()"
        >
          ×
        </button>
      </div>
      <h2 id="create-title">为一本书留个位置</h2>
      <p class="muted">先保存基本信息，创建后即可导入原文。</p>
      <form class="stack dialog-form" @submit.prevent="createBook">
        <label
          >书名<input
            v-model="title"
            name="title"
            maxlength="120"
            required
            autofocus
            placeholder="输入书名"
            :disabled="busy" /></label
        ><label
          >作者 <span class="optional">选填</span
          ><input
            v-model="author"
            name="author"
            maxlength="80"
            placeholder="输入作者姓名"
            :disabled="busy"
        /></label>
        <p v-if="error" class="error-message" role="alert">{{ error }}</p>
        <div class="dialog-actions">
          <button
            type="button"
            class="secondary-button"
            :disabled="busy"
            @click="createDialog?.close()"
          >
            取消</button
          ><button
            class="primary-button"
            type="submit"
            :disabled="busy || !title.trim()"
          >
            {{ busy ? "正在保存…" : "创建书籍" }}
          </button>
        </div>
      </form>
    </dialog>

    <ModelSettings ref="modelSettings" />
    <ConfirmDialog />
  </div>
</template>
