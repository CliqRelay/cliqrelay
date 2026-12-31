import { beforeEach, describe, expect, test, vi } from "vitest";

import { ApiError } from "@repo/api-client";

import { createSessionManager } from "./session-manager";
import {
  type LocalSession,
  type LocalStep,
  type OutboxLifecycle,
  type RecordingLifecycleStore,
  type SidePanelCommand,
} from "@/models";
import type { GetSettings, UpdateSettings } from "@/services/settings";

const NOW = new Date().toISOString();

const smartBlur = {
  enabled: false,
  presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
};
const settings = {
  smartBlur,
};
const updatedSettings = {
  smartBlur: {
    enabled: true,
    presets: { emailAddresses: true, phoneNumbers: false, apiKeys: true },
  },
};
const noPresetsSettings = {
  smartBlur: {
    enabled: true,
    presets: { emailAddresses: false, phoneNumbers: false, apiKeys: false },
  },
};

const { apiMock, authulaMock } = vi.hoisted(() => ({
  apiMock: {
    guides: {
      createGuide: vi.fn(),
      deleteGuide: vi.fn(),
    },
  },
  authulaMock: {
    core: { getMe: vi.fn() },
  },
}));

vi.mock("@repo/api-client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@repo/api-client")>();
  return { ...actual, api: apiMock };
});
vi.mock("@/lib/authula-client", () => ({ authulaClient: authulaMock }));
vi.mock("@/lib/active-team", () => ({ getActiveTeamId: async () => "team-1" }));
vi.mock("@/lib/csrf", () => ({ withCsrf: async () => ({}) }));

type SessionManagerDeps = Parameters<typeof createSessionManager>[0];

const session = (overrides: Partial<LocalSession> = {}): LocalSession => ({
  id: "session-1",
  userId: "user-1",
  guideId: "guide-1",
  clientGuideId: "client-guide-1",
  startedAt: NOW,
  lastActivityAt: NOW,
  nextStepIndex: 2,
  ...overrides,
});

const step = (overrides: Partial<LocalStep> = {}): LocalStep => ({
  id: "step-1",
  sessionId: "session-1",
  guideId: "guide-1",
  stepIndex: 0,
  kind: "interaction",
  action: "click",
  url: "https://example.com",
  capturedAt: NOW,
  syncStatus: "pending",
  retryCount: 0,
  createdAt: NOW,
  updatedAt: NOW,
  ...overrides,
});

const createLifecycleStore = (initial: OutboxLifecycle) => {
  let value = initial;

  const get = vi.fn<RecordingLifecycleStore["get"]>().mockImplementation(async () => value);
  const set = vi.fn<RecordingLifecycleStore["set"]>().mockImplementation(async (next) => {
    value = next;
  });
  const patch = vi.fn<RecordingLifecycleStore["patch"]>().mockImplementation(async (changes) => {
    value = { ...value, ...changes };
    return value;
  });

  const store: RecordingLifecycleStore = { get, set, patch };

  return { store, read: () => value };
};

type SetupOptions = {
  lifecycle?: OutboxLifecycle;
  activeSession?: LocalSession;
  userId?: string | null;
  failedRetried?: number;
  activeTab?: { tabId: number; title: string; url: string; windowId: number };
  pickMode?: boolean;
  getActiveTab?: () => Promise<
    { tabId: number; title: string; url: string; windowId: number } | undefined
  >;
};

const defaultActiveTab = {
  tabId: 7,
  title: "Angular",
  url: "https://angular.dev",
  windowId: 1,
};

