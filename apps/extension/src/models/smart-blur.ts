import { z } from "zod";

export const smartBlurPresetKeys = ["emailAddresses", "phoneNumbers", "apiKeys"] as const;

export const smartBlurPresetKeySchema = z.enum(smartBlurPresetKeys);
export type SmartBlurPresetKey = z.infer<typeof smartBlurPresetKeySchema>;

export const smartBlurPresets: ReadonlyArray<{ key: SmartBlurPresetKey; label: string }> = [
  { key: "emailAddresses", label: "Email addresses" },
  { key: "phoneNumbers", label: "Phone numbers" },
  { key: "apiKeys", label: "API keys" },
];

export const smartBlurPresetsSchema = z.object({
  emailAddresses: z.boolean(),
  phoneNumbers: z.boolean(),
  apiKeys: z.boolean(),
});
export type SmartBlurPresets = z.infer<typeof smartBlurPresetsSchema>;

export const smartBlurSettingsSchema = z.object({
  enabled: z.boolean(),
  presets: smartBlurPresetsSchema,
});
export type SmartBlurSettings = z.infer<typeof smartBlurSettingsSchema>;

export const defaultSmartBlurSettings: SmartBlurSettings = {
  enabled: false,
  presets: {
    emailAddresses: true,
    phoneNumbers: true,
    apiKeys: true,
  },
};

export const isSmartBlurActive = (settings: SmartBlurSettings): boolean =>
  settings.enabled && smartBlurPresetKeys.some((key) => settings.presets[key]);

export const smartBlurPickModeSchema = z.boolean();
export type SmartBlurPickMode = z.infer<typeof smartBlurPickModeSchema>;

export type SmartBlurPickModeStore = {
  get: () => Promise<boolean>;
  set: (enabled: boolean) => Promise<void>;
  watch: (listener: (enabled: boolean) => void) => () => void;
};

export type SmartBlurPicker = {
  enable: () => void;
  disable: () => void;
  isEnabled: () => boolean;
  clear: () => void;
  dispose: () => void;
};
