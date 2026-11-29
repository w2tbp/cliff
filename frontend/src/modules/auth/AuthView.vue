<script setup lang="ts">
import { ref } from "vue";
import { NButton, NInput } from "naive-ui";
import { useRouter } from "vue-router";
import { ApiError } from "../../api";
import { useAuthStore } from "../../stores/auth";

const auth = useAuthStore();
const router = useRouter();
const mode = ref<"login" | "register">(
  auth.registrationAllowed ? "register" : "login",
);
const username = ref("");
const password = ref("");
const confirmation = ref("");
const error = ref("");

function switchMode() {
  mode.value = mode.value === "login" ? "register" : "login";
  password.value = "";
  confirmation.value = "";
  error.value = "";
}

async function authenticate() {
  if (auth.busy) return;
  error.value = "";
  if (mode.value === "register" && password.value !== confirmation.value) {
    error.value = "两次输入的密码不一致";
    return;
  }
  try {
    await auth.authenticate(mode.value, username.value.trim(), password.value);
    password.value = "";
    confirmation.value = "";
    await router.push({ name: "library" });
  } catch (cause) {
    if (cause instanceof ApiError && cause.code === "REGISTRATION_CLOSED") {
      auth.registrationAllowed = false;
      mode.value = "login";
    }
    error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
  }
}

async function retry() {
  await auth.initialize();
  if (auth.authenticated) await router.push({ name: "library" });
}
</script>

<template>
  <main class="auth-layout">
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
        <h2>{{ mode === "register" ? "建立你的工作空间" : "回到你的书库" }}</h2>
        <p class="muted form-intro">
          {{
            mode === "register"
              ? "创建账号，从第一本值得拆解的书开始。"
              : "登录后，继续积累属于你的创作知识。"
          }}
        </p>
        <form class="stack" @submit.prevent="authenticate">
          <label
            >用户名
            <NInput
              v-model:value="username"
              placeholder="3–32 位字母、数字或下划线"
              :input-props="{ name: 'username', autocomplete: 'username', maxlength: 32 }"
              :disabled="auth.busy"
            />
          </label>
          <label
            >密码
            <NInput
              v-model:value="password"
              type="password"
              show-password-on="click"
              placeholder="至少 8 位，建议使用长口令"
              :input-props="{
                name: 'password',
                autocomplete:
                  mode === 'register' ? 'new-password' : 'current-password',
                maxlength: 128,
              }"
              :disabled="auth.busy"
            />
          </label>
          <label v-if="mode === 'register'"
            >确认密码
            <NInput
              v-model:value="confirmation"
              type="password"
              show-password-on="click"
              placeholder="再次输入密码"
              :input-props="{
                name: 'confirmation',
                autocomplete: 'new-password',
                maxlength: 128,
              }"
              :disabled="auth.busy"
            />
          </label>
          <p v-if="error" class="error-message" role="alert">{{ error }}</p>
          <NButton
            type="primary"
            attr-type="submit"
            size="large"
            block
            :loading="auth.busy"
            :disabled="auth.busy"
          >
            {{
              auth.busy
                ? "正在处理…"
                : mode === "register"
                  ? "创建账号并进入"
                  : "登录工作空间"
            }}
          </NButton>
        </form>
        <p v-if="auth.registrationAllowed" class="switch-auth">
          {{ mode === "register" ? "已有账号？" : "还没有账号？"
          }}<button class="text-button" :disabled="auth.busy" @click="switchMode">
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
          v-if="error || auth.error"
          class="text-button retry-button"
          :disabled="auth.busy"
          @click="retry"
        >
          重新连接服务
        </button>
      </div>
    </section>
  </main>
</template>
