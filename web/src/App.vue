<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { NConfigProvider, dateZhCN, zhCN } from "naive-ui";
import { useRoute, useRouter } from "vue-router";
import AppVersion from "./components/AppVersion.vue";
import { useAuthStore } from "./stores/auth";
import { useBooksStore } from "./stores/books";
import { naiveThemeOverrides } from "./theme/naive";

const auth = useAuthStore();
const books = useBooksStore();
const router = useRouter();
const route = useRoute();
const loggingOut = ref(false);
const menuOpen = ref(false);
const isMobile = ref(false);
const menuButton = ref<HTMLButtonElement | null>(null);
const sidebar = ref<HTMLElement | null>(null);
let mobileMedia: MediaQueryList | null = null;
const showShell = computed(
  () => auth.authenticated && route.name !== "login",
);
const activeSection = computed(() => {
  if (route.name === "inspirations") return "inspirations";
  if (route.name === "trinovel") return "trinovel";
  if (route.name === "settings") return "settings";
  return "library";
});
const userInitial = computed(
  () => auth.account?.username.slice(0, 1).toUpperCase() ?? "C",
);

function syncMobile(event: MediaQueryList | MediaQueryListEvent) {
  isMobile.value = event.matches;
  if (!event.matches) menuOpen.value = false;
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape" && menuOpen.value) menuOpen.value = false;
}

async function closeMenu() {
  menuOpen.value = false;
  await nextTick();
  if (isMobile.value) menuButton.value?.focus();
}

onMounted(() => {
  mobileMedia = window.matchMedia("(max-width: 960px)");
  syncMobile(mobileMedia);
  mobileMedia.addEventListener("change", syncMobile);
  window.addEventListener("keydown", onKeydown);
});

onUnmounted(() => {
  mobileMedia?.removeEventListener("change", syncMobile);
  window.removeEventListener("keydown", onKeydown);
});

watch(
  () => route.fullPath,
  () => {
    menuOpen.value = false;
  },
);

watch(menuOpen, async (open) => {
  if (open) {
    await nextTick();
    sidebar.value?.querySelector<HTMLElement>(".sidebar-link")?.focus();
    return;
  }
  const focusInside = sidebar.value?.contains(document.activeElement) ?? false;
  if (isMobile.value && focusInside) {
    await nextTick();
    menuButton.value?.focus();
  }
});

async function logout() {
  if (loggingOut.value) return;
  loggingOut.value = true;
  try {
    await auth.logout();
    books.reset();
    await router.push({ name: "login" });
  } finally {
    loggingOut.value = false;
  }
}
</script>

<template>
  <NConfigProvider
    :locale="zhCN"
    :date-locale="dateZhCN"
    :theme-overrides="naiveThemeOverrides"
  >
    <div v-if="showShell" class="app-shell app-layout">
      <header class="mobile-bar">
        <button
          ref="menuButton"
          class="menu-toggle"
          type="button"
          aria-label="打开菜单"
          aria-controls="app-sidebar"
          :aria-expanded="menuOpen"
          @click="menuOpen = true"
        >
          <span></span><span></span><span></span>
        </button>
        <RouterLink class="mobile-brand" to="/"
          >CLIFF<span>创作工作台</span></RouterLink
        >
      </header>

      <button
        v-if="menuOpen"
        class="sidebar-scrim"
        type="button"
        aria-label="关闭菜单"
        @click="closeMenu"
      ></button>

      <aside
        id="app-sidebar"
        ref="sidebar"
        class="sidebar"
        :class="{ open: menuOpen }"
        :inert="isMobile && !menuOpen"
        :aria-hidden="isMobile && !menuOpen ? 'true' : undefined"
        aria-label="主导航与账号"
      >
        <RouterLink
          class="sidebar-brand"
          to="/"
          aria-label="Cliff 创作工作台首页"
          @click="menuOpen = false"
        >
          <span class="brand-mark" aria-hidden="true">C</span>
          <span class="sidebar-brand-copy"
            ><strong>CLIFF</strong><span>创作工作台</span></span
          >
        </RouterLink>
        <p class="sidebar-slogan">先做个垃圾出来，别想着一次成功</p>

        <nav class="sidebar-nav" aria-label="主导航">
          <RouterLink
            class="sidebar-link"
            :class="{ active: activeSection === 'library' }"
            :aria-current="activeSection === 'library' ? 'page' : undefined"
            :to="{ name: 'library' }"
            @click="menuOpen = false"
          >
            <span class="sidebar-index">01</span>
            <span class="sidebar-link-copy"
              ><span class="sidebar-label">拆书</span
              ><span class="sidebar-note">DECONSTRUCT</span></span
            >
          </RouterLink>
          <RouterLink
            class="sidebar-link"
            :class="{ active: activeSection === 'inspirations' }"
            :aria-current="
              activeSection === 'inspirations' ? 'page' : undefined
            "
            :to="{ name: 'inspirations' }"
            @click="menuOpen = false"
          >
            <span class="sidebar-index">02</span>
            <span class="sidebar-link-copy"
              ><span class="sidebar-label">灵感碎片</span
              ><span class="sidebar-note">COMPOST</span></span
            >
          </RouterLink>
          <RouterLink
            class="sidebar-link"
            :class="{ active: activeSection === 'trinovel' }"
            :aria-current="activeSection === 'trinovel' ? 'page' : undefined"
            :to="{ name: 'trinovel' }"
            @click="menuOpen = false"
          >
            <span class="sidebar-index">03</span>
            <span class="sidebar-link-copy"
              ><span class="sidebar-label">三词小说</span
              ><span class="sidebar-note">TRINOVEL</span></span
            >
          </RouterLink>
          <RouterLink
            class="sidebar-link"
            :class="{ active: activeSection === 'settings' }"
            :aria-current="activeSection === 'settings' ? 'page' : undefined"
            :to="{ name: 'settings' }"
            @click="menuOpen = false"
          >
            <span class="sidebar-index">04</span>
            <span class="sidebar-link-copy"
              ><span class="sidebar-label">系统配置</span
              ><span class="sidebar-note">SETTINGS</span></span
            >
          </RouterLink>
        </nav>

        <div class="sidebar-foot">
          <div class="sidebar-user">
            <span class="sidebar-avatar" aria-hidden="true">{{
              userInitial
            }}</span>
            <div class="sidebar-user-copy">
              <p class="sidebar-username">{{ auth.account?.username }}</p>
              <span class="sidebar-user-note">私有创作工作台</span>
            </div>
          </div>
          <button
            class="sidebar-logout"
            type="button"
            :disabled="loggingOut"
            @click="logout"
          >
            <span>{{ loggingOut ? "正在退出…" : "退出登录" }}</span
            ><span aria-hidden="true">→</span>
          </button>
          <AppVersion class="sidebar-version" />
        </div>
      </aside>

      <div class="app-main">
        <div v-if="!auth.ready" class="loading-state" aria-live="polite">
          <span class="loading-line"></span>正在连接你的创作工作台…
        </div>
        <RouterView v-else />
      </div>
    </div>

    <div v-else class="app-shell app-shell-bare">
      <div v-if="!auth.ready" class="loading-state" aria-live="polite">
        <span class="loading-line"></span>正在连接你的创作工作台…
      </div>
      <RouterView v-else />
    </div>
  </NConfigProvider>
</template>
