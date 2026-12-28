import { ApiError } from "@repo/api-client";
import {
  buildFaviconLogoFromUrl,
  getGuideLogo,
  normalizeGuideDomain,
  type GuideLogo,
} from "@repo/data-commons";

import { OutboxPermanentError } from "./outbox-api.service";
import type { OutboxStepStateRepository } from "./outbox-step-state.repository";
import type { OutboxRepository } from "./outbox.repository";
import { env } from "@/constants/env";
import type {
  LocalBlob,
  LocalSession,
  LocalStep,
  OutboxApi,
  OutboxFailureKind,
  OutboxLifecycle,
  PushStepInput,
  RecordingLifecycleStore,
} from "@/models";
import { RECORDING_PENDING_START_TTL_MS } from "@/utils/constants";
import { blobToDataUrl } from "@/utils/image";

const AUTH_STATUSES = [401, 403];
const GUIDE_GONE_STATUSES = [404, 409];

export const classifyOutboxError = (error: unknown): OutboxFailureKind | null => {
  if (error instanceof OutboxPermanentError) {
    return error.kind;
  }

  if (!(error instanceof ApiError)) {
    return null;
  }

  if (AUTH_STATUSES.includes(error.status)) {
    return "auth";
  }

  if (GUIDE_GONE_STATUSES.includes(error.status)) {
    return "guide-gone";
  }

  return null;
};

const guideTitleForSession = (session: LocalSession): string => {
  const startedAt = Date.parse(session.startedAt);
  return Number.isNaN(startedAt) ? `guide-${session.clientGuideId}` : `guide-${startedAt}`;
};

const measureBlob = async (blob: Blob): Promise<{ width: number; height: number } | undefined> => {
  try {
    const bitmap = await createImageBitmap(blob);
    try {
      return { width: bitmap.width, height: bitmap.height };
    } finally {
      bitmap.close();
    }
  } catch {
    return undefined;
  }
};

type OutboxPusherDeps = {
  repository: Pick<
    OutboxRepository,
    "markStepUploading" | "markStepSynced" | "setSessionGuideId" | "listSteps"
  > & {
    getBlob: (id: string) => Promise<LocalBlob | undefined>;
  };
  stepState: Pick<OutboxStepStateRepository, "setServerStepId" | "setServerScreenshotUrl">;
  lifecycleStore: Pick<RecordingLifecycleStore, "get">;
  api: OutboxApi;
  getActiveTeamId: () => Promise<string | undefined>;
  thumbnailToDataUrl?: (blob: Blob) => Promise<string>;
  measureImage?: (blob: Blob) => Promise<{ width: number; height: number } | undefined>;
  now?: () => Date;
};

