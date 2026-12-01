import type { Browser } from "wxt/browser";

import type { PrefetchedFrame } from "./capture-prefetch";
import type {
  CaptureBridgeMessage,
  PendingFrame,
  PendingFrameService,
  RecordingLifecycleStore,
  RecordingStateMachine,
} from "@/models";
import type { OutboxWriter } from "@/services/outbox/outbox-writer.service";
import { PENDING_FRAME_WAIT_MS } from "@/utils/constants";
import { createDroppedCaptureReporter } from "@/utils/diagnostics";
import { isCaptureBridgeMessage, isPrimeScreenshotMessage } from "@/utils/message";

type CaptureHandlerDeps = {
  writer: OutboxWriter;
  recording: RecordingStateMachine;
  lifecycleStore: Pick<RecordingLifecycleStore, "get">;
  pendingFrame: Pick<PendingFrameService, "consume" | "discard">;
  isPinnedTabActive: (tabId: number) => Promise<boolean>;
  waitForFrameMs?: number;
  onStateChanged?: () => void | Promise<void>;
};

const withTimeout = async <T>(promise: Promise<T>, fallback: T, timeoutMs: number): Promise<T> => {
  let timeoutId: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<T>((resolve) => {
    timeoutId = setTimeout(() => resolve(fallback), timeoutMs);
  });

  try {
    return await Promise.race([promise, timeout]);
  } finally {
    if (timeoutId !== undefined) {
      clearTimeout(timeoutId);
    }
  }
};

export const createCaptureHandler = ({
  writer,
  recording,
  lifecycleStore,
  pendingFrame,
  isPinnedTabActive,
  waitForFrameMs = PENDING_FRAME_WAIT_MS,
  onStateChanged,
}: CaptureHandlerDeps) => {
  const reportDroppedCapture = createDroppedCaptureReporter();

  const shouldKeepPrime = async (tabId: number | undefined): Promise<boolean> => {
    if (tabId == null) {
      return false;
    }

    const { status } = recording.getSnapshot();
    if (status !== "recording") {
      return false;
    }

    const lifecycle = await lifecycleStore.get();
    if (lifecycle.tabId === undefined || lifecycle.tabId !== tabId) {
      return false;
    }

    return isPinnedTabActive(tabId);
  };

  const handlePrime = async (
    message: unknown,
    sender: Browser.runtime.MessageSender,
    prefetched: PrefetchedFrame | null,
  ): Promise<boolean> => {
    if (!isPrimeScreenshotMessage(message)) {
      return false;
    }

    if (!(await shouldKeepPrime(sender.tab?.id))) {
      await pendingFrame.discard(message.captureId);
      return true;
    }

    if (prefetched?.captureId === message.captureId) {
      await prefetched.frame;
    }

    return true;
  };

  const resolveInteractionFrame = async (
    message: CaptureBridgeMessage,
    tabId: number,
    prefetched: PrefetchedFrame | null,
  ): Promise<PendingFrame | null> => {
    const { captureId, url } = message.payload;

    if (captureId !== undefined) {
      return withTimeout(
        pendingFrame.consume(captureId, { tabId, expectedUrl: url }),
        null,
        waitForFrameMs,
      );
    }

    if (!prefetched) {
      return null;
    }

    const frame = await withTimeout(prefetched.frame, null, waitForFrameMs);
    await pendingFrame.discard(prefetched.captureId);

    if (!frame || frame.url !== url) {
      return null;
    }

    return frame;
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
      if (prefetched) {
        await pendingFrame.discard(prefetched.captureId);
      }
      return true;
    }

    const lifecycle = await lifecycleStore.get();
    if (lifecycle.tabId !== undefined && lifecycle.tabId !== tabId) {
      if (prefetched) {
        await pendingFrame.discard(prefetched.captureId);
      }
      return true;
    }

    const isTyping = message.payload.action === "input" && message.payload.typedText != null;
    const write = isTyping
      ? writer.writeTyping(message)
      : resolveInteractionFrame(message, tabId, prefetched).then((frame) =>
          writer.writeCapture(message, frame),
        );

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
