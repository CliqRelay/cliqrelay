import type {
  CaptureScreenshotOptions,
  CaptureVisibleTab,
  GetTab,
  ScreenshotFrame,
  ScreenshotResult,
  SetHighlightSuppressed,
} from "@/models";
import {
  SCREENSHOT_FRAME_MAX_AGE_MS,
  SCREENSHOT_FRAME_RING_SIZE,
  SCREENSHOT_LATE_PRIME_WAIT_MS,
  SCREENSHOT_PRIME_THROTTLE_MS,
} from "@/utils/constants";
import { dataUrlToBlob } from "@/utils/image";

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
    const [tab] = await Promise.all([
      getTab(tabId),
      hideHighlightFirst ? setHighlightSuppressed(tabId, true) : undefined,
    ]);

    if (expectedUrl !== undefined && tab.url !== expectedUrl) {
      if (hideHighlightFirst) {
        void setHighlightSuppressed(tabId, false);
      }
      return null;
    }

    try {
      const dataUrl = await captureVisibleTab(tab.windowId, {
        format: "png",
      });

      return {
        dataUrl,
        tabId,
        capturedAt: new Date().toISOString(),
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

const defaultWait = (ms: number) =>
  new Promise<void>((resolve) => {
    setTimeout(resolve, ms);
  });

export const createScreenshotFrameBuffer = ({
  captureScreenshot,
  now = Date.now,
  wait = defaultWait,
}: FrameBufferDeps) => {
  const framesByTab = new Map<number, ScreenshotFrame[]>();
  const lastPrimeAt = new Map<number, number>();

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

  const captureFrame = async (
    tabId: number,
    options?: CaptureScreenshotOptions,
  ): Promise<ScreenshotFrame | null> => {
    try {
      const result = await captureScreenshot(tabId, options);
      if (!result) {
        return null;
      }

      const frame: ScreenshotFrame = {
        dataUrl: result.dataUrl,
        capturedAt: Date.parse(result.capturedAt),
        blob: dataUrlToBlob(result.dataUrl),
      };
      storeFrame(tabId, frame);
      return frame;
    } catch (error) {
      console.warn("[background] Screenshot capture failed:", error);
      return null;
    }
  };

  const newestFrameAtOrBefore = (tabId: number, clickedAtMs: number): ScreenshotFrame | null => {
    prune(tabId, now());
    const candidates = (framesByTab.get(tabId) ?? []).filter(
      (frame) =>
        frame.capturedAt <= clickedAtMs &&
        clickedAtMs - frame.capturedAt <= SCREENSHOT_FRAME_MAX_AGE_MS,
    );

    return candidates.reduce<ScreenshotFrame | null>(
      (newest, frame) => (!newest || frame.capturedAt > newest.capturedAt ? frame : newest),
      null,
    );
  };

  const prime = async (tabId: number): Promise<void> => {
    const nowMs = now();
    const last = lastPrimeAt.get(tabId) ?? 0;
    if (nowMs - last < SCREENSHOT_PRIME_THROTTLE_MS) {
      return;
    }
    lastPrimeAt.set(tabId, nowMs);
    await captureFrame(tabId);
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

    const primed = newestFrameAtOrBefore(tabId, clickedAtMs);
    if (primed) {
      return primed;
    }

    await wait(SCREENSHOT_LATE_PRIME_WAIT_MS);
    const late = newestFrameAtOrBefore(tabId, clickedAtMs);
    if (late) {
      return late;
    }

    if (expectedUrl === undefined) {
      return null;
    }

    return captureFrame(tabId, { expectedUrl });
  };

  const captureNavigation = async (tabId: number, url: string): Promise<ScreenshotFrame | null> => {
    const first = await captureFrame(tabId, {
      expectedUrl: url,
      hideHighlightFirst: true,
    });
    if (first) {
      return first;
    }

    await wait(SCREENSHOT_PRIME_THROTTLE_MS);
    return captureFrame(tabId, {
      expectedUrl: url,
      hideHighlightFirst: true,
    });
  };

  const clear = (tabId?: number) => {
    if (tabId === undefined) {
      framesByTab.clear();
      lastPrimeAt.clear();
      return;
    }
    framesByTab.delete(tabId);
    lastPrimeAt.delete(tabId);
  };

  return { prime, take, captureNavigation, clear };
};
