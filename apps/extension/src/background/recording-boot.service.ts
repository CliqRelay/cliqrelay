import type {
  OutboxLifecycle,
  PinnedTab,
  RecordingLifecycleStore,
  RecordingStateMachine,
  RecordingStatus,
} from "@/models";
import { isCapturableUrl } from "@/models";
import type { ActiveTab } from "@/services/background/tab-activity.service";
import { isDeveloperBuild } from "@/utils/diagnostics";

type RestoreRecordingSessionDeps = {
  lifecycleStore: RecordingLifecycleStore;
  recording: RecordingStateMachine;
  mirrorStatus: (status: RecordingStatus) => Promise<void>;
  hasSession?: (sessionId: string) => Promise<boolean>;
  getActiveTab?: () => Promise<ActiveTab | undefined>;
  isDev?: boolean;
  log?: (message: string, details: Record<string, unknown>) => void;
};

const liveStatuses: RecordingStatus[] = ["recording", "paused"];

const isLiveStatus = (status: RecordingStatus): boolean => liveStatuses.includes(status);

const pinnedTabFrom = (tab: ActiveTab): PinnedTab => ({
  ...tab,
  isActive: true,
  isBlocked: false,
});

/**
 * Restores the recording session that was live when the worker last suspended.
 *
 * `storage.session` survives worker restarts but not browser restarts or
 * extension reloads, so a missing record means "idle". Captures now write
 * straight to Dexie, so a live status only needs its local session to exist;
 * there is no upload session to reattach.
 *
 * A live session without a pinned tab cannot capture safely. Boot resolves the
 * active tab and backfills the pin, or pauses the session instead.
 */
export const restoreRecordingSession = async ({
  lifecycleStore,
  recording,
  mirrorStatus,
  hasSession = async () => true,
  getActiveTab = async () => undefined,
  isDev = isDeveloperBuild,
  log = console.info,
}: RestoreRecordingSessionDeps): Promise<RecordingStatus> => {
  const lifecycle: OutboxLifecycle = await lifecycleStore.get();

  let status: RecordingStatus = "idle";
  if (isLiveStatus(lifecycle.status) && lifecycle.sessionId) {
    if (await hasSession(lifecycle.sessionId)) {
      status = lifecycle.status;
    }
  }

  if (status === "idle") {
    if (
      lifecycle.status !== "idle" ||
      lifecycle.sessionId !== undefined ||
      lifecycle.tabId !== undefined ||
      lifecycle.pinnedTab !== undefined
    ) {
      await lifecycleStore.patch({
        status: "idle",
        sessionId: undefined,
        tabId: undefined,
        pinnedTab: undefined,
      });
    }

    await mirrorStatus(status);

    if (isDev) {
      log("[background] Recording session boot", {
        status,
        persistedStatus: lifecycle.status,
        sessionId: lifecycle.sessionId ?? null,
      });
    }

    return status;
  }

  let tabId = lifecycle.tabId ?? lifecycle.pinnedTab?.tabId;
  let pinnedTab = lifecycle.pinnedTab;

  if (tabId === undefined || pinnedTab === undefined) {
    const activeTab = await getActiveTab();
    if (activeTab && isCapturableUrl(activeTab.url)) {
      tabId = activeTab.tabId;
      pinnedTab = pinnedTabFrom(activeTab);
    }
  }

  if (tabId === undefined || pinnedTab === undefined) {
    status = "paused";
    await lifecycleStore.patch({ status, tabId: undefined, pinnedTab: undefined });
  } else if (tabId !== lifecycle.tabId || pinnedTab !== lifecycle.pinnedTab) {
    await lifecycleStore.patch({ tabId, pinnedTab });
  }

  recording.restore(status);
  await mirrorStatus(status);

  if (isDev) {
    log("[background] Recording session boot", {
      status,
      persistedStatus: lifecycle.status,
      sessionId: lifecycle.sessionId ?? null,
    });
  }

  return status;
};
