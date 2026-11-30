import { describe, expect, test, vi } from "vitest";

import { restoreRecordingSession } from "./recording-boot.service";
import type { OutboxLifecycle } from "@/models";
import { createRecordingStateMachine } from "@/services/recording/recording.service";

const pinnedTab = {
  tabId: 7,
  windowId: 1,
  title: "Angular",
  url: "https://angular.dev",
  isActive: true,
  isBlocked: false,
};

const activeTab = {
  tabId: 7,
  windowId: 1,
  title: "Angular",
  url: "https://angular.dev",
};

const createDeps = ({
  lifecycle,
  hasSession = true,
  activeTabValue = activeTab,
}: {
  lifecycle: OutboxLifecycle;
  hasSession?: boolean;
  activeTabValue?: typeof activeTab;
}) => {
  const lifecycleStore = {
    get: vi.fn().mockResolvedValue(lifecycle),
    set: vi.fn().mockResolvedValue(undefined),
    patch: vi.fn().mockImplementation(async (changes: Partial<OutboxLifecycle>) => ({
      ...lifecycle,
      ...changes,
    })),
  };
  const checkSession = vi.fn().mockResolvedValue(hasSession);
  const getActiveTab = vi.fn().mockResolvedValue(activeTabValue);
  const mirrorStatus = vi.fn().mockResolvedValue(undefined);
  const log = vi.fn();
  const recording = createRecordingStateMachine("idle");

  return {
    recording,
    lifecycleStore,
    checkSession,
    getActiveTab,
    mirrorStatus,
    log,
    deps: {
      lifecycleStore,
      recording,
      hasSession: checkSession,
      getActiveTab,
      mirrorStatus,
      isDev: false,
      log,
    },
  };
};

describe("restore recording session", () => {
  test("restores a pinned recording session from the persisted lifecycle", async () => {
    const { deps, recording, checkSession, lifecycleStore, mirrorStatus } = createDeps({
      lifecycle: {
        status: "recording",
        isSignedOut: false,
        sessionId: "session-1",
        tabId: 7,
        pinnedTab,
      },
    });

    await expect(restoreRecordingSession(deps)).resolves.toBe("recording");

    expect(checkSession).toHaveBeenCalledWith("session-1");
    expect(recording.getSnapshot().status).toBe("recording");
    expect(mirrorStatus).toHaveBeenCalledWith("recording");
    expect(lifecycleStore.patch).not.toHaveBeenCalled();
  });

  test("backfills the pinned tab for a live legacy session", async () => {
    const { deps, recording, lifecycleStore, getActiveTab } = createDeps({
      lifecycle: { status: "recording", isSignedOut: false, sessionId: "session-1" },
    });

    await expect(restoreRecordingSession(deps)).resolves.toBe("recording");

    expect(getActiveTab).toHaveBeenCalled();
    expect(recording.getSnapshot().status).toBe("recording");
    expect(lifecycleStore.patch).toHaveBeenCalledWith({ tabId: 7, pinnedTab });
  });

  test("pauses a live legacy session when the active tab cannot be captured", async () => {
    const { deps, recording, lifecycleStore } = createDeps({
      lifecycle: { status: "recording", isSignedOut: false, sessionId: "session-1" },
      activeTabValue: { tabId: 7, windowId: 1, title: "Settings", url: "chrome://settings" },
    });

    await expect(restoreRecordingSession(deps)).resolves.toBe("paused");

    expect(recording.getSnapshot().status).toBe("paused");
    expect(lifecycleStore.patch).toHaveBeenCalledWith({
      status: "paused",
      tabId: undefined,
      pinnedTab: undefined,
    });
  });

  test("restores a paused session", async () => {
    const { deps, recording } = createDeps({
      lifecycle: {
        status: "paused",
        isSignedOut: false,
        sessionId: "session-1",
        tabId: 7,
        pinnedTab,
      },
    });

    await expect(restoreRecordingSession(deps)).resolves.toBe("paused");
    expect(recording.getSnapshot().status).toBe("paused");
  });

  test("stays idle without touching storage when nothing was live", async () => {
    const { deps, recording, checkSession, lifecycleStore, mirrorStatus } = createDeps({
      lifecycle: { status: "idle", isSignedOut: false },
    });

    await expect(restoreRecordingSession(deps)).resolves.toBe("idle");

    expect(checkSession).not.toHaveBeenCalled();
    expect(recording.getSnapshot().status).toBe("idle");
    expect(mirrorStatus).toHaveBeenCalledWith("idle");
    expect(lifecycleStore.patch).not.toHaveBeenCalled();
  });

  test("clears the session and pin when the local session is gone", async () => {
    const { deps, recording, lifecycleStore, mirrorStatus } = createDeps({
      lifecycle: {
        status: "recording",
        isSignedOut: false,
        sessionId: "session-1",
        tabId: 7,
        pinnedTab,
        pendingStart: { clientGuideId: "client-1", startedAt: "2026-11-24T10:00:00.000Z" },
      },
      hasSession: false,
    });

    await expect(restoreRecordingSession(deps)).resolves.toBe("idle");

    expect(recording.getSnapshot().status).toBe("idle");
    expect(lifecycleStore.patch).toHaveBeenCalledWith({
      status: "idle",
      sessionId: undefined,
      tabId: undefined,
      pinnedTab: undefined,
    });
    expect(mirrorStatus).toHaveBeenCalledWith("idle");
  });

  test("clears a stale pin when the session was already stopped", async () => {
    const { deps, checkSession, lifecycleStore } = createDeps({
      lifecycle: {
        status: "stopped",
        isSignedOut: false,
        tabId: 7,
        pinnedTab,
      },
    });

    await expect(restoreRecordingSession(deps)).resolves.toBe("idle");

    expect(checkSession).not.toHaveBeenCalled();
    expect(lifecycleStore.patch).toHaveBeenCalledWith({
      status: "idle",
      sessionId: undefined,
      tabId: undefined,
      pinnedTab: undefined,
    });
  });

  test("logs the boot outcome in developer builds only", async () => {
    const idle = createDeps({ lifecycle: { status: "idle", isSignedOut: false } });
    await restoreRecordingSession({ ...idle.deps, isDev: false });
    expect(idle.log).not.toHaveBeenCalled();

    const live = createDeps({
      lifecycle: {
        status: "recording",
        isSignedOut: false,
        sessionId: "session-1",
        tabId: 7,
        pinnedTab,
      },
    });
    await restoreRecordingSession({ ...live.deps, isDev: true });

    expect(live.log).toHaveBeenCalledWith("[background] Recording session boot", {
      status: "recording",
      persistedStatus: "recording",
      sessionId: "session-1",
    });
  });
});