const setup = ({
  lifecycle = { status: "stopped", sessionId: "session-1", isSignedOut: false },
  activeSession = session(),
  userId = "user-1",
  failedRetried = 2,
  activeTab = defaultActiveTab,
  pickMode = false,
  getActiveTab = async () => activeTab,
}: SetupOptions = {}) => {
  let pickModeValue = pickMode;
  const smartBlurPickModeStore: NonNullable<SessionManagerDeps["smartBlurPickModeStore"]> = {
    get: vi.fn().mockImplementation(async () => pickModeValue),
    set: vi.fn().mockImplementation(async (enabled: boolean) => {
      pickModeValue = enabled;
    }),
    watch: vi.fn(() => () => {}),
  };
  const { store: lifecycleStore, read: readLifecycle } = createLifecycleStore(lifecycle);

  const recording: SessionManagerDeps["recording"] = {
    getSnapshot: vi
      .fn<SessionManagerDeps["recording"]["getSnapshot"]>()
      .mockReturnValue({ status: "idle" }),
    start: vi
      .fn<SessionManagerDeps["recording"]["start"]>()
      .mockReturnValue({ status: "recording" }),
    pause: vi.fn<SessionManagerDeps["recording"]["pause"]>().mockReturnValue({ status: "paused" }),
    resume: vi
      .fn<SessionManagerDeps["recording"]["resume"]>()
      .mockReturnValue({ status: "recording" }),
    stop: vi.fn<SessionManagerDeps["recording"]["stop"]>().mockReturnValue({ status: "stopped" }),
    restore: vi
      .fn<SessionManagerDeps["recording"]["restore"]>()
      .mockImplementation((status) => ({ status })),
  };

  const finalizeTypingSteps = vi
    .fn<SessionManagerDeps["repository"]["finalizeTypingSteps"]>()
    .mockResolvedValue(0);

  const repository: SessionManagerDeps["repository"] = {
    getSession: vi
      .fn<SessionManagerDeps["repository"]["getSession"]>()
      .mockResolvedValue(activeSession),
    createSession: vi
      .fn<SessionManagerDeps["repository"]["createSession"]>()
      .mockImplementation(async (input) =>
        session({ userId: input.userId, guideId: input.guideId }),
      ),
    updateSession: vi
      .fn<SessionManagerDeps["repository"]["updateSession"]>()
      .mockResolvedValue(activeSession),
    setSessionGuideId: vi
      .fn<SessionManagerDeps["repository"]["setSessionGuideId"]>()
      .mockResolvedValue(activeSession),
    listSessions: vi
      .fn<SessionManagerDeps["repository"]["listSessions"]>()
      .mockResolvedValue([activeSession]),
    listSteps: vi.fn<SessionManagerDeps["repository"]["listSteps"]>().mockResolvedValue([]),
    deleteSessionData: vi
      .fn<SessionManagerDeps["repository"]["deleteSessionData"]>()
      .mockResolvedValue({ sessions: 1, steps: 1, blobs: 1 }),
    finalizeTypingSteps,
    flushSessionIfSettled: vi
      .fn<SessionManagerDeps["repository"]["flushSessionIfSettled"]>()
      .mockResolvedValue({ sessions: 1, steps: 0, blobs: 0 }),
    discardForUser: vi
      .fn<SessionManagerDeps["repository"]["discardForUser"]>()
      .mockResolvedValue({ sessions: 1, steps: 1, blobs: 1 }),
  };

  const drainer: SessionManagerDeps["drainer"] = {
    kick: vi.fn<SessionManagerDeps["drainer"]["kick"]>().mockResolvedValue(undefined),
    kickSession: vi.fn<SessionManagerDeps["drainer"]["kickSession"]>(),
    drainAll: vi.fn<SessionManagerDeps["drainer"]["drainAll"]>().mockResolvedValue(undefined),
    pause: vi.fn<SessionManagerDeps["drainer"]["pause"]>(),
  };
  const deleter: SessionManagerDeps["deleter"] = {
    deleteStep: vi.fn<SessionManagerDeps["deleter"]["deleteStep"]>().mockResolvedValue("removed"),
    deleteGuide: vi.fn<SessionManagerDeps["deleter"]["deleteGuide"]>().mockResolvedValue("deleted"),
  };
  const scheduler: SessionManagerDeps["scheduler"] = {
    start: vi.fn<SessionManagerDeps["scheduler"]["start"]>().mockResolvedValue(undefined),
    sync: vi.fn<SessionManagerDeps["scheduler"]["sync"]>().mockResolvedValue("stopped"),
  };
  const auth: SessionManagerDeps["auth"] = {
    getUserId: vi.fn<SessionManagerDeps["auth"]["getUserId"]>().mockResolvedValue(userId),
  };
  const stepState: SessionManagerDeps["stepState"] = {
    retryFailedSteps: vi
      .fn<SessionManagerDeps["stepState"]["retryFailedSteps"]>()
      .mockResolvedValue(failedRetried),
    discardUnsyncedSteps: vi
      .fn<SessionManagerDeps["stepState"]["discardUnsyncedSteps"]>()
      .mockResolvedValue(0),
  };
  const badge: SessionManagerDeps["badge"] = {
    refresh: vi.fn<SessionManagerDeps["badge"]["refresh"]>().mockResolvedValue(undefined),
  };
  const getSettings = vi.fn<GetSettings>().mockResolvedValue(settings);
  const updateSettings = vi.fn<UpdateSettings>().mockResolvedValue(updatedSettings);

  const pendingFrame = {
    clearAll: vi.fn().mockResolvedValue(undefined),
  };
  const stream = {
    start: vi.fn().mockResolvedValue(true),
    stop: vi.fn().mockResolvedValue(undefined),
  };
  const flushPendingNavigation = vi.fn().mockResolvedValue(undefined);
  const clearDedupe = vi.fn();

  const manager = createSessionManager({
    recording,
    lifecycleStore,
    repository,
    getSettings,
    updateSettings,
    drainer,
    deleter,
    scheduler,
    auth,
    stepState,
    badge,
    getActiveTab,
    pendingFrame,
    stream,
    smartBlurPickModeStore,
  });
  manager.setFlushPendingNavigation(flushPendingNavigation);
  manager.setClearDedupe(clearDedupe);

  return {
    manager,
    recording,
    lifecycleStore,
    repository,
    finalizeTypingSteps,
    drainer,
    deleter,
    scheduler,
    auth,
    stepState,
    badge,
    getSettings,
    updateSettings,
    pendingFrame,
    stream,
    flushPendingNavigation,
    clearDedupe,
    readLifecycle,
    smartBlurPickModeStore,
    readPickMode: () => pickModeValue,
  };
};

const command = (overrides: Partial<SidePanelCommand>): SidePanelCommand => ({
  type: "cliqrelay.sidepanel-command",
  command: "dismiss_step",
  ...overrides,
});

