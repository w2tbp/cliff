import { reactive } from "vue";

export interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel: string;
  danger?: boolean;
}

export const confirmState = reactive({
  open: false,
  title: "",
  message: "",
  confirmLabel: "确认",
  danger: false,
});

let resolver: ((accepted: boolean) => void) | null = null;

export function askConfirm(options: ConfirmOptions): Promise<boolean> {
  resolver?.(false);
  Object.assign(confirmState, {
    open: true,
    danger: false,
    ...options,
  });
  return new Promise<boolean>((resolve) => {
    resolver = resolve;
  });
}

export function settleConfirm(accepted: boolean) {
  if (!confirmState.open) return;
  const resolve = resolver;
  resolver = null;
  confirmState.open = false;
  resolve?.(accepted);
}
