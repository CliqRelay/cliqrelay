import { beforeEach, describe, expect, test, vi, type Mock } from "vitest";

import { ApiError } from "@repo/api-client";

import { OutboxPermanentError } from "./outbox-api.service";
import { createOutboxDrainer, findInsertAfterStepId } from "./outbox-drainer.service";
import {
  emptyOutboxCounts,
  type ListSyncableStepsScope,
  type LocalSession,
  type LocalStep,
  type OutboxCleanupResult,
  type OutboxCounts,
  type OutboxLifecycle,
} from "@/models";

type DrainerDeps = Parameters<typeof createOutboxDrainer>[0];
type PushStep = DrainerDeps["pusher"]["pushStep"];
type PushDeletion = DrainerDeps["deleter"]["pushDeletion"];

const NOW = "2026-11-24T10:00:00.000Z";

const session = (overrides: Partial<LocalSession> = {}): LocalSession => ({
  id: "session-1",
  userId: "user-1",
  guideId: "guide-1",
  clientGuideId: "client-guide-1",
  startedAt: NOW,
  lastActivityAt: NOW,
  nextStepIndex: 3,
  ...overrides,
});

const step = (overrides: Partial<LocalStep> = {}): LocalStep => ({
  id: "step-1",
  sessionId: "session-1",
  guideId: "guide-1",
  stepIndex: 0,
  kind: "interaction",
  action: "click",
  url: "https://angular.dev",
  capturedAt: NOW,
  syncStatus: "pending",
  retryCount: 0,
  createdAt: NOW,
  updatedAt: NOW,
  ...overrides,
});

const createApiError = (status: number) => new ApiError("boom", status, {}, new Headers());

const isSyncable = (entry: LocalStep) =>
  entry.syncStatus === "pending" ||
  entry.syncStatus === "uploading" ||
  entry.syncStatus === "failed";

const countStatuses = (steps: readonly LocalStep[]): OutboxCounts => {
  const counts = { ...emptyOutboxCounts };
  for (const entry of steps) {
    counts[entry.syncStatus] += 1;
  }
  return counts;
};

const deferred = () => {
  let resolve!: () => void;
  const promise = new Promise<void>((resolvePromise) => {
    resolve = resolvePromise;
  });
  return { promise, resolve };
};

type SetupOptions = {
  steps?: LocalStep[];
  userId?: string | null;
  activeSession?: LocalSession;
  pushStep?: Mock<PushStep>;
  pushDeletion?: Mock<PushDeletion>;
  pendingDeletions?: number;
  onDrainCompleted?: Mock<() => Promise<void>>;
  log?: (message: string, details?: Record<string, unknown>) => void;
};

