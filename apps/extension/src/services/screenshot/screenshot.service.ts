import type {
  CaptureScreenshotOptions,
  CaptureVisibleTab,
  GetTab,
  ScreenshotFrame,
  ScreenshotFrameBuffer,
  ScreenshotResult,
  ScreenshotService,
  SetHighlightSuppressed,
} from "@/models";
import { delay } from "@/utils/async";
import {
  SCREENSHOT_CAPTURE_INTERVAL_MS,
  SCREENSHOT_FRAME_MAX_AGE_MS,
  SCREENSHOT_FRAME_RING_SIZE,
  SCREENSHOT_LATE_PRIME_WAIT_MS,
  SCREENSHOT_THROTTLE_MS,
} from "@/utils/constants";

export type CaptureScreenshot = ReturnType<typeof captureScreenshotFactory>;

export const captureScreenshotFactory = (
  captureVisibleTab: CaptureVisibleTab,
  getTab: GetTab,
  setHighlightSuppressed: SetHighlightSuppressed,
) => {
  return async (
    tabId: number,
    { hideHighlightFirst = false, expectedUrl }: CaptureScreenshotOptions = {},
  ): Promise<ScreenshotResult | null> => {
    try {
      if (hideHighlightFirst) {
        await setHighlightSuppressed(tabId, true);
      }

      const tab = await getTab(tabId);
      if (!tab.active) {
        return null;
      }
      if (expectedUrl !== undefined && tab.url !== expectedUrl) {
        return null;
      }

      const capturedAt = new Date();
      const dataUrl = await captureVisibleTab(tab.windowId, {
        format: "png",
      });

      return {
        dataUrl,
        tabId,
        capturedAt: capturedAt.toISOString(),
        ...(tab.url !== undefined ? { url: tab.url } : {}),
      };
    } finally {
      void setHighlightSuppressed(tabId, false);
    }
  };
};

type FrameBufferDeps = {
  captureScreenshot: CaptureScreenshot;
  now?: () => number;
  wait?: (ms: number) => Promise<void>;
};

