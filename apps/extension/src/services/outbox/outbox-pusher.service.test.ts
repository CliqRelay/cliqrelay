import { beforeEach, describe, expect, test, vi } from "vitest";

import { ApiError } from "@repo/api-client";

import { OutboxPermanentError } from "./outbox-api.service";
import { classifyOutboxError, createOutboxPusher } from "./outbox-pusher.service";
import type { OutboxStepStateRepository } from "./outbox-step-state.repository";
import type { OutboxRepository } from "./outbox.repository";
import type {
  LocalBlob,
  LocalSession,
  LocalStep,
  OutboxApi,
  OutboxFailureKind,
  OutboxLifecycle,
  RecordingLifecycleStore,
} from "@/models";
import { RECORDING_PENDING_START_TTL_MS } from "@/utils/constants";

const NOW = new Date("2026-11-24T10:00:00.000Z");

const session = (overrides: Partial<LocalSession> = {}): LocalSession => ({
  id: "session-1",
  userId: "user-1",
  guideId: "guide-1",
  clientGuideId: "client-guide-1",
  startedAt: NOW.toISOString(),
  lastActivityAt: NOW.toISOString(),
  nextStepIndex: 1,
  ...overrides,
});

const step = (overrides: Partial<LocalStep> = {}): LocalStep => ({
  id: "step-1",
  sessionId: "session-1",
  guideId: "guide-1",
  stepIndex: 0,
  kind: "interaction",
  action: "click",
  actionText: 'Click "Sign in"',
  url: "https://angular.dev",
  capturedAt: NOW.toISOString(),
  screenshotBlobId: "blob-screenshot",
  thumbnailBlobId: "blob-thumbnail",
  syncStatus: "pending",
  retryCount: 0,
  createdAt: NOW.toISOString(),
  updatedAt: NOW.toISOString(),
  ...overrides,
});

const createApiError = (status: number) => new ApiError("boom", status, {}, new Headers());

type SetupOptions = {
  activeSession?: LocalSession;
  pendingStart?: OutboxLifecycle["pendingStart"];
  omitThumbnailEncoder?: boolean;
  steps?: LocalStep[];
};

const setup = ({
  activeSession = session(),
  pendingStart,
  omitThumbnailEncoder,
  steps = [],
}: SetupOptions = {}) => {
  const repository: Pick<
    OutboxRepository,
    "markStepUploading" | "markStepSynced" | "setSessionGuideId" | "listSteps"
  > & {
    getBlob: (id: string) => Promise<LocalBlob | undefined>;
  } = {
    listSteps: vi.fn().mockResolvedValue(steps),
    getBlob: vi.fn(async (id: string): Promise<LocalBlob> => ({
      id,
      stepId: "step-1",
      kind: id === "blob-screenshot" ? "screenshot" : "thumbnail",
      blob: new Blob([id === "blob-screenshot" ? "screenshot" : "thumb"], { type: "image/webp" }),
      createdAt: "",
    })),
    markStepUploading: vi.fn().mockResolvedValue(undefined),
    markStepSynced: vi.fn().mockResolvedValue(undefined),
    setSessionGuideId: vi.fn().mockResolvedValue(activeSession),
  };

  const stepState: Pick<OutboxStepStateRepository, "setServerStepId" | "setServerScreenshotUrl"> = {
    setServerStepId: vi.fn().mockResolvedValue(undefined),
    setServerScreenshotUrl: vi.fn().mockResolvedValue(undefined),
  };

  const api: OutboxApi = {
    createGuide: vi.fn().mockResolvedValue({ id: "guide-created" }),
    deleteGuide: vi.fn().mockResolvedValue(undefined),
    getGuideMetadata: vi.fn().mockResolvedValue(null),
    updateGuideMetadata: vi.fn().mockResolvedValue(undefined),
    createStep: vi.fn().mockResolvedValue({ id: "server-step-1" }),
    deleteStep: vi.fn().mockResolvedValue(undefined),
    presignUpload: vi
      .fn()
      .mockResolvedValue({ presignedUrl: "https://s3.test/put", storagePath: "path/one" }),
    uploadBlob: vi.fn().mockResolvedValue(undefined),
    replaceUpload: vi.fn().mockResolvedValue({ url: "https://cdn.test/one.webp" }),
  };

  const lifecycleStore: Pick<RecordingLifecycleStore, "get"> = {
    get: vi.fn(async (): Promise<OutboxLifecycle> => ({
      status: "recording",
      sessionId: activeSession.id,
      isSignedOut: false,
      ...(pendingStart ? { pendingStart } : {}),
    })),
  };

  const pusher = createOutboxPusher({
    repository,
    stepState,
    lifecycleStore,
    api,
    getActiveTeamId: vi.fn().mockResolvedValue("team-1"),
    ...(omitThumbnailEncoder
      ? {}
      : {
          thumbnailToDataUrl: vi.fn().mockResolvedValue("data:image/webp;base64,thumb-base64"),
        }),
    measureImage: vi.fn().mockResolvedValue({ width: 1280, height: 720 }),
    now: () => NOW,
  });

  return { pusher, repository, stepState, api };
};