const setup = ({
  steps = [step()],
  userId = "user-1",
  activeSession = session(),
  pushStep = vi.fn<PushStep>().mockResolvedValue(undefined),
  pushDeletion = vi.fn<PushDeletion>().mockResolvedValue("removed"),
  pendingDeletions = 0,
  onDrainCompleted = vi.fn<() => Promise<void>>().mockResolvedValue(undefined),
  log = vi.fn<(message: string, details?: Record<string, unknown>) => void>(),
}: SetupOptions = {}) => {
  const sessions = [activeSession];
  const storedSteps = steps.map((entry) => ({ ...entry }));

  const sessionIdsForUser = (id: string) =>
    sessions.filter((entry) => entry.userId === id).map((entry) => entry.id);

  const getSession = vi.fn<DrainerDeps["repository"]["getSession"]>(async (id) =>
    sessions.find((entry) => entry.id === id),
  );

  const listSteps = vi.fn<DrainerDeps["repository"]["listSteps"]>(async (sessionId) =>
    storedSteps
      .filter((entry) => entry.sessionId === sessionId)
      .sort((a, b) => a.stepIndex - b.stepIndex),
  );

  const listSyncableSteps = vi.fn<DrainerDeps["repository"]["listSyncableSteps"]>(
    async (scope: ListSyncableStepsScope) => {
      const sessionIds = scope.sessionId
        ? [scope.sessionId]
        : sessionIdsForUser(scope.userId ?? "");
      return storedSteps
        .filter((entry) => sessionIds.includes(entry.sessionId) && isSyncable(entry))
        .sort((a, b) => a.stepIndex - b.stepIndex);
    },
  );

  const listSessions = vi.fn<DrainerDeps["repository"]["listSessions"]>(async () => [...sessions]);

  const listSessionsByUserId = vi.fn<DrainerDeps["repository"]["listSessionsByUserId"]>(
    async (id) => sessions.filter((entry) => entry.userId === id),
  );

  const markStepFailed = vi.fn<DrainerDeps["repository"]["markStepFailed"]>(async (id, message) => {
    const target = storedSteps.find((entry) => entry.id === id);
    if (!target) {
      return;
    }
    target.syncStatus = "failed";
    target.retryCount += 1;
    target.lastError = message;
  });

  const getCounts = vi.fn<DrainerDeps["repository"]["getCounts"]>(async (sessionId) =>
    countStatuses(storedSteps.filter((entry) => entry.sessionId === sessionId)),
  );

  const deleteSessionData = vi.fn<DrainerDeps["repository"]["deleteSessionData"]>(
    async (sessionId): Promise<OutboxCleanupResult> => {
      const stepCount = storedSteps.filter((entry) => entry.sessionId === sessionId).length;
      for (let index = storedSteps.length - 1; index >= 0; index -= 1) {
        if (storedSteps[index]?.sessionId === sessionId) {
          storedSteps.splice(index, 1);
        }
      }
      const sessionIndex = sessions.findIndex((entry) => entry.id === sessionId);
      if (sessionIndex !== -1) {
        sessions.splice(sessionIndex, 1);
      }
      return {
        sessions: sessionIndex === -1 ? 0 : 1,
        steps: stepCount,
        blobs: stepCount * 2,
      };
    },
  );

  const repository = {
    getSession,
    listSteps,
    listSyncableSteps,
    listSessions,
    listSessionsByUserId,
    getCounts,
    markStepFailed,
    deleteSessionData,
  } satisfies DrainerDeps["repository"];

  const ensureGuide = vi
    .fn<DrainerDeps["pusher"]["ensureGuide"]>()
    .mockResolvedValue(activeSession.guideId ?? "guide-new");
  const pusher = { ensureGuide, pushStep } satisfies DrainerDeps["pusher"];

  const countPendingDeletions = vi
    .fn<DrainerDeps["deleter"]["countPendingDeletions"]>()
    .mockResolvedValue(pendingDeletions);
  const deleter = { pushDeletion, countPendingDeletions } satisfies DrainerDeps["deleter"];

  const getUserId = vi.fn<DrainerDeps["auth"]["getUserId"]>().mockResolvedValue(userId);
  const invalidate = vi.fn<DrainerDeps["auth"]["invalidate"]>();
  const auth = { getUserId, invalidate } satisfies DrainerDeps["auth"];

  const lifecycle: OutboxLifecycle = {
    status: "recording",
    sessionId: activeSession.id,
    isSignedOut: false,
  };
  const getLifecycle = vi.fn<DrainerDeps["lifecycleStore"]["get"]>().mockResolvedValue(lifecycle);
  const patchLifecycle = vi
    .fn<DrainerDeps["lifecycleStore"]["patch"]>()
    .mockResolvedValue(lifecycle);
  const lifecycleStore = {
    get: getLifecycle,
    patch: patchLifecycle,
  } satisfies DrainerDeps["lifecycleStore"];

  const onStepFailed = vi.fn<() => Promise<void>>().mockResolvedValue(undefined);
  const onAuthLost = vi.fn<() => Promise<void>>().mockResolvedValue(undefined);
  const onGuideGone = vi
    .fn<(session: LocalSession) => Promise<void>>()
    .mockResolvedValue(undefined);

  const drainer = createOutboxDrainer({
    repository,
    pusher,
    deleter,
    auth,
    lifecycleStore,
    waitMs: 0,
    retryBaseWaitMs: 1,
    onStepFailed,
    onDrainCompleted,
    onAuthLost,
    onGuideGone,
    log,
  });

  return {
    drainer,
    repository,
    pusher,
    deleter,
    auth,
    lifecycleStore,
    onStepFailed,
    onDrainCompleted,
    onAuthLost,
    onGuideGone,
    appendStoredStep: (entry: LocalStep) => {
      storedSteps.push({ ...entry });
    },
    setScreenshotState: (stepId: string, screenshotState: LocalStep["screenshotState"]) => {
      const target = storedSteps.find((entry) => entry.id === stepId);
      if (target) {
        target.screenshotState = screenshotState;
      }
    },
    setTypingActive: (stepId: string, typingActive: boolean) => {
      const target = storedSteps.find((entry) => entry.id === stepId);
      if (target) {
        target.typingActive = typingActive;
      }
    },
    markStoredStepSynced: (stepId: string, serverStepId = `server-${stepId}`) => {
      const target = storedSteps.find((entry) => entry.id === stepId);
      if (target) {
        target.syncStatus = "synced";
        target.serverStepId = serverStepId;
      }
    },
  };
};

