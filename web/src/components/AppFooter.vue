<script setup lang="ts">
import AppVersion from "./AppVersion.vue";

defineProps<{ note?: string }>();
</script>

<template>
  <footer class="workspace-footer">
    <span>CLIFF · {{ note ?? "先做个垃圾出来，别想着一次成功" }}</span>
    <span class="app-footer-meta"
      >仅自己可见 · <AppVersion
    /></span>
  </footer>
</template>