const withoutGuide = () => session({ guideId: null });

const freshPendingStart = () => ({
  clientGuideId: "client-guide-1",
  startedAt: new Date(NOW.getTime() - 1000).toISOString(),
});

describe("outbox pusher", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe("ensureGuide", () => {
    test("reuses the guide already on the session", async () => {
      const { pusher, api, repository } = setup();

      await expect(pusher.ensureGuide(session())).resolves.toBe("guide-1");
      expect(api.createGuide).not.toHaveBeenCalled();
      expect(repository.setSessionGuideId).not.toHaveBeenCalled();
    });

    test("creates the guide with the session's client id and a title derived from the start time", async () => {
      const { pusher, api, repository } = setup({
        activeSession: withoutGuide(),
        pendingStart: freshPendingStart(),
      });

      await expect(pusher.ensureGuide(withoutGuide())).resolves.toBe("guide-created");

      expect(api.createGuide).toHaveBeenCalledWith({
        title: `guide-${NOW.getTime()}`,
        teamId: "team-1",
        clientGuideId: "client-guide-1",
      });
      expect(repository.setSessionGuideId).toHaveBeenCalledWith("session-1", "guide-created");
    });

    test("includes the persisted pending-start logo when creating the guide", async () => {
      const logo = {
        url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
      };
      const { pusher, api } = setup({
        activeSession: withoutGuide(),
        pendingStart: { ...freshPendingStart(), logo },
      });

      await expect(pusher.ensureGuide(withoutGuide())).resolves.toBe("guide-created");

      expect(api.createGuide).toHaveBeenCalledWith({
        title: `guide-${NOW.getTime()}`,
        teamId: "team-1",
        clientGuideId: "client-guide-1",
        logo,
      });
    });

    test("derives the logo from the first step when the pending start has none", async () => {
      const { pusher, api } = setup({
        activeSession: withoutGuide(),
        pendingStart: freshPendingStart(),
        steps: [
          step({ url: "https://www.react.dev/docs", stepIndex: 0 }),
          step({ id: "step-2", url: "https://angular.dev/guide", stepIndex: 1 }),
        ],
      });

      await expect(pusher.ensureGuide(withoutGuide())).resolves.toBe("guide-created");

      expect(api.createGuide).toHaveBeenCalledWith({
        title: `guide-${NOW.getTime()}`,
        teamId: "team-1",
        clientGuideId: "client-guide-1",
        logo: {
          url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
        },
      });
    });

    test("never recreates a guide after the pending start window closes", async () => {
      const { pusher, api } = setup({
        activeSession: withoutGuide(),
        pendingStart: {
          clientGuideId: "client-guide-1",
          startedAt: new Date(NOW.getTime() - RECORDING_PENDING_START_TTL_MS - 1).toISOString(),
        },
      });

      const error = await pusher.ensureGuide(withoutGuide()).catch((err) => err);

      expect(error).toBeInstanceOf(OutboxPermanentError);
      expect(classifyOutboxError(error)).toBe("guide-required");
      expect(api.createGuide).not.toHaveBeenCalled();
    });

    test("does not reuse a pending start belonging to another session or user", async () => {
      const logo = {
        url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
      };
      const { pusher, api } = setup({
        activeSession: withoutGuide(),
        pendingStart: {
          clientGuideId: "someone-elses-client",
          startedAt: new Date(NOW.getTime() - 1000).toISOString(),
          userId: "user-2",
          logo,
        },
      });

      const error = await pusher.ensureGuide(withoutGuide()).catch((err) => err);

      expect(classifyOutboxError(error)).toBe("guide-required");
      expect(api.createGuide).not.toHaveBeenCalled();
    });

    test("creates the guide without a logo when the pending start team changed", async () => {
      const logo = {
        url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
      };
      const { pusher, api } = setup({
        activeSession: withoutGuide(),
        pendingStart: {
          clientGuideId: "client-guide-1",
          startedAt: new Date(NOW.getTime() - 1000).toISOString(),
          userId: "user-1",
          teamId: "team-2",
          logo,
        },
      });

      await expect(pusher.ensureGuide(withoutGuide())).resolves.toBe("guide-created");

      expect(api.createGuide).toHaveBeenCalledWith({
        title: `guide-${NOW.getTime()}`,
        teamId: "team-1",
        clientGuideId: "client-guide-1",
      });
    });

    test("requires a guide when no pending start exists", async () => {
      const { pusher, api } = setup({ activeSession: withoutGuide() });

      const error = await pusher.ensureGuide(withoutGuide()).catch((err) => err);

      expect(classifyOutboxError(error)).toBe("guide-required");
      expect(api.createGuide).not.toHaveBeenCalled();
    });

    test("classifies a guide creation conflict as guide-gone", async () => {
      const { pusher, api } = setup({
        activeSession: withoutGuide(),
        pendingStart: freshPendingStart(),
      });
      vi.mocked(api.createGuide).mockRejectedValue(createApiError(409));

      const error = await pusher.ensureGuide(withoutGuide()).catch((err) => err);

      expect(classifyOutboxError(error)).toBe("guide-gone");
    });

    test("propagates a server error so the drainer can retry it", async () => {
      const { pusher, api } = setup({
        activeSession: withoutGuide(),
        pendingStart: freshPendingStart(),
      });
      vi.mocked(api.createGuide).mockRejectedValue(createApiError(500));

      const error = await pusher.ensureGuide(withoutGuide()).catch((err) => err);

      expect(classifyOutboxError(error)).toBeNull();
    });
  });

  describe("pushStep", () => {
    test("creates the step with its local id and anchor, persisting the server id before uploading", async () => {
      const { pusher, api, repository, stepState } = setup();

      await pusher.pushStep({
        step: step({ targetElement: { selector: "#sign-in" } }),
        guideId: "guide-1",
        insertAfterStepId: "server-0",
      });

      expect(api.createStep).toHaveBeenCalledWith({
        guideId: "guide-1",
        clientStepId: "step-1",
        action: "click",
        actionText: 'Click "Sign in"',
        url: "https://angular.dev",
        targetElement: { selector: "#sign-in" },
        insertAfterStepId: "server-0",
      });
      expect(stepState.setServerStepId).toHaveBeenCalledWith("step-1", "server-step-1", NOW);
      expect(vi.mocked(stepState.setServerStepId).mock.invocationCallOrder[0]).toBeLessThan(
        vi.mocked(api.presignUpload).mock.invocationCallOrder[0] ?? 0,
      );
      expect(vi.mocked(repository.markStepUploading).mock.invocationCallOrder[0]).toBeLessThan(
        vi.mocked(api.createStep).mock.invocationCallOrder[0] ?? 0,
      );
    });

    test("backfills the guide logo from the first step when the guide has none", async () => {
      const firstStep = step({ stepIndex: 0, url: "https://www.react.dev/docs" });
      const { pusher, api } = setup({ steps: [firstStep] });

      await pusher.pushStep({ step: firstStep, guideId: "guide-1" });

      expect(api.getGuideMetadata).toHaveBeenCalledWith("guide-1");
      expect(api.updateGuideMetadata).toHaveBeenCalledWith("guide-1", {
        logo: {
          url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
        },
      });
    });

    test("keeps the existing guide metadata when backfilling the logo", async () => {
      const firstStep = step({ stepIndex: 0, url: "https://www.react.dev/docs" });
      const { pusher, api } = setup({ steps: [firstStep] });
      vi.mocked(api.getGuideMetadata).mockResolvedValue({ domains: ["react.dev"] });

      await pusher.pushStep({ step: firstStep, guideId: "guide-1" });

      expect(api.updateGuideMetadata).toHaveBeenCalledWith("guide-1", {
        domains: ["react.dev"],
        logo: {
          url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
        },
      });
    });

    test("does not overwrite a guide logo that is already set", async () => {
      const { pusher, api } = setup();
      vi.mocked(api.getGuideMetadata).mockResolvedValue({
        logo: {
          url: "https://favicon.example.com/angular.dev?larger=true&throw-error-on-404=true",
        },
      });

      await pusher.pushStep({
        step: step({ stepIndex: 0, url: "https://www.react.dev/docs" }),
        guideId: "guide-1",
      });

      expect(api.updateGuideMetadata).not.toHaveBeenCalled();
    });

    test("skips steps without a public domain when backfilling the logo", async () => {
      const steps = [
        step({ stepIndex: 0, url: "http://localhost:3000/dashboard" }),
        step({ id: "step-2", stepIndex: 1, url: "https://vuejs.org/guide" }),
      ];
      const { pusher, api } = setup({ steps });

      await pusher.pushStep({ step: steps[0] as LocalStep, guideId: "guide-1" });

      expect(api.updateGuideMetadata).toHaveBeenCalledWith("guide-1", {
        logo: {
          url: "https://favicon.example.com/vuejs.org?larger=true&throw-error-on-404=true",
        },
      });
    });

    test("does not check the guide logo again after backfilling it", async () => {
      const steps = [
        step({ stepIndex: 0, url: "https://www.react.dev/docs" }),
        step({ id: "step-2", stepIndex: 1, url: "https://angular.dev/guide" }),
      ];
      const { pusher, api } = setup({ steps });

      await pusher.pushStep({ step: steps[0] as LocalStep, guideId: "guide-1" });
      await pusher.pushStep({ step: steps[1] as LocalStep, guideId: "guide-1" });

      expect(api.getGuideMetadata).toHaveBeenCalledTimes(1);
      expect(api.updateGuideMetadata).toHaveBeenCalledTimes(1);
    });

    test("still marks the first step synced when the logo backfill fails", async () => {
      const { pusher, api, repository } = setup();
      vi.mocked(api.getGuideMetadata).mockRejectedValue(new Error("offline"));

      await expect(
        pusher.pushStep({ step: step({ stepIndex: 0 }), guideId: "guide-1" }),
      ).resolves.toBeUndefined();

      expect(repository.markStepSynced).toHaveBeenCalled();
    });

    const stepCreationCases: Array<[number, OutboxFailureKind | null]> = [
      [409, "step-conflict"],
      [500, null],
    ];

    test.each(stepCreationCases)(
      "classifies a %s from step creation as %s",
      async (status, expected) => {
        const { pusher, api, repository, stepState } = setup();
        vi.mocked(api.createStep).mockRejectedValue(createApiError(status));

        const error = await pusher
          .pushStep({ step: step(), guideId: "guide-1" })
          .catch((err) => err);

        expect(classifyOutboxError(error)).toBe(expected);
        expect(stepState.setServerStepId).not.toHaveBeenCalled();
        expect(repository.markStepSynced).not.toHaveBeenCalled();
      },
    );

    test("classifies an invalid stored action rejected by the API adapter", async () => {
      const { pusher, api } = setup();
      vi.mocked(api.createStep).mockRejectedValue(
        new OutboxPermanentError("step-conflict", "invalid stored action"),
      );

      const error = await pusher.pushStep({ step: step(), guideId: "guide-1" }).catch((err) => err);

      expect(classifyOutboxError(error)).toBe("step-conflict");
    });

    test("uploads the screenshot and replaces the local blob with the server URL", async () => {
      const { pusher, api, repository } = setup();

      await pusher.pushStep({ step: step(), guideId: "guide-1" });

      expect(api.presignUpload).toHaveBeenCalledWith({
        stepId: "server-step-1",
        guideId: "guide-1",
      });
      expect(api.uploadBlob).toHaveBeenCalledWith("https://s3.test/put", expect.any(Blob));
      expect(api.replaceUpload).toHaveBeenCalledWith({
        stepId: "server-step-1",
        storagePath: "path/one",
        fileSize: 10,
        thumbnail: "data:image/webp;base64,thumb-base64",
        width: 1280,
        height: 720,
      });
      expect(repository.markStepSynced).toHaveBeenCalledWith("step-1", {
        serverStepId: "server-step-1",
        serverScreenshotUrl: "https://cdn.test/one.webp",
        now: NOW,
      });
    });

    test("uploads the thumbnail as an image data URL", async () => {
      const { pusher, api } = setup({ omitThumbnailEncoder: true });

      await pusher.pushStep({ step: step(), guideId: "guide-1" });

      expect(api.replaceUpload).toHaveBeenCalledWith(
        expect.objectContaining({
          thumbnail: "data:image/webp;base64,dGh1bWI=",
        }),
      );
    });

    test("skips the create when the server step already exists", async () => {
      const { pusher, api, stepState } = setup();

      await pusher.pushStep({
        step: step({ serverStepId: "server-existing" }),
        guideId: "guide-1",
      });

      expect(api.createStep).not.toHaveBeenCalled();
      expect(stepState.setServerStepId).not.toHaveBeenCalled();
      expect(api.presignUpload).toHaveBeenCalledWith({
        stepId: "server-existing",
        guideId: "guide-1",
      });
    });

    test("replays the same clientStepId when the server id was never persisted", async () => {
      const { pusher, api } = setup();

      await pusher.pushStep({ step: step(), guideId: "guide-1" });
      await pusher.pushStep({ step: step(), guideId: "guide-1" });

      expect(vi.mocked(api.createStep).mock.calls.map(([input]) => input.clientStepId)).toEqual([
        "step-1",
        "step-1",
      ]);
    });

    test("resumes a step whose screenshot was already replaced without uploading twice", async () => {
      const { pusher, api, repository } = setup();

      await pusher.pushStep({
        step: step({
          serverStepId: "server-existing",
          serverScreenshotUrl: "https://cdn.test/already.webp",
        }),
        guideId: "guide-1",
      });

      expect(api.presignUpload).not.toHaveBeenCalled();
      expect(api.uploadBlob).not.toHaveBeenCalled();
      expect(repository.markStepSynced).toHaveBeenCalledWith("step-1", {
        serverStepId: "server-existing",
        serverScreenshotUrl: "https://cdn.test/already.webp",
        now: NOW,
      });
    });

    test("marks a step without a screenshot as synced without uploading", async () => {
      const { pusher, api, repository } = setup();

      await pusher.pushStep({
        step: step({ screenshotBlobId: undefined, thumbnailBlobId: undefined }),
        guideId: "guide-1",
      });

      expect(api.presignUpload).not.toHaveBeenCalled();
      expect(repository.markStepSynced).toHaveBeenCalledWith("step-1", {
        serverStepId: "server-step-1",
        now: NOW,
      });
    });
  });

  describe("classifyOutboxError", () => {
    test.each([
      [401, "auth"],
      [403, "auth"],
      [404, "guide-gone"],
      [409, "guide-gone"],
      [400, null],
      [500, null],
    ])("classifies a %s response as %s", (status, expected) => {
      expect(classifyOutboxError(createApiError(status))).toBe(expected);
    });

    const permanentKinds: OutboxFailureKind[] = [
      "auth",
      "guide-gone",
      "step-conflict",
      "guide-required",
    ];

    test.each(permanentKinds)("classifies a permanent %s error", (kind) => {
      expect(classifyOutboxError(new OutboxPermanentError(kind, "boom"))).toBe(kind);
    });

    test("classifies plain errors as retryable", () => {
      expect(classifyOutboxError(new Error("offline"))).toBeNull();
    });
  });
});
