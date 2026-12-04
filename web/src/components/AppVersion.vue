<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { fetchHealth } from "../api/health";

const version = ref("");

const label = computed(() => {
  const value = version.value.trim();
  if (!value) return "";
  if (value === "dev" || /^v/i.test(value)) return value;
  return `v${value}`;
});

onMounted(async () => {
  try {
    version.value = (await fetchHealth()).version;
  } catch {
    version.value = "";
  }
});
</script>

<template>
  <span v-if="label" class="app-version" :title="`构建版本 ${label}`"
    >CLIFF {{ label }}</span
  >
</template>
