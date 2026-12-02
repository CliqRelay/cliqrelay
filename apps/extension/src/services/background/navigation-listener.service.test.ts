import { beforeEach, describe, expect, test, vi } from "vitest";

import { createNavigationListener } from "./navigation-listener.service";
import { createRecordingStateMachine } from "@/services/recording/recording.service";

const TAB_ID = 5;

type OnCommitted = (details: {
  url: string;
  tabId: number;
  frameId: number;
  documentId?: string;
  transitionType?: string;
  transitionQualifiers?: string[];
}) => void;
type OnCompleted = (details: {
  url: string;
  tabId: number;
  frameId: number;
  documentId?: string;
}) => void;
type OnHistoryStateUpdated = (details: {
  url: string;
  tabId: number;
  frameId: number;
  transitionType?: string;
}) => void;
type OnErrorOccurred = (details: { tabId: number; frameId: number }) => void;
type OnActivated = (activeInfo: { tabId: number; windowId: number }) => void;
type OnRemoved = (tabId: number) => void;

const { browserMock } = vi.hoisted(() => {
  const listener = () => ({ addListener: vi.fn(), removeListener: vi.fn() });
  return {
    browserMock: {
      tabs: {
        get: vi.fn(),
        query: vi.fn(),
        onActivated: listener(),
        onRemoved: listener(),
      },
      webNavigation: {
        onCommitted: listener(),
        onHistoryStateUpdated: listener(),
        onCompleted: listener(),
        onErrorOccurred: listener(),
      },
    },
  };
});

vi.mock("wxt/browser", () => ({ browser: browserMock }));

const createWriter = () => {
  let sequence = 0;
  return {
    writeNavigation: vi.fn().mockImplementation(async () => ({ id: `nav-${++sequence}` })),
    updateNavigationUrl: vi.fn().mockResolvedValue(undefined),
    enrichNavigationScreenshot: vi.fn().mockResolvedValue(undefined),
    abandonNavigationScreenshot: vi.fn().mockResolvedValue(1),
  };
};

type SetupOptions = {
  isActiveTab?: (tabId: number) => Promise<boolean>;
  navigationCapMs?: number;
  redirectWindowMs?: number;
  now?: () => number;
  ready?: Promise<unknown>;
};

