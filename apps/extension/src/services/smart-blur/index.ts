import { browser } from "wxt/browser";

import { createSmartBlurPickModeStore } from "./smart-blur-pick-mode.service";
import { createSmartBlurPicker as createSmartBlurPickerWithRoot } from "./smart-blur-picker.service";
import { createSmartBlurState as createSmartBlurStateWithDependencies } from "./smart-blur.service";
import { getSettings, watchSettings } from "@/services/settings";

export type { SmartBlurState } from "./smart-blur.service";
export { createSmartBlurPickModeStore } from "./smart-blur-pick-mode.service";
export { createSmartBlurState } from "./smart-blur.service";

export const createContentSmartBlurState = () =>
  createSmartBlurStateWithDependencies({ getSettings, watchSettings });

export const smartBlurPickModeStore = createSmartBlurPickModeStore(
  browser.storage.session,
  browser.storage.onChanged,
);

export const createSmartBlurPicker = (root?: Document) =>
  createSmartBlurPickerWithRoot(root ?? document);

export const createContentSmartBlurPicker = () => createSmartBlurPicker();
