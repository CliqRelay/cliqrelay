import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { ScreenshotFrame } from "@/models";
import { streamFrameSchema } from "@/models";

type StreamFrameSourceDeps = {
  sendMessage: (message: unknown) => Promise<unknown>;
  isActive: () => boolean;
  getTabId: () => number | undefined;
  log?: (message: string, error: unknown) => void;
};

export type StreamFrameSource = {
  captureInteraction: (tabId: number, clickedAt: string) => Promise<ScreenshotFrame | null>;
  isStreamActive: () => boolean;
  isStreamTab: (tabId: number) => boolean;
};

export const createStreamFrameSource = ({
  sendMessage,
  isActive,
  getTabId,
  log = (message, error) => console.warn(message, error),
}: StreamFrameSourceDeps): StreamFrameSource => {
  const ownsTab = (tabId: number): boolean => {
    const ownerTabId = getTabId();
    return ownerTabId !== undefined && ownerTabId === tabId;
  };

  const captureInteraction = async (tabId: number): Promise<ScreenshotFrame | null> => {
    const ownerTabId = getTabId();
    if (ownerTabId !== undefined && ownerTabId !== tabId) {
      return null;
    }

    try {
      const response = await sendMessage({ type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_GRAB_FRAME });
      if (response === null || response === undefined) {
        return null;
      }

      const parsed = streamFrameSchema.safeParse(response);
      if (!parsed.success) {
        log("[background] Invalid offscreen frame response:", parsed.error);
        return null;
      }

      return {
        dataUrl: parsed.data.dataUrl,
        capturedAt: parsed.data.capturedAt,
      };
    } catch (error) {
      log("[background] Offscreen frame grab failed:", error);
      return null;
    }
  };

  return {
    captureInteraction,
    isStreamActive: isActive,
    isStreamTab: ownsTab,
  };
};
