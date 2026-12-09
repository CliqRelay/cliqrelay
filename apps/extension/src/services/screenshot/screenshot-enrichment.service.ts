import type { MaskConfig, ProcessScreenshotOptions, ProcessedScreenshot } from "@/models";
import { SCREENSHOT_ENRICHMENT_QUEUE_SIZE } from "@/utils/constants";

export type ScreenshotEnrichmentTask = {
  stepIds: readonly string[];
  dataUrl: string;
  mask?: MaskConfig;
};

type ScreenshotEnrichmentDeps = {
  processScreenshot: (
    dataUrl: string,
    options?: ProcessScreenshotOptions,
  ) => Promise<ProcessedScreenshot>;
  attachBlobs: (stepIds: readonly string[], blobs: ProcessedScreenshot) => Promise<void>;
  markUnavailable: (stepIds: readonly string[]) => Promise<void>;
  maxSize?: number;
  log?: (message: string, details?: Record<string, unknown>) => void;
};

type QueuedTask = {
  task: ScreenshotEnrichmentTask;
  resolve: () => void;
};

export const createScreenshotEnrichmentQueue = ({
  processScreenshot,
  attachBlobs,
  markUnavailable,
  maxSize = SCREENSHOT_ENRICHMENT_QUEUE_SIZE,
  log = console.warn,
}: ScreenshotEnrichmentDeps) => {
  const pending: QueuedTask[] = [];
  const slotWaiters: Array<() => void> = [];
  let isRunning = false;

  const markMissing = async (stepIds: readonly string[]): Promise<void> => {
    try {
      await markUnavailable(stepIds);
    } catch (error) {
      log("[background] Failed to mark a screenshot unavailable:", { error });
    }
  };

  const runTask = async ({ task }: QueuedTask): Promise<void> => {
    try {
      const blobs = task.mask
        ? await processScreenshot(task.dataUrl, { mask: task.mask })
        : await processScreenshot(task.dataUrl);
      await attachBlobs(task.stepIds, blobs);
    } catch (error) {
      log("[background] Screenshot enrichment failed:", { error });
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

        slotWaiters.shift()?.();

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

    return new Promise<void>((resolve) => {
      const enqueueWhenReady = () => {
        if (pending.length >= maxSize) {
          slotWaiters.push(enqueueWhenReady);
          return;
        }

        pending.push({ task, resolve });
        void drain().catch((error: unknown) => {
          log("[background] Screenshot enrichment queue failed:", { error });
        });
      };

      enqueueWhenReady();
    });
  };

  return {
    enqueue,
    size: () => pending.length,
  };
};

export type ScreenshotEnrichmentQueue = ReturnType<typeof createScreenshotEnrichmentQueue>;
