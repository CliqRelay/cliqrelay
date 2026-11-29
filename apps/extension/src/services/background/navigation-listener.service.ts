import { browser } from "wxt/browser";

import type { OutboxLifecycle, RecordingStateMachine } from "@/models";
import type { OutboxWriter } from "@/services/outbox/outbox-writer.service";
import { CLIENT_REDIRECT_WINDOW_MS, NAVIGATION_SCREENSHOT_CAP_MS } from "@/utils/constants";

type NavigationWriter = Pick<
  OutboxWriter,
  | "writeNavigation"
  | "updateNavigationUrl"
  | "enrichNavigationScreenshot"
  | "abandonNavigationScreenshot"
>;

type NavigationListenerDeps = {
  getLifecycle: () => Promise<OutboxLifecycle>;
  isActiveTab?: (tabId: number) => Promise<boolean>;
  now?: () => number;
  redirectWindowMs?: number;
  navigationCapMs?: number;
  onStateChanged?: () => void | Promise<void>;
  log?: (message: string, details?: Record<string, unknown>) => void;
};

type CommitDetails = {
  tabId: number;
  frameId: number;
  url: string;
  documentId?: string;
  transitionQualifiers?: string[];
};

type CompletedDetails = {
  tabId: number;
  frameId: number;
  url: string;
  documentId?: string;
};

type HistoryDetails = {
  tabId: number;
  frameId: number;
  url: string;
};

type PendingNavigation = {
  stepId: string;
  url: string;
  documentId?: string;
  committedAt: number;
  timeoutId: ReturnType<typeof setTimeout>;
};

export type NavigationListener = ReturnType<typeof createNavigationListener>;

const CAPTURABLE_PROTOCOLS = new Set(["http:", "https:", "file:"]);

const isCapturableUrl = (url: string): boolean => {
  try {
    return CAPTURABLE_PROTOCOLS.has(new URL(url).protocol);
  } catch {
    return false;
  }
};

const stripHash = (url: string): string => {
  try {
    const parsed = new URL(url);
    parsed.hash = "";
    return parsed.toString();
  } catch {
    return url;
  }
};

const isRedirectQualifier = (qualifiers: readonly string[] | undefined): boolean =>
  qualifiers?.includes("client_redirect") === true ||
  qualifiers?.includes("server_redirect") === true;

