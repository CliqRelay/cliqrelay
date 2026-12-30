// @vitest-environment jsdom
import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { defaultExtensionSettings, type ExtensionSettings, type RecordingStatus } from "@/models";

const mocks = vi.hoisted(() => ({
  getPickMode: vi.fn(),
  watchPickMode: vi.fn(),
  setPickModeCommand: vi.fn(),
}));

vi.mock("@/services/smart-blur", () => ({
  smartBlurPickModeStore: {
    get: mocks.getPickMode,
    watch: mocks.watchPickMode,
    set: vi.fn(),
  },
}));

vi.mock("./useSidePanelCommands", () => ({
  sidePanelCommands: {
    setPickMode: mocks.setPickModeCommand,
  },
}));

import { useSmartBlurPickMode } from "./useSmartBlurPickMode";

const activeSettings: ExtensionSettings = {
  ...defaultExtensionSettings,
  smartBlur: {
    enabled: true,
    presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
  },
};

const inactiveSettings: ExtensionSettings = {
  ...defaultExtensionSettings,
  smartBlur: {
    enabled: false,
    presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
  },
};

const noPresetsSettings: ExtensionSettings = {
  ...defaultExtensionSettings,
  smartBlur: {
    enabled: true,
    presets: { emailAddresses: false, phoneNumbers: false, apiKeys: false },
  },
};

describe("useSmartBlurPickMode", () => {
  let watchListener: ((enabled: boolean) => void) | undefined;
  const unwatch = vi.fn();

  beforeEach(() => {
    mocks.getPickMode.mockReset().mockResolvedValue(false);
    mocks.setPickModeCommand.mockReset().mockResolvedValue(true);
    mocks.watchPickMode.mockReset();
    unwatch.mockClear();
    watchListener = undefined;
    mocks.watchPickMode.mockImplementation((listener: (enabled: boolean) => void) => {
      watchListener = listener;
      return unwatch;
    });
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  test("hydrates the armed state from storage.session", async () => {
    mocks.getPickMode.mockResolvedValue(true);

    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: activeSettings }),
    );

    await waitFor(() => expect(result.current.pickMode).toBe(true));
    expect(result.current.armed).toBe(true);
    expect(result.current.canToggle).toBe(true);
    expect(result.current.statusMessage).toBe(
      "Pick mode on — click elements to blur or unblur them.",
    );
  });

  test("applies live changes from the store", async () => {
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: activeSettings }),
    );
    await waitFor(() => expect(result.current.pickMode).toBe(false));

    act(() => watchListener?.(true));

    await waitFor(() => expect(result.current.pickMode).toBe(true));
  });

  test("toggles through the background command and uses the returned value", async () => {
    mocks.setPickModeCommand.mockResolvedValue(true);
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: activeSettings }),
    );
    await waitFor(() => expect(result.current.pickMode).toBe(false));

    await act(async () => {
      await result.current.togglePickMode();
    });

    expect(mocks.setPickModeCommand).toHaveBeenCalledWith(true);
    expect(result.current.pickMode).toBe(true);
    expect(result.current.error).toBeNull();
  });

  test("background may force the armed value to false", async () => {
    mocks.setPickModeCommand.mockResolvedValue(false);
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: activeSettings }),
    );

    await act(async () => {
      await result.current.togglePickMode(true);
    });

    expect(result.current.pickMode).toBe(false);
    expect(result.current.error).toBeNull();
  });

  test("keeps the old state and shows an error when the command fails", async () => {
    mocks.setPickModeCommand.mockRejectedValue(new Error("background unavailable"));
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: activeSettings }),
    );
    await waitFor(() => expect(result.current.pickMode).toBe(false));

    await act(async () => {
      await result.current.togglePickMode();
    });

    expect(result.current.pickMode).toBe(false);
    expect(result.current.error).toBe("Failed to update pick mode.");
    expect(result.current.isPending).toBe(false);
  });

  test("keeps the old state and shows an error when the command resolves without a boolean", async () => {
    mocks.setPickModeCommand.mockResolvedValue(undefined);
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: activeSettings }),
    );

    await act(async () => {
      await result.current.togglePickMode();
    });

    expect(result.current.pickMode).toBe(false);
    expect(result.current.error).toBe("Failed to update pick mode.");
  });

  test("shows the paused hint and can still toggle while paused", async () => {
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "paused", settings: activeSettings }),
    );

    await waitFor(() => expect(result.current.canToggle).toBe(true));
    expect(result.current.hint).toBe("Picking resumes when recording resumes.");
  });

  test("shows the armed status message while paused", async () => {
    mocks.getPickMode.mockResolvedValue(true);
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "paused", settings: activeSettings }),
    );

    await waitFor(() => expect(result.current.pickMode).toBe(true));
    expect(result.current.statusMessage).toBe(
      "Pick mode is armed and resumes when recording resumes.",
    );
  });

  test("allows toggling when Smart Blur is enabled with no presets selected", async () => {
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: noPresetsSettings }),
    );

    await waitFor(() => expect(result.current.canToggle).toBe(true));
    expect(result.current.hint).toBeNull();
  });

  test("disables toggling with a hint when Smart Blur is inactive", async () => {
    const { result } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: inactiveSettings }),
    );

    await waitFor(() => expect(result.current.canToggle).toBe(false));
    expect(result.current.hint).toBe("Enable Smart Blur in settings first.");
  });

  test("shows the recording hint outside a recording", async () => {
    const { result, rerender } = renderHook(
      ({ status }: { status: RecordingStatus }) =>
        useSmartBlurPickMode({ status, settings: activeSettings }),
      { initialProps: { status: "idle" as RecordingStatus } },
    );

    expect(result.current.hint).toBe("Blur picking is available during a recording.");
    expect(result.current.canToggle).toBe(false);

    rerender({ status: "recording" });
    expect(result.current.hint).toBeNull();
    expect(result.current.canToggle).toBe(true);
  });

  test("unsubscribes on unmount", async () => {
    const { unmount } = renderHook(() =>
      useSmartBlurPickMode({ status: "recording", settings: activeSettings }),
    );
    await waitFor(() => expect(mocks.getPickMode).toHaveBeenCalled());

    unmount();
    expect(unwatch).toHaveBeenCalledTimes(1);
  });
});
