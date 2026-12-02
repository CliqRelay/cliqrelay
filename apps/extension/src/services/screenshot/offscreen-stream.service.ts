import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { OffscreenStream } from "@/models";
import { streamCommandResponseSchema } from "@/models";

type OffscreenApi = {
  createDocument: (parameters: {
    reasons: ["USER_MEDIA"];
    url: string;
    justification: string;
  }) => Promise<void>;
  closeDocument: () => Promise<void>;
};

type OffscreenStreamDeps = {
  offscreen: OffscreenApi | undefined;
  hasDocument: () => Promise<boolean>;
  sendMessage: (message: unknown) => Promise<unknown>;
  documentUrl?: string;
  log?: (message: string, error?: unknown) => void;
};

export const createOffscreenStream = ({
  offscreen,
  hasDocument,
  sendMessage,
  documentUrl = "offscreen.html",
  log = (message, error) => console.warn(message, error),
}: OffscreenStreamDeps): OffscreenStream => {
  let active = false;
  let streamTabId: number | undefined;
  let documentCreation: Promise<void> | null = null;
  let queue: Promise<unknown> = Promise.resolve();

  const enqueue = <T>(operation: () => Promise<T>): Promise<T> => {
    const result = queue.then(operation, operation);
    queue = result.then(
      () => undefined,
      () => undefined,
    );
    return result;
  };

  const ensureDocument = async (): Promise<void> => {
    if (!offscreen) {
      throw new Error("The offscreen API is unavailable");
    }

    if (await hasDocument()) {
      return;
    }

    documentCreation ??= offscreen.createDocument({
      reasons: ["USER_MEDIA"],
      url: documentUrl,
      justification: "Keep the recorded tab stream available for interaction screenshots.",
    });

    try {
      await documentCreation;
    } finally {
      documentCreation = null;
    }
  };

  const stopNow = async (): Promise<void> => {
    active = false;
    streamTabId = undefined;

    if (!offscreen) {
      return;
    }

    try {
      if (await hasDocument()) {
        try {
          await sendMessage({ type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_STOP_STREAM });
        } catch (error) {
          log("[background] Failed to stop the offscreen tab stream:", error);
        }

        await offscreen.closeDocument();
      }
    } catch (error) {
      log("[background] Failed to close the offscreen document:", error);
    }
  };

  const rehydrateNow = async (): Promise<void> => {
    streamTabId = undefined;

    if (!offscreen) {
      active = false;
      return;
    }

    try {
      active = await hasDocument();
    } catch (error) {
      active = false;
      log("[background] Failed to inspect the offscreen document:", error);
    }
  };

  const startNow = async (streamId: string, tabId: number): Promise<boolean> => {
    if (!offscreen) {
      return false;
    }

    if (active) {
      return true;
    }

    try {
      await ensureDocument();
      const response = streamCommandResponseSchema.safeParse(
        await sendMessage({ type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_START_STREAM, streamId }),
      );

      if (!response.success || !response.data.ok) {
        throw new Error("The offscreen stream host rejected the stream");
      }

      active = true;
      streamTabId = tabId;
      return true;
    } catch (error) {
      log("[background] Failed to start the offscreen tab stream:", error);
      active = false;
      await stopNow();
      return false;
    }
  };

  return {
    start: (streamId, tabId) => enqueue(() => startNow(streamId, tabId)),
    stop: () => enqueue(stopNow),
    rehydrate: () => enqueue(rehydrateNow),
    isActive: () => active,
    getTabId: () => streamTabId,
  };
};