export const createOutboxPusher = ({
  repository,
  stepState,
  lifecycleStore,
  api,
  getActiveTeamId,
  thumbnailToDataUrl = blobToDataUrl,
  measureImage = measureBlob,
  now = () => new Date(),
}: OutboxPusherDeps) => {
  const getFreshPendingStart = async (
    session: LocalSession,
  ): Promise<OutboxLifecycle["pendingStart"]> => {
    const { pendingStart } = await lifecycleStore.get();
    if (!pendingStart) {
      return undefined;
    }

    const startedAt = Date.parse(pendingStart.startedAt);
    const isFresh =
      !Number.isNaN(startedAt) && now().getTime() - startedAt <= RECORDING_PENDING_START_TTL_MS;
    const belongsToSession =
      pendingStart.clientGuideId === session.clientGuideId &&
      (pendingStart.userId === undefined || pendingStart.userId === session.userId);
    return isFresh && belongsToSession ? pendingStart : undefined;
  };

  const firstStepLogo = async (sessionId: string): Promise<GuideLogo | undefined> => {
    const steps = await repository.listSteps(sessionId);
    for (const step of steps) {
      const hostname = normalizeGuideDomain(step.url);
      if (hostname) {
        return buildFaviconLogoFromUrl(step.url, env.VITE_FAVICON_SERVICE_URL) ?? undefined;
      }
    }
    return undefined;
  };

  const logoBackfilledGuideIds = new Set<string>();

  const ensureGuide = async (session: LocalSession): Promise<string> => {
    if (session.guideId) {
      return session.guideId;
    }

    const pendingStart = await getFreshPendingStart(session);
    if (!pendingStart) {
      throw new OutboxPermanentError("guide-required", "Local session has no guide to upload to");
    }

    const teamId = (await getActiveTeamId()) ?? "";
    const teamMatches = pendingStart.teamId === undefined || pendingStart.teamId === teamId;
    let logo = teamMatches ? pendingStart.logo : undefined;
    if (teamMatches && !logo) {
      logo = await firstStepLogo(session.id);
    }

    const guide = await api.createGuide({
      title: guideTitleForSession(session),
      teamId,
      clientGuideId: session.clientGuideId,
      ...(logo ? { logo } : {}),
    });
    await repository.setSessionGuideId(session.id, guide.id);
    return guide.id;
  };

  const uploadScreenshot = async (
    step: LocalStep,
    serverStepId: string,
    guideId: string,
  ): Promise<string | undefined> => {
    const [screenshot, thumbnail, presign] = await Promise.all([
      step.screenshotBlobId ? repository.getBlob(step.screenshotBlobId) : undefined,
      step.thumbnailBlobId ? repository.getBlob(step.thumbnailBlobId) : undefined,
      step.screenshotBlobId
        ? api.presignUpload({ stepId: serverStepId, guideId })
        : Promise.resolve(undefined),
    ]);

    if (!screenshot || !presign) {
      return undefined;
    }

    await api.uploadBlob(presign.presignedUrl, screenshot.blob);

    const [dimensions, thumbnailDataUrl] = await Promise.all([
      measureImage(screenshot.blob),
      thumbnail ? thumbnailToDataUrl(thumbnail.blob) : undefined,
    ]);

    const replace = await api.replaceUpload({
      stepId: serverStepId,
      storagePath: presign.storagePath,
      fileSize: screenshot.blob.size,
      ...(thumbnailDataUrl !== undefined ? { thumbnail: thumbnailDataUrl } : {}),
      ...dimensions,
    });

    if (replace.url) {
      await stepState.setServerScreenshotUrl(step.id, replace.url, now());
    }

    return replace.url || undefined;
  };

  const backfillGuideLogo = async (guideId: string, sessionId: string): Promise<void> => {
    if (logoBackfilledGuideIds.has(guideId)) {
      return;
    }
    try {
      const metadata = await api.getGuideMetadata(guideId);
      if (getGuideLogo(metadata)) {
        logoBackfilledGuideIds.add(guideId);
        return;
      }
      const logo = await firstStepLogo(sessionId);
      if (!logo) {
        return;
      }
      await api.updateGuideMetadata(guideId, { ...metadata, logo });
      logoBackfilledGuideIds.add(guideId);
    } catch (error) {
      console.warn("[background] Failed to backfill guide logo:", error);
    }
  };

  const pushStep = async ({ step, guideId, insertAfterStepId }: PushStepInput): Promise<void> => {
    await repository.markStepUploading(step.id, now());

    let serverStepId = step.serverStepId;
    if (!serverStepId) {
      try {
        const created = await api.createStep({
          guideId,
          clientStepId: step.id,
          action: step.action,
          url: step.url,
          ...(step.actionText !== undefined ? { actionText: step.actionText } : {}),
          ...(step.targetElement !== undefined ? { targetElement: step.targetElement } : {}),
          ...(insertAfterStepId !== undefined ? { insertAfterStepId } : {}),
        });

        serverStepId = created.id;
      } catch (error) {
        if (error instanceof ApiError && error.status === 409) {
          throw new OutboxPermanentError(
            "step-conflict",
            `Step ${step.id} conflicts with its server copy`,
          );
        }
        throw error;
      }

      await stepState.setServerStepId(step.id, serverStepId, now());
    }

    const serverScreenshotUrl =
      step.serverScreenshotUrl ?? (await uploadScreenshot(step, serverStepId, guideId));

    await repository.markStepSynced(step.id, {
      serverStepId,
      ...(serverScreenshotUrl ? { serverScreenshotUrl } : {}),
      now: now(),
    });

    await backfillGuideLogo(guideId, step.sessionId);
  };

  return { ensureGuide, pushStep };
};

export type OutboxPusher = ReturnType<typeof createOutboxPusher>;
