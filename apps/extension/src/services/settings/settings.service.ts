import type {
  BrowserStorage,
  ExtensionSettings,
  StorageChangeEvent,
  StorageChangeListener,
} from "@/models";
import { defaultExtensionSettings, extensionSettingsSchema } from "@/models";
import { STORAGE_KEY_SETTINGS } from "@/utils/constants";

const settingsStorageKey = STORAGE_KEY_SETTINGS;

const freshDefaults = (): ExtensionSettings => ({
  capturePreferences: { ...defaultExtensionSettings.capturePreferences },
  smartBlur: {
    enabled: defaultExtensionSettings.smartBlur.enabled,
    presets: { ...defaultExtensionSettings.smartBlur.presets },
  },
});

const mergeSettings = (stored?: Partial<ExtensionSettings>): ExtensionSettings => {
  const merged: ExtensionSettings = {
    capturePreferences: {
      ...defaultExtensionSettings.capturePreferences,
      ...stored?.capturePreferences,
    },
    smartBlur: {
      enabled: stored?.smartBlur?.enabled ?? defaultExtensionSettings.smartBlur.enabled,
      presets: {
        ...defaultExtensionSettings.smartBlur.presets,
        ...stored?.smartBlur?.presets,
      },
    },
  };

  const parsed = extensionSettingsSchema.safeParse(merged);
  return parsed.success ? parsed.data : freshDefaults();
};

export const getSettingsFactory = (storage: BrowserStorage) => {
  return async (): Promise<ExtensionSettings> => {
    const result = await storage.get([settingsStorageKey]);
    const stored = result[settingsStorageKey] as Partial<ExtensionSettings> | undefined;
    return mergeSettings(stored);
  };
};

export type GetSettings = ReturnType<typeof getSettingsFactory>;

export const watchSettingsFactory = (onChanged: StorageChangeEvent) => {
  return (listener: (settings: ExtensionSettings) => void): (() => void) => {
    const handleChange: StorageChangeListener = (changes, areaName) => {
      if (areaName !== "local" || !(settingsStorageKey in changes)) {
        return;
      }
      listener(
        mergeSettings(
          changes[settingsStorageKey].newValue as Partial<ExtensionSettings> | undefined,
        ),
      );
    };

    onChanged.addListener(handleChange);
    return () => onChanged.removeListener(handleChange);
  };
};

export type WatchSettings = ReturnType<typeof watchSettingsFactory>;

export const updateSettingsFactory = (storage: BrowserStorage, getSettings: GetSettings) => {
  return async (updates: Partial<ExtensionSettings>): Promise<ExtensionSettings> => {
    const current = await getSettings();
    const merged: ExtensionSettings = {
      capturePreferences: {
        ...current.capturePreferences,
        ...updates.capturePreferences,
      },
      smartBlur: {
        enabled: updates.smartBlur?.enabled ?? current.smartBlur.enabled,
        presets: {
          ...current.smartBlur.presets,
          ...updates.smartBlur?.presets,
        },
      },
    };
    const parsed = extensionSettingsSchema.safeParse(merged);
    const toPersist = parsed.success ? parsed.data : current;
    await storage.set({ [settingsStorageKey]: toPersist });
    return toPersist;
  };
};

export type UpdateSettings = ReturnType<typeof updateSettingsFactory>;
