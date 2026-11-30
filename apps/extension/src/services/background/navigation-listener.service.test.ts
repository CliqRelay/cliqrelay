import { beforeEach, describe, expect, test, vi } from "vitest";

import { createNavigationListener } from "./navigation-listener.service";
import type { OutboxLifecycle } from "@/models";
import { createRecordingStateMachine } from "@/services/recording/recording.service";

const TAB_ID = 5;

type OnCommitted = (details: {
  url: string;
  tabId: number;
  frameId: number;
  documentId?: string;
}) => void;
type OnCompleted = (details: {
  url: string;
  tabId: number;
  frameId: number;
  documentId?: string;
}) => void;
type OnErrorOccurred = (details: { tabId: number; frameId: number }) => void;
type OnActivated = (activeInfo: { tabId: number; windowId: number }) => void;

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
        onCompleted: listener(),
        onErrorOccurred: listener(),
      },
    },
  };
});

vi.mock("wxt/browser", () => ({ browser: browserMock }));

const lifecycle = (overrides: Partial<OutboxLifecycle> = {}): OutboxLifecycle => ({
  status: "recording",
  sessionId: "session-1",
  tabId: TAB_ID,
  isSignedOut: false,
  ...overrides,
});

const createWriter = () => ({
  writeNavigation: vi.fn().mockResolvedValue({ id: "nav-1" }),
  enrichNavigationScreenshot: vi.fn().mockResolvedValue(undefined),
  abandonNavigationScreenshot: vi.fn().mockResolvedValue(1),
});

type SetupOptions = {
  lifecycle?: OutboxLifecycle;
  isActiveTab?: (tabId: number) => Promise<boolean>;
  navigationCapMs?: number;
  ready?: Promise<unknown>;
};

const setup = ({
  lifecycle: lifecycleValue = lifecycle(),
  isActiveTab,
  navigationCapMs = 5000,
  ready,
}: SetupOptions = {}) => {
  const writer = createWriter();
  const listener = createNavigationListener(createRecordingStateMachine("recording"), writer, {
    getLifecycle: async () => lifecycleValue,
    ...(isActiveTab ? { isActiveTab } : {}),
    navigationCapMs,
    ...(ready ? { ready } : {}),
    log: vi.fn(),
  });
  const { clearPendingActivations, stop } = listener.start();

  const committed = (browserMock.webNavigation.onCommitted.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnCommitted;
  const completed = (browserMock.webNavigation.onCompleted.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnCompleted;
  const errored = (browserMock.webNavigation.onErrorOccurred.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnErrorOccurred;
  const activated = (browserMock.tabs.onActivated.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnActivated;

  return {
    writer,
    listener,
    committed,
    completed,
    errored,
    activated,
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

describe("navigation listener", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    browserMock.tabs.get.mockResolvedValue({ id: TAB_ID, windowId: 1 });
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

  test("ignores commits from other tabs and subframes", async () => {
    const { writer, committed } = setup();

    committed({ url: "https://angular.dev", tabId: 6, frameId: 0, documentId: "doc-1" });
    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 1, documentId: "doc-2" });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();
  });

  test("does not write for a non-capturable destination", async () => {
    const { writer, committed } = setup();

    committed({ url: "chrome://settings", tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.writeNavigation).not.toHaveBeenCalled();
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

  test("defers the screenshot while the pinned tab is inactive, then flushes on activation", async () => {
    let active = false;
    const { writer, committed, completed, activated } = setup({
      isActiveTab: async () => active,
    });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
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

  test("abandons a pending navigation after the cap", async () => {
    const { writer, committed } = setup({ isActiveTab: async () => false, navigationCapMs: 5 });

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
    const { writer, committed, completed } = setup({
      isActiveTab: () => active.promise,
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
    const listener = createNavigationListener(createRecordingStateMachine("paused"), writer, {
      getLifecycle: async () => lifecycle(),
    });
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
    const { writer, committed, stop } = setup({ isActiveTab: async () => false });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    stop();
    await flush();

    expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1");
  });

  test("clears pending activations on demand", async () => {
    const { writer, committed, clearPendingActivations } = setup({
      isActiveTab: async () => false,
    });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    clearPendingActivations();
    await flush();

    expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1");
  });
});
