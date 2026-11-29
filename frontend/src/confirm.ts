import { createDiscreteApi } from "naive-ui";
import { naiveThemeOverrides } from "./theme/naive";

export interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel: string;
  danger?: boolean;
}

const { dialog } = createDiscreteApi(["dialog"], {
  configProviderProps: { themeOverrides: naiveThemeOverrides },
});

export function askConfirm(options: ConfirmOptions): Promise<boolean> {
  return new Promise<boolean>((resolve) => {
    let settled = false;
    const settle = (accepted: boolean) => {
      if (settled) return;
      settled = true;
      resolve(accepted);
    };
    dialog.warning({
      title: options.title,
      content: options.message,
      positiveText: options.confirmLabel,
      negativeText: "取消",
      positiveButtonProps: options.danger ? { type: "error" } : undefined,
      onPositiveClick: () => settle(true),
      onNegativeClick: () => settle(false),
      onMaskClick: () => settle(false),
      onClose: () => settle(false),
    });
  });
}
