import { describe, expect, test, vi } from "vitest";

import {
  getSettingsFactory,
  updateSettingsFactory,
  watchSettingsFactory,
} from "./settings.service";
import { defaultExtensionSettings } from "@/models";
import { STORAGE_KEY_SETTINGS } from "@/utils/constants";

const key = STORAGE_KEY_SETTINGS;

describe("settings service", () => {
  test("returns default settings when nothing is stored", async () => {
    const storage = {
      get: vi.fn().mockResolvedValue({}),
      set: vi.fn().mockResolvedValue(undefined),
    };

    const getSettings = getSettingsFactory(storage);
    const settings = await getSettings();

    expect(settings).toEqual(defaultExtensionSettings);
    expect(settings.smartBlur).toEqual({
      enabled: false,
      presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
    });
  });

  test("prefers stored settings over defaults", async () => {
    const storage = {
      get: vi.fn().mockResolvedValue({
        [key]: {
          capturePreferences: {
            captureClicks: true,
            captureInput: false,
          },
        },
      }),
      set: vi.fn().mockResolvedValue(undefined),
    };

    const getSettings = getSettingsFactory(storage);
    const settings = await getSettings();

    expect(settings.capturePreferences.captureClicks).toBe(true);
    expect(settings.capturePreferences.captureInput).toBe(false);
  });

  test("merges partial stored smartBlur with defaults", async () => {
    const storage = {
      get: vi.fn().mockResolvedValue({
        [key]: {
          smartBlur: {
            enabled: true,
            presets: { emailAddresses: false },
          },
        },
      }),
      set: vi.fn().mockResolvedValue(undefined),
    };

    const settings = await getSettingsFactory(storage)();

    expect(settings.smartBlur).toEqual({
      enabled: true,
      presets: { emailAddresses: false, phoneNumbers: true, apiKeys: true },
    });
    expect(settings.capturePreferences).toEqual(defaultExtensionSettings.capturePreferences);
  });

  test("falls back to complete defaults for malformed stored settings", async () => {
    const storage = {
      get: vi.fn().mockResolvedValue({
        [key]: {
          capturePreferences: { captureClicks: "yes", captureInput: true },
          smartBlur: { enabled: "yes", presets: { emailAddresses: true } },
        },
      }),
      set: vi.fn().mockResolvedValue(undefined),
    };

    const settings = await getSettingsFactory(storage)();

    expect(settings).toEqual(defaultExtensionSettings);
  });

  test("updates and persists settings", async () => {
    const storage = {
      get: vi.fn().mockResolvedValue({
        [key]: {
          capturePreferences: {
            captureClicks: false,
            captureInput: false,
          },
        },
      }),
      set: vi.fn().mockResolvedValue(undefined),
    };

    const getSettings = getSettingsFactory(storage);
    const updateSettings = updateSettingsFactory(storage, getSettings);
    const updated = await updateSettings({
      capturePreferences: {
        captureClicks: true,
        captureInput: false,
      },
    });

    expect(updated.capturePreferences.captureClicks).toBe(true);
    expect(updated.capturePreferences.captureInput).toBe(false);
    expect(storage.set).toHaveBeenCalledWith({
      [key]: updated,
    });
  });

  test("merges smartBlur enabled and individual presets without dropping others", async () => {
    let stored: Record<string, unknown> = {
      [key]: {
        smartBlur: {
          enabled: false,
          presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
        },
      },
    };
    const storage = {
      get: vi.fn(async () => stored),
      set: vi.fn(async (items: Record<string, unknown>) => {
        stored = { ...stored, ...items };
      }),
    };

    const getSettings = getSettingsFactory(storage);
    const updateSettings = updateSettingsFactory(storage, getSettings);

    const afterPreset = await updateSettings({
      smartBlur: { presets: { phoneNumbers: false } } as never,
    });
    expect(afterPreset.smartBlur).toEqual({
      enabled: false,
      presets: { emailAddresses: true, phoneNumbers: false, apiKeys: true },
    });

    const afterEnabled = await updateSettings({ smartBlur: { enabled: true } } as never);
    expect(afterEnabled.smartBlur.enabled).toBe(true);
    expect(afterEnabled.smartBlur.presets.phoneNumbers).toBe(false);
  });

  test("watchSettings emits merged settings and ignores unrelated keys and areas", () => {
    let listener:
      | ((changes: Record<string, { newValue?: unknown }>, area: string) => void)
      | undefined;
    const onChanged = {
      addListener: vi.fn((next: typeof listener) => {
        listener = next;
      }),
      removeListener: vi.fn(),
    };
    const watch = watchSettingsFactory(onChanged as never);
    const spy = vi.fn();
    const unsubscribe = watch(spy);

    listener?.({ other: { newValue: {} } }, "local");
    listener?.({ [key]: { newValue: { smartBlur: { enabled: true } } } }, "sync");
    expect(spy).not.toHaveBeenCalled();

    listener?.(
      { [key]: { newValue: { smartBlur: { enabled: true, presets: { apiKeys: false } } } } },
      "local",
    );
    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy.mock.calls[0]?.[0].smartBlur).toEqual({
      enabled: true,
      presets: { emailAddresses: true, phoneNumbers: true, apiKeys: false },
    });

    unsubscribe();
    expect(onChanged.removeListener).toHaveBeenCalled();
  });
});
