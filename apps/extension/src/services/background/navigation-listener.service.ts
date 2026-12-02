import { browser } from "wxt/browser";

import { isTabActiveInWindow } from "./tab-activity.service";
import type { RecordingStateMachine } from "@/models";
import { isCapturableUrl, isSamePageUrl } from "@/models";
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
  isActiveTab?: (tabId: number) => Promise<boolean>;
  ready?: Promise<unknown>;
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
  transitionType?: string;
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
  transitionType?: string;
};

type PendingNavigation = {
  stepId: string;
  url: string;
  documentId?: string;
  committedAt: number;
  timeoutId?: ReturnType<typeof setTimeout>;
};

const MAX_SEEN_DOCUMENTS_PER_TAB = 100;

const isRedirectQualifier = (qualifiers: readonly string[] | undefined): boolean =>
  qualifiers?.includes("client_redirect") === true ||
  qualifiers?.includes("server_redirect") === true;

const isLinkTransition = (transitionType: string | undefined): boolean => transitionType === "link";

export type NavigationListener = ReturnType<typeof createNavigationListener>;

export const createNavigationListener = (
  recording: RecordingStateMachine,
  writer: NavigationWriter,
  {
    isActiveTab = isTabActiveInWindow,
    ready = Promise.resolve(),
    now = Date.now,
    redirectWindowMs = CLIENT_REDIRECT_WINDOW_MS,
    navigationCapMs = NAVIGATION_SCREENSHOT_CAP_MS,
    onStateChanged,
    log = console.warn,
  }: NavigationListenerDeps,
) => {
  const pendingByTab = new Map<number, PendingNavigation>();
  const lastUrlByTab = new Map<number, string>();
  const seenDocumentsByTab = new Map<number, Set<string>>();
  const suppressedLinkByTab = new Map<number, number>();

  const notifyStateChanged = () => {
    void Promise.resolve(onStateChanged?.()).catch((error: unknown) => {
      log("[navigation-listener] State change handler failed", {
        error: error instanceof Error ? error.message : String(error),
      });
    });
  };

  const isRecording = () => recording.getSnapshot().status === "recording";

  const isActiveRecordingTab = async (tabId: number): Promise<boolean> => {
    if (!isRecording()) {
      return false;
    }
    return isActiveTab(tabId);
  };

  const hasSeenDocument = (tabId: number, documentId: string): boolean =>
    seenDocumentsByTab.get(tabId)?.has(documentId) ?? false;

  const markDocumentSeen = (tabId: number, documentId: string) => {
    const seen = seenDocumentsByTab.get(tabId) ?? new Set<string>();
    seen.add(documentId);

    if (seen.size > MAX_SEEN_DOCUMENTS_PER_TAB) {
      const oldest = seen.values().next().value;
      if (oldest !== undefined) {
        seen.delete(oldest);
      }
    }

    seenDocumentsByTab.set(tabId, seen);
  };

  const forgetTab = (tabId: number) => {
    lastUrlByTab.delete(tabId);
    seenDocumentsByTab.delete(tabId);
    suppressedLinkByTab.delete(tabId);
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

  const writePendingNavigation = async (tabId: number, url: string, documentId?: string) => {
    let step: { id: string } | null;
    try {
      step = await writer.writeNavigation({
        url,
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

    if (documentId !== undefined) {
      markDocumentSeen(tabId, documentId);
    }
    lastUrlByTab.set(tabId, url);

    const pending: PendingNavigation = {
      stepId: step.id,
      url,
      committedAt: now(),
      ...(documentId !== undefined ? { documentId } : {}),
    };
    pendingByTab.set(tabId, pending);
    scheduleCap(tabId, pending);
  };

  const processCommit = async (details: CommitDetails) => {
    await ready;

    if (!(await isActiveRecordingTab(details.tabId))) {
      return;
    }
    if (!isCapturableUrl(details.url)) {
      await abandonPending(details.tabId);
      return;
    }

    const existing = pendingByTab.get(details.tabId);
    const committedAt = now();
    const suppressedAt = suppressedLinkByTab.get(details.tabId);
    const suppressedLink =
      isLinkTransition(details.transitionType) ||
      (isRedirectQualifier(details.transitionQualifiers) &&
        suppressedAt !== undefined &&
        committedAt - suppressedAt <= redirectWindowMs);

    if (suppressedLink) {
      suppressedLinkByTab.set(details.tabId, committedAt);
      lastUrlByTab.set(details.tabId, details.url);
      if (details.documentId !== undefined) {
        markDocumentSeen(details.tabId, details.documentId);
      }
      await abandonPending(details.tabId);
      return;
    }

    if (suppressedAt !== undefined) {
      suppressedLinkByTab.delete(details.tabId);
    }

    if (
      existing &&
      isRedirectQualifier(details.transitionQualifiers) &&
      committedAt - existing.committedAt <= redirectWindowMs &&
      existing.url !== details.url
    ) {
      if (existing.timeoutId !== undefined) {
        clearTimeout(existing.timeoutId);
      }
      existing.url = details.url;
      existing.committedAt = committedAt;
      existing.documentId = details.documentId;
      scheduleCap(details.tabId, existing);

      try {
        await writer.updateNavigationUrl(existing.stepId, details.url);
        if (details.documentId !== undefined) {
          markDocumentSeen(details.tabId, details.documentId);
        }
        lastUrlByTab.set(details.tabId, details.url);
      } catch (error) {
        log("[navigation-listener] Failed to collapse a redirect", {
          error: error instanceof Error ? error.message : String(error),
        });
      }
      return;
    }

    if (existing && existing.documentId === undefined && isSamePageUrl(existing.url, details.url)) {
      if (details.documentId !== undefined) {
        existing.documentId = details.documentId;
        markDocumentSeen(details.tabId, details.documentId);
      }
      lastUrlByTab.set(details.tabId, details.url);
      if (existing.timeoutId !== undefined) {
        clearTimeout(existing.timeoutId);
      }
      scheduleCap(details.tabId, existing);
      return;
    }

    if (details.documentId !== undefined && hasSeenDocument(details.tabId, details.documentId)) {
      return;
    }

    await abandonPending(details.tabId);
    await writePendingNavigation(details.tabId, details.url, details.documentId);
  };

  const processHistoryState = async (details: HistoryDetails) => {
    await ready;

    if (!(await isActiveRecordingTab(details.tabId))) {
      return;
    }
    if (!isCapturableUrl(details.url)) {
      return;
    }

    if (isLinkTransition(details.transitionType)) {
      lastUrlByTab.set(details.tabId, details.url);
      await abandonPending(details.tabId);
      return;
    }

    const previous = lastUrlByTab.get(details.tabId);
    if (previous !== undefined && isSamePageUrl(previous, details.url)) {
      return;
    }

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

    lastUrlByTab.set(details.tabId, details.url);
    await abandonPending(details.tabId);

    const pending: PendingNavigation = {
      stepId: step.id,
      url: details.url,
      committedAt: now(),
    };
    pendingByTab.set(details.tabId, pending);
    scheduleCap(details.tabId, pending);

    if (await isActiveTab(details.tabId)) {
      await flushPending(details.tabId);
    }
  };

  const processCompleted = async (details: CompletedDetails) => {
    await ready;

    if (!isRecording()) {
      return;
    }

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
  };

  const processActivated = async (tabId: number) => {
    await ready;

    if (!isRecording()) {
      return;
    }

    let tab: { url?: string; status?: string };
    try {
      tab = await browser.tabs.get(tabId);
    } catch (error) {
      log("[navigation-listener] Failed to read the activated tab", {
        error: error instanceof Error ? error.message : String(error),
      });
      return;
    }

    const url = tab.url;
    if (!url || !isCapturableUrl(url)) {
      await abandonPending(tabId);
      return;
    }

    if (!(await isActiveTab(tabId))) {
      return;
    }

    const pending = pendingByTab.get(tabId);
    if (!pending || !isSamePageUrl(pending.url, url)) {
      await abandonPending(tabId);
      await writePendingNavigation(tabId, url);
    }

    if (tab.status === "complete") {
      await flushPending(tabId);
    }
  };

  let eventChain: Promise<void> = Promise.resolve();

  const enqueue = (label: string, operation: () => Promise<void>) => {
    eventChain = eventChain.then(operation).catch((error: unknown) => {
      log(`[navigation-listener] ${label} failed`, {
        error: error instanceof Error ? error.message : String(error),
      });
    });
  };

  const onCommitted = (details: CommitDetails) => {
    if (details.frameId !== 0) {
      return;
    }

    enqueue("Navigation commit handler", () => processCommit(details));
  };

  const onHistoryStateUpdated = (details: HistoryDetails) => {
    if (details.frameId !== 0) {
      return;
    }

    enqueue("Navigation history handler", () => processHistoryState(details));
  };

  const onCompleted = (details: CompletedDetails) => {
    if (details.frameId !== 0) {
      return;
    }

    enqueue("Navigation completion handler", () => processCompleted(details));
  };

  const onActivated = (activeInfo: { tabId: number }) => {
    enqueue("Tab activation handler", () => processActivated(activeInfo.tabId));
  };

  const onErrorOccurred = (details: { tabId: number; frameId: number }) => {
    if (details.frameId !== 0) {
      return;
    }

    enqueue("Navigation error handler", () => abandonPending(details.tabId));
  };

  const onRemoved = (tabId: number) => {
    enqueue("Tab removal handler", async () => {
      await abandonPending(tabId);
      forgetTab(tabId);
    });
  };

  const clearDedupe = () => {
    lastUrlByTab.clear();
    seenDocumentsByTab.clear();
    suppressedLinkByTab.clear();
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
        suppressedLinkByTab.clear();
      },
      clearDedupe,
      clearPendingActivations: clearPending,
    };
  };

  return { start, flushPending };
};
