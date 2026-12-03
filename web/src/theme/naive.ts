import type { GlobalThemeOverrides } from "naive-ui";

const fontFamily =
  '"Source Han Sans SC", "Noto Sans CJK SC", "Microsoft YaHei UI", "PingFang SC", sans-serif';

export const naiveThemeOverrides: GlobalThemeOverrides = {
  common: {
    primaryColor: "#2e5a66",
    primaryColorHover: "#3f6b78",
    primaryColorPressed: "#1e3a44",
    primaryColorSuppl: "#3f6b78",
    successColor: "#2f6b55",
    warningColor: "#c08a3e",
    errorColor: "#9d4632",
    infoColor: "#4a5d85",
    textColorBase: "#29322d",
    textColor1: "#1f2823",
    textColor2: "#29322d",
    textColor3: "#66726c",
    bodyColor: "#e6e9e2",
    cardColor: "#f3f5ef",
    modalColor: "#f5f7f1",
    popoverColor: "#f5f7f1",
    borderColor: "#d1d7cc",
    dividerColor: "#dae0d5",
    inputColor: "#f9fbf5",
    borderRadius: "2px",
    fontFamily,
    fontSize: "14px",
  },
  Button: {
    borderRadiusMedium: "2px",
    borderRadiusSmall: "2px",
    fontWeight: "500",
    textColorPrimary: "#f3f5ef",
    textColorHoverPrimary: "#f3f5ef",
    textColorPressedPrimary: "#f3f5ef",
    textColorFocusPrimary: "#f3f5ef",
    borderPrimary: "1px solid #2e5a66",
    borderHoverPrimary: "1px solid #3f6b78",
    borderPressedPrimary: "1px solid #1e3a44",
    borderFocusPrimary: "1px solid #2e5a66",
  },
  Input: {
    borderRadius: "2px",
    border: "1px solid #c6cec2",
    borderHover: "1px solid #3f6b78",
    borderFocus: "1px solid #3f6b78",
    boxShadowFocus: "0 0 0 3px #dcd5c4",
    color: "#f9fbf5",
    paddingMedium: "0 14px",
    heightMedium: "42px",
  },
  Select: {
    peers: { InternalSelection: { borderRadius: "2px", color: "#f9fbf5" } },
  },
  Modal: {
    borderRadius: "2px",
    color: "#f5f7f1",
    maskColor: "#1f282366",
  },
  Tag: {
    borderRadius: "2px",
  },
  Message: {
    borderRadius: "2px",
    colorInfo: "#f3f5ef",
    colorSuccess: "#f3f5ef",
    colorWarning: "#f3f5ef",
    colorError: "#f3f5ef",
  },
  Dialog: {
    borderRadius: "2px",
    color: "#f5f7f1",
    titleTextColor: "#1f2823",
    textColor: "#29322d",
  },
};
