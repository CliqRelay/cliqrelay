import type {
  AppendStepInput,
  CaptureBridgeMessage,
  LocalSession,
  LocalStep,
  ProcessedScreenshot,
  RecordingLifecycleStore,
  ScreenshotFrameBuffer,
} from "@/models";
import type { OutboxRepository } from "@/services/outbox/outbox.repository";
import { createScreenshotEnrichmentQueue } from "@/services/screenshot/screenshot-enrichment.service";
import { buildActionText, getStepActionText } from "@/utils/action-text";
import { processScreenshot as defaultProcessScreenshot } from "@/utils/image";

type NavigationWriteInput = {
  url: string;
  capturedAt: string;
};

type OutboxWriterDeps = {
  repository: OutboxRepository;
  lifecycleStore: RecordingLifecycleStore;
  screenshotBuffer: Pick<ScreenshotFrameBuffer, "take" | "captureNavigation">;
  processScreenshot?: (dataUrl: string) => Promise<ProcessedScreenshot>;
  enrichmentTimeoutMs?: number;
};

/**
 * The only writer for locally captured steps. It never talks to the API: a
 * capture becomes a Dexie row first and the drainer owns the network.
 *
 * Removing the screenshot from the row write keeps rapid clicks fast. The
 * screenshot is attached afterwards on a bounded enrichment queue, so a slow
 * capture can never lose a step.
 */
