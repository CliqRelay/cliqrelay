import { browser } from "wxt/browser";

import { isTabActiveInWindow } from "./tab-activity.service";
import type { OutboxLifecycle, RecordingStateMachine } from "@/models";
import { isCapturableUrl, isSamePageUrl } from "@/models";
import type { OutboxWriter } from "@/services/outbox/outbox-writer.service";
import { NAVIGATION_SCREENSHOT_CAP_MS } from "@/utils/constants";

type NavigationWriter = Pick<
  OutboxWriter,
  "writeNavigation" | "enrichNavigationScreenshot" | "abandonNavigationScreenshot"
>;

type NavigationListenerDeps = {
  getLifecycle: () => Promise<OutboxLifecycle>;
  isActiveTab?: (tabId: number) => Promise<boolean>;
  ready?: Promise<unknown>;
  now?: () => number;
  navigationCapMs?: number;
  onStateChanged?: () => void | Promise<void>;
  log?: (message: string, details?: Record<string, unknown>) => void;
};

type CommitDetails = {
  tabId: number;
  frameId: number;
  url: string;
  documentId?: string;
};

type CompletedDetails = {
  tabId: number;
  frameId: number;
  url: string;
  documentId?: string;
};

type PendingNavigation = {
  stepId: string;
  url: string;
  documentId?: string;
  timeoutId?: ReturnType<typeof setTimeout>;
};

export type NavigationListener = ReturnType<typeof createNavigationListener>;

export const createNavigationListener = (
  recording: RecordingStateMachine,
  writer: NavigationWriter,
  {
    getLifecycle,
    isActiveTab = isTabActiveInWindow,
    ready = Promise.resolve(),
    now = Date.now,
    navigationCapMs = NAVIGATION_SCREENSHOT_CAP_MS,
    onStateChanged,
    log = console.warn,
  }: NavigationListenerDeps,
) => {
  const pendingByTab = new Map<number, PendingNavigation>();

  const notifyStateChanged = () => {
    void Promise.resolve(onStateChanged?.()).catch((error: unknown) => {
      log("[navigation-listener] State change handler failed", {
        error: error instanceof Error ? error.message : String(error),
      });
    });
  };

  const isRecording = () => recording.getSnapshot().status === "recording";

  const isPinnedTab = async (tabId: number): Promise<boolean> => {
    if (!isRecording()) {
      return false;
    }
    const lifecycle = await getLifecycle();
    return lifecycle.status === "recording" && lifecycle.tabId === tabId;
  };

  const abandonPending = async (tabId: number) => {
    const pending = pendingByTab.get(tabId);
    if (!pending) {
      return;
    }

    if (pending.timeoutId !== undefined) {
      clearTimeout(pending.timeoutId);
    }
    pendingByTab.delete(tabId);

    try {
      await writer.abandonNavigationScreenshot(pending.stepId);
    } catch (error) {
      log("[navigation-listener] Failed to mark a navigation screenshot unavailable", {
        error: error instanceof Error ? error.message : String(error),
      });
    } finally {
      notifyStateChanged();
    }
  };

  const scheduleCap = (tabId: number, pending: PendingNavigation) => {
    pending.timeoutId = setTimeout(() => {
      if (pendingByTab.get(tabId) !== pending) {
        return;
      }
      void abandonPending(tabId);
    }, navigationCapMs);
  };

  const flushPending = async (tabId: number) => {
    const pending = pendingByTab.get(tabId);
    if (!pending) {
      return;
    }

    if (!(await isActiveTab(tabId))) {
      return;
    }

    if (pendingByTab.get(tabId) !== pending) {
      return;
    }

    if (pending.timeoutId !== undefined) {
      clearTimeout(pending.timeoutId);
    }
    pendingByTab.delete(tabId);

    try {
      await writer.enrichNavigationScreenshot(pending.stepId, tabId, pending.url);
    } catch (error) {
      log("[navigation-listener] Failed to capture a navigation screenshot", {
        error: error instanceof Error ? error.message : String(error),
      });
    } finally {
      notifyStateChanged();
    }
  };

  const processCommit = async (details: CommitDetails) => {
    await ready;

    if (!(await isPinnedTab(details.tabId))) {
      return;
    }
    if (!isCapturableUrl(details.url)) {
      await abandonPending(details.tabId);
      return;
    }

    await abandonPending(details.tabId);

    let step: { id: string } | null;
    try {
      step = await writer.writeNavigation({
        url: details.url,
        capturedAt: new Date(now()).toISOString(),
      });
    } catch (error) {
      log("[navigation-listener] Failed to write navigation", {
        error: error instanceof Error ? error.message : String(error),
      });
      return;
    }

    if (!step) {
      return;
    }

    const pending: PendingNavigation = {
      stepId: step.id,
      url: details.url,
      ...(details.documentId !== undefined ? { documentId: details.documentId } : {}),
    };
    pendingByTab.set(details.tabId, pending);
    scheduleCap(details.tabId, pending);
  };

  let commitChain: Promise<void> = Promise.resolve();

  const onCommitted = (details: CommitDetails) => {
    if (details.frameId !== 0) {
      return;
    }

    commitChain = commitChain
      .then(() => processCommit(details))
      .catch((error: unknown) => {
        log("[navigation-listener] Navigation commit handler failed", {
          error: error instanceof Error ? error.message : String(error),
        });
      });
  };

  const onCompleted = (details: CompletedDetails) => {
    if (details.frameId !== 0) {
      return;
    }

    void (async () => {
      await ready;

      if (!(await isPinnedTab(details.tabId))) {
        return;
      }

      await commitChain;

      const pending = pendingByTab.get(details.tabId);
      if (!pending) {
        return;
      }
      if (pending.documentId && details.documentId && pending.documentId !== details.documentId) {
        return;
      }
      if (!isSamePageUrl(pending.url, details.url)) {
        return;
      }

      await flushPending(details.tabId);
    })();
  };

  const onActivated = (activeInfo: { tabId: number }) => {
    void (async () => {
      await ready;

      if (!(await isPinnedTab(activeInfo.tabId))) {
        return;
      }

      await flushPending(activeInfo.tabId);
    })();
  };

  const onErrorOccurred = (details: { tabId: number; frameId: number }) => {
    if (details.frameId !== 0) {
      return;
    }

    void (async () => {
      await ready;
      await commitChain;
      await abandonPending(details.tabId);
    })();
  };

  const onRemoved = (tabId: number) => {
    void abandonPending(tabId);
  };

  const clearPending = () => {
    for (const tabId of pendingByTab.keys()) {
      void abandonPending(tabId);
    }
  };

  const start = () => {
    browser.webNavigation.onCommitted.addListener(onCommitted);
    browser.webNavigation.onCompleted.addListener(onCompleted);
    browser.webNavigation.onErrorOccurred.addListener(onErrorOccurred);
    browser.tabs.onActivated.addListener(onActivated);
    browser.tabs.onRemoved.addListener(onRemoved);

    return {
      stop: () => {
        browser.webNavigation.onCommitted.removeListener(onCommitted);
        browser.webNavigation.onCompleted.removeListener(onCompleted);
        browser.webNavigation.onErrorOccurred.removeListener(onErrorOccurred);
        browser.tabs.onActivated.removeListener(onActivated);
        browser.tabs.onRemoved.removeListener(onRemoved);
        clearPending();
      },
      clearPendingActivations: clearPending,
    };
  };

  return { start, flushPending };
};
