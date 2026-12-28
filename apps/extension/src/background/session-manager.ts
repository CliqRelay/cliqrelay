import { api } from "@repo/api-client";
import { createGuideTitle } from "@repo/data-commons";

import { getActiveTeamId } from "@/lib/active-team";
import { isUnauthorizedError } from "@/lib/api-error";
import { authulaClient } from "@/lib/authula-client";
import { withCsrf } from "@/lib/csrf";
import type {
  ExtensionSettings,
  OffscreenStream,
  PendingFrameService,
  PinnedTab,
  RecordingLifecycleStore,
  RecordingStateMachine,
  SidePanelCommand,
  SmartBlurPickModeStore,
} from "@/models";
import { isCapturableUrl, isSmartBlurActive } from "@/models";
import type { ActiveTab } from "@/services/background/tab-activity.service";
import type { OutboxAuth } from "@/services/outbox/outbox-auth.service";
import type { OutboxBadge } from "@/services/outbox/outbox-badge.service";
import type { OutboxDeleter } from "@/services/outbox/outbox-deleter.service";
import type { OutboxDrainer } from "@/services/outbox/outbox-drainer.service";
import type { OutboxScheduler } from "@/services/outbox/outbox-scheduler.service";
import type { OutboxStepStateRepository } from "@/services/outbox/outbox-step-state.repository";
import type { OutboxRepository } from "@/services/outbox/outbox.repository";
import { createRecordingSessionService } from "@/services/recording/recording-session.service";
import type { GetSettings, UpdateSettings } from "@/services/settings";

type SessionManagerRepository = Pick<
  OutboxRepository,
  | "createSession"
  | "getSession"
  | "updateSession"
  | "setSessionGuideId"
  | "listSessions"
  | "listSteps"
  | "deleteSessionData"
  | "finalizeTypingSteps"
  | "flushSessionIfSettled"
  | "discardForUser"
>;

type SessionManagerDeps = {
  recording: RecordingStateMachine;
  lifecycleStore: RecordingLifecycleStore;
  repository: SessionManagerRepository;
  getSettings: GetSettings;
  updateSettings: UpdateSettings;
  drainer: Pick<OutboxDrainer, "kick" | "kickSession" | "drainAll" | "pause">;
  deleter: Pick<OutboxDeleter, "deleteStep" | "deleteGuide">;
  scheduler: Pick<OutboxScheduler, "start" | "sync">;
  auth: Pick<OutboxAuth, "getUserId">;
  stepState: Pick<OutboxStepStateRepository, "retryFailedSteps" | "discardUnsyncedSteps">;
  badge: Pick<OutboxBadge, "refresh">;
  getActiveTab: () => Promise<ActiveTab | undefined>;
  pendingFrame: Pick<PendingFrameService, "clearAll">;
  stream: Pick<OffscreenStream, "start" | "stop">;
  smartBlurPickModeStore?: SmartBlurPickModeStore;
};

const toPinnedTab = (tab: ActiveTab): PinnedTab => ({
  ...tab,
  isActive: true,
  isBlocked: !isCapturableUrl(tab.url),
});

