<script setup lang="ts">
import { computed, ref } from "vue";
import { NConfigProvider, dateZhCN, zhCN } from "naive-ui";
import { useRoute, useRouter } from "vue-router";
import ModelSettings from "./modules/ai/ModelSettings.vue";
import { useAuthStore } from "./stores/auth";
import { useBooksStore } from "./stores/books";
import { naiveThemeOverrides } from "./theme/naive";

const auth = useAuthStore();
const books = useBooksStore();
const router = useRouter();
const route = useRoute();
const modelSettings = ref<InstanceType<typeof ModelSettings>>();
const loggingOut = ref(false);
const inWorkspace = computed(() => route.name === "workspace");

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
    <div class="app-shell" :class="{ 'shell-workspace': inWorkspace }">
      <header class="topbar">
        <RouterLink class="brand" to="/" aria-label="Cliff 首页"
          ><span class="brand-mark" aria-hidden="true">C</span
          ><span>CLIFF<span class="brand-sub">拆书工作台</span></span></RouterLink
        >
        <div class="topbar-right">
          <span class="private-label">私有工作空间</span
          ><template v-if="auth.authenticated"
            ><span class="username">{{ auth.account?.username }}</span
            ><RouterLink class="text-button topbar-link" :to="{ name: 'inspirations' }"
              >灵感碎片</RouterLink
            ><button
              class="text-button"
              :disabled="auth.busy"
              @click="modelSettings?.open()"
            >
              模型设置</button
            ><button
              class="text-button"
              :disabled="loggingOut"
              @click="logout"
            >
              退出登录
            </button></template
          ><span v-else class="edition">PERSONAL EDITION</span>
        </div>
      </header>

      <main v-if="!auth.ready" class="loading-state" aria-live="polite">
        <span class="loading-line"></span>正在连接你的书库…
      </main>
      <RouterView v-else />
    </div>

    <ModelSettings ref="modelSettings" />
  </NConfigProvider>
</template>
