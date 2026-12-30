import type { Browser } from "wxt/browser";

import type { PrefetchedFrame } from "./capture-prefetch";
import type { PendingFrameService, RecordingStateMachine } from "@/models";
import type { OutboxWriter } from "@/services/outbox/outbox-writer.service";
import { createDroppedCaptureReporter } from "@/utils/diagnostics";
import { isCaptureBridgeMessage, isPrimeScreenshotMessage } from "@/utils/message";

type CaptureHandlerDeps = {
  writer: OutboxWriter;
  recording: RecordingStateMachine;
  pendingFrame: Pick<PendingFrameService, "discard">;
  isTabActive: (tabId: number) => Promise<boolean>;
  isStreamTab: (tabId: number) => boolean;
  onStateChanged?: () => void | Promise<void>;
};

export const createCaptureHandler = ({
  writer,
  recording,
  pendingFrame,
  isTabActive,
  isStreamTab,
  onStateChanged,
}: CaptureHandlerDeps) => {
  const reportDroppedCapture = createDroppedCaptureReporter();

  const shouldKeepPrime = async (tabId: number | undefined): Promise<boolean> => {
    if (tabId == null) {
      return false;
    }

    if (recording.getSnapshot().status !== "recording") {
      return false;
    }

    return isTabActive(tabId);
  };

  const handlePrime = async (
    message: unknown,
    sender: Browser.runtime.MessageSender,
    prefetched: PrefetchedFrame | null,
  ): Promise<boolean> => {
    if (!isPrimeScreenshotMessage(message)) {
      return false;
    }

    const tabId = sender.tab?.id;
    if (tabId != null && isStreamTab(tabId)) {
      return true;
    }

    if (!(await shouldKeepPrime(tabId))) {
      await pendingFrame.discard(message.captureId);
      return true;
    }

    if (prefetched?.captureId === message.captureId) {
      await prefetched.frame;
    }

    return true;
  };

  const handleCapture = async (
    message: unknown,
    sender: Browser.runtime.MessageSender,
    prefetched: PrefetchedFrame | null = null,
  ): Promise<boolean> => {
    if (await handlePrime(message, sender, prefetched)) {
      return true;
    }

    if (!isCaptureBridgeMessage(message)) {
      return false;
    }

    const tabId = sender.tab?.id;
    if (tabId == null) {
      return true;
    }

    const { status } = recording.getSnapshot();
    if (status !== "recording") {
      reportDroppedCapture(`status=${status} action=${message.payload.action}`);
      if (prefetched?.captureId) {
        await pendingFrame.discard(prefetched.captureId);
      }
      return true;
    }

    const isTyping = message.payload.action === "input" && message.payload.typedText != null;
    const write = isTyping
      ? writer.writeTyping(message, tabId)
      : writer.writeCapture(message, {
          tabId,
          ...(prefetched ? { frame: prefetched.frame } : {}),
        });

    try {
      await write;
    } catch (error) {
      console.warn("[background] Local capture write failed:", error);
    } finally {
      void Promise.resolve(onStateChanged?.()).catch((error: unknown) => {
        console.warn("[background] Capture state change handler failed:", error);
      });
    }

    return true;
  };

  return { handleCapture };
};

export type CaptureHandler = ReturnType<typeof createCaptureHandler>;
