import { z } from "zod";

import { defaultSmartBlurSettings, smartBlurSettingsSchema } from "./smart-blur";
import { getValidationResult } from "./validation";

export const extensionSettingsSchema = z.object({
  smartBlur: smartBlurSettingsSchema,
});
export type ExtensionSettings = z.infer<typeof extensionSettingsSchema>;

export const defaultExtensionSettings: ExtensionSettings = {
  smartBlur: defaultSmartBlurSettings,
};

export const validateExtensionSettings = (data: unknown) =>
  getValidationResult(data, extensionSettingsSchema);
