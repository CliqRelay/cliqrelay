// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { RecordingStatus } from "@/models";

const startMock = vi.fn();
const stopCaptureMock = vi.fn();
const addMessageListenerMock = vi.fn();
const unwatchMock = vi.fn();
const overlayMock = {
  enable: vi.fn(),
  disable: vi.fn(),
  suppress: vi.fn().mockResolvedValue(undefined),
  restore: vi.fn(),
};
const statusStoreMock = {
  get: vi.fn<() => Promise<RecordingStatus>>(),
  set: vi.fn(),
  watch: vi.fn(() => unwatchMock),
};
const smartBlurDisposeMock = vi.fn();
const createContentSmartBlurStateMock = vi.fn(() => ({
  getSnapshot: vi.fn(),
  isActive: vi.fn(() => false),
  dispose: smartBlurDisposeMock,
}));
const sendRuntimeMessageMock = vi.fn();
const pickerMock = {
  enable: vi.fn(),
  disable: vi.fn(),
  isEnabled: vi.fn(() => false),
  clear: vi.fn(),
  dispose: vi.fn(),
  suppressOutlines: vi.fn().mockResolvedValue(undefined),
  restoreOutlines: vi.fn(),
};
const createSmartBlurPickerMock = vi.fn(() => pickerMock);

vi.mock("wxt/browser", () => ({
  browser: {
    runtime: {
      sendMessage: sendRuntimeMessageMock,
      onMessage: {
        addListener: addMessageListenerMock,
      },
    },
    storage: {
      local: vi.fn(),
    },
  },
}));

vi.mock("@/services/capture", () => ({
  createCaptureService: vi.fn(() => ({
    start: startMock,
  })),
}));

vi.mock("@/services/highlight", () => ({
  createHighlightOverlay: vi.fn(() => overlayMock),
}));

vi.mock("@/services/recording", () => ({
  recordingStatusStore: statusStoreMock,
}));

vi.mock("@/services/smart-blur", () => ({
  createContentSmartBlurState: createContentSmartBlurStateMock,
  createSmartBlurPicker: createSmartBlurPickerMock,
}));

const ctx = { onInvalidated: vi.fn() };

const loadContentScript = async () => {
  vi.resetModules();
  await import("@/entrypoints/content");
  await Promise.resolve();
};

const getMessageListener = () =>
  addMessageListenerMock.mock.calls[0]?.[0] as (message: unknown) => unknown;

const armPickModeOnLoad = () => {
  sendRuntimeMessageMock.mockImplementation((message: unknown) =>
    Promise.resolve(
      typeof message === "object" &&
        message !== null &&
        "type" in message &&
        message.type === RUNTIME_MESSAGE_TYPES.GET_SMART_BLUR_PICK_MODE
        ? true
        : undefined,
    ),
  );
};

