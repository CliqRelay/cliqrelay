// @vitest-environment jsdom
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { defaultExtensionSettings, type ExtensionSettings } from "@/models";

const mocks = vi.hoisted(() => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  watchSettings: vi.fn(),
}));

vi.mock("./useSidePanelCommands", () => ({
  sidePanelCommands: {
    getSettings: mocks.getSettings,
    updateSettings: mocks.updateSettings,
  },
}));

vi.mock("@/services/settings", () => ({
  watchSettings: mocks.watchSettings,
}));

import { useSidePanelStore } from "../stores/sidepanel-store";
import { useSidePanelSettings } from "./useSidePanelSettings";

const updatedSettings: ExtensionSettings = {
  ...defaultExtensionSettings,
  smartBlur: {
    enabled: true,
    presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
  },
};

describe("useSidePanelSettings", () => {
  let watchListener: ((settings: ExtensionSettings) => void) | undefined;
  const unwatch = vi.fn();

  beforeEach(() => {
    mocks.getSettings.mockReset();
    mocks.updateSettings.mockReset();
    mocks.watchSettings.mockReset();
    unwatch.mockClear();
    watchListener = undefined;
    mocks.watchSettings.mockImplementation((listener: (settings: ExtensionSettings) => void) => {
      watchListener = listener;
      return unwatch;
    });
    useSidePanelStore.setState({ settings: undefined });
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  test("hydrates settings from the background on mount", async () => {
    mocks.getSettings.mockResolvedValue(defaultExtensionSettings);

    const { result } = renderHook(() => useSidePanelSettings());

    await waitFor(() => expect(result.current.settings).toEqual(defaultExtensionSettings));
    expect(mocks.getSettings).toHaveBeenCalledTimes(1);
    expect(mocks.watchSettings).toHaveBeenCalledTimes(1);
  });

  test("applies live changes from watchSettings", async () => {
    mocks.getSettings.mockResolvedValue(defaultExtensionSettings);

    const { result } = renderHook(() => useSidePanelSettings());
    await waitFor(() => expect(result.current.settings).toEqual(defaultExtensionSettings));

    act(() => {
      watchListener?.(updatedSettings);
    });

    await waitFor(() => expect(result.current.settings).toEqual(updatedSettings));
  });

  test("stale initial response does not overwrite a newer change", async () => {
    let resolveGet: ((settings: ExtensionSettings) => void) | undefined;
    mocks.getSettings.mockImplementation(
      () =>
        new Promise<ExtensionSettings>((resolve) => {
          resolveGet = resolve;
        }),
    );

    const { result } = renderHook(() => useSidePanelSettings());

    act(() => {
      watchListener?.(updatedSettings);
    });
    resolveGet?.(defaultExtensionSettings);

    await waitFor(() => expect(result.current.settings).toEqual(updatedSettings));
    expect(result.current.settings?.smartBlur.enabled).toBe(true);
  });

  test("unsubscribes on unmount", async () => {
    mocks.getSettings.mockResolvedValue(defaultExtensionSettings);

    const { unmount } = renderHook(() => useSidePanelSettings());
    await waitFor(() => expect(useSidePanelStore.getState().settings).toBeDefined());

    unmount();
    expect(unwatch).toHaveBeenCalledTimes(1);
  });

  test("delegates updates to the command helper", async () => {
    mocks.getSettings.mockResolvedValue(defaultExtensionSettings);
    mocks.updateSettings.mockResolvedValue(undefined);

    const { result } = renderHook(() => useSidePanelSettings());
    await waitFor(() => expect(result.current.settings).toBeDefined());

    const payload = {
      smartBlur: {
        enabled: true,
        presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
      },
    };
    await result.current.updateSettings(payload);

    expect(mocks.updateSettings).toHaveBeenCalledWith(payload);
  });
});
