import { z } from "zod";

import { defaultSmartBlurSettings, smartBlurSettingsSchema } from "./smart-blur";
import { getValidationResult } from "./validation";

export const extensionSettingsSchema = z.object({
  capturePreferences: z.object({
    captureClicks: z.boolean(),
    captureInput: z.boolean(),
  }),
  smartBlur: smartBlurSettingsSchema,
});
export type ExtensionSettings = z.infer<typeof extensionSettingsSchema>;

export const defaultExtensionSettings: ExtensionSettings = {
  capturePreferences: {
    captureClicks: true,
    captureInput: true,
  },
  smartBlur: defaultSmartBlurSettings,
};

export const validateExtensionSettings = (data: unknown) =>
  getValidationResult(data, extensionSettingsSchema);
