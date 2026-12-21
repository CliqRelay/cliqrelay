import type {
  CaptureVisibleTab,
  GetTab,
  PendingFrame,
  PendingFrameCaptureFailureReason,
  PendingFrameCaptureInput,
  PendingFrameConsumeOptions,
  PendingFrameService,
  PendingFrameStore,
  SetHighlightSuppressed,
} from "@/models";
import { isSamePageUrl, pendingFrameSchema } from "@/models";
import {
  PENDING_FRAME_MAX_ENTRIES,
  PENDING_FRAME_TTL_MS,
  STORAGE_KEY_PENDING_FRAME,
} from "@/utils/constants";

const frameKey = (captureId: string): string => `${STORAGE_KEY_PENDING_FRAME}.${captureId}`;

const isFrameKey = (key: string): boolean => key.startsWith(`${STORAGE_KEY_PENDING_FRAME}.`);

export const classifyPendingFrameError = (error: unknown): PendingFrameCaptureFailureReason => {
  const message = error instanceof Error ? error.message : String(error);

  if (/quota|MAX_CAPTURE_VISIBLE_TAB_CALLS|too many/i.test(message)) {
    return "quota";
  }
  if (/cannot access|restricted|not allowed|chrome:\/\//i.test(message)) {
    return "restricted-page";
  }
  if (/active tab|not active|tab is not active|not visible/i.test(message)) {
    return "tab-inactive";
  }
  return "unknown";
};

type PendingFrameServiceDeps = {
  captureVisibleTab: CaptureVisibleTab;
  getTab: GetTab;
  storage: PendingFrameStore;
  setHighlightSuppressed?: SetHighlightSuppressed;
  now?: () => number;
  ttlMs?: number;
  maxEntries?: number;
  log?: (message: string, details?: Record<string, unknown>) => void;
};

export const createPendingFrameService = ({
  captureVisibleTab,
  getTab,
  storage,
  setHighlightSuppressed,
  now = Date.now,
  ttlMs = PENDING_FRAME_TTL_MS,
  maxEntries = PENDING_FRAME_MAX_ENTRIES,
  log = (message, details) => console.warn(message, details),
}: PendingFrameServiceDeps): PendingFrameService => {
  const inFlight = new Map<string, Promise<PendingFrame | null>>();
  const discarded = new Set<string>();
  let epoch = 0;

  const logFailure = (error: unknown) => {
    log("[background] Pending frame capture failed:", {
      reason: classifyPendingFrameError(error),
      error: error instanceof Error ? error.message : String(error),
    });
  };

  const removeStored = async (captureId: string): Promise<void> => {
    try {
      await storage.remove(frameKey(captureId));
    } catch (error) {
      log("[background] Failed to remove a pending frame:", { error });
    }
  };

  const readFrame = async (captureId: string): Promise<PendingFrame | null> => {
    try {
      const items = await storage.get([frameKey(captureId)]);
      const parsed = pendingFrameSchema.safeParse(items[frameKey(captureId)]);
      if (!parsed.success) {
        if (items[frameKey(captureId)] !== undefined) {
          await removeStored(captureId);
        }
        return null;
      }
      return parsed.data;
    } catch (error) {
      log("[background] Failed to read a pending frame:", { error });
      return null;
    }
  };

  const capture = (input: PendingFrameCaptureInput): Promise<PendingFrame | null> => {
    const capturedAt = now();
    const captureEpoch = epoch;
    let dataUrl: Promise<string>;

    try {
      dataUrl = setHighlightSuppressed
        ? (async () => {
            await setHighlightSuppressed(input.tabId, true);
            try {
              const tabBeforeCapture = await getTab(input.tabId);
              if (!tabBeforeCapture.active || tabBeforeCapture.windowId !== input.windowId) {
                throw new Error("Active tab changed before pending frame capture");
              }
              return await captureVisibleTab(input.windowId, { format: "jpeg" });
            } finally {
              await setHighlightSuppressed(input.tabId, false);
            }
          })()
        : captureVisibleTab(input.windowId, { format: "jpeg" });
    } catch (error) {
      logFailure(error);
      return Promise.resolve(null);
    }

    const framePromise = (async () => {
      try {
        const capturedDataUrl = await dataUrl;
        const tab = await getTab(input.tabId);
        if (!tab.active || tab.windowId !== input.windowId) {
          log("[background] Pending frame capture skipped:", {
            reason: "tab-inactive",
            tabId: input.tabId,
          });
          return null;
        }

        const frame: PendingFrame = {
          dataUrl: capturedDataUrl,
          tabId: input.tabId,
          url: input.url ?? tab.url ?? "",
          capturedAt,
        };

        if (captureEpoch === epoch && !discarded.has(input.captureId)) {
          try {
            await storage.set({ [frameKey(input.captureId)]: frame });
          } catch (error) {
            log("[background] Failed to store a pending frame:", { error });
          }
        }

        return frame;
      } catch (error) {
        logFailure(error);
        return null;
      } finally {
        inFlight.delete(input.captureId);
        discarded.delete(input.captureId);
      }
    })();

    inFlight.set(input.captureId, framePromise);
    return framePromise;
  };

  const consume = async (
    captureId: string,
    { tabId, expectedUrl }: PendingFrameConsumeOptions,
  ): Promise<PendingFrame | null> => {
    const pending = inFlight.get(captureId);
    const frame = pending ? await pending : await readFrame(captureId);
    if (!frame) {
      return null;
    }

    const matchesTab = frame.tabId === tabId;
    const matchesUrl = expectedUrl === undefined || isSamePageUrl(frame.url, expectedUrl);

    await removeStored(captureId);

    if (!matchesTab || !matchesUrl) {
      return null;
    }

    return frame;
  };

  const discard = async (captureId: string): Promise<void> => {
    if (inFlight.has(captureId)) {
      discarded.add(captureId);
    }
    inFlight.delete(captureId);
    await removeStored(captureId);
  };

  const clearAll = async (): Promise<void> => {
    epoch += 1;
    inFlight.clear();
    discarded.clear();

    try {
      const items = await storage.get(null);
      const keys = Object.keys(items).filter(isFrameKey);
      if (keys.length > 0) {
        await storage.remove(keys);
      }
    } catch (error) {
      log("[background] Failed to clear pending frames:", { error });
    }
  };

  const prune = async (): Promise<void> => {
    try {
      const items = await storage.get(null);
      const staleKeys: string[] = [];
      const frames: Array<{ key: string; frame: PendingFrame }> = [];

      for (const [key, value] of Object.entries(items)) {
        if (!isFrameKey(key)) {
          continue;
        }

        const parsed = pendingFrameSchema.safeParse(value);
        if (!parsed.success) {
          staleKeys.push(key);
          continue;
        }
        frames.push({ key, frame: parsed.data });
      }

      const nowMs = now();
      frames
        .sort((left, right) => right.frame.capturedAt - left.frame.capturedAt)
        .forEach((entry, index) => {
          const isExpired = nowMs - entry.frame.capturedAt > ttlMs;
          const isOverLimit = index >= maxEntries;
          if (isExpired || isOverLimit) {
            staleKeys.push(entry.key);
          }
        });

      if (staleKeys.length > 0) {
        await storage.remove(staleKeys);
      }
    } catch (error) {
      log("[background] Failed to prune pending frames:", { error });
    }
  };

  return { capture, consume, discard, clearAll, prune };
};