export const createScreenshotFrameBuffer = ({
  captureScreenshot,
  now = Date.now,
  wait = delay,
}: FrameBufferDeps): ScreenshotFrameBuffer => {
  const framesByTab = new Map<number, ScreenshotFrame[]>();
  const lastPrimeAt = new Map<number, number>();
  const lastCaptureAt = new Map<number, number>();
  const captureQueues = new Map<number, Promise<void>>();
  const tabEpochs = new Map<number, number>();
  let globalEpoch = 0;

  const epochFor = (tabId: number) => `${globalEpoch}:${tabEpochs.get(tabId) ?? 0}`;

  const prune = (tabId: number, nowMs: number) => {
    const frames = framesByTab.get(tabId);
    if (!frames) {
      return;
    }

    const fresh = frames.filter((frame) => nowMs - frame.capturedAt <= SCREENSHOT_FRAME_MAX_AGE_MS);
    if (fresh.length === 0) {
      framesByTab.delete(tabId);
      return;
    }
    framesByTab.set(tabId, fresh);
  };

  const storeFrame = (tabId: number, frame: ScreenshotFrame) => {
    const frames = [...(framesByTab.get(tabId) ?? []), frame]
      .sort((a, b) => a.capturedAt - b.capturedAt)
      .slice(-SCREENSHOT_FRAME_RING_SIZE);
    framesByTab.set(tabId, frames);
  };

  const newestFrameAtOrBefore = (
    tabId: number,
    clickedAtMs: number,
    expectedUrl?: string,
  ): ScreenshotFrame | null => {
    prune(tabId, now());
    const candidates = (framesByTab.get(tabId) ?? []).filter(
      (frame) =>
        frame.capturedAt <= clickedAtMs &&
        clickedAtMs - frame.capturedAt <= SCREENSHOT_FRAME_MAX_AGE_MS &&
        (expectedUrl === undefined || frame.url === expectedUrl),
    );

    return candidates.reduce<ScreenshotFrame | null>(
      (newest, frame) => (!newest || frame.capturedAt > newest.capturedAt ? frame : newest),
      null,
    );
  };

  const enqueueCapture = <T>(tabId: number, task: () => Promise<T>): Promise<T> => {
    const previous = captureQueues.get(tabId) ?? Promise.resolve();
    const result = previous.then(async () => {
      const lastCapture = lastCaptureAt.get(tabId);
      if (lastCapture !== undefined) {
        const remaining = SCREENSHOT_CAPTURE_INTERVAL_MS - (now() - lastCapture);
        if (remaining > 0) {
          await wait(remaining);
        }
      }
      lastCaptureAt.set(tabId, now());
      return task();
    });
    const tail = result.then(
      () => undefined,
      () => undefined,
    );
    captureQueues.set(tabId, tail);
    void tail.then(() => {
      if (captureQueues.get(tabId) === tail) {
        captureQueues.delete(tabId);
      }
    });
    return result;
  };

  const captureFrame = async (
    tabId: number,
    options?: CaptureScreenshotOptions,
  ): Promise<ScreenshotFrame | null> => {
    const epoch = epochFor(tabId);

    try {
      const result = await captureScreenshot(tabId, options);
      if (!result || epoch !== epochFor(tabId)) {
        return null;
      }

      const frame: ScreenshotFrame = {
        dataUrl: result.dataUrl,
        capturedAt: Date.parse(result.capturedAt),
        ...(result.url !== undefined ? { url: result.url } : {}),
      };
      storeFrame(tabId, frame);
      return frame;
    } catch (error) {
      console.warn("[background] Screenshot capture failed:", error);
      return null;
    }
  };

  const prime = async (tabId: number): Promise<void> => {
    const nowMs = now();
    const last = lastPrimeAt.get(tabId);
    if (last !== undefined && nowMs - last < SCREENSHOT_CAPTURE_INTERVAL_MS) {
      return;
    }
    lastPrimeAt.set(tabId, nowMs);
    await enqueueCapture(tabId, () => captureFrame(tabId));
  };

  const take = async (
    tabId: number,
    clickedAt: string,
    expectedUrl?: string,
  ): Promise<ScreenshotFrame | null> => {
    const clickedAtMs = Date.parse(clickedAt);
    if (Number.isNaN(clickedAtMs)) {
      return null;
    }

    const primed = newestFrameAtOrBefore(tabId, clickedAtMs, expectedUrl);
    if (primed) {
      return primed;
    }

    await wait(SCREENSHOT_LATE_PRIME_WAIT_MS);
    const late = newestFrameAtOrBefore(tabId, clickedAtMs, expectedUrl);
    if (late) {
      return late;
    }

    if (expectedUrl === undefined) {
      return null;
    }

    return enqueueCapture(tabId, async () => {
      const queued = newestFrameAtOrBefore(tabId, clickedAtMs, expectedUrl);
      if (queued) {
        return queued;
      }
      return captureFrame(tabId, { expectedUrl });
    });
  };

  const captureNavigation = async (tabId: number, url: string): Promise<ScreenshotFrame | null> => {
    const capture = () =>
      enqueueCapture(tabId, () =>
        captureFrame(tabId, { expectedUrl: url, hideHighlightFirst: true }),
      );

    const first = await capture();
    if (first) {
      return first;
    }

    return capture();
  };

  const clear = (tabId: number) => {
    tabEpochs.set(tabId, (tabEpochs.get(tabId) ?? 0) + 1);
    framesByTab.delete(tabId);
    lastPrimeAt.delete(tabId);
  };

  const clearAll = () => {
    globalEpoch += 1;
    framesByTab.clear();
    lastPrimeAt.clear();
  };

  return { prime, take, captureNavigation, clear, clearAll };
};

export const createScreenshotService = (
  captureScreenshot: CaptureScreenshot,
): ScreenshotService => {
  const lastScreenshotTimestamps = new Map<number, number>();

  const captureWithThrottle = async (
    tabId: number,
    options?: CaptureScreenshotOptions,
  ): Promise<string | null> => {
    const now = Date.now();
    const lastTime = lastScreenshotTimestamps.get(tabId) ?? 0;
    if (now - lastTime < SCREENSHOT_THROTTLE_MS) {
      return null;
    }
    lastScreenshotTimestamps.set(tabId, now);

    try {
      const result = await captureScreenshot(tabId, options);
      return result?.dataUrl ?? null;
    } catch (error) {
      console.warn("[background] Screenshot capture failed:", error);
      return null;
    }
  };

  return { captureWithThrottle };
};

export type { ScreenshotService };