export const createNavigationListener = (
  recording: RecordingStateMachine,
  writer: NavigationWriter,
  {
    getLifecycle,
    isActiveTab = async (tabId: number) => {
      try {
        const tab = await browser.tabs.get(tabId);
        if (!tab.windowId) return false;
        const tabs = await browser.tabs.query({ active: true, windowId: tab.windowId });
        return tabs.some((entry) => entry.id === tabId);
      } catch {
        return false;
      }
    },
    now = Date.now,
    redirectWindowMs = CLIENT_REDIRECT_WINDOW_MS,
    navigationCapMs = NAVIGATION_SCREENSHOT_CAP_MS,
    onStateChanged,
    log = console.warn,
  }: NavigationListenerDeps,
) => {
  const notifyStateChanged = () => {
    void Promise.resolve(onStateChanged?.()).catch((error: unknown) => {
      log("[navigation-listener] State change handler failed", {
        error: error instanceof Error ? error.message : String(error),
      });
    });
  };
  const pendingByTab = new Map<number, PendingNavigation>();
  const lastUrlByTab = new Map<number, string>();
  const seenDocumentIds = new Set<string>();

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

    clearTimeout(pending.timeoutId);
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

    clearTimeout(pending.timeoutId);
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

  let commitChain: Promise<void> = Promise.resolve();

  const processCommit = async (details: CommitDetails) => {
    if (!(await isPinnedTab(details.tabId))) {
      return;
    }
    if (!isCapturableUrl(details.url)) {
      await abandonPending(details.tabId);
      return;
    }
    if (details.documentId) {
      if (seenDocumentIds.has(details.documentId)) {
        return;
      }
      seenDocumentIds.add(details.documentId);
    }

    const committedAt = now();
    lastUrlByTab.set(details.tabId, details.url);

    const existing = pendingByTab.get(details.tabId);
    if (
      existing &&
      isRedirectQualifier(details.transitionQualifiers) &&
      committedAt - existing.committedAt <= redirectWindowMs &&
      existing.url !== details.url
    ) {
      clearTimeout(existing.timeoutId);
      existing.url = details.url;
      existing.committedAt = committedAt;
      existing.documentId = details.documentId;
      scheduleCap(details.tabId, existing);

      try {
        await writer.updateNavigationUrl(existing.stepId, details.url);
      } catch (error) {
        log("[navigation-listener] Failed to collapse a redirect", {
          error: error instanceof Error ? error.message : String(error),
        });
      }
      return;
    }

    if (existing) {
      await abandonPending(details.tabId);
    }

    let step: { id: string } | null;
    try {
      step = await writer.writeNavigation({
        url: details.url,
        capturedAt: new Date(committedAt).toISOString(),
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
      documentId: details.documentId,
      committedAt,
      timeoutId: setTimeout(() => undefined, 0),
    };
    pendingByTab.set(details.tabId, pending);
    scheduleCap(details.tabId, pending);
  };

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
      if (pending.url !== details.url) {
        return;
      }

      await flushPending(details.tabId);
    })();
  };

  const onHistoryStateUpdated = (details: HistoryDetails) => {
    if (details.frameId !== 0) {
      return;
    }

    void (async () => {
      if (!(await isPinnedTab(details.tabId))) {
        return;
      }
      if (!isCapturableUrl(details.url)) {
        return;
      }

      const previous = lastUrlByTab.get(details.tabId);
      if (previous && stripHash(previous) === stripHash(details.url)) {
        return;
      }
      lastUrlByTab.set(details.tabId, details.url);

      let step: { id: string } | null;
      try {
        step = await writer.writeNavigation({
          url: details.url,
          capturedAt: new Date(now()).toISOString(),
        });
      } catch (error) {
        log("[navigation-listener] Failed to write an SPA navigation", {
          error: error instanceof Error ? error.message : String(error),
        });
        return;
      }

      if (!step) {
        return;
      }

      try {
        if (await isActiveTab(details.tabId)) {
          await writer.enrichNavigationScreenshot(step.id, details.tabId, details.url);
        } else {
          await writer.abandonNavigationScreenshot(step.id);
        }
      } catch (error) {
        log("[navigation-listener] Failed to capture an SPA navigation screenshot", {
          error: error instanceof Error ? error.message : String(error),
        });
      } finally {
        notifyStateChanged();
      }
    })();
  };

  const onActivated = (activeInfo: { tabId: number }) => {
    void (async () => {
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
    void abandonPending(details.tabId);
  };

  const onRemoved = (tabId: number) => {
    void abandonPending(tabId);
    lastUrlByTab.delete(tabId);
  };

  const clearPending = () => {
    for (const tabId of pendingByTab.keys()) {
      void abandonPending(tabId);
    }
  };

  const start = () => {
    browser.webNavigation.onCommitted.addListener(onCommitted);
    browser.webNavigation.onHistoryStateUpdated.addListener(onHistoryStateUpdated);
    browser.webNavigation.onCompleted.addListener(onCompleted);
    browser.webNavigation.onErrorOccurred.addListener(onErrorOccurred);
    browser.tabs.onActivated.addListener(onActivated);
    browser.tabs.onRemoved.addListener(onRemoved);

    return {
      stop: () => {
        browser.webNavigation.onCommitted.removeListener(onCommitted);
        browser.webNavigation.onHistoryStateUpdated.removeListener(onHistoryStateUpdated);
        browser.webNavigation.onCompleted.removeListener(onCompleted);
        browser.webNavigation.onErrorOccurred.removeListener(onErrorOccurred);
        browser.tabs.onActivated.removeListener(onActivated);
        browser.tabs.onRemoved.removeListener(onRemoved);
        clearPending();
      },
      clearDedupe: () => {
        seenDocumentIds.clear();
        lastUrlByTab.clear();
      },
      clearPendingActivations: clearPending,
    };
  };

  return { start, flushPending };
};
