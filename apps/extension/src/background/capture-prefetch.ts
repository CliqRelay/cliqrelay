import type { Browser } from "wxt/browser";

import type {
  FrameSource,
  PendingFrameService,
  RecordingStateMachine,
  ScreenshotFrame,
} from "@/models";
import { isCaptureBridgeMessage, isPrimeScreenshotMessage } from "@/utils/message";

type CapturePrefetchDeps = {
  recording: Pick<RecordingStateMachine, "getSnapshot">;
  pendingFrame: Pick<PendingFrameService, "capture">;
  frameSource: Pick<FrameSource, "captureInteraction" | "isStreamActive">;
  getPinnedTabId?: () => number | undefined;
};

export type PrefetchedFrame = {
  captureId?: string;
  frame: Promise<ScreenshotFrame | null>;
};

export const createCapturePrefetch =
  ({
    recording,
    pendingFrame,
    frameSource,
    getPinnedTabId = () => undefined,
  }: CapturePrefetchDeps) =>
  (message: unknown, sender: Browser.runtime.MessageSender): PrefetchedFrame | null => {
    const tab = sender.tab;
    if (tab?.id == null || tab.windowId == null) {
      return null;
    }

    const pinnedTabId = getPinnedTabId();
    if (pinnedTabId !== undefined && pinnedTabId !== tab.id) {
      return null;
    }

    if (isPrimeScreenshotMessage(message)) {
      if (frameSource.isStreamActive()) {
        return null;
      }

      return {
        captureId: message.captureId,
        frame: pendingFrame.capture({
          tabId: tab.id,
          windowId: tab.windowId,
          captureId: message.captureId,
          url: message.url,
        }),
      };
    }

    if (!isCaptureBridgeMessage(message)) {
      return null;
    }

    const isTyping = message.payload.action === "input" && message.payload.typedText != null;
    if (isTyping) {
      return null;
    }

    if (message.payload.captureId === undefined && recording.getSnapshot().status !== "recording") {
      return null;
    }

    return {
      frame: frameSource.captureInteraction(
        tab.id,
        message.payload.capturedAt,
        message.payload.captureId,
      ),
    };
  };

export type CapturePrefetch = ReturnType<typeof createCapturePrefetch>;
