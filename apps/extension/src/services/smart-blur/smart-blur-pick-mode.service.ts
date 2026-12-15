import type {
  BrowserStorage,
  SmartBlurPickModeStore,
  StorageChangeEvent,
  StorageChangeListener,
} from "@/models";
import { smartBlurPickModeSchema } from "@/models";
import { STORAGE_KEY_SMART_BLUR_PICK_MODE } from "@/utils/constants";

const parsePickMode = (value: unknown): boolean =>
  smartBlurPickModeSchema.catch(false).parse(value);

export const createSmartBlurPickModeStore = (
  storage: BrowserStorage,
  onChanged: StorageChangeEvent,
): SmartBlurPickModeStore => ({
  get: async () => {
    try {
      const items = await storage.get([STORAGE_KEY_SMART_BLUR_PICK_MODE]);
      return parsePickMode(items[STORAGE_KEY_SMART_BLUR_PICK_MODE]);
    } catch {
      return false;
    }
  },
  set: (enabled) => storage.set({ [STORAGE_KEY_SMART_BLUR_PICK_MODE]: enabled }),
  watch: (listener) => {
    const handleChange: StorageChangeListener = (changes, areaName) => {
      if (areaName !== "session" || !(STORAGE_KEY_SMART_BLUR_PICK_MODE in changes)) {
        return;
      }
      listener(parsePickMode(changes[STORAGE_KEY_SMART_BLUR_PICK_MODE].newValue));
    };

    onChanged.addListener(handleChange);
    return () => onChanged.removeListener(handleChange);
  },
});
