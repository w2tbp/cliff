<script setup lang="ts">
withDefaults(defineProps<{ value: number; max?: number }>(), { max: 5 });
</script>

<template>
  <span
    class="strength-meter"
    :class="`lv-${Math.min(Math.max(Math.round(value), 1), max)}`"
    role="img"
    :aria-label="`强度 ${value}/${max}`"
  >
    <i
      v-for="level in max"
      :key="level"
      :class="{ on: level <= Math.round(value) }"
    ></i>
    <b>{{ value }}</b>
  </span>
</template>