export const createOutboxWriter = ({
  repository,
  lifecycleStore,
  screenshotBuffer,
  processScreenshot = defaultProcessScreenshot,
  enrichmentTimeoutMs,
}: OutboxWriterDeps) => {
  let rowQueue: Promise<unknown> = Promise.resolve();

  const enqueueRow = <T>(operation: () => Promise<T>): Promise<T> => {
    const result = rowQueue.then(operation, operation);
    rowQueue = result.then(
      () => undefined,
      () => undefined,
    );
    return result;
  };

  const enrichmentQueue = createScreenshotEnrichmentQueue({
    processScreenshot,
    attachBlobs: async (stepIds, blobs) => {
      await repository.attachStepBlobs(stepIds, {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
    },
    markUnavailable: async (stepIds) => {
      await repository.markScreenshotUnavailable(stepIds);
    },
    ...(enrichmentTimeoutMs !== undefined ? { timeoutMs: enrichmentTimeoutMs } : {}),
  });

  const getRecordingSession = async (): Promise<LocalSession | null> => {
    const lifecycle = await lifecycleStore.get();
    if (lifecycle.status !== "recording" || !lifecycle.sessionId) {
      return null;
    }
    return (await repository.getSession(lifecycle.sessionId)) ?? null;
  };

  const navigationStepInput = (
    session: LocalSession,
    url: string,
    capturedAt: string,
  ): AppendStepInput => ({
    sessionId: session.id,
    guideId: session.guideId,
    kind: "navigation",
    action: "navigation",
    actionText: getStepActionText(undefined, "navigation", url),
    url,
    capturedAt,
    screenshotState: "pending",
  });

  const ensureInitialNavigation = async (
    session: LocalSession,
    url: string,
    capturedAt: string,
  ): Promise<LocalStep | undefined> => {
    if (await repository.getLastStep(session.id)) {
      return undefined;
    }

    return repository.appendStep(navigationStepInput(session, url, capturedAt));
  };

  const enrich = (stepIds: readonly string[], dataUrl: string): Promise<void> =>
    enrichmentQueue.enqueue({ stepIds, dataUrl });

  const writeCapture = async (
    message: CaptureBridgeMessage,
    tabId: number,
    tabUrl?: string,
  ): Promise<LocalStep | null> => {
    const payload = message.payload;

    const rows = await enqueueRow(async () => {
      const session = await getRecordingSession();
      if (!session) {
        return null;
      }

      const initial = await ensureInitialNavigation(session, payload.url, payload.capturedAt);

      try {
        const step = await repository.appendStep({
          sessionId: session.id,
          guideId: session.guideId,
          kind: "interaction",
          action: payload.action,
          actionText: buildActionText(
            payload.action,
            payload.targetElement,
            payload.typedText,
            payload.keyCombo,
          ),
          url: payload.url,
          capturedAt: payload.capturedAt,
          targetElement: payload.targetElement as Record<string, unknown> | undefined,
          typingSessionId: payload.typingSessionId,
          screenshotState: "pending",
        });

        return {
          step,
          stepIds: [initial?.id, step.id].filter((id): id is string => id !== undefined),
        };
      } catch (error) {
        if (initial) {
          await repository.markScreenshotUnavailable([initial.id]);
        }
        throw error;
      }
    });

    if (!rows) {
      return null;
    }

    const isChangeCapture = payload.action === "input" && payload.typedText == null;
    const frame = isChangeCapture
      ? await screenshotBuffer.captureNavigation(tabId, tabUrl ?? payload.url)
      : await screenshotBuffer.take(tabId, payload.capturedAt, tabUrl);

    if (!frame) {
      await repository.markScreenshotUnavailable(rows.stepIds);
      return rows.step;
    }

    await enrich(rows.stepIds, frame.dataUrl);
    return rows.step;
  };

  const writeTyping = async (
    message: CaptureBridgeMessage,
    tabId: number,
    tabUrl?: string,
  ): Promise<LocalStep | null> => {
    const payload = message.payload;

    const result = await enqueueRow(async () => {
      const session = await getRecordingSession();
      if (!session) {
        return null;
      }

      const typingSessionId = payload.typingSessionId;
      if (!typingSessionId) {
        console.warn("[background] Dropped typing capture without a typing session id");
        return null;
      }

      if (payload.typedText === "") {
        await repository.deleteTypingStep(session.id, typingSessionId);
        return null;
      }

      const initial = await ensureInitialNavigation(session, payload.url, payload.capturedAt);

      try {
        const step = await repository.upsertTypingStep({
          sessionId: session.id,
          guideId: session.guideId,
          kind: "interaction",
          action: "input",
          actionText: buildActionText("input", undefined, payload.typedText),
          url: payload.url,
          capturedAt: payload.capturedAt,
          typingSessionId,
          screenshotState: "none",
        });

        return { step, initialStepId: initial?.id };
      } catch (error) {
        if (initial) {
          await repository.markScreenshotUnavailable([initial.id]);
        }
        throw error;
      }
    });

    if (!result) {
      return null;
    }

    if (result.initialStepId) {
      const frame = await screenshotBuffer.take(tabId, payload.capturedAt, tabUrl);
      if (frame) {
        await enrich([result.initialStepId], frame.dataUrl);
      } else {
        await repository.markScreenshotUnavailable([result.initialStepId]);
      }
    }

    return result.step;
  };

  const writeNavigation = ({ url, capturedAt }: NavigationWriteInput): Promise<LocalStep | null> =>
    enqueueRow(async () => {
      const session = await getRecordingSession();
      if (!session) {
        return null;
      }

      const lastStep = await repository.getLastStep(session.id);
      if (lastStep?.url === url) {
        return null;
      }

      return repository.appendStep(navigationStepInput(session, url, capturedAt));
    });

  const updateNavigationUrl = (stepId: string, url: string): Promise<void> =>
    repository.updateNavigationStepUrl(
      stepId,
      url,
      getStepActionText(undefined, "navigation", url),
    );

  const enrichNavigationScreenshot = async (
    stepId: string,
    tabId: number,
    url: string,
  ): Promise<void> => {
    const frame = await screenshotBuffer.captureNavigation(tabId, url);
    if (!frame) {
      await repository.markScreenshotUnavailable([stepId]);
      return;
    }

    await enrich([stepId], frame.dataUrl);
  };

  const abandonNavigationScreenshot = (stepId: string): Promise<number> =>
    repository.markScreenshotUnavailable([stepId]);

  return {
    writeCapture,
    writeTyping,
    writeNavigation,
    updateNavigationUrl,
    enrichNavigationScreenshot,
    abandonNavigationScreenshot,
  };
};

export type OutboxWriter = ReturnType<typeof createOutboxWriter>;
