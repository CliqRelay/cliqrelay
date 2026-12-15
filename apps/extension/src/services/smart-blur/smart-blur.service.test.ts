import { describe, expect, test, vi } from "vitest";

import { createSmartBlurState } from "./smart-blur.service";
import { defaultExtensionSettings, type ExtensionSettings } from "@/models";

type SmartBlurOverrides = {
  enabled?: boolean;
  presets?: Partial<ExtensionSettings["smartBlur"]["presets"]>;
};

const settingsWith = (overrides: SmartBlurOverrides): ExtensionSettings => ({
  ...defaultExtensionSettings,
  smartBlur: {
    enabled: overrides.enabled ?? false,
    presets: {
      emailAddresses: true,
      phoneNumbers: true,
      apiKeys: true,
      ...overrides.presets,
    },
  },
});

const flush = async () => {
  await Promise.resolve();
  await Promise.resolve();
};

describe("smart blur state service", () => {
  test("loads the initial snapshot", async () => {
    const getSettings = vi
      .fn()
      .mockResolvedValue(settingsWith({ enabled: true, presets: { phoneNumbers: false } }));
    const watchSettings = vi.fn(() => () => {});

    const state = createSmartBlurState({ getSettings, watchSettings });
    await flush();

    expect(state.getSnapshot()).toEqual({
      enabled: true,
      presets: { emailAddresses: true, phoneNumbers: false, apiKeys: true },
    });
    expect(state.isActive()).toBe(true);
  });

  test("applies later changes", async () => {
    const getSettings = vi.fn().mockResolvedValue(settingsWith({ enabled: false }));
    let listener: ((settings: ExtensionSettings) => void) | undefined;
    const watchSettings = vi.fn((next: (settings: ExtensionSettings) => void) => {
      listener = next;
      return () => {};
    });

    const state = createSmartBlurState({ getSettings, watchSettings });
    await flush();

    listener?.(settingsWith({ enabled: true }));

    expect(state.getSnapshot().enabled).toBe(true);
    expect(state.isActive()).toBe(true);
  });

  test("a change during initial load wins over the stale initial read", async () => {
    let resolveGet: ((settings: ExtensionSettings) => void) | undefined;
    const getSettings = vi.fn(
      () =>
        new Promise<ExtensionSettings>((resolve) => {
          resolveGet = resolve;
        }),
    );
    let listener: ((settings: ExtensionSettings) => void) | undefined;
    const watchSettings = vi.fn((next: (settings: ExtensionSettings) => void) => {
      listener = next;
      return () => {};
    });

    const state = createSmartBlurState({ getSettings, watchSettings });

    listener?.(settingsWith({ enabled: true, presets: { emailAddresses: false } }));
    resolveGet?.(settingsWith({ enabled: false }));
    await flush();

    expect(state.getSnapshot()).toEqual({
      enabled: true,
      presets: { emailAddresses: false, phoneNumbers: true, apiKeys: true },
    });
  });

  test("watch notifies listeners of snapshot changes and unwatch stops them", async () => {
    const getSettings = vi.fn().mockResolvedValue(settingsWith({ enabled: false }));
    let listener: ((settings: ExtensionSettings) => void) | undefined;
    const watchSettings = vi.fn((next: (settings: ExtensionSettings) => void) => {
      listener = next;
      return () => {};
    });

    const state = createSmartBlurState({ getSettings, watchSettings });
    const seen: boolean[] = [];
    const unwatch = state.watch((settings) => seen.push(settings.enabled));
    await flush();

    listener?.(settingsWith({ enabled: true }));
    expect(seen).toEqual([false, true]);

    unwatch();
    listener?.(settingsWith({ enabled: false }));
    expect(seen).toEqual([false, true]);
    state.dispose();
  });

  test("dispose removes the listener and ignores later changes", async () => {
    const getSettings = vi.fn().mockResolvedValue(settingsWith({ enabled: false }));
    const unwatch = vi.fn();
    let listener: ((settings: ExtensionSettings) => void) | undefined;
    const watchSettings = vi.fn((next: (settings: ExtensionSettings) => void) => {
      listener = next;
      return unwatch;
    });

    const state = createSmartBlurState({ getSettings, watchSettings });
    await flush();

    state.dispose();
    expect(unwatch).toHaveBeenCalledTimes(1);

    listener?.(settingsWith({ enabled: true }));
    expect(state.getSnapshot().enabled).toBe(false);
  });

  test("isActive truth table", async () => {
    const cases: Array<[ExtensionSettings["smartBlur"], boolean]> = [
      [
        { enabled: false, presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true } },
        false,
      ],
      [
        { enabled: true, presets: { emailAddresses: true, phoneNumbers: false, apiKeys: false } },
        true,
      ],
      [
        { enabled: true, presets: { emailAddresses: false, phoneNumbers: false, apiKeys: false } },
        false,
      ],
      [
        { enabled: false, presets: { emailAddresses: false, phoneNumbers: false, apiKeys: false } },
        false,
      ],
    ];

    for (const [smartBlur, expected] of cases) {
      const getSettings = vi.fn().mockResolvedValue({ ...defaultExtensionSettings, smartBlur });
      const state = createSmartBlurState({ getSettings, watchSettings: () => () => {} });
      await flush();
      expect(state.isActive()).toBe(expected);
      state.dispose();
    }
  });
});
