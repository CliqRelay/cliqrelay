import { describe, expect, test, vi } from "vitest";

import { createScreenshotFrameSource } from "./index";
import type { FrameSource, PendingFrameService, ScreenshotFrame } from "@/models";

vi.mock("wxt/browser", () => ({
  browser: {
    tabs: {
      sendMessage: vi.fn(),
      captureVisibleTab: vi.fn(),
      get: vi.fn(),
    },
  },
}));

const streamFrame: ScreenshotFrame = {
  dataUrl: "data:image/webp;base64,stream",
  capturedAt: 1000,
};

const pendingFrame = {
  dataUrl: "data:image/jpeg;base64,pending",
  tabId: 5,
  url: "https://angular.dev",
  capturedAt: 2000,
};

const fallbackFrame: ScreenshotFrame = {
  dataUrl: "data:image/png;base64,fallback",
  capturedAt: 3000,
};

type SetupOptions = {
  streamActive?: boolean;
  streamOwnsTab?: boolean;
};

const setup = ({ streamActive = false, streamOwnsTab = false }: SetupOptions = {}) => {
  const streamFrameSource = {
    captureInteraction: vi.fn().mockResolvedValue(streamFrame),
    isStreamActive: vi.fn().mockReturnValue(streamActive),
    isStreamTab: vi.fn().mockReturnValue(streamOwnsTab),
  };
  const consume = vi.fn().mockResolvedValue(pendingFrame);
  const fallbackFrameSource = {
    captureInteraction: vi.fn().mockResolvedValue(fallbackFrame),
    captureNavigation: vi.fn().mockResolvedValue(fallbackFrame),
  };
  const setHighlightSuppressed = vi.fn().mockResolvedValue(undefined);
  const source: FrameSource = createScreenshotFrameSource({
    streamFrameSource,
    pendingFrame: { consume } as Pick<PendingFrameService, "consume">,
    fallbackFrameSource,
    setHighlightSuppressed,
  });
  return { source, streamFrameSource, consume, fallbackFrameSource, setHighlightSuppressed };
};

describe("screenshot frame source", () => {
  test("uses the stream frame when the stream owns the tab", async () => {
    const { source, streamFrameSource, consume, fallbackFrameSource, setHighlightSuppressed } =
      setup({
        streamActive: true,
        streamOwnsTab: true,
      });

    await expect(
      source.captureInteraction(5, "2026-11-30T10:00:00.000Z", "capture-1"),
    ).resolves.toEqual(streamFrame);
    expect(streamFrameSource.captureInteraction).toHaveBeenCalledWith(
      5,
      "2026-11-30T10:00:00.000Z",
    );
    expect(setHighlightSuppressed).toHaveBeenCalledWith(5, true);
    expect(setHighlightSuppressed).toHaveBeenCalledWith(5, false);
    expect(setHighlightSuppressed.mock.invocationCallOrder[0]).toBeLessThan(
      streamFrameSource.captureInteraction.mock.invocationCallOrder[0] ?? 0,
    );
    expect(setHighlightSuppressed.mock.invocationCallOrder[1]).toBeGreaterThan(
      streamFrameSource.captureInteraction.mock.invocationCallOrder[0] ?? 0,
    );
    expect(consume).not.toHaveBeenCalled();
    expect(fallbackFrameSource.captureInteraction).not.toHaveBeenCalled();
  });

  test("consumes the pending frame when the stream is inactive", async () => {
    const { source, streamFrameSource, consume, fallbackFrameSource } = setup();

    await expect(
      source.captureInteraction(5, "2026-11-30T10:00:00.000Z", "capture-1"),
    ).resolves.toEqual({
      dataUrl: pendingFrame.dataUrl,
      capturedAt: pendingFrame.capturedAt,
      url: pendingFrame.url,
    });
    expect(streamFrameSource.captureInteraction).not.toHaveBeenCalled();
    expect(consume).toHaveBeenCalledWith("capture-1", { tabId: 5 });
    expect(fallbackFrameSource.captureInteraction).not.toHaveBeenCalled();
  });

  test("does not consult the stream for a tab it does not own", async () => {
    const { source, streamFrameSource, consume } = setup({
      streamActive: true,
      streamOwnsTab: false,
    });

    await expect(
      source.captureInteraction(5, "2026-11-30T10:00:00.000Z", "capture-1"),
    ).resolves.toEqual({
      dataUrl: pendingFrame.dataUrl,
      capturedAt: pendingFrame.capturedAt,
      url: pendingFrame.url,
    });
    expect(streamFrameSource.captureInteraction).not.toHaveBeenCalled();
    expect(consume).toHaveBeenCalledWith("capture-1", { tabId: 5 });
  });

  test("does not attach a post-click interaction frame when nothing was captured", async () => {
    const { source, streamFrameSource, consume, fallbackFrameSource } = setup({
      streamActive: true,
      streamOwnsTab: true,
    });
    streamFrameSource.captureInteraction.mockResolvedValue(null);
    consume.mockResolvedValue(null);

    await expect(
      source.captureInteraction(5, "2026-11-30T10:00:00.000Z", "capture-1"),
    ).resolves.toBeNull();
    expect(fallbackFrameSource.captureInteraction).not.toHaveBeenCalled();
  });

  test("delegates navigation captures to the fallback source", async () => {
    const { source, fallbackFrameSource } = setup({
      streamActive: true,
      streamOwnsTab: true,
    });

    await expect(source.captureNavigation(5, "https://angular.dev/next")).resolves.toEqual(
      fallbackFrame,
    );
    expect(fallbackFrameSource.captureNavigation).toHaveBeenCalledWith(
      5,
      "https://angular.dev/next",
    );
  });

  test("exposes the stream state to the capture handler", () => {
    const { source, streamFrameSource } = setup({ streamActive: true });

    expect(source.isStreamActive()).toBe(true);
    expect(streamFrameSource.isStreamActive).toHaveBeenCalled();
  });

  test("exposes the stream tab ownership to the capture handler", () => {
    const { source, streamFrameSource } = setup({ streamOwnsTab: true });

    expect(source.isStreamTab(5)).toBe(true);
    expect(streamFrameSource.isStreamTab).toHaveBeenCalledWith(5);
  });
});