const waitForIdle = async (drainer: ReturnType<typeof createOutboxDrainer>) => {
  await vi.waitFor(() => {
    const state = drainer.getState();
    expect(state.queued).toBe(0);
    expect(state.active).toBe(0);
  });
};

describe("findInsertAfterStepId", () => {
  test("picks the highest earlier step that exists on the server", () => {
    const steps = [
      step({ id: "a", stepIndex: 0, serverStepId: "server-0" }),
      step({ id: "b", stepIndex: 3, serverStepId: "server-3" }),
      step({ id: "c", stepIndex: 7 }),
      step({ id: "d", stepIndex: 9, serverStepId: "server-9" }),
    ];

    expect(findInsertAfterStepId(steps, 7)).toBe("server-3");
  });

  test("ignores steps deleted on the server", () => {
    const steps = [
      step({ id: "a", stepIndex: 0, serverStepId: "server-0" }),
      step({ id: "b", stepIndex: 4, serverStepId: "server-4", syncStatus: "deleted" }),
    ];

    expect(findInsertAfterStepId(steps, 7)).toBe("server-0");
  });

  test("returns undefined when nothing earlier is on the server", () => {
    const steps = [step({ id: "a", stepIndex: 2 }), step({ id: "b", stepIndex: 6 })];

    expect(findInsertAfterStepId(steps, 6)).toBeUndefined();
  });
});

