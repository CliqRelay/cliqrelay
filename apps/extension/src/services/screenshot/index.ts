import { browser } from "wxt/browser";

import { captureScreenshotFactory, createFrameSource } from "./screenshot.service";
import type { StreamFrameSource } from "./stream-frame-source";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import { isSamePageUrl } from "@/models";
import type {
  CaptureVisibleTab,
  FrameSource,
  GetTab,
  PendingFrameService,
  SetHighlightSuppressed,
} from "@/models";
import { HIGHLIGHT_SUPPRESS_TIMEOUT_MS } from "@/utils/constants";

const suppressionCounts = new Map<number, number>();

const isNoReceiverError = (error: unknown): boolean =>
  error instanceof Error && error.message.includes("Receiving end does not exist");

const sendSuppressionMessage = (tabId: number, suppressed: boolean): Promise<void> => {
  const sent = Promise.resolve(
    browser.tabs.sendMessage(tabId, {
      type: suppressed
        ? RUNTIME_MESSAGE_TYPES.HIGHLIGHT_SUPPRESS
        : RUNTIME_MESSAGE_TYPES.HIGHLIGHT_RESTORE,
    }),
  );
  const timedOut = new Promise<never>((_resolve, reject) => {
    setTimeout(
      () => reject(new Error("Highlight suppression timed out")),
      HIGHLIGHT_SUPPRESS_TIMEOUT_MS,
    );
  });
  return Promise.race([sent, timedOut]).then(
    () => undefined,
    (error: unknown) => {
      if (!suppressed || isNoReceiverError(error)) {
        return undefined;
      }
      throw error;
    },
  );
};

export const setHighlightSuppressed: SetHighlightSuppressed = (tabId, suppressed) => {
  const count = suppressionCounts.get(tabId) ?? 0;
  if (suppressed) {
    suppressionCounts.set(tabId, count + 1);
    if (count > 0) {
      return Promise.resolve();
    }
    return sendSuppressionMessage(tabId, true).catch((error: unknown) => {
      suppressionCounts.delete(tabId);
      throw error;
    });
  }

  if (count > 1) {
    suppressionCounts.set(tabId, count - 1);
    return Promise.resolve();
  }
  suppressionCounts.delete(tabId);
  return sendSuppressionMessage(tabId, false);
};

export const captureVisibleTab: CaptureVisibleTab = (windowId, options) =>
  browser.tabs.captureVisibleTab(windowId, options ?? {});

export const getTab: GetTab = (tabId) => browser.tabs.get(tabId);

export const captureScreenshot = captureScreenshotFactory(
  captureVisibleTab,
  getTab,
  setHighlightSuppressed,
);

type ScreenshotFrameSourceDeps = {
  streamFrameSource: StreamFrameSource;
  pendingFrame: Pick<PendingFrameService, "consume">;
  fallbackFrameSource?: ReturnType<typeof createFrameSource>;
  setHighlightSuppressed?: SetHighlightSuppressed;
  getTab?: GetTab;
};

export const createScreenshotFrameSource = ({
  streamFrameSource,
  pendingFrame,
  fallbackFrameSource = createFrameSource({ captureScreenshot }),
  setHighlightSuppressed: suppressHighlights = setHighlightSuppressed,
  getTab: resolveTab = getTab,
}: ScreenshotFrameSourceDeps): FrameSource => {
  const captureNavigation = async (tabId: number, url: string) => {
    if (!streamFrameSource.isStreamTab(tabId)) {
      return fallbackFrameSource.captureNavigation(tabId, url);
    }

    await suppressHighlights(tabId, true);
    try {
      const streamFrame = await streamFrameSource
        .captureInteraction(tabId, new Date().toISOString())
        .catch(() => null);
      if (streamFrame) {
        const tab = await resolveTab(tabId).catch(() => undefined);
        if (tab && isSamePageUrl(tab.url ?? "", url)) {
          return streamFrame;
        }
      }

      return await fallbackFrameSource.captureNavigation(tabId, url);
    } finally {
      await suppressHighlights(tabId, false);
    }
  };

  return {
    isStreamActive: streamFrameSource.isStreamActive,
    isStreamTab: streamFrameSource.isStreamTab,
    captureInteraction: async (tabId, _clickedAt, captureId) => {
      await suppressHighlights(tabId, true);
      try {
        if (streamFrameSource.isStreamTab(tabId)) {
          const streamFrame = await streamFrameSource.captureInteraction(tabId, _clickedAt);
          if (streamFrame) {
            return streamFrame;
          }
        }

        if (captureId !== undefined) {
          const pending = await pendingFrame.consume(captureId, { tabId });
          if (pending) {
            return {
              dataUrl: pending.dataUrl,
              capturedAt: pending.capturedAt,
              url: pending.url,
            };
          }
        }

        return null;
      } finally {
        await suppressHighlights(tabId, false);
      }
    },
    captureNavigation,
  };
};

export type { CaptureScreenshot } from "./screenshot.service";
