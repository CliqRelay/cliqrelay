import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { OffscreenStream } from "@/models";
import { streamCommandResponseSchema } from "@/models";

type OffscreenApi = {
  hasDocument: () => Promise<boolean>;
  createDocument: (parameters: {
    reasons: ["USER_MEDIA"];
    url: string;
    justification: string;
  }) => Promise<void>;
  closeDocument: () => Promise<void>;
};

type OffscreenStreamDeps = {
  offscreen: OffscreenApi | undefined;
  sendMessage: (message: unknown) => Promise<unknown>;
  documentUrl?: string;
  log?: (message: string, error?: unknown) => void;
};

export const createOffscreenStream = ({
  offscreen,
  sendMessage,
  documentUrl = "offscreen.html",
  log = (message, error) => console.warn(message, error),
}: OffscreenStreamDeps): OffscreenStream => {
  let active = false;
  let documentCreation: Promise<void> | null = null;

  const ensureDocument = async (): Promise<void> => {
    if (!offscreen) {
      throw new Error("The offscreen API is unavailable");
    }

    if (await offscreen.hasDocument()) {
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

  const stop = async (): Promise<void> => {
    active = false;

    if (!offscreen) {
      return;
    }

    try {
      if (await offscreen.hasDocument()) {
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

  const rehydrate = async (): Promise<void> => {
    if (!offscreen) {
      active = false;
      return;
    }

    try {
      active = await offscreen.hasDocument();
    } catch (error) {
      active = false;
      log("[background] Failed to inspect the offscreen document:", error);
    }
  };

  const start = async (streamId: string): Promise<boolean> => {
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
      return true;
    } catch (error) {
      log("[background] Failed to start the offscreen tab stream:", error);
      active = false;
      await stop();
      return false;
    }
  };

  return {
    start,
    stop,
    rehydrate,
    isActive: () => active,
  };
};
