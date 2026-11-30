import { describe, expect, test, vi } from "vitest";

import {
  type CaptureScreenshot,
  captureScreenshotFactory,
  createFrameSource,
} from "./screenshot.service";
import type { ScreenshotResult } from "@/models";
import { SCREENSHOT_NAVIGATION_INTERVAL_MS } from "@/utils/constants";

const activeTab = (overrides: { windowId?: number; url?: string; active?: boolean } = {}) => ({
  windowId: 42,
  url: "https://angular.dev",
  active: true,
  ...overrides,
});

const screenshotResult = (
  tabId: number,
  overrides: Partial<Omit<ScreenshotResult, "tabId">> = {},
): ScreenshotResult => ({
  dataUrl: "data:image/png;base64,abc123",
  tabId,
  capturedAt: new Date().toISOString(),
  url: "https://angular.dev",
  ...overrides,
});

describe("screenshot service", () => {
  test("captures visible tab and returns the tab URL", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const getTab = vi.fn().mockResolvedValue(activeTab({ url: "https://angular.dev/start" }));

    const service = captureScreenshotFactory(
      captureVisibleTab,
      getTab,
      vi.fn().mockResolvedValue(undefined),
    );
    const result = await service(1);

    expect(getTab).toHaveBeenCalledWith(1);
    expect(captureVisibleTab).toHaveBeenCalledWith(42, { format: "png" });
    expect(result?.dataUrl).toBe("data:image/png;base64,abc123");
    expect(result?.tabId).toBe(1);
    expect(result?.url).toBe("https://angular.dev/start");
    expect(result?.capturedAt).toBeDefined();
  });

  test("does not capture when the tab has moved to another URL", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const service = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab({ url: "https://angular.dev/next" })),
      vi.fn().mockResolvedValue(undefined),
    );

    const result = await service(1, { expectedUrl: "https://angular.dev" });

    expect(result).toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });

  test("does not capture a background tab", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const service = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab({ active: false })),
      vi.fn().mockResolvedValue(undefined),
    );

    const result = await service(1);

    expect(result).toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });

  test("hides the highlight before capturing when asked to", async () => {
    const calls: string[] = [];
    const setHighlightSuppressed = vi.fn(async (_tabId: number, suppressed: boolean) => {
      calls.push(suppressed ? "suppress" : "restore");
    });
    const captureVisibleTab = vi.fn(async () => {
      calls.push("capture");
      return "data:image/png;base64,abc123";
    });

    const capture = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab()),
      setHighlightSuppressed,
    );

    await capture(7, { hideHighlightFirst: true });

    expect(calls).toEqual(["suppress", "capture", "restore"]);
  });

  test("restores the highlight when capture fails", async () => {
    const setHighlightSuppressed = vi.fn().mockResolvedValue(undefined);
    const capture = captureScreenshotFactory(
      vi.fn().mockRejectedValue(new Error("permission denied")),
      vi.fn().mockResolvedValue(activeTab()),
      setHighlightSuppressed,
    );

    await expect(capture(1)).rejects.toThrow("permission denied");
    expect(setHighlightSuppressed).toHaveBeenLastCalledWith(1, false);
  });
});

describe("frame source", () => {
  const createSource = (providedCapture?: CaptureScreenshot) => {
    const captureScreenshot = providedCapture ?? vi.fn<CaptureScreenshot>();
    if (!providedCapture) {
      vi.mocked(captureScreenshot).mockImplementation(async (tabId, options) =>
        screenshotResult(tabId, { url: options?.expectedUrl ?? "https://angular.dev" }),
      );
    }

    const wait = vi.fn<(ms: number) => Promise<void>>().mockResolvedValue(undefined);
    const source = createFrameSource({ captureScreenshot, wait });
    return { source, captureScreenshot, wait };
  };

  test("captures the visible tab for an interaction fallback", async () => {
    const { source, captureScreenshot } = createSource();
    const frame = await source.captureInteraction(1, new Date().toISOString());

    expect(frame?.dataUrl).toBe("data:image/png;base64,abc123");
    expect(captureScreenshot).toHaveBeenCalledWith(1);
  });

  test("returns null when the interaction fallback cannot capture", async () => {
    const captureScreenshot = vi.fn<CaptureScreenshot>().mockResolvedValue(null);
    const { source } = createSource(captureScreenshot);

    await expect(source.captureInteraction(1, new Date().toISOString())).resolves.toBeNull();
  });

  test("captures the destination page with the highlight hidden", async () => {
    const { source, captureScreenshot } = createSource();

    const frame = await source.captureNavigation(1, "https://angular.dev/next");

    expect(frame?.url).toBe("https://angular.dev/next");
    expect(captureScreenshot).toHaveBeenCalledWith(1, {
      expectedUrl: "https://angular.dev/next",
      hideHighlightFirst: true,
    });
  });

  test("retries the navigation capture once", async () => {
    const captureScreenshot = vi
      .fn<CaptureScreenshot>()
      .mockResolvedValueOnce(null)
      .mockResolvedValueOnce(screenshotResult(1));
    const { source } = createSource(captureScreenshot);

    const frame = await source.captureNavigation(1, "https://angular.dev/next");

    expect(frame).not.toBeNull();
    expect(captureScreenshot).toHaveBeenCalledTimes(2);
  });

  test("returns null when both navigation attempts fail", async () => {
    const captureScreenshot = vi.fn<CaptureScreenshot>().mockResolvedValue(null);
    const { source } = createSource(captureScreenshot);

    await expect(source.captureNavigation(1, "https://angular.dev/next")).resolves.toBeNull();
    expect(captureScreenshot).toHaveBeenCalledTimes(2);
  });

  test("does not capture a navigation frame when the tab is on another URL", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const capture = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab({ url: "https://angular.dev/other" })),
      vi.fn().mockResolvedValue(undefined),
    );
    const source = createFrameSource({
      captureScreenshot: capture,
      wait: vi.fn<(ms: number) => Promise<void>>().mockResolvedValue(undefined),
    });

    await expect(source.captureNavigation(1, "https://angular.dev/next")).resolves.toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });

  test("serializes navigation captures per tab and keeps the minimum interval", async () => {
    let clock = 1000;
    let inFlight = 0;
    let maxInFlight = 0;
    const waits: number[] = [];
    const captureScreenshot = vi.fn<CaptureScreenshot>(async (tabId, options) => {
      inFlight += 1;
      maxInFlight = Math.max(maxInFlight, inFlight);
      await Promise.resolve();
      inFlight -= 1;
      return screenshotResult(tabId, {
        capturedAt: new Date(clock).toISOString(),
        url: options?.expectedUrl ?? "https://angular.dev",
      });
    });
    const source = createFrameSource({
      captureScreenshot,
      now: () => clock,
      wait: async (ms) => {
        waits.push(ms);
        clock += ms;
      },
    });

    await Promise.all([
      source.captureNavigation(1, "https://angular.dev/a"),
      source.captureNavigation(1, "https://angular.dev/b"),
    ]);

    expect(maxInFlight).toBe(1);
    expect(waits).toContain(SCREENSHOT_NAVIGATION_INTERVAL_MS);
    expect(captureScreenshot).toHaveBeenCalledTimes(2);
  });
});