describe("content script", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    startMock.mockReturnValue(stopCaptureMock);
    statusStoreMock.get.mockResolvedValue("idle");
    sendRuntimeMessageMock.mockReset();
    sendRuntimeMessageMock.mockResolvedValue(false);
    Object.defineProperty(document, "visibilityState", {
      value: "visible",
      configurable: true,
    });
    vi.stubGlobal(
      "defineContentScript",
      vi.fn((config: { main: (context: typeof ctx) => void }) => {
        config.main(ctx);
      }),
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("creates capture service and starts it", async () => {
    await loadContentScript();

    expect(startMock).toHaveBeenCalledTimes(1);
  }, 60_000);

  test("enables the highlight overlay while recording", async () => {
    statusStoreMock.get.mockResolvedValue("recording");

    await loadContentScript();

    expect(overlayMock.enable).toHaveBeenCalledTimes(1);
  }, 60_000);

  test("disables the highlight overlay when recording is paused", async () => {
    await loadContentScript();
    const [[onStatusChange]] = statusStoreMock.watch.mock.calls as unknown as [
      [(status: RecordingStatus) => void],
    ];

    onStatusChange("paused");

    expect(overlayMock.disable).toHaveBeenCalled();
  }, 60_000);

  test("routes highlight suppress and restore messages to the overlay", async () => {
    await loadContentScript();
    const listener = getMessageListener();

    await listener({ type: RUNTIME_MESSAGE_TYPES.HIGHLIGHT_SUPPRESS });
    await listener({ type: RUNTIME_MESSAGE_TYPES.HIGHLIGHT_RESTORE });

    expect(overlayMock.suppress).toHaveBeenCalledTimes(1);
    expect(overlayMock.restore).toHaveBeenCalledTimes(1);
    expect(pickerMock.suppressOutlines).toHaveBeenCalledTimes(1);
    expect(pickerMock.restoreOutlines).toHaveBeenCalledTimes(1);
  }, 60_000);

  test("creates the smart blur state subscription on load", async () => {
    await loadContentScript();

    expect(createContentSmartBlurStateMock).toHaveBeenCalledTimes(1);
  }, 60_000);

  test("enables the picker when armed, recording and visible", async () => {
    statusStoreMock.get.mockResolvedValue("recording");
    armPickModeOnLoad();

    await loadContentScript();

    await vi.waitFor(() => expect(pickerMock.enable).toHaveBeenCalled());
    expect(sendRuntimeMessageMock).toHaveBeenCalledWith({
      type: RUNTIME_MESSAGE_TYPES.GET_SMART_BLUR_PICK_MODE,
    });
  }, 60_000);

  test("enables the picker when the background broadcasts armed", async () => {
    statusStoreMock.get.mockResolvedValue("recording");

    await loadContentScript();
    await vi.waitFor(() => expect(pickerMock.enable).not.toHaveBeenCalled());
    pickerMock.enable.mockClear();

    await getMessageListener()({
      type: RUNTIME_MESSAGE_TYPES.SMART_BLUR_PICK_MODE_CHANGED,
      pickMode: true,
    });

    expect(pickerMock.enable).toHaveBeenCalled();
  }, 60_000);

  test("disables the picker when the document becomes hidden", async () => {
    statusStoreMock.get.mockResolvedValue("recording");
    armPickModeOnLoad();

    await loadContentScript();
    await vi.waitFor(() => expect(pickerMock.enable).toHaveBeenCalled());
    pickerMock.disable.mockClear();

    Object.defineProperty(document, "visibilityState", {
      value: "hidden",
      configurable: true,
    });
    document.dispatchEvent(new Event("visibilitychange"));

    expect(pickerMock.disable).toHaveBeenCalled();
  }, 60_000);

  test("disables the picker on pause without clearing blurs", async () => {
    statusStoreMock.get.mockResolvedValue("recording");
    armPickModeOnLoad();

    await loadContentScript();
    await vi.waitFor(() => expect(pickerMock.enable).toHaveBeenCalled());
    pickerMock.disable.mockClear();
    pickerMock.clear.mockClear();

    const [[onStatusChange]] = statusStoreMock.watch.mock.calls as unknown as [
      [(status: RecordingStatus) => void],
    ];
    onStatusChange("paused");

    expect(pickerMock.disable).toHaveBeenCalled();
    expect(pickerMock.clear).not.toHaveBeenCalled();
  }, 60_000);

  test("clears then disables the picker when recording stops", async () => {
    statusStoreMock.get.mockResolvedValue("recording");
    armPickModeOnLoad();

    await loadContentScript();
    await vi.waitFor(() => expect(pickerMock.enable).toHaveBeenCalled());
    pickerMock.clear.mockClear();
    pickerMock.disable.mockClear();

    const [[onStatusChange]] = statusStoreMock.watch.mock.calls as unknown as [
      [(status: RecordingStatus) => void],
    ];
    onStatusChange("stopped");

    expect(pickerMock.clear).toHaveBeenCalledTimes(1);
    expect(pickerMock.disable).toHaveBeenCalled();
    expect(pickerMock.clear.mock.invocationCallOrder[0]).toBeLessThan(
      pickerMock.disable.mock.invocationCallOrder[0] ?? 0,
    );
  }, 60_000);

  test("disables the picker when pick mode is disarmed", async () => {
    statusStoreMock.get.mockResolvedValue("recording");
    armPickModeOnLoad();

    await loadContentScript();
    await vi.waitFor(() => expect(pickerMock.enable).toHaveBeenCalled());
    pickerMock.disable.mockClear();

    await getMessageListener()({
      type: RUNTIME_MESSAGE_TYPES.SMART_BLUR_PICK_MODE_CHANGED,
      pickMode: false,
    });

    expect(pickerMock.disable).toHaveBeenCalled();
  }, 60_000);

  test("cleans up when the content script is invalidated", async () => {
    await loadContentScript();
    const [[onInvalidated]] = ctx.onInvalidated.mock.calls as unknown as [[() => void]];

    onInvalidated();

    expect(smartBlurDisposeMock).toHaveBeenCalledTimes(1);
    expect(unwatchMock).toHaveBeenCalled();
    expect(pickerMock.dispose).toHaveBeenCalledTimes(1);
    expect(overlayMock.disable).toHaveBeenCalled();
    expect(stopCaptureMock).toHaveBeenCalled();
  }, 60_000);
});
