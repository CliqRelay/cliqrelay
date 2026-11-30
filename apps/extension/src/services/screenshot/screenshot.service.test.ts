import { afterEach, describe, expect, test, vi } from "vitest";

import {
  type CaptureScreenshot,
  captureScreenshotFactory,
  createScreenshotFrameBuffer,
  createScreenshotService,
} from "./screenshot.service";
import type { ScreenshotResult } from "@/models";
import { SCREENSHOT_CAPTURE_INTERVAL_MS, SCREENSHOT_FRAME_MAX_AGE_MS } from "@/utils/constants";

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
  afterEach(() => {
    vi.useRealTimers();
  });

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

  test("stamps the capture time when the capture starts", async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-01-01T00:00:00.000Z"));
    const captureVisibleTab = vi.fn(async () => {
      vi.setSystemTime(new Date("2026-01-01T00:00:05.000Z"));
      return "data:image/png;base64,abc123";
    });

    const capture = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab()),
      vi.fn().mockResolvedValue(undefined),
    );
    const result = await capture(1);

    expect(result?.capturedAt).toBe("2026-01-01T00:00:00.000Z");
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

  test("rejects when captureVisibleTab fails", async () => {
    const captureVisibleTab = vi.fn().mockRejectedValue(new Error("permission denied"));

    const service = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab()),
      vi.fn().mockResolvedValue(undefined),
    );
    await expect(service(1)).rejects.toThrow("permission denied");
  });

  test("rejects when getTab fails", async () => {
    const captureVisibleTab = vi.fn();
    const getTab = vi.fn().mockRejectedValue(new Error("tab not found"));

    const service = captureScreenshotFactory(
      captureVisibleTab,
      getTab,
      vi.fn().mockResolvedValue(undefined),
    );
    await expect(service(99)).rejects.toThrow("tab not found");
  });

  const createOrderedCapture = () => {
    const calls: string[] = [];
    const setHighlightSuppressed = vi.fn(async (_tabId: number, suppressed: boolean) => {
      calls.push(suppressed ? "suppress" : "restore");
    });
    const captureVisibleTab = vi.fn(async () => {
      calls.push("capture");
      return "data:image/png;base64,abc123";
    });
    const getTab = vi.fn().mockResolvedValue(activeTab());

    return {
      calls,
      setHighlightSuppressed,
      capture: captureScreenshotFactory(captureVisibleTab, getTab, setHighlightSuppressed),
    };
  };

  test("captures without waiting on the tab and restores the highlight after", async () => {
    const { calls, setHighlightSuppressed, capture } = createOrderedCapture();

    await capture(7);

    expect(calls).toEqual(["capture", "restore"]);
    expect(setHighlightSuppressed).toHaveBeenCalledWith(7, false);
  });

  test("hides the highlight before capturing when asked to", async () => {
    const { calls, setHighlightSuppressed, capture } = createOrderedCapture();

    await capture(7, { hideHighlightFirst: true });

    expect(calls).toEqual(["suppress", "capture", "restore"]);
    expect(setHighlightSuppressed).toHaveBeenNthCalledWith(1, 7, true);
    expect(setHighlightSuppressed).toHaveBeenNthCalledWith(2, 7, false);
  });

  test("restores the highlight when the tab lookup fails", async () => {
    const setHighlightSuppressed = vi.fn().mockResolvedValue(undefined);
    const capture = captureScreenshotFactory(
      vi.fn(),
      vi.fn().mockRejectedValue(new Error("tab not found")),
      setHighlightSuppressed,
    );

    await expect(capture(1, { hideHighlightFirst: true })).rejects.toThrow("tab not found");

    expect(setHighlightSuppressed).toHaveBeenNthCalledWith(1, 1, true);
    expect(setHighlightSuppressed).toHaveBeenLastCalledWith(1, false);
  });

  test("restores the highlight when capture fails", async () => {
    const setHighlightSuppressed = vi.fn().mockResolvedValue(undefined);
    const captureVisibleTab = vi.fn().mockRejectedValue(new Error("permission denied"));

    const capture = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab()),
      setHighlightSuppressed,
    );

    await expect(capture(1)).rejects.toThrow("permission denied");
    expect(setHighlightSuppressed).toHaveBeenLastCalledWith(1, false);
  });

  test("does not touch the highlight for throttled captures", async () => {
    const setHighlightSuppressed = vi.fn().mockResolvedValue(undefined);
    const capture = captureScreenshotFactory(
      vi.fn().mockResolvedValue("data:image/png;base64,abc123"),
      vi.fn().mockResolvedValue(activeTab()),
      setHighlightSuppressed,
    );
    const service = createScreenshotService(capture);

    await service.captureWithThrottle(1);
    setHighlightSuppressed.mockClear();
    const result = await service.captureWithThrottle(1);

    expect(result).toBeNull();
    expect(setHighlightSuppressed).not.toHaveBeenCalled();
  });

  test("returns null from the legacy service when the tab rejects the capture", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const capture = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab({ active: false })),
      vi.fn().mockResolvedValue(undefined),
    );
    const service = createScreenshotService(capture);

    await expect(service.captureWithThrottle(1)).resolves.toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });
});

