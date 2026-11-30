import type { Browser } from "wxt/browser";

import type { RecordingLifecycleStore, RecordingStateMachine } from "@/models";
import type { OutboxWriter } from "@/services/outbox/outbox-writer.service";
import { createDroppedCaptureReporter } from "@/utils/diagnostics";
import { isCaptureBridgeMessage } from "@/utils/message";

type CaptureHandlerDeps = {
  writer: OutboxWriter;
  recording: RecordingStateMachine;
  lifecycleStore: Pick<RecordingLifecycleStore, "get">;
  onStateChanged?: () => void | Promise<void>;
};

export const createCaptureHandler = ({
  writer,
  recording,
  lifecycleStore,
  onStateChanged,
}: CaptureHandlerDeps) => {
  const reportDroppedCapture = createDroppedCaptureReporter();

  const handleCapture = async (
    message: unknown,
    sender: Browser.runtime.MessageSender,
  ): Promise<boolean> => {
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
    if (lifecycle.tabId !== undefined && lifecycle.tabId !== tabId) {
      return true;
    }

    const tabUrl = sender.tab?.url ?? message.payload.url;
    const isTyping = message.payload.action === "input" && message.payload.typedText != null;
    const write = isTyping
      ? writer.writeTyping(message, tabId, tabUrl)
      : writer.writeCapture(message, tabId, tabUrl);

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
