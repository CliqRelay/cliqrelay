import { browser } from "wxt/browser";

import { captureScreenshotFactory, createFrameSource } from "./screenshot.service";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { CaptureVisibleTab, GetTab, SetHighlightSuppressed } from "@/models";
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

export const frameSource = createFrameSource({ captureScreenshot });

export type { CaptureScreenshot } from "./screenshot.service";