const setup = ({
  isActiveTab,
  navigationCapMs = 5000,
  redirectWindowMs = 1000,
  now,
  ready,
}: SetupOptions = {}) => {
  const writer = createWriter();
  const listener = createNavigationListener(createRecordingStateMachine("recording"), writer, {
    ...(isActiveTab ? { isActiveTab } : {}),
    navigationCapMs,
    redirectWindowMs,
    ...(now ? { now } : {}),
    ...(ready ? { ready } : {}),
    log: vi.fn(),
  });
  const { clearDedupe, clearPendingActivations, stop } = listener.start();

  const committed = (browserMock.webNavigation.onCommitted.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnCommitted;
  const completed = (browserMock.webNavigation.onCompleted.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnCompleted;
  const history = (browserMock.webNavigation.onHistoryStateUpdated.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnHistoryStateUpdated;
  const errored = (browserMock.webNavigation.onErrorOccurred.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnErrorOccurred;
  const activated = (browserMock.tabs.onActivated.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnActivated;
  const removed = (browserMock.tabs.onRemoved.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnRemoved;

  return {
    writer,
    listener,
    committed,
    completed,
    history,
    errored,
    activated,
    removed,
    clearDedupe,
    clearPendingActivations,
    stop,
  };
};

const flush = async () => {
  await new Promise((resolve) => setTimeout(resolve, 10));
};

const createDeferred = <T>() => {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise;
  });
  return { promise, resolve };
};

const setupTabSwitching = () => {
  const urls = new Map<number, string>([
    [TAB_ID, "https://react.dev"],
    [6, "https://angular.dev"],
  ]);
  let activeTabId = TAB_ID;

  browserMock.tabs.get.mockImplementation(async (tabId: number) => ({
    id: tabId,
    windowId: 1,
    url: urls.get(tabId),
    status: "complete",
  }));

  return {
    activate: (tabId: number) => {
      activeTabId = tabId;
    },
    isActiveTab: async (tabId: number) => tabId === activeTabId,
  };
};

describe("navigation listener", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    browserMock.tabs.get.mockResolvedValue({
      id: TAB_ID,
      windowId: 1,
      url: "https://angular.dev",
      status: "complete",
    });
    browserMock.tabs.query.mockResolvedValue([{ id: TAB_ID }]);
  });

  test("writes a provisional row on commit", async () => {
    const { writer, committed } = setup();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledWith({
      url: "https://angular.dev",
      capturedAt: expect.any(String),
    });
    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();
  });

  test("does not write a navigation step for a link click", async () => {
    const { writer, committed } = setup();

    committed({
      url: "https://angular.dev/guide",
      tabId: TAB_ID,
      frameId: 0,
      documentId: "doc-1",
      transitionType: "link",
    });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();
    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();
  });

  test("does not write for a link SPA history change", async () => {
    const { writer, committed, history } = setup();

    committed({
      url: "https://angular.dev/app",
      tabId: TAB_ID,
      frameId: 0,
      documentId: "doc-1",
      transitionType: "typed",
    });
    await flush();

    history({
      url: "https://angular.dev/app/settings",
      tabId: TAB_ID,
      frameId: 0,
      transitionType: "link",
    });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(1);
    expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1");
  });

  test("still writes a navigation step for a typed commit", async () => {
    const { writer, committed } = setup();

    committed({
      url: "https://angular.dev/typed",
      tabId: TAB_ID,
      frameId: 0,
      documentId: "doc-1",
      transitionType: "typed",
    });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledWith({
      url: "https://angular.dev/typed",
      capturedAt: expect.any(String),
    });
  });

  test.each(["client_redirect", "server_redirect"])(
    "stays suppressed through a %s chain after a link click",
    async (qualifier) => {
      let currentTime = 1_000;
      const { writer, committed } = setup({ now: () => currentTime });

      committed({
        url: "https://angular.dev/start",
        tabId: TAB_ID,
        frameId: 0,
        documentId: "doc-1",
        transitionType: "link",
      });
      await flush();

      currentTime += 500;
      committed({
        url: "https://angular.dev/final",
        tabId: TAB_ID,
        frameId: 0,
        documentId: "doc-2",
        transitionQualifiers: [qualifier],
      });
      await flush();

      expect(writer.writeNavigation).not.toHaveBeenCalled();
    },
  );

  test("updates the last URL after a suppressed link navigation", async () => {
    const { writer, committed, history } = setup();

    committed({
      url: "https://angular.dev/next",
      tabId: TAB_ID,
      frameId: 0,
      documentId: "doc-1",
      transitionType: "link",
    });
    await flush();

    history({ url: "https://angular.dev/next", tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();
  });

  test("ignores commits from inactive tabs and subframes", async () => {
    const { writer, committed } = setup({
      isActiveTab: async (tabId) => tabId === TAB_ID,
    });

    committed({ url: "https://angular.dev", tabId: 6, frameId: 0, documentId: "doc-1" });
    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 1, documentId: "doc-2" });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();
  });

  test("records a commit from a different tab when that tab is active", async () => {
    const { writer, committed } = setup({
      isActiveTab: async (tabId) => tabId === 6,
    });

    committed({ url: "https://react.dev", tabId: 6, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledWith({
      url: "https://react.dev",
      capturedAt: expect.any(String),
    });
  });

  test("does not write for a non-capturable destination", async () => {
    const { writer, committed } = setup();

    committed({ url: "chrome://settings", tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();
  });

  test.each(["client_redirect", "server_redirect"])(
    "collapses a %s into one provisional row",
    async (qualifier) => {
      const { writer, committed } = setup();

      committed({
        url: "https://angular.dev/redirect",
        tabId: TAB_ID,
        frameId: 0,
        documentId: "doc-1",
      });
      committed({
        url: "https://angular.dev/final",
        tabId: TAB_ID,
        frameId: 0,
        documentId: "doc-2",
        transitionQualifiers: [qualifier],
      });
      await flush();

      expect(writer.writeNavigation).toHaveBeenCalledTimes(1);
      expect(writer.updateNavigationUrl).toHaveBeenCalledWith("nav-1", "https://angular.dev/final");
    },
  );

  test("writes a separate row when a redirect lands outside the collapse window", async () => {
    let currentTime = 1_000;
    const { writer, committed } = setup({ now: () => currentTime });

    committed({
      url: "https://angular.dev/redirect",
      tabId: TAB_ID,
      frameId: 0,
      documentId: "doc-1",
    });
    await flush();
    currentTime = 3_000;

    committed({
      url: "https://angular.dev/final",
      tabId: TAB_ID,
      frameId: 0,
      documentId: "doc-2",
      transitionQualifiers: ["client_redirect"],
    });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(2);
    expect(writer.updateNavigationUrl).not.toHaveBeenCalled();
  });

  test("records an SPA path change but ignores hash-only changes", async () => {
    const { writer, committed, history } = setup();

    committed({ url: "https://angular.dev/app", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    history({ url: "https://angular.dev/app#section", tabId: TAB_ID, frameId: 0 });
    history({ url: "https://angular.dev/app/settings", tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(2);
    expect(writer.writeNavigation).toHaveBeenLastCalledWith({
      url: "https://angular.dev/app/settings",
      capturedAt: expect.any(String),
    });
    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-2",
      TAB_ID,
      "https://angular.dev/app/settings",
    );
  });

  test("retries an SPA navigation after a failed write", async () => {
    const { writer, committed, history } = setup();

    committed({ url: "https://angular.dev/app", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    writer.writeNavigation.mockRejectedValueOnce(new Error("write failed"));
    history({ url: "https://angular.dev/app/settings", tabId: TAB_ID, frameId: 0 });
    await flush();
    expect(writer.writeNavigation).toHaveBeenCalledTimes(2);

    history({ url: "https://angular.dev/app/settings", tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(3);
    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-2",
      TAB_ID,
      "https://angular.dev/app/settings",
    );
  });

  test("enriches the pending row when the page completes on the active tab", async () => {
    const { writer, committed, completed } = setup();

    committed({ url: "https://angular.dev/guide", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    completed({ url: "https://angular.dev/guide", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-1",
      TAB_ID,
      "https://angular.dev/guide",
    );
    expect(writer.abandonNavigationScreenshot).not.toHaveBeenCalled();
  });

  test("does not enrich a completion from a different document", async () => {
    const { writer, committed, completed } = setup();

    committed({ url: "https://angular.dev/guide", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    completed({ url: "https://angular.dev/guide", tabId: TAB_ID, frameId: 0, documentId: "doc-2" });
    await flush();

    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();
  });

  test("defers the screenshot while the tab is inactive, then flushes on activation", async () => {
    let active = true;
    const { writer, committed, completed, activated } = setup({
      isActiveTab: async () => active,
    });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    active = false;
    completed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();

    active = true;
    activated({ tabId: TAB_ID, windowId: 1 });
    await flush();

    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-1",
      TAB_ID,
      "https://angular.dev",
    );
  });

  test("records an SPA navigation on activation when the tab was inactive", async () => {
    let active = true;
    const { writer, committed, history, activated } = setup({
      isActiveTab: async () => active,
    });
    browserMock.tabs.get.mockResolvedValue({
      id: TAB_ID,
      windowId: 1,
      url: "https://angular.dev/app/settings",
      status: "complete",
    });

    committed({ url: "https://angular.dev/app", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    active = false;
    history({ url: "https://angular.dev/app/settings", tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();

    active = true;
    activated({ tabId: TAB_ID, windowId: 1 });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(2);
    expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1");
    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-2",
      TAB_ID,
      "https://angular.dev/app/settings",
    );
  });

  test("writes a navigation step and screenshot when switching to an already loaded tab", async () => {
    const switching = setupTabSwitching();
    const { writer, committed, completed, activated } = setup({
      isActiveTab: switching.isActiveTab,
    });

    committed({ url: "https://react.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    completed({ url: "https://react.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    switching.activate(6);
    activated({ tabId: 6, windowId: 1 });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(2);
    expect(writer.writeNavigation).toHaveBeenLastCalledWith({
      url: "https://angular.dev",
      capturedAt: expect.any(String),
    });
    expect(writer.enrichNavigationScreenshot).toHaveBeenLastCalledWith(
      "nav-2",
      6,
      "https://angular.dev",
    );
  });

  test("writes another navigation step when switching back to the first tab", async () => {
    const switching = setupTabSwitching();
    const { writer, committed, completed, activated } = setup({
      isActiveTab: switching.isActiveTab,
    });

    committed({ url: "https://react.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    completed({ url: "https://react.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    switching.activate(6);
    activated({ tabId: 6, windowId: 1 });
    await flush();

    switching.activate(TAB_ID);
    activated({ tabId: TAB_ID, windowId: 1 });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(3);
    expect(writer.writeNavigation).toHaveBeenLastCalledWith({
      url: "https://react.dev",
      capturedAt: expect.any(String),
    });
    expect(writer.enrichNavigationScreenshot).toHaveBeenLastCalledWith(
      "nav-3",
      TAB_ID,
      "https://react.dev",
    );
  });

  test("merges a same-URL commit after activation without abandoning the pending screenshot", async () => {
    const { writer, activated, committed, completed } = setup({
      isActiveTab: async () => true,
    });
    browserMock.tabs.get.mockResolvedValue({
      id: TAB_ID,
      windowId: 1,
      url: "https://angular.dev",
      status: "loading",
    });

    activated({ tabId: TAB_ID, windowId: 1 });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(1);

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(1);
    expect(writer.abandonNavigationScreenshot).not.toHaveBeenCalled();

    completed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-1",
      TAB_ID,
      "https://angular.dev",
    );
    expect(writer.abandonNavigationScreenshot).not.toHaveBeenCalled();
  });

  test("abandons a pending navigation after the cap", async () => {
    const { writer, committed } = setup({ navigationCapMs: 5 });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });

    await vi.waitFor(
      () => expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1"),
      { timeout: 1000 },
    );
  });

  test("abandons a pending navigation when the page errors", async () => {
    const { writer, committed, errored } = setup();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    errored({ tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1");
    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();
  });

  test("lets abandon win when the cap fires during a deferred flush", async () => {
    const active = createDeferred<boolean>();
    let isFirstCheck = true;
    const { writer, committed, completed } = setup({
      isActiveTab: () => {
        if (isFirstCheck) {
          isFirstCheck = false;
          return Promise.resolve(true);
        }
        return active.promise;
      },
      navigationCapMs: 5,
    });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    completed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });

    await vi.waitFor(
      () => expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1"),
      { timeout: 1000 },
    );

    active.resolve(true);
    await flush();

    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();
  });

  test("does not write while recording is paused", async () => {
    const writer = createWriter();
    const listener = createNavigationListener(createRecordingStateMachine("paused"), writer, {});
    listener.start();
    const committed = browserMock.webNavigation.onCommitted.addListener.mock
      .calls[0]?.[0] as OnCommitted;

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();
  });

  test("waits for hydration before reading recording state", async () => {
    const hydration = createDeferred<void>();
    const { writer, committed } = setup({ ready: hydration.promise });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();

    hydration.resolve();
    await vi.waitFor(() => expect(writer.writeNavigation).toHaveBeenCalled());
  });

  test("abandons pending work when stopped", async () => {
    const { writer, committed, stop } = setup();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    stop();
    await flush();

    expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1");
  });

  test("clears pending activations on demand", async () => {
    const { writer, committed, clearPendingActivations } = setup();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    clearPendingActivations();
    await flush();

    expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1");
  });

  test("prunes seen documents when the tab is removed", async () => {
    const { writer, committed, removed } = setup();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();
    expect(writer.writeNavigation).toHaveBeenCalledTimes(1);

    removed(TAB_ID);
    await flush();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(2);
  });

  test("clears document dedupe for a new recording", async () => {
    const { writer, committed, clearDedupe } = setup();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    clearDedupe();

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(2);
  });
});