describe("outbox drainer", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe("ordering", () => {
    test("pushes pending steps in stepIndex order without anchoring sequential appends", async () => {
      const steps = [
        step({ id: "step-0", stepIndex: 0, serverStepId: "server-0", syncStatus: "synced" }),
        step({ id: "step-4", stepIndex: 4, serverStepId: "server-4", syncStatus: "synced" }),
        step({ id: "step-7", stepIndex: 7 }),
        step({ id: "step-9", stepIndex: 9 }),
      ];
      const { drainer, pusher } = setup({ steps });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pusher.pushStep.mock.calls.map(([input]) => input.step.id)).toEqual([
        "step-7",
        "step-9",
      ]);
      expect(pusher.pushStep.mock.calls.map(([input]) => input.insertAfterStepId)).toEqual([
        undefined,
        undefined,
      ]);
    });

    test("anchors a retried step before a step the server already has", async () => {
      const steps = [
        step({ id: "step-0", stepIndex: 0, serverStepId: "server-0", syncStatus: "synced" }),
        step({ id: "step-5", stepIndex: 5 }),
        step({ id: "step-8", stepIndex: 8, serverStepId: "server-8", syncStatus: "synced" }),
      ];
      const { drainer, pusher } = setup({ steps });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pusher.pushStep).toHaveBeenCalledWith(
        expect.objectContaining({
          step: expect.objectContaining({ id: "step-5" }),
          insertAfterStepId: "server-0",
        }),
      );
    });
  });

  describe("retries", () => {
    test("retries a failed step up to the capped attempt count and then leaves it failed", async () => {
      const pushStep = vi.fn<PushStep>().mockRejectedValue(new Error("network down"));
      const { drainer, repository, onStepFailed } = setup({ pushStep });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pushStep).toHaveBeenCalledTimes(3);
      expect(repository.markStepFailed).toHaveBeenCalledTimes(3);
      expect(onStepFailed).toHaveBeenCalledTimes(3);
      expect(drainer.getState().lastError).toBe("network down");
    });

    test("stops retrying after a successful retry", async () => {
      const pushStep = vi
        .fn<PushStep>()
        .mockRejectedValueOnce(new Error("transient"))
        .mockResolvedValue(undefined);
      const { drainer, repository, onDrainCompleted } = setup({ pushStep });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pushStep).toHaveBeenCalledTimes(2);
      expect(repository.markStepFailed).toHaveBeenCalledTimes(1);
      expect(onDrainCompleted).toHaveBeenCalled();
    });

    test("swallows a rejecting completion handler", async () => {
      const onDrainCompleted = vi
        .fn<() => Promise<void>>()
        .mockRejectedValue(new Error("handler failed"));
      const log = vi.fn<(message: string, details?: Record<string, unknown>) => void>();
      const { drainer } = setup({ onDrainCompleted, log });

      await drainer.drainAll();
      await waitForIdle(drainer);

      await vi.waitFor(() =>
        expect(log).toHaveBeenCalledWith("[background] Drain completion handler failed", {
          error: "handler failed",
        }),
      );
    });
  });

  describe("auth and user gating", () => {
    test("pauses and keeps data when nobody is signed in", async () => {
      const { drainer, auth, pusher, onAuthLost, onDrainCompleted } = setup({ userId: null });

      await drainer.drainAll();

      expect(pusher.pushStep).not.toHaveBeenCalled();
      expect(onAuthLost).toHaveBeenCalledTimes(1);
      expect(onDrainCompleted).not.toHaveBeenCalled();
      expect(drainer.getState().isPaused).toBe(true);
      expect(auth.invalidate).toHaveBeenCalled();

      await drainer.drainAll();

      expect(onAuthLost).toHaveBeenCalledTimes(1);
    });

    test("propagates a transient auth error from drainAll without pausing", async () => {
      const { drainer, auth, onAuthLost, lifecycleStore } = setup();
      const error = new Error("network down");
      auth.getUserId.mockRejectedValue(error);

      await expect(drainer.drainAll()).rejects.toBe(error);

      expect(onAuthLost).not.toHaveBeenCalled();
      expect(drainer.getState().isPaused).toBe(false);
      expect(auth.invalidate).not.toHaveBeenCalled();
      expect(lifecycleStore.patch).not.toHaveBeenCalled();
    });

    test("retries a transient auth error in the queue without pausing or signing out", async () => {
      const { drainer, auth, pusher, onAuthLost, lifecycleStore } = setup();
      auth.getUserId.mockRejectedValue(new Error("network down"));

      await drainer.kick();
      await waitForIdle(drainer);

      expect(auth.getUserId).toHaveBeenCalledTimes(3);
      expect(onAuthLost).not.toHaveBeenCalled();
      expect(drainer.getState().isPaused).toBe(false);
      expect(lifecycleStore.patch).not.toHaveBeenCalled();

      auth.getUserId.mockResolvedValue("user-1");
      await drainer.kick();
      await waitForIdle(drainer);

      expect(pusher.pushStep).toHaveBeenCalledTimes(1);
    });

    test("skips sessions owned by another user", async () => {
      const { drainer, pusher, auth } = setup({ userId: "user-2" });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(auth.getUserId).toHaveBeenCalled();
      expect(pusher.ensureGuide).not.toHaveBeenCalled();
      expect(pusher.pushStep).not.toHaveBeenCalled();
    });

    test("pauses on a 401 from the API instead of retrying the step", async () => {
      const pushStep = vi.fn<PushStep>().mockRejectedValue(createApiError(401));
      const { drainer, onAuthLost, repository, onDrainCompleted } = setup({ pushStep });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pushStep).toHaveBeenCalledTimes(1);
      expect(onAuthLost).toHaveBeenCalledTimes(1);
      expect(onDrainCompleted).not.toHaveBeenCalled();
      expect(repository.markStepFailed).not.toHaveBeenCalled();
      expect(drainer.getState().isPaused).toBe(true);
    });

    test("resumes draining once the user is signed in again", async () => {
      const first = setup({ userId: null });
      await first.drainer.drainAll();
      expect(first.drainer.getState().isPaused).toBe(true);

      first.auth.getUserId.mockResolvedValue("user-1");
      await first.drainer.drainAll();
      await waitForIdle(first.drainer);

      expect(first.drainer.getState().isPaused).toBe(false);
      expect(first.pusher.pushStep).toHaveBeenCalledTimes(1);
      expect(first.lifecycleStore.patch).toHaveBeenCalledWith({ isSignedOut: false });
    });
  });

  describe("deleted guides", () => {
    test.each([404, 409])(
      "discards the session on a %s and never recreates the guide",
      async (status) => {
        const pushStep = vi.fn<PushStep>().mockRejectedValue(createApiError(status));
        const { drainer, repository, pusher, onGuideGone, onStepFailed } = setup({ pushStep });

        await drainer.drainAll();
        await waitForIdle(drainer);

        expect(repository.deleteSessionData).toHaveBeenCalledWith("session-1");
        expect(onGuideGone).toHaveBeenCalledWith(expect.objectContaining({ id: "session-1" }));
        expect(onStepFailed).not.toHaveBeenCalled();
        expect(pushStep).toHaveBeenCalledTimes(1);

        await drainer.drainAll();
        await waitForIdle(drainer);

        expect(pusher.ensureGuide).toHaveBeenCalledTimes(1);
        expect(pushStep).toHaveBeenCalledTimes(1);
        expect(onGuideGone).toHaveBeenCalledTimes(1);
      },
    );
  });

  describe("kick", () => {
    test("queues the live session from the lifecycle", async () => {
      const { drainer, pusher } = setup();

      await drainer.kick();
      await waitForIdle(drainer);

      expect(pusher.pushStep).toHaveBeenCalledTimes(1);
    });

    test("does not queue while paused", async () => {
      const { drainer, auth, pusher } = setup({ userId: null });

      await drainer.drainAll();
      await drainer.kick();

      expect(auth.getUserId).toHaveBeenCalledTimes(1);
      expect(pusher.pushStep).not.toHaveBeenCalled();
    });

    test("re-drains when new work arrives while a session is in flight", async () => {
      const started = deferred();
      const release = deferred();
      const pushStep = vi.fn<PushStep>(async () => {
        started.resolve();
        await release.promise;
      });
      const { drainer } = setup({ pushStep });

      void drainer.kick();
      await started.promise;
      void drainer.kick();
      drainer.kickSession("session-1");
      release.resolve();
      await waitForIdle(drainer);

      expect(pushStep.mock.calls.length).toBeGreaterThanOrEqual(2);
    });

    test("drains a step appended mid-drain without another kick", async () => {
      const second = step({ id: "step-2", stepIndex: 1 });
      const context = setup({ steps: [step({ id: "step-1", stepIndex: 0 })] });
      context.pusher.pushStep.mockImplementation(async ({ step: pushed }) => {
        context.markStoredStepSynced(pushed.id);
        if (pushed.id === "step-1") {
          context.appendStoredStep(second);
        }
      });

      await context.drainer.drainAll();
      await waitForIdle(context.drainer);

      expect(context.pusher.pushStep.mock.calls.map(([input]) => input.step.id)).toEqual([
        "step-1",
        "step-2",
      ]);
    });

    test("treats a screenshot-pending step as an ordered barrier", async () => {
      const pending = step({ id: "step-1", stepIndex: 0, screenshotState: "pending" });
      const later = step({ id: "step-2", stepIndex: 1 });
      const context = setup({ steps: [pending, later] });

      await context.drainer.drainAll();
      await waitForIdle(context.drainer);

      expect(context.pusher.pushStep).not.toHaveBeenCalled();

      context.setScreenshotState("step-1", "ready");
      await context.drainer.kick();
      await waitForIdle(context.drainer);

      expect(context.pusher.pushStep.mock.calls.map(([input]) => input.step.id)).toEqual([
        "step-1",
        "step-2",
      ]);
    });

    test("treats an active typing step as an ordered barrier", async () => {
      const typing = step({ id: "step-1", stepIndex: 0, typingActive: true });
      const later = step({ id: "step-2", stepIndex: 1 });
      const context = setup({ steps: [typing, later] });

      await context.drainer.drainAll();
      await waitForIdle(context.drainer);

      expect(context.pusher.pushStep).not.toHaveBeenCalled();

      context.setTypingActive("step-1", false);
      await context.drainer.kick();
      await waitForIdle(context.drainer);

      expect(context.pusher.pushStep.mock.calls.map(([input]) => input.step.id)).toEqual([
        "step-1",
        "step-2",
      ]);
    });

    test("keeps a dirty session queued while paused", async () => {
      const { drainer, pusher } = setup();

      drainer.pause();
      drainer.kickSession("session-1");

      expect(pusher.pushStep).not.toHaveBeenCalled();
      expect(drainer.getState().isPaused).toBe(true);

      await drainer.resume();
      await waitForIdle(drainer);

      expect(pusher.pushStep).toHaveBeenCalledTimes(1);
    });
  });

  describe("countOutstanding", () => {
    test("returns zero when the outbox is idle", async () => {
      const steps = [
        step({ id: "step-0", syncStatus: "synced" }),
        step({ id: "step-1", stepIndex: 1, syncStatus: "failed" }),
      ];
      const { drainer, deleter } = setup({ steps });

      await expect(drainer.countOutstanding()).resolves.toBe(0);
      expect(deleter.countPendingDeletions).toHaveBeenCalledWith("user-1");
    });

    test("counts uploads plus pending server deletions", async () => {
      const steps = [
        step({ id: "step-0", syncStatus: "pending" }),
        step({ id: "step-1", stepIndex: 1, syncStatus: "uploading" }),
        step({ id: "step-2", stepIndex: 2, syncStatus: "failed" }),
      ];
      const { drainer } = setup({ steps, pendingDeletions: 2 });

      await expect(drainer.countOutstanding()).resolves.toBe(4);
    });

    test("counts retained sessions when signed out so the alarm keeps waking", async () => {
      const { drainer, repository } = setup({ userId: null });

      await expect(drainer.countOutstanding()).resolves.toBe(1);
      expect(repository.listSessions).toHaveBeenCalled();
    });

    test("loads session counts in parallel when signed out", async () => {
      const first = session({ id: "session-1" });
      const second = session({ id: "session-2", clientGuideId: "client-guide-2" });
      const { drainer, repository } = setup({ userId: null });
      const gate = deferred();

      repository.listSessions.mockResolvedValue([first, second]);
      repository.getCounts.mockImplementation(async () => {
        await gate.promise;
        return emptyOutboxCounts;
      });

      const pending = drainer.countOutstanding();
      await vi.waitFor(() => expect(repository.getCounts).toHaveBeenCalledTimes(2));
      gate.resolve();

      await expect(pending).resolves.toBe(0);
    });
  });

  describe("deletions", () => {
    test("queues sessions that only hold a pending server delete", async () => {
      const deleted = step({
        id: "step-9",
        stepIndex: 9,
        syncStatus: "deleted",
        serverStepId: "server-9",
      });
      const { drainer, deleter, pusher, repository } = setup({ steps: [deleted] });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(repository.listSessionsByUserId).toHaveBeenCalledWith("user-1");
      expect(deleter.pushDeletion).toHaveBeenCalledWith(deleted);
      expect(pusher.ensureGuide).not.toHaveBeenCalled();
      expect(pusher.pushStep).not.toHaveBeenCalled();
    });

    test("leaves a failed delete for the next drain instead of looping in one", async () => {
      const deleted = step({
        id: "step-9",
        stepIndex: 9,
        syncStatus: "deleted",
        serverStepId: "server-9",
      });
      const pushDeletion = vi.fn<PushDeletion>().mockResolvedValue("retrying");
      const { drainer, onDrainCompleted } = setup({ steps: [deleted], pushDeletion });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pushDeletion).toHaveBeenCalledTimes(1);
      expect(onDrainCompleted).toHaveBeenCalled();

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pushDeletion).toHaveBeenCalledTimes(2);
    });

    test("pauses when a delete hits an auth failure", async () => {
      const deleted = step({
        id: "step-9",
        stepIndex: 9,
        syncStatus: "deleted",
        serverStepId: "server-9",
      });
      const pushDeletion = vi
        .fn<PushDeletion>()
        .mockRejectedValue(new OutboxPermanentError("auth", "Unauthorized"));
      const { drainer, onAuthLost, onDrainCompleted } = setup({ steps: [deleted], pushDeletion });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pushDeletion).toHaveBeenCalledTimes(1);
      expect(onAuthLost).toHaveBeenCalledTimes(1);
      expect(onDrainCompleted).not.toHaveBeenCalled();
      expect(drainer.getState().isPaused).toBe(true);
    });

    test("pushes uploads and deletions for the same session", async () => {
      const pending = step({ id: "step-1", stepIndex: 1 });
      const deleted = step({
        id: "step-0",
        stepIndex: 0,
        syncStatus: "deleted",
        serverStepId: "server-0",
      });
      const { drainer, pusher, deleter } = setup({ steps: [deleted, pending] });

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pusher.pushStep).toHaveBeenCalledTimes(1);
      expect(deleter.pushDeletion).toHaveBeenCalledWith(deleted);
    });
  });

  describe("guide failures", () => {
    test("marks steps failed and retries when the guide cannot be resolved", async () => {
      const { drainer, pusher, repository } = setup();
      pusher.ensureGuide.mockRejectedValue(new Error("Local session has no guide to upload to"));

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(repository.markStepFailed).toHaveBeenCalledTimes(3);
      expect(drainer.getState().lastError).toBe("Local session has no guide to upload to");
    });

    test("treats a permanent auth error from the guide lookup as a pause", async () => {
      const { drainer, pusher, onAuthLost, repository } = setup();
      pusher.ensureGuide.mockRejectedValue(new OutboxPermanentError("auth", "Unauthorized"));

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(onAuthLost).toHaveBeenCalledTimes(1);
      expect(repository.markStepFailed).not.toHaveBeenCalled();
      expect(drainer.getState().isPaused).toBe(true);
    });

    test("keeps captures when the session has no guide", async () => {
      const { drainer, pusher, repository } = setup();
      pusher.ensureGuide.mockRejectedValue(
        new OutboxPermanentError("guide-required", "Guide is missing"),
      );

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(repository.markStepFailed).toHaveBeenCalledTimes(1);
      expect(repository.deleteSessionData).not.toHaveBeenCalled();
      expect(drainer.getState().lastError).toBe("Guide is missing");
    });
  });

  describe("step conflicts", () => {
    test("fails the conflicting step and continues with the rest", async () => {
      const { drainer, pusher, repository } = setup({
        steps: [step(), step({ id: "step-2", stepIndex: 1 })],
      });
      pusher.pushStep
        .mockRejectedValueOnce(new OutboxPermanentError("step-conflict", "Step conflicts"))
        .mockResolvedValueOnce(undefined);

      await drainer.drainAll();
      await waitForIdle(drainer);

      expect(pusher.pushStep).toHaveBeenCalledTimes(2);
      expect(repository.markStepFailed.mock.calls[0]?.slice(0, 2)).toEqual([
        "step-1",
        "Step conflicts",
      ]);
      expect(repository.deleteSessionData).not.toHaveBeenCalled();
    });
  });
});
