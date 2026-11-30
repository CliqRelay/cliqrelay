import type {
  CaptureScreenshotOptions,
  CaptureVisibleTab,
  FrameSource,
  GetTab,
  ScreenshotFrame,
  ScreenshotResult,
  SetHighlightSuppressed,
} from "@/models";
import { isSamePageUrl } from "@/models";
import { delay } from "@/utils/async";
import { SCREENSHOT_NAVIGATION_INTERVAL_MS } from "@/utils/constants";

export type CaptureScreenshot = ReturnType<typeof captureScreenshotFactory>;
export type FallbackFrameSource = Pick<FrameSource, "captureInteraction" | "captureNavigation">;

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
      if (expectedUrl !== undefined && !isSamePageUrl(tab.url ?? "", expectedUrl)) {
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

type FrameSourceDeps = {
  captureScreenshot: CaptureScreenshot;
  now?: () => number;
  wait?: (ms: number) => Promise<void>;
  minIntervalMs?: number;
  log?: (message: string, error: unknown) => void;
};

export const createFrameSource = ({
  captureScreenshot,
  now = Date.now,
  wait = delay,
  minIntervalMs = SCREENSHOT_NAVIGATION_INTERVAL_MS,
  log = (message, error) => console.warn(message, error),
}: FrameSourceDeps): FallbackFrameSource => {
  const lastCaptureAt = new Map<number, number>();
  const captureQueues = new Map<number, Promise<void>>();

  const enqueueCapture = <T>(tabId: number, task: () => Promise<T>): Promise<T> => {
    const previous = captureQueues.get(tabId) ?? Promise.resolve();
    const result = previous.then(async () => {
      const lastCapture = lastCaptureAt.get(tabId);
      if (lastCapture !== undefined) {
        const remaining = minIntervalMs - (now() - lastCapture);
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

  const toFrame = (result: ScreenshotResult): ScreenshotFrame => {
    const capturedAt = Date.parse(result.capturedAt);
    return {
      dataUrl: result.dataUrl,
      capturedAt: Number.isNaN(capturedAt) ? now() : capturedAt,
      ...(result.url !== undefined ? { url: result.url } : {}),
    };
  };

  const attemptNavigation = async (tabId: number, url: string): Promise<ScreenshotFrame | null> => {
    try {
      const result = await captureScreenshot(tabId, {
        expectedUrl: url,
        hideHighlightFirst: true,
      });
      return result ? toFrame(result) : null;
    } catch (error) {
      log("[background] Navigation screenshot capture failed:", error);
      return null;
    }
  };

  const captureNavigation = async (tabId: number, url: string): Promise<ScreenshotFrame | null> => {
    const first = await enqueueCapture(tabId, () => attemptNavigation(tabId, url));
    if (first) {
      return first;
    }

    return enqueueCapture(tabId, () => attemptNavigation(tabId, url));
  };

  const attemptInteraction = async (
    tabId: number,
    _clickedAt: string,
  ): Promise<ScreenshotFrame | null> => {
    try {
      const result = await captureScreenshot(tabId);
      return result ? toFrame(result) : null;
    } catch (error) {
      log("[background] Interaction screenshot capture failed:", error);
      return null;
    }
  };

  return {
    captureInteraction: attemptInteraction,
    captureNavigation,
  };
};
