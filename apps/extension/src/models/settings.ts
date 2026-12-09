import { z } from "zod";

import { maskModeSchema } from "./masking";
import { getValidationResult } from "./validation";

export const extensionSettingsSchema = z.object({
  capturePreferences: z.object({
    captureClicks: z.boolean(),
    captureInput: z.boolean(),
  }),
  masking: z.object({
    enabled: z.boolean(),
    mode: maskModeSchema,
  }),
});
export type ExtensionSettings = z.infer<typeof extensionSettingsSchema>;

export const defaultExtensionSettings: ExtensionSettings = {
  capturePreferences: {
    captureClicks: true,
    captureInput: true,
  },
  masking: {
    enabled: false,
    mode: "blur",
  },
};

export const validateExtensionSettings = (data: unknown) =>
  getValidationResult(data, extensionSettingsSchema);
