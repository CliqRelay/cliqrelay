import { describe, expect, test, vi } from "vitest";

import { captureScreenshotFactory, createScreenshotFrameBuffer } from "./screenshot.service";

describe("screenshot service", () => {
  test("captures visible tab and returns screenshot result", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const getTab = vi.fn().mockResolvedValue({ windowId: 42 });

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
    expect(result?.capturedAt).toBeDefined();
  });

  test("does not capture when the tab has moved to another URL", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const getTab = vi.fn().mockResolvedValue({ windowId: 42, url: "https://angular.dev/next" });
    const service = captureScreenshotFactory(
      captureVisibleTab,
      getTab,
      vi.fn().mockResolvedValue(undefined),
    );

    const result = await service(1, { expectedUrl: "https://angular.dev" });

    expect(result).toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });

  test("rejects when captureVisibleTab fails", async () => {
    const captureVisibleTab = vi.fn().mockRejectedValue(new Error("permission denied"));
    const getTab = vi.fn().mockResolvedValue({ windowId: 42 });

    const service = captureScreenshotFactory(
      captureVisibleTab,
      getTab,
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
    const getTab = vi.fn().mockResolvedValue({ windowId: 42 });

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

  test("restores the highlight when capture fails", async () => {
    const setHighlightSuppressed = vi.fn().mockResolvedValue(undefined);
    const captureVisibleTab = vi.fn().mockRejectedValue(new Error("permission denied"));
    const getTab = vi.fn().mockResolvedValue({ windowId: 42 });

    const capture = captureScreenshotFactory(captureVisibleTab, getTab, setHighlightSuppressed);

    await expect(capture(1)).rejects.toThrow("permission denied");
    expect(setHighlightSuppressed).toHaveBeenLastCalledWith(1, false);
  });

  test("throttles repeated primes per tab", async () => {
    const captureVisibleTab = vi.fn().mockResolvedValue("data:image/png;base64,abc123");
    const buffer = createScreenshotFrameBuffer({
      captureScreenshot: captureScreenshotFactory(
        captureVisibleTab,
        vi.fn().mockResolvedValue({ windowId: 42 }),
        vi.fn().mockResolvedValue(undefined),
      ),
    });

    await buffer.prime(1);
    await buffer.prime(1);

    expect(captureVisibleTab).toHaveBeenCalledTimes(1);
  });
});

describe("screenshot frame buffer", () => {
  const createBuffer = (captureScreenshot = vi.fn()) => {
    captureScreenshot.mockImplementation(async (tabId: number) => ({
      dataUrl: "data:image/png;base64,abc123",
      tabId,
      capturedAt: new Date().toISOString(),
    }));

    const wait = vi.fn().mockResolvedValue(undefined);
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

  test("falls back to a fresh capture only for the expected URL", async () => {
    const { buffer, captureScreenshot } = createBuffer();

    const frame = await buffer.take(1, new Date().toISOString(), "https://angular.dev/next");

    expect(frame).not.toBeNull();
    expect(captureScreenshot).toHaveBeenCalledWith(1, {
      expectedUrl: "https://angular.dev/next",
    });
  });

  test("navigation capture retries after the throttle", async () => {
    const captureScreenshot = vi.fn().mockResolvedValueOnce(null).mockResolvedValueOnce({
      dataUrl: "data:image/png;base64,abc123",
      tabId: 1,
      capturedAt: new Date().toISOString(),
    });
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
      vi.fn().mockResolvedValue({ windowId: 42, url: "https://angular.dev/other" }),
      vi.fn().mockResolvedValue(undefined),
    );
    const buffer = createScreenshotFrameBuffer({
      captureScreenshot: capture,
      wait: vi.fn().mockResolvedValue(undefined),
    });

    const frame = await buffer.captureNavigation(1, "https://angular.dev/next");

    expect(frame).toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });
});
