import { browser } from "wxt/browser";

import { createSmartBlurContentController as createController } from "./smart-blur-content.controller";
import { createSmartBlurPickModeStore } from "./smart-blur-pick-mode.service";
import { createSmartBlurPicker as createSmartBlurPickerWithRoot } from "./smart-blur-picker.service";
import { createSmartBlurState as createSmartBlurStateWithDependencies } from "./smart-blur.service";
import { recordingStatusStore } from "@/services/recording";
import { getSettings, watchSettings } from "@/services/settings";

export type { SmartBlurState } from "./smart-blur.service";
export { findPiiMatches } from "./pii-patterns";
export { createSmartBlurContentController } from "./smart-blur-content.controller";
export { createSmartBlurMask } from "./smart-blur-mask.service";
export { createSmartBlurPickModeStore } from "./smart-blur-pick-mode.service";
export { createSmartBlurPicker } from "./smart-blur-picker.service";
export { createSmartBlurRedactionRegistry } from "./smart-blur-redaction-registry.service";
export { createSmartBlurScanner } from "./smart-blur-scanner.service";
export { createSmartBlurState } from "./smart-blur.service";

export const createContentSmartBlurState = () =>
  createSmartBlurStateWithDependencies({ getSettings, watchSettings });

export const smartBlurPickModeStore = createSmartBlurPickModeStore(
  browser.storage.session,
  browser.storage.onChanged,
);

export const createContentSmartBlurController = () => {
  const smartBlurState = createContentSmartBlurState();
  const controller = createController({
    smartBlurState,
    recordingStatusStore,
  });
  let disposed = false;

  return {
    ...controller,
    dispose: () => {
      if (disposed) {
        return;
      }
      disposed = true;
      controller.dispose();
      smartBlurState.dispose();
    },
  };
};

export const createContentSmartBlurPicker = () => createSmartBlurPickerWithRoot(document);
