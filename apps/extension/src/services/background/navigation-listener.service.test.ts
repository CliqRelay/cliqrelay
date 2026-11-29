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
  transitionQualifiers?: string[];
}) => void;
type OnCompleted = (details: {
  url: string;
  tabId: number;
  frameId: number;
  documentId?: string;
}) => void;
type OnHistoryStateUpdated = (details: { url: string; tabId: number; frameId: number }) => void;
type OnActivated = (activeInfo: { tabId: number; windowId: number }) => void;

const { browserMock } = vi.hoisted(() => {
  const listener = () => ({ addListener: vi.fn(), removeListener: vi.fn() });
  return {
    browserMock: {
      tabs: {
        get: vi.fn(),
        query: vi.fn(),
        sendMessage: vi.fn(),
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

const lifecycle = (overrides: Partial<OutboxLifecycle> = {}): OutboxLifecycle => ({
  status: "recording",
  sessionId: "session-1",
  tabId: TAB_ID,
  isSignedOut: false,
  ...overrides,
});

const createWriter = () => ({
  writeNavigation: vi.fn().mockResolvedValue({ id: "nav-1" }),
  updateNavigationUrl: vi.fn().mockResolvedValue(undefined),
  enrichNavigationScreenshot: vi.fn().mockResolvedValue(undefined),
  abandonNavigationScreenshot: vi.fn().mockResolvedValue(1),
});

type SetupOptions = {
  active?: boolean;
  lifecycle?: OutboxLifecycle;
  navigationCapMs?: number;
};

const setup = ({
  active = true,
  lifecycle: lifecycleValue = lifecycle(),
  navigationCapMs = 5000,
}: SetupOptions = {}) => {
  let activeTab = active;
  const writer = createWriter();
  const listener = createNavigationListener(createRecordingStateMachine("recording"), writer, {
    getLifecycle: async () => lifecycleValue,
    isActiveTab: async () => activeTab,
    navigationCapMs,
    log: vi.fn(),
  });
  const { clearDedupe, clearPendingActivations } = listener.start();

  const committed = (browserMock.webNavigation.onCommitted.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnCommitted;
  const completed = (browserMock.webNavigation.onCompleted.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnCompleted;
  const history = (browserMock.webNavigation.onHistoryStateUpdated.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnHistoryStateUpdated;
  const activated = (browserMock.tabs.onActivated.addListener.mock.calls[0]?.[0] ??
    (() => undefined)) as OnActivated;

  return {
    writer,
    listener,
    committed,
    completed,
    history,
    activated,
    setActive: (value: boolean) => {
      activeTab = value;
    },
    clearDedupe,
    clearPendingActivations,
  };
};

const flush = async () => {
  await new Promise((resolve) => setTimeout(resolve, 10));
};

describe("navigation listener", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    browserMock.tabs.get.mockResolvedValue({ id: TAB_ID, windowId: 1, status: "complete" });
    browserMock.tabs.query.mockResolvedValue([{ id: TAB_ID }]);
    browserMock.tabs.sendMessage.mockResolvedValue({ viewportWidth: 1280, viewportHeight: 720 });
  });

  test("writes a provisional row on commit", async () => {
    const { writer, committed } = setup();

    committed({
      url: "https://angular.dev",
      tabId: TAB_ID,
      frameId: 0,
      documentId: "doc-1",
    });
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

  test("collapses a client redirect into one provisional row", async () => {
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
      transitionQualifiers: ["client_redirect"],
    });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(1);
    expect(writer.updateNavigationUrl).toHaveBeenCalledWith("nav-1", "https://angular.dev/final");
  });

  test("records an SPA path change but ignores hash-only changes", async () => {
    const { writer, committed, history } = setup();

    committed({ url: "https://angular.dev/app", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();
    writer.writeNavigation.mockClear();

    history({ url: "https://angular.dev/app#section", tabId: TAB_ID, frameId: 0 });
    history({ url: "https://angular.dev/app/settings", tabId: TAB_ID, frameId: 0 });
    await flush();

    expect(writer.writeNavigation).toHaveBeenCalledTimes(1);
    expect(writer.writeNavigation).toHaveBeenCalledWith({
      url: "https://angular.dev/app/settings",
      capturedAt: expect.any(String),
    });
    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-1",
      TAB_ID,
      "https://angular.dev/app/settings",
    );
  });

  test("defers the screenshot while the pinned tab is inactive, then flushes on activation", async () => {
    const { writer, committed, completed, activated, setActive } = setup({ active: false });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();
    completed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });
    await flush();

    expect(writer.enrichNavigationScreenshot).not.toHaveBeenCalled();
    expect(writer.abandonNavigationScreenshot).not.toHaveBeenCalled();

    setActive(true);
    activated({ tabId: TAB_ID, windowId: 1 });
    await flush();

    expect(writer.enrichNavigationScreenshot).toHaveBeenCalledWith(
      "nav-1",
      TAB_ID,
      "https://angular.dev",
    );
  });

  test("marks a pending navigation screenshot unavailable after the cap", async () => {
    const { writer, committed } = setup({ active: false, navigationCapMs: 5 });

    committed({ url: "https://angular.dev", tabId: TAB_ID, frameId: 0, documentId: "doc-1" });

    await vi.waitFor(
      () => expect(writer.abandonNavigationScreenshot).toHaveBeenCalledWith("nav-1"),
      { timeout: 1000 },
    );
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
});
