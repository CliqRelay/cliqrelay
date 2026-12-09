import type {
  BrowserStorage,
  ExtensionSettings,
  StorageChangeEvent,
  StorageChangeListener,
} from "@/models";
import { defaultExtensionSettings } from "@/models";
import { STORAGE_KEY_SETTINGS } from "@/utils/constants";

const settingsStorageKey = STORAGE_KEY_SETTINGS;

const mergeSettings = (stored?: Partial<ExtensionSettings>): ExtensionSettings => ({
  ...defaultExtensionSettings,
  ...stored,
  capturePreferences: {
    ...defaultExtensionSettings.capturePreferences,
    ...stored?.capturePreferences,
  },
  masking: {
    ...defaultExtensionSettings.masking,
    ...stored?.masking,
    categories: {
      ...defaultExtensionSettings.masking.categories,
      ...stored?.masking?.categories,
    },
  },
});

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
      ...current,
      ...updates,
      capturePreferences: {
        ...current.capturePreferences,
        ...updates.capturePreferences,
      },
      masking: {
        ...current.masking,
        ...updates.masking,
        categories: {
          ...current.masking.categories,
          ...updates.masking?.categories,
        },
      },
    };
    await storage.set({ [settingsStorageKey]: merged });
    return merged;
  };
};

export type UpdateSettings = ReturnType<typeof updateSettingsFactory>;
