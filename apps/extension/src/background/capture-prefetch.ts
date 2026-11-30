import type { Browser } from "wxt/browser";

import type { PendingFrame, PendingFrameService, RecordingStateMachine } from "@/models";
import { isCaptureBridgeMessage, isPrimeScreenshotMessage } from "@/utils/message";

type CapturePrefetchDeps = {
  recording: Pick<RecordingStateMachine, "getSnapshot">;
  pendingFrame: Pick<PendingFrameService, "capture">;
};

export type PrefetchedFrame = {
  captureId: string;
  frame: Promise<PendingFrame | null>;
};

export const createCapturePrefetch =
  ({ recording, pendingFrame }: CapturePrefetchDeps) =>
  (message: unknown, sender: Browser.runtime.MessageSender): PrefetchedFrame | null => {
    const tab = sender.tab;
    if (tab?.id == null || tab.windowId == null) {
      return null;
    }

    if (isPrimeScreenshotMessage(message)) {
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

    if (
      recording.getSnapshot().status !== "recording" ||
      !isCaptureBridgeMessage(message) ||
      message.payload.captureId !== undefined
    ) {
      return null;
    }

    const isTyping = message.payload.action === "input" && message.payload.typedText != null;
    if (isTyping) {
      return null;
    }

    const captureId = crypto.randomUUID();
    return {
      captureId,
      frame: pendingFrame.capture({
        tabId: tab.id,
        windowId: tab.windowId,
        captureId,
        url: message.payload.url,
      }),
    };
  };

export type CapturePrefetch = ReturnType<typeof createCapturePrefetch>;
