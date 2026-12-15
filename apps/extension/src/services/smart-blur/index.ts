import { createSmartBlurState as createSmartBlurStateWithDependencies } from "./smart-blur.service";
import { getSettings, watchSettings } from "@/services/settings";

export type { SmartBlurState } from "./smart-blur.service";
export { createSmartBlurState } from "./smart-blur.service";

export const createContentSmartBlurState = () =>
  createSmartBlurStateWithDependencies({ getSettings, watchSettings });