describe("screenshot frame buffer", () => {
  const createBuffer = (captureScreenshot = vi.fn<CaptureScreenshot>()) => {
    captureScreenshot.mockImplementation(async (tabId, options) =>
      screenshotResult(tabId, { url: options?.expectedUrl ?? "https://angular.dev" }),
    );

    const wait = vi.fn<(ms: number) => Promise<void>>().mockResolvedValue(undefined);
    const buffer = createScreenshotFrameBuffer({ captureScreenshot, wait });
    return { buffer, captureScreenshot, wait };
  };

  test("prime stores a frame that take reuses", async () => {
    const { buffer, captureScreenshot } = createBuffer();
    await buffer.prime(1);

    const frame = await buffer.take(1, new Date(Date.now() + 50).toISOString());

    expect(frame?.dataUrl).toBe("data:image/png;base64,abc123");
    expect(captureScreenshot).toHaveBeenCalledTimes(1);
  });

  test("rapid clicks reuse the primed frame", async () => {
    const { buffer, captureScreenshot } = createBuffer();
    await buffer.prime(1);
    const clickedAt = new Date(Date.now() + 50).toISOString();

    const first = await buffer.take(1, clickedAt);
    const second = await buffer.take(1, clickedAt);

    expect(first).toBe(second);
    expect(captureScreenshot).toHaveBeenCalledTimes(1);
  });

  test("never uses a frame captured after the click", async () => {
    const { buffer, captureScreenshot } = createBuffer();
    await buffer.prime(1);

    const frame = await buffer.take(1, new Date(Date.now() - 1000).toISOString());

    expect(frame).toBeNull();
    expect(captureScreenshot).toHaveBeenCalledTimes(1);
  });

  test("ignores expired frames", async () => {
    const { buffer, captureScreenshot } = createBuffer();
    await buffer.prime(1);

    const frame = await buffer.take(
      1,
      new Date(Date.now() + SCREENSHOT_FRAME_MAX_AGE_MS + 1000).toISOString(),
    );

    expect(frame).toBeNull();
    expect(captureScreenshot).toHaveBeenCalledTimes(1);
  });

  test("rejects a primed frame from another URL", async () => {
    const { buffer, captureScreenshot } = createBuffer();
    captureScreenshot.mockResolvedValueOnce(
      screenshotResult(1, { url: "https://angular.dev/old" }),
    );
    captureScreenshot.mockResolvedValueOnce(null);
    await buffer.prime(1);

    const frame = await buffer.take(
      1,
      new Date(Date.now() + 50).toISOString(),
      "https://angular.dev/new",
    );

    expect(frame).toBeNull();
    expect(captureScreenshot).toHaveBeenNthCalledWith(2, 1, {
      expectedUrl: "https://angular.dev/new",
    });
  });

  test("falls back to a fresh capture only for the expected URL", async () => {
    const { buffer, captureScreenshot } = createBuffer();

    const frame = await buffer.take(1, new Date().toISOString(), "https://angular.dev/next");

    expect(frame?.url).toBe("https://angular.dev/next");
    expect(captureScreenshot).toHaveBeenCalledWith(1, {
      expectedUrl: "https://angular.dev/next",
    });
  });

  test("throttles repeated primes per tab", async () => {
    const { buffer, captureScreenshot } = createBuffer();

    await buffer.prime(1);
    await buffer.prime(1);

    expect(captureScreenshot).toHaveBeenCalledTimes(1);
  });

  test("serializes captures per tab and keeps the minimum interval", async () => {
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
    const buffer = createScreenshotFrameBuffer({
      captureScreenshot,
      now: () => clock,
      wait: async (ms) => {
        waits.push(ms);
        clock += ms;
      },
    });

    await Promise.all([buffer.prime(1), buffer.captureNavigation(1, "https://angular.dev")]);

    expect(maxInFlight).toBe(1);
    expect(waits).toContain(SCREENSHOT_CAPTURE_INTERVAL_MS);
    expect(captureScreenshot).toHaveBeenCalledTimes(2);
  });

  test("navigation capture retries after the interval", async () => {
    const captureScreenshot = vi
      .fn<CaptureScreenshot>()
      .mockResolvedValueOnce(null)
      .mockResolvedValueOnce(screenshotResult(1));
    const { buffer } = createBuffer(captureScreenshot);

    const frame = await buffer.captureNavigation(1, "https://angular.dev/next");

    expect(frame).not.toBeNull();
    expect(captureScreenshot).toHaveBeenCalledTimes(2);
    expect(captureScreenshot).toHaveBeenNthCalledWith(1, 1, {
      expectedUrl: "https://angular.dev/next",
      hideHighlightFirst: true,
    });
  });

  test("rejects a navigation capture when the tab is on another URL", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const capture = captureScreenshotFactory(
      captureVisibleTab,
      vi.fn().mockResolvedValue(activeTab({ url: "https://angular.dev/other" })),
      vi.fn().mockResolvedValue(undefined),
    );
    const buffer = createScreenshotFrameBuffer({
      captureScreenshot: capture,
      wait: vi.fn<(ms: number) => Promise<void>>().mockResolvedValue(undefined),
    });

    const frame = await buffer.captureNavigation(1, "https://angular.dev/next");

    expect(frame).toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });

  test("clear drops the frames for one tab only", async () => {
    const { buffer } = createBuffer();
    await buffer.prime(1);
    await buffer.prime(2);

    buffer.clear(1);

    const clickedAt = new Date(Date.now() + 50).toISOString();
    await expect(buffer.take(1, clickedAt)).resolves.toBeNull();
    await expect(buffer.take(2, clickedAt)).resolves.not.toBeNull();
  });

  test("clearAll drops every buffered frame", async () => {
    const { buffer } = createBuffer();
    await buffer.prime(1);
    await buffer.prime(2);

    buffer.clearAll();

    const clickedAt = new Date(Date.now() + 50).toISOString();
    await expect(buffer.take(1, clickedAt)).resolves.toBeNull();
    await expect(buffer.take(2, clickedAt)).resolves.toBeNull();
  });

  test("drops a frame that resolves after the tab was cleared", async () => {
    let resolveCapture!: (value: ScreenshotResult) => void;
    let markStarted!: () => void;
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    const captureScreenshot = vi.fn<CaptureScreenshot>(
      () =>
        new Promise<ScreenshotResult>((resolve) => {
          resolveCapture = resolve;
          markStarted();
        }),
    );
    const buffer = createScreenshotFrameBuffer({
      captureScreenshot,
      wait: vi.fn<(ms: number) => Promise<void>>().mockResolvedValue(undefined),
    });

    const priming = buffer.prime(1);
    await started;
    buffer.clear(1);
    resolveCapture(screenshotResult(1));
    await priming;

    await expect(buffer.take(1, new Date(Date.now() + 50).toISOString())).resolves.toBeNull();
  });
});