export const createSessionManager = ({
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
}: SessionManagerDeps) => {
  const clearPickMode = async (): Promise<void> => {
    await smartBlurPickModeStore?.set(false);
  };

  const stopRecording = async (): Promise<void> => {
    recording.stop();
    await clearPickMode();
  };

  const teardownCapture = async (): Promise<void> => {
    await Promise.all([pendingFrame.clearAll(), stream.stop()]);
  };

  const finalizeActiveTyping = async (): Promise<void> => {
    const { sessionId } = await lifecycleStore.get();
    if (sessionId) {
      await repository.finalizeTypingSteps(sessionId);
    }
  };

  let clearPendingActivations: (() => void) | undefined;
  let clearDedupe: (() => void) | undefined;
  let flushPendingNavigation: ((tabId: number) => Promise<void>) | undefined;

  const recordingSession = createRecordingSessionService({
    lifecycleStore,
    repository,
    resolveUserId: async () => (await authulaClient.core.getMe()).user.id,
    resolveTeamId: getActiveTeamId,
    createGuide: async ({ clientGuideId, logo }) => {
      const teamId = await getActiveTeamId();
      const response = await api.guides.createGuide(
        {
          title: createGuideTitle(),
          teamId: teamId ?? "",
          clientGuideId,
          ...(logo ? { metadata: { logo } } : {}),
        },
        await withCsrf(),
      );
      return { id: response.guide.id };
    },
    deleteGuide: async (guideId) => {
      await api.guides.deleteGuide(guideId, await withCsrf());
    },
  });

  const setClearPendingActivations = (fn: () => void) => {
    clearPendingActivations = fn;
  };

  const setClearDedupe = (fn: () => void) => {
    clearDedupe = fn;
  };

  const setFlushPendingNavigation = (fn: (tabId: number) => Promise<void>) => {
    flushPendingNavigation = fn;
  };

  const flushNavigation = async (): Promise<void> => {
    const { tabId } = await lifecycleStore.get();
    if (tabId === undefined) {
      return;
    }
    await flushPendingNavigation?.(tabId);
  };

  const stopIfLive = async (sessionId: string): Promise<void> => {
    const lifecycle = await lifecycleStore.get();
    if (lifecycle.sessionId !== sessionId) {
      return;
    }

    await stopRecording();
    await teardownCapture();
    await lifecycleStore.patch({
      status: "stopped",
      sessionId: undefined,
      tabId: undefined,
      pinnedTab: undefined,
    });
  };

  const handlePinnedTabUpdated = async (
    tabId: number,
    changeInfo: { title?: string; url?: string },
  ): Promise<void> => {
    const lifecycle = await lifecycleStore.get();
    const pinned = lifecycle.pinnedTab;
    if (!pinned || lifecycle.tabId !== tabId) {
      return;
    }

    const url = changeInfo.url ?? pinned.url;
    await lifecycleStore.patch({
      pinnedTab: {
        ...pinned,
        title: changeInfo.title ?? pinned.title,
        url,
        isBlocked: !isCapturableUrl(url),
      },
    });
  };

  const handleTabActivated = async (tabId: number, windowId: number): Promise<void> => {
    const lifecycle = await lifecycleStore.get();
    const pinned = lifecycle.pinnedTab;
    if (!pinned || pinned.windowId !== windowId) {
      return;
    }

    const isActive = pinned.tabId === tabId;
    if (pinned.isActive === isActive) {
      return;
    }

    await lifecycleStore.patch({ pinnedTab: { ...pinned, isActive } });
  };

  const handlePinnedTabRemoved = async (tabId: number): Promise<void> => {
    const lifecycle = await lifecycleStore.get();
    if (lifecycle.tabId !== tabId) {
      return;
    }

    if (lifecycle.status !== "recording" && lifecycle.status !== "paused") {
      await teardownCapture();
      await finalizeActiveTyping();
      await lifecycleStore.patch({ tabId: undefined, pinnedTab: undefined });
      return;
    }

    const activeTab = await getActiveTab();
    if (activeTab && activeTab.tabId !== tabId && isCapturableUrl(activeTab.url)) {
      await finalizeActiveTyping();
      await stream.stop();
      await lifecycleStore.patch({
        tabId: activeTab.tabId,
        pinnedTab: toPinnedTab(activeTab),
      });
      await drainer.kick();
      return;
    }

    await teardownCapture();
    await stopRecording();
    try {
      await recordingSession.stop();
    } finally {
      await finalizeActiveTyping();
      await lifecycleStore.patch({ tabId: undefined, pinnedTab: undefined });
      await badge.refresh();
      await scheduler.sync();
      await drainer.kick();
    }
  };

  const handleSessionExpired = async (): Promise<void> => {
    const lifecycle = await lifecycleStore.get();
    if (lifecycle.isSignedOut) {
      return;
    }

    await teardownCapture();

    if (lifecycle.status === "recording" || lifecycle.status === "paused") {
      await stopRecording();
      await recordingSession.expire();
      await finalizeActiveTyping();
      await lifecycleStore.patch({ tabId: undefined, pinnedTab: undefined });
    } else {
      await finalizeActiveTyping();
      await lifecycleStore.patch({ isSignedOut: true, pendingStart: undefined });
    }

    drainer.pause();
    await scheduler.sync();
    await badge.refresh();
  };

  const handleGuideGone = async (sessionId: string): Promise<void> => {
    await stopIfLive(sessionId);
    await badge.refresh();
    await scheduler.sync();
  };

  const handleRetryFailed = async (sessionId?: string): Promise<void> => {
    if (sessionId) {
      await stepState.retryFailedSteps({ sessionId });
      await badge.refresh();
      await scheduler.sync();
      drainer.kickSession(sessionId);
      return;
    }

    const userId = await auth.getUserId();
    if (!userId) {
      return;
    }

    await stepState.retryFailedSteps({ userId });
    await badge.refresh();
    await scheduler.sync();
    await drainer.drainAll();
  };

  const handleDeleteStep = async (stepId?: string): Promise<void> => {
    if (!stepId) {
      return;
    }

    await deleter.deleteStep(stepId);
    await badge.refresh();
    await scheduler.sync();
  };

  const clearSession = async (sessionId: string): Promise<void> => {
    await repository.deleteSessionData(sessionId);
    await teardownCapture();
    await lifecycleStore.patch({
      status: "idle",
      sessionId: undefined,
      pendingStart: undefined,
      tabId: undefined,
      pinnedTab: undefined,
    });
    await badge.refresh();
    await scheduler.sync();
  };

  const handleDeleteGuide = async (guideId?: string): Promise<void> => {
    const lifecycle = await lifecycleStore.get();
    const session = lifecycle.sessionId
      ? await repository.getSession(lifecycle.sessionId)
      : undefined;

    if (!session || (guideId !== undefined && guideId !== session.guideId)) {
      return;
    }

    await stopRecording();
    await teardownCapture();
    await lifecycleStore.patch({
      status: "stopped",
      pendingStart: undefined,
      tabId: undefined,
      pinnedTab: undefined,
    });

    await stepState.discardUnsyncedSteps(session.id);

    if (session.guideId) {
      await deleter.deleteGuide(session.guideId);
    }

    await clearSession(session.id);
  };

  const handleCancelRecording = async (): Promise<void> => {
    const lifecycle = await lifecycleStore.get();

    if (lifecycle.status !== "recording" && lifecycle.status !== "paused") {
      return;
    }

    if (!lifecycle.sessionId) {
      return;
    }

    const session = await repository.getSession(lifecycle.sessionId);

    if (!session) {
      return;
    }

    const steps = await repository.listSteps(session.id);

    if (steps.length > 0) {
      return;
    }

    await stopRecording();
    await recordingSession.stop();
    await clearSession(session.id);
  };

  const handleDiscardSession = async (sessionId?: string): Promise<void> => {
    if (!sessionId) {
      return;
    }

    await repository.deleteSessionData(sessionId);
    await stopIfLive(sessionId);
    await badge.refresh();
    await scheduler.sync();
  };

  const handleDiscardUserData = async (): Promise<void> => {
    const userId = await auth.getUserId();
    if (!userId) {
      return;
    }

    const lifecycle = await lifecycleStore.get();
    const liveSession = lifecycle.sessionId
      ? await repository.getSession(lifecycle.sessionId)
      : undefined;

    await teardownCapture();
    await repository.discardForUser(userId);

    if (liveSession?.userId === userId) {
      await stopIfLive(liveSession.id);
    }

    await badge.refresh();
    await scheduler.sync();
  };

  const handleSidePanelCommand = async (
    message: SidePanelCommand,
  ): Promise<ExtensionSettings | boolean | undefined> => {
    switch (message.command) {
      case "start_recording": {
        clearPendingActivations?.();
        clearDedupe?.();

        const activeTab = await getActiveTab();
        if (!activeTab) {
          throw new Error("Open a normal web page, then start the capture.");
        }
        if (!isCapturableUrl(activeTab.url)) {
          throw new Error(
            "Capturing is not available on this page. Open a normal web page and try again.",
          );
        }

        await teardownCapture();

        if (message.streamId !== undefined) {
          await stream.start(message.streamId, activeTab.tabId);
        }

        try {
          await recordingSession.start(activeTab.url);
        } catch (error) {
          await stream.stop();
          if (isUnauthorizedError(error)) {
            await lifecycleStore.patch({ isSignedOut: true });
            drainer.pause();
          }
          throw error;
        }

        recording.start();
        await clearPickMode();
        await lifecycleStore.patch({
          tabId: activeTab.tabId,
          pinnedTab: toPinnedTab(activeTab),
        });
        await scheduler.start();
        await drainer.drainAll();
        return undefined;
      }
      case "pause_recording": {
        recording.pause();
        await flushNavigation();
        await teardownCapture();
        await recordingSession.pause();
        await finalizeActiveTyping();
        return undefined;
      }
      case "resume_recording": {
        const activeTab = await getActiveTab();

        if (message.streamId !== undefined && activeTab) {
          await stream.start(message.streamId, activeTab.tabId);
        }

        try {
          await recordingSession.resume();
        } catch (error) {
          await stream.stop();
          throw error;
        }

        recording.resume();
        return undefined;
      }
      case "stop_recording": {
        await stopRecording();
        await flushNavigation();
        await teardownCapture();
        await recordingSession.stop();
        await finalizeActiveTyping();
        await lifecycleStore.patch({ tabId: undefined, pinnedTab: undefined });
        const lifecycle = await lifecycleStore.get();
        if (lifecycle.sessionId) {
          await repository.flushSessionIfSettled(lifecycle.sessionId);
        }
        await drainer.kick();
        await scheduler.sync();
        return undefined;
      }
      case "cancel_recording": {
        await handleCancelRecording();
        return undefined;
      }
      case "get_settings": {
        return getSettings();
      }
      case "update_settings": {
        if (message.payload) {
          await updateSettings(message.payload);
        }
        const saved = await getSettings();
        if (!isSmartBlurActive(saved.smartBlur)) {
          await clearPickMode();
        }
        return saved;
      }
      case "set_pick_mode": {
        if (!smartBlurPickModeStore) {
          return false;
        }
        const requested = message.pickMode ?? false;
        let enabled = false;
        if (requested) {
          const { status } = await lifecycleStore.get();
          enabled = status === "recording" || status === "paused";
        }
        await smartBlurPickModeStore.set(enabled);
        return smartBlurPickModeStore.get();
      }
      case "dismiss_step": {
        await handleDeleteStep(message.stepId);
        return undefined;
      }
      case "delete_step": {
        await handleDeleteStep(message.stepId);
        return undefined;
      }
      case "delete_guide": {
        await handleDeleteGuide(message.guideId);
        return undefined;
      }
      case "retry_failed": {
        await handleRetryFailed(message.sessionId);
        return undefined;
      }
      case "discard_session": {
        await handleDiscardSession(message.sessionId);
        return undefined;
      }
      case "discard_user_data": {
        await handleDiscardUserData();
        return undefined;
      }
      default:
        return undefined;
    }
  };

  return {
    setClearPendingActivations,
    setClearDedupe,
    setFlushPendingNavigation,
    handleSessionExpired,
    handleGuideGone,
    handleSidePanelCommand,
    handlePinnedTabUpdated,
    handleTabActivated,
    handlePinnedTabRemoved,
  };
};

export type SessionManager = ReturnType<typeof createSessionManager>;
