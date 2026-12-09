import { z } from "zod";

import { defaultMaskCategories, maskCategoriesSchema, maskModeSchema } from "./masking";
import { getValidationResult } from "./validation";

export const extensionSettingsSchema = z.object({
  capturePreferences: z.object({
    captureClicks: z.boolean(),
    captureInput: z.boolean(),
  }),
  masking: z.object({
    enabled: z.boolean(),
    mode: maskModeSchema,
    categories: maskCategoriesSchema,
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
    categories: defaultMaskCategories,
  },
};

export const validateExtensionSettings = (data: unknown) =>
  getValidationResult(data, extensionSettingsSchema);