describe("session manager commands", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    authulaMock.core.getMe.mockResolvedValue({ user: { id: "user-1" } });
    apiMock.guides.createGuide.mockResolvedValue({ guide: { id: "guide-created" } });
    apiMock.guides.deleteGuide.mockResolvedValue({});
  });

  describe("recording", () => {
    test("start creates the guide, starts recording, arms the alarm and drains", async () => {
      const { manager, recording, scheduler, drainer, readLifecycle } = setup({
        lifecycle: {
          status: "idle",
          isSignedOut: false,
          pendingStart: {
            clientGuideId: "client-guide-1",
            startedAt: NOW,
            userId: "user-1",
            teamId: "team-1",
          },
        },
      });

      await manager.handleSidePanelCommand(command({ command: "start_recording" }));

      expect(apiMock.guides.createGuide).toHaveBeenCalledWith(
        expect.objectContaining({ clientGuideId: "client-guide-1", teamId: "team-1" }),
        {},
      );
      expect(recording.start).toHaveBeenCalled();
      expect(scheduler.start).toHaveBeenCalled();
      expect(drainer.drainAll).toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "recording", sessionId: "session-1" });
    });

    test("creates the guide with a favicon logo from the active tab", async () => {
      const { manager } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
        activeTab: { tabId: 7, title: "Angular", url: "https://angular.dev", windowId: 2 },
      });

      await manager.handleSidePanelCommand(command({ command: "start_recording" }));

      expect(apiMock.guides.createGuide).toHaveBeenCalledWith(
        expect.objectContaining({
          metadata: {
            logo: {
              url: "https://favicon.example.com/angular.dev?larger=true&throw-error-on-404=true",
            },
          },
        }),
        {},
      );
    });

    test("pins the active tab when recording starts", async () => {
      const { manager, readLifecycle } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
        activeTab: { tabId: 7, title: "Angular", url: "https://angular.dev", windowId: 2 },
      });

      await manager.handleSidePanelCommand(command({ command: "start_recording" }));

      expect(readLifecycle()).toMatchObject({
        tabId: 7,
        pinnedTab: {
          tabId: 7,
          windowId: 2,
          title: "Angular",
          url: "https://angular.dev",
          isActive: true,
          isBlocked: false,
        },
      });
    });

    test("starts the offscreen stream with the stream id from the start command", async () => {
      const { manager, stream } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(
        command({ command: "start_recording", streamId: "stream-1" }),
      );

      expect(stream.start).toHaveBeenCalledWith("stream-1", 7);
    });

    test("starts recording when the offscreen stream fails", async () => {
      const { manager, recording, stream } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
      });
      stream.start.mockResolvedValue(false);

      await expect(
        manager.handleSidePanelCommand(
          command({ command: "start_recording", streamId: "stream-1" }),
        ),
      ).resolves.toBeUndefined();

      expect(recording.start).toHaveBeenCalled();
    });

    test("clears navigation dedupe when a new recording starts", async () => {
      const { manager, clearDedupe } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(command({ command: "start_recording" }));

      expect(clearDedupe).toHaveBeenCalledTimes(1);
    });

    test("rejects a restricted page before creating the guide", async () => {
      const { manager, recording, readLifecycle } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
        activeTab: { tabId: 7, title: "Settings", url: "chrome://settings", windowId: 1 },
      });

      await expect(
        manager.handleSidePanelCommand(command({ command: "start_recording" })),
      ).rejects.toThrow("Capturing is not available on this page");

      expect(apiMock.guides.createGuide).not.toHaveBeenCalled();
      expect(recording.start).not.toHaveBeenCalled();
      expect(readLifecycle().tabId).toBeUndefined();
    });

    test("rejects a start without an active tab", async () => {
      const { manager, recording } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
        getActiveTab: async () => undefined,
      });

      await expect(
        manager.handleSidePanelCommand(command({ command: "start_recording" })),
      ).rejects.toThrow("Open a normal web page");

      expect(apiMock.guides.createGuide).not.toHaveBeenCalled();
      expect(recording.start).not.toHaveBeenCalled();
    });

    test("marks the lifecycle signed out when the guide cannot be created without auth", async () => {
      const { manager, recording, drainer, readLifecycle } = setup({
        lifecycle: {
          status: "idle",
          isSignedOut: false,
          pendingStart: { clientGuideId: "client-guide-1", startedAt: NOW },
        },
      });
      apiMock.guides.createGuide.mockRejectedValue(
        new ApiError("Unauthorized", 401, {}, new Headers()),
      );

      await expect(
        manager.handleSidePanelCommand(command({ command: "start_recording" })),
      ).rejects.toThrow("Unauthorized");

      expect(recording.start).not.toHaveBeenCalled();
      expect(drainer.pause).toHaveBeenCalled();
      expect(readLifecycle().isSignedOut).toBe(true);
    });

    test("stop flushes pending navigation before clearing frames", async () => {
      const {
        manager,
        recording,
        repository,
        drainer,
        scheduler,
        pendingFrame,
        stream,
        flushPendingNavigation,
        readLifecycle,
      } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", tabId: 7, isSignedOut: false },
      });

      await manager.handleSidePanelCommand(command({ command: "stop_recording" }));

      expect(recording.stop).toHaveBeenCalled();
      expect(repository.finalizeTypingSteps).toHaveBeenCalledWith("session-1");
      expect(flushPendingNavigation).toHaveBeenCalledWith(7);
      expect(flushPendingNavigation.mock.invocationCallOrder[0]).toBeLessThan(
        pendingFrame.clearAll.mock.invocationCallOrder[0] ?? 0,
      );
      expect(stream.stop).toHaveBeenCalled();
      expect(repository.updateSession).toHaveBeenCalledWith("session-1", {
        stoppedAt: expect.any(String),
      });
      expect(repository.flushSessionIfSettled).toHaveBeenCalledWith("session-1");
      expect(drainer.kick).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
      expect(pendingFrame.clearAll).toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({
        status: "stopped",
        tabId: undefined,
        pinnedTab: undefined,
      });
    });

    test("pause flushes pending navigation before clearing frames", async () => {
      const { manager, repository, pendingFrame, flushPendingNavigation } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", tabId: 7, isSignedOut: false },
      });

      await manager.handleSidePanelCommand(command({ command: "pause_recording" }));

      expect(repository.finalizeTypingSteps).toHaveBeenCalledWith("session-1");
      expect(flushPendingNavigation).toHaveBeenCalledWith(7);
      expect(flushPendingNavigation.mock.invocationCallOrder[0]).toBeLessThan(
        pendingFrame.clearAll.mock.invocationCallOrder[0] ?? 0,
      );
    });

    test("stop finalizes typing after the lifecycle stops recording", async () => {
      const { manager, finalizeTypingSteps, readLifecycle } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", tabId: 7, isSignedOut: false },
      });
      const statuses: string[] = [];
      finalizeTypingSteps.mockImplementation(async () => {
        statuses.push(readLifecycle().status);
        return 0;
      });

      await manager.handleSidePanelCommand(command({ command: "stop_recording" }));

      expect(statuses).toEqual(["stopped"]);
    });

    test("pause finalizes typing after the lifecycle pauses recording", async () => {
      const { manager, finalizeTypingSteps, readLifecycle } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", tabId: 7, isSignedOut: false },
      });
      const statuses: string[] = [];
      finalizeTypingSteps.mockImplementation(async () => {
        statuses.push(readLifecycle().status);
        return 0;
      });

      await manager.handleSidePanelCommand(command({ command: "pause_recording" }));

      expect(statuses).toEqual(["paused"]);
    });

    test("pause stops the stream and resume restarts it", async () => {
      const { manager, recording, pendingFrame, stream, readLifecycle } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(command({ command: "pause_recording" }));
      expect(recording.pause).toHaveBeenCalled();
      expect(pendingFrame.clearAll).toHaveBeenCalled();
      expect(stream.stop).toHaveBeenCalled();
      expect(readLifecycle().status).toBe("paused");

      await manager.handleSidePanelCommand(
        command({ command: "resume_recording", streamId: "stream-2" }),
      );
      expect(recording.resume).toHaveBeenCalled();
      expect(stream.start).toHaveBeenCalledWith("stream-2", 7);
      expect(readLifecycle().status).toBe("recording");
    });

    test("starts the stream before resuming the session", async () => {
      const { manager, stream, lifecycleStore } = setup({
        lifecycle: { status: "paused", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(
        command({ command: "resume_recording", streamId: "stream-2" }),
      );

      const resumePatchOrder = vi.mocked(lifecycleStore.patch).mock.invocationCallOrder.at(-1) ?? 0;

      expect(stream.start.mock.invocationCallOrder[0]).toBeLessThan(resumePatchOrder);
    });

    test("resumes the recording session without a stream when no tab is active", async () => {
      const { manager, recording, stream, readLifecycle } = setup({
        lifecycle: { status: "paused", sessionId: "session-1", isSignedOut: false },
        getActiveTab: async () => undefined,
      });

      await manager.handleSidePanelCommand(
        command({ command: "resume_recording", streamId: "stream-2" }),
      );

      expect(stream.start).not.toHaveBeenCalled();
      expect(recording.resume).toHaveBeenCalled();
      expect(readLifecycle().status).toBe("recording");
    });

    test("stops the stream and keeps the recording paused when resume fails", async () => {
      const { manager, recording, stream, lifecycleStore, readLifecycle } = setup({
        lifecycle: { status: "paused", sessionId: "session-1", isSignedOut: false },
      });
      vi.mocked(lifecycleStore.patch).mockRejectedValueOnce(new Error("resume failed"));

      await expect(
        manager.handleSidePanelCommand(
          command({ command: "resume_recording", streamId: "stream-2" }),
        ),
      ).rejects.toThrow("resume failed");

      expect(stream.start).toHaveBeenCalledWith("stream-2", 7);
      expect(stream.stop).toHaveBeenCalled();
      expect(recording.resume).not.toHaveBeenCalled();
      expect(readLifecycle().status).toBe("paused");
    });
  });

  describe("settings", () => {
    test("returns the stored settings", async () => {
      const { manager, getSettings } = setup();

      await expect(
        manager.handleSidePanelCommand(command({ command: "get_settings" })),
      ).resolves.toEqual(settings);
      expect(getSettings).toHaveBeenCalled();
    });

    test("persists an update and returns the merged settings", async () => {
      const { manager, getSettings, updateSettings } = setup();
      getSettings.mockResolvedValueOnce(settings).mockResolvedValueOnce(updatedSettings);

      await expect(
        manager.handleSidePanelCommand(command({ command: "get_settings" })),
      ).resolves.toEqual(settings);
      await expect(
        manager.handleSidePanelCommand(
          command({
            command: "update_settings",
            payload: {
              smartBlur: updatedSettings.smartBlur,
            },
          }),
        ),
      ).resolves.toEqual(updatedSettings);

      expect(updateSettings).toHaveBeenCalledWith({
        smartBlur: updatedSettings.smartBlur,
      });
      expect(getSettings).toHaveBeenCalledTimes(2);
    });
  });

  describe("dismiss_step", () => {
    test("removes the local step through the deleter and refreshes counts", async () => {
      const { manager, deleter, badge, scheduler } = setup();

      await manager.handleSidePanelCommand(command({ command: "dismiss_step", stepId: "step-1" }));

      expect(deleter.deleteStep).toHaveBeenCalledWith("step-1");
      expect(badge.refresh).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });

    test("ignores a command without a step id", async () => {
      const { manager, deleter } = setup();

      await manager.handleSidePanelCommand(command({ command: "dismiss_step" }));

      expect(deleter.deleteStep).not.toHaveBeenCalled();
    });
  });

  describe("delete_step", () => {
    test("deletes through the local-first deleter and refreshes counts", async () => {
      const { manager, deleter, badge, scheduler } = setup();

      await manager.handleSidePanelCommand(command({ command: "delete_step", stepId: "step-1" }));

      expect(deleter.deleteStep).toHaveBeenCalledWith("step-1");
      expect(badge.refresh).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });
  });

  describe("delete_guide", () => {
    test("stops recording, discards unsynced captures, deletes the server guide and clears the session", async () => {
      const {
        manager,
        recording,
        deleter,
        stepState,
        repository,
        badge,
        scheduler,
        readLifecycle,
      } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(
        command({ command: "delete_guide", guideId: "guide-1" }),
      );

      expect(recording.stop).toHaveBeenCalled();
      expect(stepState.discardUnsyncedSteps).toHaveBeenCalledWith("session-1");
      expect(deleter.deleteGuide).toHaveBeenCalledWith("guide-1");
      expect(repository.deleteSessionData).toHaveBeenCalledWith("session-1");
      expect(readLifecycle()).toMatchObject({
        status: "idle",
        sessionId: undefined,
        pendingStart: undefined,
      });
      expect(badge.refresh).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });

    test("deletes the guide of the local session when no id is sent", async () => {
      const { manager, deleter } = setup();

      await manager.handleSidePanelCommand(command({ command: "delete_guide" }));

      expect(deleter.deleteGuide).toHaveBeenCalledWith("guide-1");
    });

    test("ignores a guide that is not the local session's guide", async () => {
      const { manager, deleter, recording } = setup();

      await manager.handleSidePanelCommand(
        command({ command: "delete_guide", guideId: "some-persisted-guide" }),
      );

      expect(deleter.deleteGuide).not.toHaveBeenCalled();
      expect(recording.stop).not.toHaveBeenCalled();
    });

    test("does nothing when there is no local session", async () => {
      const { manager, deleter, recording } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(
        command({ command: "delete_guide", guideId: "guide-1" }),
      );

      expect(deleter.deleteGuide).not.toHaveBeenCalled();
      expect(recording.stop).not.toHaveBeenCalled();
    });

    test("clears a session that has no guide without calling the API", async () => {
      const { manager, deleter, repository, readLifecycle } = setup({
        activeSession: session({ guideId: null }),
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(command({ command: "delete_guide" }));

      expect(deleter.deleteGuide).not.toHaveBeenCalled();
      expect(repository.deleteSessionData).toHaveBeenCalledWith("session-1");
      expect(readLifecycle()).toMatchObject({ status: "idle", sessionId: undefined });
    });

    test("keeps the stopped session when the server delete fails, then clears it on retry", async () => {
      const { manager, deleter, repository, readLifecycle, badge } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });
      vi.mocked(deleter.deleteGuide).mockRejectedValueOnce(new Error("network down"));

      await expect(
        manager.handleSidePanelCommand(command({ command: "delete_guide", guideId: "guide-1" })),
      ).rejects.toThrow("network down");

      expect(repository.deleteSessionData).not.toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "stopped", sessionId: "session-1" });
      expect(badge.refresh).not.toHaveBeenCalled();

      await manager.handleSidePanelCommand(
        command({ command: "delete_guide", guideId: "guide-1" }),
      );

      expect(deleter.deleteGuide).toHaveBeenCalledTimes(2);
      expect(repository.deleteSessionData).toHaveBeenCalledWith("session-1");
      expect(readLifecycle()).toMatchObject({ status: "idle", sessionId: undefined });
      expect(badge.refresh).toHaveBeenCalled();
    });
  });

  describe("cancel_recording", () => {
    test("stops an empty recording, deletes the local session and clears the lifecycle", async () => {
      const { manager, recording, repository, badge, scheduler, readLifecycle } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(command({ command: "cancel_recording" }));

      expect(recording.stop).toHaveBeenCalled();
      expect(repository.updateSession).toHaveBeenCalledWith("session-1", {
        stoppedAt: expect.any(String),
      });
      expect(apiMock.guides.deleteGuide).toHaveBeenCalledWith("guide-1", {});
      expect(repository.deleteSessionData).toHaveBeenCalledWith("session-1");
      expect(readLifecycle()).toMatchObject({
        status: "idle",
        sessionId: undefined,
        pendingStart: undefined,
      });
      expect(badge.refresh).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });

    test("keeps a recording that already captured steps", async () => {
      const { manager, recording, repository, deleter, readLifecycle } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });
      vi.mocked(repository.listSteps).mockResolvedValue([step()]);

      await manager.handleSidePanelCommand(command({ command: "cancel_recording" }));

      expect(recording.stop).not.toHaveBeenCalled();
      expect(deleter.deleteGuide).not.toHaveBeenCalled();
      expect(repository.deleteSessionData).not.toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "recording", sessionId: "session-1" });
    });

    test("does nothing when no recording is live", async () => {
      const { manager, recording, repository, readLifecycle } = setup({
        lifecycle: { status: "stopped", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(command({ command: "cancel_recording" }));

      expect(recording.stop).not.toHaveBeenCalled();
      expect(repository.listSteps).not.toHaveBeenCalled();
      expect(repository.deleteSessionData).not.toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "stopped", sessionId: "session-1" });
    });
  });

  describe("retry_failed", () => {
    test("retries one session and kicks it", async () => {
      const { manager, stepState, drainer, badge, scheduler } = setup();

      await manager.handleSidePanelCommand(
        command({ command: "retry_failed", sessionId: "session-1" }),
      );

      expect(stepState.retryFailedSteps).toHaveBeenCalledWith({ sessionId: "session-1" });
      expect(drainer.kickSession).toHaveBeenCalledWith("session-1");
      expect(badge.refresh).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });

    test("retries every failed step of the current user and drains", async () => {
      const { manager, stepState, drainer, auth, scheduler } = setup();

      await manager.handleSidePanelCommand(command({ command: "retry_failed" }));

      expect(auth.getUserId).toHaveBeenCalled();
      expect(stepState.retryFailedSteps).toHaveBeenCalledWith({ userId: "user-1" });
      expect(drainer.drainAll).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });

    test("does nothing when signed out", async () => {
      const { manager, stepState, drainer } = setup({ userId: null });

      await manager.handleSidePanelCommand(command({ command: "retry_failed" }));

      expect(stepState.retryFailedSteps).not.toHaveBeenCalled();
      expect(drainer.drainAll).not.toHaveBeenCalled();
    });
  });

  describe("discard_session", () => {
    test("deletes the session and stops it when it is live", async () => {
      const { manager, repository, recording, badge, scheduler, readLifecycle } = setup();

      await manager.handleSidePanelCommand(
        command({ command: "discard_session", sessionId: "session-1" }),
      );

      expect(repository.deleteSessionData).toHaveBeenCalledWith("session-1");
      expect(recording.stop).toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "stopped", sessionId: undefined });
      expect(badge.refresh).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });

    test("leaves an unrelated live session alone", async () => {
      const { manager, recording } = setup({
        lifecycle: { status: "recording", sessionId: "session-2", isSignedOut: false },
      });

      await manager.handleSidePanelCommand(
        command({ command: "discard_session", sessionId: "session-1" }),
      );

      expect(recording.stop).not.toHaveBeenCalled();
    });
  });

  describe("discard_user_data", () => {
    test("clears only the current user's data", async () => {
      const { manager, repository, auth, recording, badge } = setup();

      await manager.handleSidePanelCommand(command({ command: "discard_user_data" }));

      expect(auth.getUserId).toHaveBeenCalled();
      expect(repository.discardForUser).toHaveBeenCalledWith("user-1");
      expect(recording.stop).toHaveBeenCalled();
      expect(badge.refresh).toHaveBeenCalled();
    });

    test("does nothing when signed out", async () => {
      const { manager, repository } = setup({ userId: null });

      await manager.handleSidePanelCommand(command({ command: "discard_user_data" }));

      expect(repository.discardForUser).not.toHaveBeenCalled();
    });
  });

  describe("pinned tab", () => {
    test("re-anchors to the active tab when the pinned tab closes", async () => {
      const { manager, recording, repository, drainer, scheduler, readLifecycle, stream } = setup({
        lifecycle: {
          status: "recording",
          sessionId: "session-1",
          tabId: 7,
          isSignedOut: false,
          pinnedTab: {
            tabId: 7,
            windowId: 1,
            title: "Angular",
            url: "https://angular.dev",
            isActive: true,
            isBlocked: false,
          },
        },
        activeTab: { tabId: 9, title: "Docs", url: "https://react.dev", windowId: 1 },
      });

      await manager.handlePinnedTabRemoved(7);

      expect(recording.stop).not.toHaveBeenCalled();
      expect(repository.finalizeTypingSteps).toHaveBeenCalledWith("session-1");
      expect(stream.stop).toHaveBeenCalled();
      expect(repository.updateSession).not.toHaveBeenCalled();
      expect(drainer.kick).toHaveBeenCalled();
      expect(scheduler.sync).not.toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({
        status: "recording",
        tabId: 9,
        pinnedTab: {
          tabId: 9,
          windowId: 1,
          title: "Docs",
          url: "https://react.dev",
          isActive: true,
          isBlocked: false,
        },
      });
    });

    test("stops the live session when the pinned tab closes and keeps local steps", async () => {
      const { manager, recording, repository, drainer, scheduler, readLifecycle, pendingFrame } =
        setup({
          lifecycle: {
            status: "recording",
            sessionId: "session-1",
            tabId: 7,
            isSignedOut: false,
            pinnedTab: {
              tabId: 7,
              windowId: 1,
              title: "Angular",
              url: "https://angular.dev",
              isActive: true,
              isBlocked: false,
            },
          },
          getActiveTab: async () => undefined,
        });

      await manager.handlePinnedTabRemoved(7);

      expect(recording.stop).toHaveBeenCalled();
      expect(repository.finalizeTypingSteps).toHaveBeenCalledWith("session-1");
      expect(repository.updateSession).toHaveBeenCalledWith("session-1", {
        stoppedAt: expect.any(String),
      });
      expect(repository.deleteSessionData).not.toHaveBeenCalled();
      expect(pendingFrame.clearAll).toHaveBeenCalled();
      expect(drainer.kick).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({
        status: "stopped",
        tabId: undefined,
        pinnedTab: undefined,
      });
    });

    test("stops the live session when the remaining active tab is not capturable", async () => {
      const { manager, recording, pendingFrame, readLifecycle } = setup({
        lifecycle: {
          status: "recording",
          sessionId: "session-1",
          tabId: 7,
          isSignedOut: false,
        },
        activeTab: { tabId: 9, title: "Settings", url: "chrome://settings", windowId: 1 },
      });

      await manager.handlePinnedTabRemoved(7);

      expect(recording.stop).toHaveBeenCalled();
      expect(pendingFrame.clearAll).toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({
        status: "stopped",
        tabId: undefined,
        pinnedTab: undefined,
      });
    });

    test("ignores another tab closing", async () => {
      const { manager, recording } = setup({
        lifecycle: {
          status: "recording",
          sessionId: "session-1",
          tabId: 7,
          isSignedOut: false,
        },
      });

      await manager.handlePinnedTabRemoved(8);

      expect(recording.stop).not.toHaveBeenCalled();
    });

    test("updates the pinned tab snapshot when the tab changes", async () => {
      const { manager, readLifecycle } = setup({
        lifecycle: {
          status: "recording",
          sessionId: "session-1",
          tabId: 7,
          isSignedOut: false,
          pinnedTab: {
            tabId: 7,
            windowId: 1,
            title: "Angular",
            url: "https://angular.dev",
            isActive: true,
            isBlocked: false,
          },
        },
      });

      await manager.handlePinnedTabUpdated(7, { title: "Docs", url: "chrome://settings" });

      expect(readLifecycle().pinnedTab).toMatchObject({
        title: "Docs",
        url: "chrome://settings",
        isBlocked: true,
      });
    });

    test("tracks activation only in the pinned tab's window", async () => {
      const { manager, readLifecycle } = setup({
        lifecycle: {
          status: "recording",
          sessionId: "session-1",
          tabId: 7,
          isSignedOut: false,
          pinnedTab: {
            tabId: 7,
            windowId: 1,
            title: "Angular",
            url: "https://angular.dev",
            isActive: true,
            isBlocked: false,
          },
        },
      });

      await manager.handleTabActivated(9, 2);
      expect(readLifecycle().pinnedTab?.isActive).toBe(true);

      await manager.handleTabActivated(9, 1);
      expect(readLifecycle().pinnedTab?.isActive).toBe(false);

      await manager.handleTabActivated(7, 1);
      expect(readLifecycle().pinnedTab?.isActive).toBe(true);
    });
  });

  describe("auth expiry", () => {
    test("stops recording, keeps local data and pauses the drainer once", async () => {
      const { manager, recording, drainer, badge, scheduler, readLifecycle, repository } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSessionExpired();
      await manager.handleSessionExpired();

      expect(recording.stop).toHaveBeenCalledTimes(1);
      expect(repository.finalizeTypingSteps).toHaveBeenCalledWith("session-1");
      expect(drainer.pause).toHaveBeenCalledTimes(1);
      expect(badge.refresh).toHaveBeenCalledTimes(1);
      expect(scheduler.sync).toHaveBeenCalledTimes(1);
      expect(repository.deleteSessionData).not.toHaveBeenCalled();
      expect(repository.discardForUser).not.toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "stopped", isSignedOut: true });
    });

    test("keeps a stopped session stopped and only flags the sign-out", async () => {
      const { manager, recording, drainer, readLifecycle } = setup({
        lifecycle: { status: "stopped", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSessionExpired();

      expect(recording.stop).not.toHaveBeenCalled();
      expect(drainer.pause).toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "stopped", isSignedOut: true });
    });

    test("resumes draining when recording starts again after a sign-out", async () => {
      const { manager, drainer, readLifecycle } = setup({
        lifecycle: { status: "stopped", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleSessionExpired();
      expect(readLifecycle().isSignedOut).toBe(true);
      expect(drainer.pause).toHaveBeenCalled();

      await manager.handleSidePanelCommand(command({ command: "start_recording" }));

      expect(readLifecycle()).toMatchObject({ status: "recording", isSignedOut: false });
      expect(drainer.drainAll).toHaveBeenCalled();
    });
  });

  describe("pending frame teardown", () => {
    const recordingLifecycle = (overrides: Partial<OutboxLifecycle> = {}): OutboxLifecycle => ({
      status: "recording",
      sessionId: "session-1",
      tabId: 7,
      isSignedOut: false,
      ...overrides,
    });

    test("clears on start, session expiry, guide loss, discard and cancel", async () => {
      const start = setup({ lifecycle: { status: "idle", isSignedOut: false } });
      await start.manager.handleSidePanelCommand(command({ command: "start_recording" }));
      expect(start.pendingFrame.clearAll).toHaveBeenCalled();
      expect(start.stream.stop).toHaveBeenCalled();

      const expired = setup({ lifecycle: recordingLifecycle() });
      await expired.manager.handleSessionExpired();
      expect(expired.pendingFrame.clearAll).toHaveBeenCalled();
      expect(expired.stream.stop).toHaveBeenCalled();

      const guideGone = setup({ lifecycle: recordingLifecycle() });
      await guideGone.manager.handleGuideGone("session-1");
      expect(guideGone.pendingFrame.clearAll).toHaveBeenCalled();
      expect(guideGone.stream.stop).toHaveBeenCalled();

      const discarded = setup({ lifecycle: recordingLifecycle() });
      await discarded.manager.handleSidePanelCommand(
        command({ command: "discard_session", sessionId: "session-1" }),
      );
      expect(discarded.pendingFrame.clearAll).toHaveBeenCalled();
      expect(discarded.stream.stop).toHaveBeenCalled();

      const userData = setup({ lifecycle: recordingLifecycle() });
      await userData.manager.handleSidePanelCommand(command({ command: "discard_user_data" }));
      expect(userData.pendingFrame.clearAll).toHaveBeenCalled();
      expect(userData.stream.stop).toHaveBeenCalled();

      const cancelled = setup({ lifecycle: recordingLifecycle() });
      await cancelled.manager.handleSidePanelCommand(command({ command: "cancel_recording" }));
      expect(cancelled.pendingFrame.clearAll).toHaveBeenCalled();
      expect(cancelled.stream.stop).toHaveBeenCalled();
    });

    test("clears when the guide is deleted", async () => {
      const { manager, pendingFrame, stream } = setup({ lifecycle: recordingLifecycle() });

      await manager.handleSidePanelCommand(
        command({ command: "delete_guide", guideId: "guide-1" }),
      );

      expect(pendingFrame.clearAll).toHaveBeenCalled();
      expect(stream.stop).toHaveBeenCalled();
    });
  });

  describe("guide gone", () => {
    test("stops the live session without touching other sessions", async () => {
      const { manager, recording, badge, scheduler, readLifecycle } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });

      await manager.handleGuideGone("session-1");

      expect(recording.stop).toHaveBeenCalled();
      expect(readLifecycle()).toMatchObject({ status: "stopped", sessionId: undefined });
      expect(badge.refresh).toHaveBeenCalled();
      expect(scheduler.sync).toHaveBeenCalled();
    });

    test("ignores a session that is not live", async () => {
      const { manager, recording } = setup({
        lifecycle: { status: "stopped", sessionId: "session-2", isSignedOut: false },
      });

      await manager.handleGuideGone("session-1");

      expect(recording.stop).not.toHaveBeenCalled();
    });
  });

  describe("smart blur pick mode", () => {
    test("arms while recording and returns the stored value", async () => {
      const { manager, readPickMode } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
      });

      await expect(
        manager.handleSidePanelCommand(command({ command: "set_pick_mode", pickMode: true })),
      ).resolves.toBe(true);
      expect(readPickMode()).toBe(true);
    });

    test("arms while paused", async () => {
      const { manager, readPickMode } = setup({
        lifecycle: { status: "paused", sessionId: "session-1", isSignedOut: false },
      });

      await expect(
        manager.handleSidePanelCommand(command({ command: "set_pick_mode", pickMode: true })),
      ).resolves.toBe(true);
      expect(readPickMode()).toBe(true);
    });

    test("rejects arming while stopped and forces false", async () => {
      const { manager, readPickMode } = setup({
        lifecycle: { status: "stopped", sessionId: "session-1", isSignedOut: false },
        pickMode: true,
      });

      await expect(
        manager.handleSidePanelCommand(command({ command: "set_pick_mode", pickMode: true })),
      ).resolves.toBe(false);
      expect(readPickMode()).toBe(false);
    });

    test("disarms when pickMode is false", async () => {
      const { manager, readPickMode } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
        pickMode: true,
      });

      await expect(
        manager.handleSidePanelCommand(command({ command: "set_pick_mode", pickMode: false })),
      ).resolves.toBe(false);
      expect(readPickMode()).toBe(false);
    });

    test("clears stale armed state when recording starts", async () => {
      const { manager, readPickMode } = setup({
        lifecycle: { status: "idle", isSignedOut: false },
        pickMode: true,
      });

      await manager.handleSidePanelCommand(command({ command: "start_recording" }));

      expect(readPickMode()).toBe(false);
    });

    test("clears armed state when recording stops", async () => {
      const { manager, readPickMode } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", tabId: 7, isSignedOut: false },
        pickMode: true,
      });

      await manager.handleSidePanelCommand(command({ command: "stop_recording" }));

      expect(readPickMode()).toBe(false);
    });

    test("keeps armed state when recording pauses", async () => {
      const { manager, readPickMode } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", tabId: 7, isSignedOut: false },
        pickMode: true,
      });

      await manager.handleSidePanelCommand(command({ command: "pause_recording" }));

      expect(readPickMode()).toBe(true);
    });

    test("clears armed state when Smart Blur becomes inactive on update", async () => {
      const { manager, getSettings, readPickMode } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
        pickMode: true,
      });
      getSettings.mockResolvedValue(settings);

      await manager.handleSidePanelCommand(
        command({ command: "update_settings", payload: { smartBlur: settings.smartBlur } }),
      );

      expect(readPickMode()).toBe(false);
    });

    test("keeps armed state when Smart Blur is enabled with no presets on update", async () => {
      const { manager, getSettings, readPickMode } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
        pickMode: true,
      });
      getSettings.mockResolvedValue(noPresetsSettings);

      await manager.handleSidePanelCommand(
        command({
          command: "update_settings",
          payload: { smartBlur: noPresetsSettings.smartBlur },
        }),
      );

      expect(readPickMode()).toBe(true);
    });

    test("keeps armed state when Smart Blur remains active on update", async () => {
      const { manager, getSettings, readPickMode } = setup({
        lifecycle: { status: "recording", sessionId: "session-1", isSignedOut: false },
        pickMode: true,
      });
      getSettings.mockResolvedValue(updatedSettings);

      await manager.handleSidePanelCommand(
        command({ command: "update_settings", payload: { smartBlur: updatedSettings.smartBlur } }),
      );

      expect(readPickMode()).toBe(true);
    });
  });
});
