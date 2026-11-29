import { createDiscreteApi } from "naive-ui";
import { naiveThemeOverrides } from "./theme/naive";

export const { message } = createDiscreteApi(["message"], {
  configProviderProps: { themeOverrides: naiveThemeOverrides },
});
