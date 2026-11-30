import type { ProcessedScreenshot } from "@/models";
import {
  SCREENSHOT_ENRICHMENT_QUEUE_SIZE,
  SCREENSHOT_ENRICHMENT_TIMEOUT_MS,
} from "@/utils/constants";

export type ScreenshotEnrichmentTask = {
  stepIds: readonly string[];
  dataUrl: string;
};

type ScreenshotEnrichmentDeps = {
  processScreenshot: (dataUrl: string) => Promise<ProcessedScreenshot>;
  attachBlobs: (stepIds: readonly string[], blobs: ProcessedScreenshot) => Promise<void>;
  markUnavailable: (stepIds: readonly string[]) => Promise<void>;
  maxSize?: number;
  timeoutMs?: number;
  log?: (message: string, details?: Record<string, unknown>) => void;
};

type QueuedTask = {
  task: ScreenshotEnrichmentTask;
  resolve: () => void;
};

/**
 * Enriches screenshot-pending rows one at a time. The timeout starts when a
 * task begins processing, so queue wait never eats a task's budget. A full
 * queue marks the new rows unavailable instead of rejecting.
 */
export const createScreenshotEnrichmentQueue = ({
  processScreenshot,
  attachBlobs,
  markUnavailable,
  maxSize = SCREENSHOT_ENRICHMENT_QUEUE_SIZE,
  timeoutMs = SCREENSHOT_ENRICHMENT_TIMEOUT_MS,
  log = console.warn,
}: ScreenshotEnrichmentDeps) => {
  const pending: QueuedTask[] = [];
  let isRunning = false;

  const markMissing = async (stepIds: readonly string[]): Promise<void> => {
    try {
      await markUnavailable(stepIds);
    } catch (error) {
      log("[background] Failed to mark a screenshot unavailable:", { error });
    }
  };

  const runTask = async ({ task }: QueuedTask): Promise<void> => {
    let timeoutId: ReturnType<typeof setTimeout> | undefined;
    let failed = false;
    let timedOut = false;

    const work = (async () => {
      const blobs = await processScreenshot(task.dataUrl);
      await attachBlobs(task.stepIds, blobs);
    })().then(
      () => undefined,
      () => {
        failed = true;
      },
    );

    const timeout = new Promise<void>((resolve) => {
      timeoutId = setTimeout(() => {
        timedOut = true;
        resolve();
      }, timeoutMs);
    });

    await Promise.race([work, timeout]);

    if (timeoutId !== undefined) {
      clearTimeout(timeoutId);
    }

    if (failed || timedOut) {
      log("[background] Screenshot enrichment failed:", { timedOut });
      await markMissing(task.stepIds);
    }
  };

  const drain = async (): Promise<void> => {
    if (isRunning) {
      return;
    }

    isRunning = true;

    try {
      while (pending.length > 0) {
        const entry = pending.shift();
        if (!entry) {
          break;
        }

        try {
          await runTask(entry);
        } finally {
          entry.resolve();
        }
      }
    } finally {
      isRunning = false;
    }
  };

  const enqueue = (task: ScreenshotEnrichmentTask): Promise<void> => {
    if (task.stepIds.length === 0) {
      return Promise.resolve();
    }

    if (pending.length >= maxSize) {
      return markMissing(task.stepIds);
    }

    return new Promise<void>((resolve) => {
      pending.push({ task, resolve });
      void drain().catch((error: unknown) => {
        log("[background] Screenshot enrichment queue failed:", { error });
      });
    });
  };

  return {
    enqueue,
    size: () => pending.length,
  };
};

export type ScreenshotEnrichmentQueue = ReturnType<typeof createScreenshotEnrichmentQueue>;
