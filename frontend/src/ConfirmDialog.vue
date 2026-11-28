<script setup lang="ts">
import { nextTick, ref, watch } from "vue";
import { confirmState, settleConfirm } from "./confirm";

const dialog = ref<HTMLDialogElement>();
const cancelButton = ref<HTMLButtonElement>();
const confirmButton = ref<HTMLButtonElement>();

watch(
  () => confirmState.open,
  async (open) => {
    if (!open) {
      dialog.value?.close();
      return;
    }
    if (!dialog.value?.open) dialog.value?.showModal();
    await nextTick();
    cancelButton.value?.focus();
  },
);

function onKeydown(event: KeyboardEvent) {
  if (event.key !== "Tab") return;
  const first = cancelButton.value;
  const last = confirmButton.value;
  if (!first || !last) return;
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
}

function onBackdropClick(event: MouseEvent) {
  if (event.target === dialog.value) settleConfirm(false);
}
</script>

<template>
  <dialog
    ref="dialog"
    class="confirm-native"
    @cancel.prevent="settleConfirm(false)"
    @click="onBackdropClick"
    @keydown="onKeydown"
  >
    <section
      class="confirm-slip"
      :class="{ danger: confirmState.danger }"
      role="alertdialog"
      aria-modal="true"
      aria-labelledby="confirm-title"
      aria-describedby="confirm-message"
    >
      <div class="confirm-ruler" aria-hidden="true"></div>
      <p class="confirm-kicker">
        CALIBRATION CHECK
        <span v-if="confirmState.danger" class="confirm-stamp">不可撤销</span>
      </p>
      <h2 id="confirm-title">{{ confirmState.title }}</h2>
      <p id="confirm-message" class="confirm-message">{{ confirmState.message }}</p>
      <div class="confirm-actions">
        <button ref="cancelButton" type="button" class="secondary-button" @click="settleConfirm(false)">
          取消
        </button>
        <button
          ref="confirmButton"
          type="button"
          class="primary-button"
          :class="{ danger: confirmState.danger }"
          @click="settleConfirm(true)"
        >
          {{ confirmState.confirmLabel }}
        </button>
      </div>
    </section>
  </dialog>
</template>
