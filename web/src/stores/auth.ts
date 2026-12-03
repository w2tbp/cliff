import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { ApiError, type Account } from "../api";
import * as authApi from "../modules/auth/auth.api";

export const useAuthStore = defineStore("auth", () => {
  const account = ref<Account | null>(null);
  const ready = ref(false);
  const registrationAllowed = ref(false);
  const error = ref("");
  const busy = ref(false);
  const authenticated = computed(() => account.value !== null);

  async function initialize() {
    error.value = "";
    try {
      await authApi.refreshCsrf();
      registrationAllowed.value = (
        await authApi.fetchStatus()
      ).registrationAllowed;
      try {
        account.value = await authApi.fetchMe();
      } catch (cause) {
        if (!(cause instanceof ApiError && cause.status === 401)) throw cause;
        account.value = null;
      }
    } catch (cause) {
      error.value =
        cause instanceof Error ? cause.message : "无法连接服务，请稍后重试";
    } finally {
      ready.value = true;
    }
  }

  async function authenticate(
    mode: "login" | "register",
    username: string,
    password: string,
  ) {
    if (busy.value) return;
    busy.value = true;
    error.value = "";
    try {
      account.value = await (mode === "login"
        ? authApi.login(username, password)
        : authApi.register(username, password));
      await authApi.refreshCsrf();
      registrationAllowed.value = (
        await authApi.fetchStatus()
      ).registrationAllowed;
    } finally {
      busy.value = false;
    }
  }

  async function logout() {
    if (busy.value) return;
    busy.value = true;
    try {
      await authApi.logout();
    } finally {
      account.value = null;
      busy.value = false;
      await authApi.refreshCsrf().catch(() => undefined);
    }
  }

  function clear() {
    account.value = null;
  }

  return {
    account,
    ready,
    registrationAllowed,
    error,
    busy,
    authenticated,
    initialize,
    authenticate,
    logout,
    clear,
  };
});
