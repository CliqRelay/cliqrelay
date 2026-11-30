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

const setHighlightSuppressed: SetHighlightSuppressed = (tabId, suppressed) =>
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
};

export const createScreenshotFrameSource = ({
  streamFrameSource,
  pendingFrame,
  fallbackFrameSource = createFrameSource({ captureScreenshot }),
}: ScreenshotFrameSourceDeps): FrameSource => {
  const captureNavigation = fallbackFrameSource.captureNavigation;

  return {
    isStreamActive: streamFrameSource.isStreamActive,
    captureInteraction: async (tabId, clickedAt, captureId) => {
      if (streamFrameSource.isStreamActive()) {
        const streamFrame = await streamFrameSource.captureInteraction(tabId, clickedAt);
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

      return fallbackFrameSource.captureInteraction(tabId, clickedAt);
    },
    captureNavigation,
  };
};

export type { CaptureScreenshot } from "./screenshot.service";
