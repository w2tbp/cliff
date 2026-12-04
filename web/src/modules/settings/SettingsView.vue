<script setup lang="ts">
import { ref } from "vue";
import { useRouter } from "vue-router";
import AppFooter from "../../components/AppFooter.vue";
import { useAuthStore } from "../../stores/auth";
import { useBooksStore } from "../../stores/books";
import ModelSettings from "../ai/ModelSettings.vue";

const auth = useAuthStore();
const books = useBooksStore();
const router = useRouter();
const loggingOut = ref(false);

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
  <main class="workspace settings-workspace">
    <div class="workspace-heading settings-heading">
      <div>
        <p class="eyebrow">WORKBENCH / SETTINGS</p>
        <h1>系统配置</h1>
        <p class="muted">账号与模型设置，决定这座创作工作台如何运转。</p>
      </div>
    </div>

    <div class="settings-grid">
      <section
        class="settings-card settings-account"
        aria-labelledby="account-title"
      >
        <p class="eyebrow">ACCOUNT</p>
        <h2 id="account-title">当前账号</h2>
        <dl>
          <dt>用户名</dt>
          <dd>{{ auth.account?.username }}</dd>
          <dt>数据范围</dt>
          <dd>书籍与灵感碎片按账号隔离</dd>
          <dt>存储</dt>
          <dd>私有数据目录，仅自己可见</dd>
        </dl>
        <button
          class="settings-logout"
          type="button"
          :disabled="loggingOut"
          @click="logout"
        >
          <span>{{ loggingOut ? "正在退出…" : "退出登录" }}</span
          ><span aria-hidden="true">→</span>
        </button>
      </section>

      <ModelSettings />
    </div>

    <AppFooter />
  </main>
</template>
