import { api, type CreateStepRequest } from "@repo/api-client";

import { withCsrf } from "@/lib/csrf";
import {
  captureActionSchema,
  type OutboxApi,
  type OutboxCreateStepInput,
  type OutboxFailureKind,
} from "@/models";

export class OutboxPermanentError extends Error {
  readonly kind: OutboxFailureKind;

  constructor(kind: OutboxFailureKind, message: string) {
    super(message);
    this.name = "OutboxPermanentError";
    this.kind = kind;
  }
}

const toCreateStepRequest = (input: OutboxCreateStepInput): CreateStepRequest => {
  const action = captureActionSchema.safeParse(input.action);

  if (!action.success) {
    throw new OutboxPermanentError(
      "step-conflict",
      `Step ${input.clientStepId} has an invalid stored action: ${String(input.action)}`,
    );
  }

  return {
    guideId: input.guideId,
    clientStepId: input.clientStepId,
    type: "interaction",
    action: action.data,
    url: input.url,
    ...(input.actionText !== undefined ? { actionText: input.actionText } : {}),
    ...(input.insertAfterStepId !== undefined
      ? { insertAfterStepId: input.insertAfterStepId }
      : {}),
    ...(input.targetElement !== undefined ? { targetElement: input.targetElement } : {}),
  };
};

export const createOutboxApi = (): OutboxApi => ({
  createGuide: async (input) => {
    const response = await api.guides.createGuide(
      {
        title: input.title,
        teamId: input.teamId,
        clientGuideId: input.clientGuideId,
        ...(input.logo ? { metadata: { logo: input.logo } } : {}),
      },
      await withCsrf(),
    );
    return { id: response.guide.id };
  },

  deleteGuide: async (guideId) => {
    await api.guides.deleteGuide(guideId, await withCsrf());
  },

  getGuideMetadata: async (guideId) => {
    const response = await api.guides.getGuideById(guideId, await withCsrf());
    return response.guide?.metadata ?? null;
  },

  updateGuideMetadata: async (guideId, metadata) => {
    await api.guides.updateGuide(guideId, { metadata }, await withCsrf());
  },

  createStep: async (input) => {
    const response = await api.steps.createStep(toCreateStepRequest(input), await withCsrf());
    return { id: response.step.id };
  },

  deleteStep: async (serverStepId) => {
    await api.steps.deleteStep(serverStepId, await withCsrf());
  },

  presignUpload: async (input) => {
    const response = await api.uploads.presignUpload(input, await withCsrf());
    return { presignedUrl: response.presignedUrl, storagePath: response.storagePath };
  },

  uploadBlob: async (presignedUrl, blob) => {
    const response = await fetch(presignedUrl, {
      method: "PUT",
      body: blob,
      headers: { "Content-Type": "image/webp" },
    });

    if (!response.ok) {
      throw new Error(`Screenshot upload failed with status ${response.status}`);
    }
  },

  replaceUpload: async (input) => {
    const response = await api.uploads.replaceUpload(
      {
        stepId: input.stepId,
        storagePath: input.storagePath,
        fileSize: input.fileSize,
        mimeType: "image/webp",
        ...(input.thumbnail !== undefined ? { thumbnail: input.thumbnail } : {}),
        ...(input.width !== undefined ? { width: input.width } : {}),
        ...(input.height !== undefined ? { height: input.height } : {}),
      },
      await withCsrf(),
    );
    return { url: response.url };
  },
});
