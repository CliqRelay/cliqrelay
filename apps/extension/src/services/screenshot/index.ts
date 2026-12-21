import { browser } from "wxt/browser";

import { captureScreenshotFactory, createFrameSource } from "./screenshot.service";
import type { StreamFrameSource } from "./stream-frame-source";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type {
  CaptureVisibleTab,
  FrameSource,
  GetTab,
  PendingFrameService,
  SetHighlightSuppressed,
} from "@/models";
import { HIGHLIGHT_SUPPRESS_TIMEOUT_MS } from "@/utils/constants";

export const setHighlightSuppressed: SetHighlightSuppressed = (tabId, suppressed) =>
  Promise.race([
    browser.tabs.sendMessage(tabId, {
      type: suppressed
        ? RUNTIME_MESSAGE_TYPES.HIGHLIGHT_SUPPRESS
        : RUNTIME_MESSAGE_TYPES.HIGHLIGHT_RESTORE,
    }),
    new Promise((resolve) => setTimeout(resolve, HIGHLIGHT_SUPPRESS_TIMEOUT_MS)),
  ]).then(
    () => undefined,
    () => undefined,
  );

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
};

export const createScreenshotFrameSource = ({
  streamFrameSource,
  pendingFrame,
  fallbackFrameSource = createFrameSource({ captureScreenshot }),
  setHighlightSuppressed: suppressHighlights = setHighlightSuppressed,
}: ScreenshotFrameSourceDeps): FrameSource => {
  const captureNavigation = fallbackFrameSource.captureNavigation;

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
