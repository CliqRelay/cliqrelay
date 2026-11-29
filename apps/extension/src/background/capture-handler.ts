import { Debouncer } from "@tanstack/pacer";

import type { Browser } from "wxt/browser";

import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type {
  RecordingLifecycleStore,
  RecordingStateMachine,
  ScreenshotFrameBuffer,
} from "@/models";
import type { OutboxWriter } from "@/services/outbox/outbox-writer.service";
import { CAPTURE_STATE_CHANGED_DEBOUNCE_MS } from "@/utils/constants";
import { createDroppedCaptureReporter } from "@/utils/diagnostics";
import { isCaptureBridgeMessage, isMessageOfType } from "@/utils/message";

type CaptureHandlerDeps = {
  writer: OutboxWriter;
  recording: RecordingStateMachine;
  lifecycleStore: Pick<RecordingLifecycleStore, "get">;
  screenshotBuffer: Pick<ScreenshotFrameBuffer, "prime">;
  isPinnedTabActive?: (tabId: number) => Promise<boolean>;
  onStateChanged?: () => void | Promise<void>;
};

export const createCaptureHandler = ({
  writer,
  recording,
  lifecycleStore,
  screenshotBuffer,
  isPinnedTabActive = async () => true,
  onStateChanged,
}: CaptureHandlerDeps) => {
  const reportDroppedCapture = createDroppedCaptureReporter();

  const notifyStateChanged = new Debouncer(
    () => {
      void Promise.resolve(onStateChanged?.()).catch((error) => {
        console.warn("[background] Capture state change handler failed:", error);
      });
    },
    { wait: CAPTURE_STATE_CHANGED_DEBOUNCE_MS, trailing: true },
  );

  const handlePrime = async (
    message: unknown,
    sender: Browser.runtime.MessageSender,
  ): Promise<boolean> => {
    if (!isMessageOfType(message, RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT)) {
      return false;
    }

    const tabId = sender.tab?.id;
    if (tabId == null) {
      return true;
    }

    const { status } = recording.getSnapshot();
    if (status !== "recording") {
      return true;
    }

    const lifecycle = await lifecycleStore.get();
    if (lifecycle.tabId === undefined || lifecycle.tabId !== tabId) {
      return true;
    }

    if (!(await isPinnedTabActive(tabId))) {
      return true;
    }

    void screenshotBuffer.prime(tabId);
    return true;
  };

  const handleCapture = async (
    message: unknown,
    sender: Browser.runtime.MessageSender,
  ): Promise<boolean> => {
    if (await handlePrime(message, sender)) {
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
      return true;
    }

    const lifecycle = await lifecycleStore.get();
    if (lifecycle.tabId === undefined || lifecycle.tabId !== tabId) {
      return true;
    }

    const tabUrl = sender.tab?.url;
    const isTyping = message.payload.action === "input" && message.payload.typedText != null;
    const write = isTyping
      ? writer.writeTyping(message, tabId, tabUrl)
      : writer.writeCapture(message, tabId, tabUrl);

    void write
      .catch((error) => {
        console.warn("[background] Local capture write failed:", error);
      })
      .finally(() => {
        notifyStateChanged.maybeExecute();
      });

    return true;
  };

  return { handleCapture };
};

export type CaptureHandler = ReturnType<typeof createCaptureHandler>;
