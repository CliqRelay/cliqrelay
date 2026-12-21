import { describe, expect, test, vi } from "vitest";

import { classifyPendingFrameError, createPendingFrameService } from "./pending-frame.service";
import type { PendingFrame, PendingFrameStore } from "@/models";
import { STORAGE_KEY_PENDING_FRAME } from "@/utils/constants";

const frameKey = (captureId: string) => `${STORAGE_KEY_PENDING_FRAME}.${captureId}`;

const createDeferred = <T>() => {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
};

const createStorage = (initial: Record<string, unknown> = {}) => {
  let data: Record<string, unknown> = { ...initial };

  const store: PendingFrameStore = {
    get: vi.fn(async (keys: string[] | null) => {
      if (keys === null) {
        return { ...data };
      }
      return Object.fromEntries(
        keys.filter((key: string) => key in data).map((key: string) => [key, data[key]]),
      );
    }),
    set: vi.fn(async (items) => {
      data = { ...data, ...items };
    }),
    remove: vi.fn(async (keys) => {
      const list = Array.isArray(keys) ? keys : [keys];
      for (const key of list) {
        delete data[key];
      }
    }),
  };

  return { store, read: () => data };
};

const frame = (overrides: Partial<PendingFrame> = {}): PendingFrame => ({
  dataUrl: "data:image/jpeg;base64,abc123",
  tabId: 1,
  url: "https://angular.dev",
  capturedAt: 1000,
  ...overrides,
});

const setup = (options: { withSuppression?: boolean } = {}) => {
  let clock = 5000;
  const { store, read } = createStorage();
  const captureVisibleTab = vi.fn().mockResolvedValue("data:image/jpeg;base64,abc123");
  const getTab = vi.fn().mockResolvedValue({
    windowId: 2,
    url: "https://angular.dev",
    active: true,
  });
  const log = vi.fn();
  const setHighlightSuppressed = vi.fn().mockResolvedValue(undefined);

  const service = createPendingFrameService({
    captureVisibleTab,
    getTab,
    storage: store,
    ...(options.withSuppression ? { setHighlightSuppressed } : {}),
    now: () => clock,
    ttlMs: 30_000,
    maxEntries: 8,
    log,
  });

  return {
    service,
    captureVisibleTab,
    getTab,
    setHighlightSuppressed,
    store,
    read,
    log,
    setClock: (value: number) => {
      clock = value;
    },
    advance: (ms: number) => {
      clock += ms;
    },
  };
};

describe("pending frame service", () => {
  test("captures synchronously with a jpeg before any await", () => {
    const { service, captureVisibleTab } = setup();
    const order: string[] = [];
    captureVisibleTab.mockImplementation(() => {
      order.push("capture");
      return Promise.resolve("data:image/jpeg;base64,abc123");
    });

    void service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });
    order.push("after-call");

    expect(order).toEqual(["capture", "after-call"]);
    expect(captureVisibleTab).toHaveBeenCalledWith(2, { format: "jpeg" });
  });

  test("suppresses highlights around the capture when a suppressor is provided", async () => {
    const { service, captureVisibleTab, setHighlightSuppressed } = setup({
      withSuppression: true,
    });
    const order: string[] = [];
    setHighlightSuppressed.mockImplementation(async (_tabId: number, suppressed: boolean) => {
      order.push(suppressed ? "suppress" : "restore");
    });
    captureVisibleTab.mockImplementation(() => {
      order.push("capture");
      return Promise.resolve("data:image/jpeg;base64,abc123");
    });

    await service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });

    expect(order).toEqual(["suppress", "capture", "restore"]);
    expect(setHighlightSuppressed).toHaveBeenCalledWith(1, true);
    expect(setHighlightSuppressed).toHaveBeenCalledWith(1, false);
  });

  test("aborts before capturing when the sender tab is no longer active after suppression", async () => {
    const { service, captureVisibleTab, getTab } = setup({ withSuppression: true });
    getTab.mockResolvedValueOnce({ windowId: 2, url: "https://angular.dev", active: false });

    const captured = await service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });

    expect(captured).toBeNull();
    expect(captureVisibleTab).not.toHaveBeenCalled();
  });

  test("stores the frame under the capture id and consumes it once", async () => {
    const { service, store, read } = setup();

    const captured = await service.capture({
      tabId: 1,
      windowId: 2,
      captureId: "capture-1",
    });

    expect(captured).toMatchObject({ tabId: 1, url: "https://angular.dev" });
    expect(store.set).toHaveBeenCalledWith({ [frameKey("capture-1")]: captured });

    await expect(service.consume("capture-1", { tabId: 1 })).resolves.toEqual(captured);
    expect(read()[frameKey("capture-1")]).toBeUndefined();
    await expect(service.consume("capture-1", { tabId: 1 })).resolves.toBeNull();
  });

  test("does not store a frame when the tab is not active", async () => {
    const { service, store, getTab, log } = setup();
    getTab.mockResolvedValue({ windowId: 2, url: "https://angular.dev", active: false });

    await expect(
      service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" }),
    ).resolves.toBeNull();

    expect(store.set).not.toHaveBeenCalled();
    expect(log).toHaveBeenCalledWith("[background] Pending frame capture skipped:", {
      reason: "tab-inactive",
      tabId: 1,
    });
  });

  test("does not store a frame when the tab is in another window", async () => {
    const { store } = createStorage();
    const service = createPendingFrameService({
      captureVisibleTab: vi.fn().mockResolvedValue("data:image/jpeg;base64,abc123"),
      getTab: vi.fn().mockResolvedValue({ windowId: 3, url: "https://angular.dev", active: true }),
      storage: store,
      now: () => 5000,
      log: vi.fn(),
    });

    await expect(
      service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" }),
    ).resolves.toBeNull();

    expect(store.set).not.toHaveBeenCalled();
  });

  test("waits for an in-flight capture before the frame is written", async () => {
    const { service, captureVisibleTab, store } = setup();
    const deferred = createDeferred<string>();
    captureVisibleTab.mockReturnValue(deferred.promise);

    const capture = service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });
    const consumed = service.consume("capture-1", { tabId: 1 });

    await Promise.resolve();
    expect(store.set).not.toHaveBeenCalled();

    deferred.resolve("data:image/jpeg;base64,abc123");

    await expect(consumed).resolves.toMatchObject({
      dataUrl: "data:image/jpeg;base64,abc123",
    });
    await expect(capture).resolves.toMatchObject({ tabId: 1 });
  });

  test("rejects a frame from another tab and removes it", async () => {
    const { service, read } = setup();

    await service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });

    await expect(service.consume("capture-1", { tabId: 2 })).resolves.toBeNull();
    expect(read()[frameKey("capture-1")]).toBeUndefined();
  });

  test("rejects a frame from another URL and removes it", async () => {
    const { service } = setup();

    await service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });

    await expect(
      service.consume("capture-1", { tabId: 1, expectedUrl: "https://angular.dev/next" }),
    ).resolves.toBeNull();
  });

  test("accepts a frame older than the old interaction age limit", async () => {
    const { service, advance } = setup();

    const captured = await service.capture({
      tabId: 1,
      windowId: 2,
      captureId: "capture-1",
    });
    advance(2001);

    await expect(service.consume("capture-1", { tabId: 1 })).resolves.toEqual(captured);
  });

  test("matches the expected URL ignoring the hash", async () => {
    const { service } = setup();

    await service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });

    await expect(
      service.consume("capture-1", {
        tabId: 1,
        expectedUrl: "https://angular.dev/#setup",
      }),
    ).resolves.toMatchObject({ url: "https://angular.dev" });
  });

  test("returns null and classifies a quota failure", async () => {
    const { service, captureVisibleTab, log } = setup();
    captureVisibleTab.mockRejectedValue(
      new Error("MAX_CAPTURE_VISIBLE_TAB_CALLS_PER_SECOND quota exceeded"),
    );

    await expect(
      service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" }),
    ).resolves.toBeNull();

    expect(log).toHaveBeenCalledWith(
      "[background] Pending frame capture failed:",
      expect.objectContaining({ reason: "quota" }),
    );
  });

  test("returns null and classifies a restricted page failure", async () => {
    const { service, captureVisibleTab, log } = setup();
    captureVisibleTab.mockRejectedValue(new Error("Cannot access a chrome:// URL"));

    await expect(
      service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" }),
    ).resolves.toBeNull();

    expect(log).toHaveBeenCalledWith(
      "[background] Pending frame capture failed:",
      expect.objectContaining({ reason: "restricted-page" }),
    );
  });

  test("discards a frame that is still in flight", async () => {
    const { service, captureVisibleTab, store, read } = setup();
    const deferred = createDeferred<string>();
    captureVisibleTab.mockReturnValue(deferred.promise);

    const capture = service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });
    await service.discard("capture-1");
    deferred.resolve("data:image/jpeg;base64,abc123");
    await capture;

    expect(store.set).not.toHaveBeenCalled();
    expect(read()[frameKey("capture-1")]).toBeUndefined();
  });

  test("clears every pending frame without touching other storage keys", async () => {
    const { service, read } = setup();

    await service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });
    await service.capture({ tabId: 1, windowId: 2, captureId: "capture-2" });
    await service.clearAll();

    expect(read()).toEqual({});
  });

  test("drops a frame that resolves after the store was cleared", async () => {
    const { service, captureVisibleTab, store } = setup();
    const deferred = createDeferred<string>();
    captureVisibleTab.mockReturnValue(deferred.promise);

    const capture = service.capture({ tabId: 1, windowId: 2, captureId: "capture-1" });
    await service.clearAll();
    deferred.resolve("data:image/jpeg;base64,abc123");
    await capture;

    expect(store.set).not.toHaveBeenCalled();
  });

  test("prunes expired and over-limit frames and drops invalid entries", async () => {
    const { store, read } = createStorage({
      [frameKey("fresh-1")]: frame({ capturedAt: 25_100, url: "https://a" }),
      [frameKey("fresh-2")]: frame({ capturedAt: 25_000, url: "https://b" }),
      [frameKey("over-limit")]: frame({ capturedAt: 24_900, url: "https://c" }),
      [frameKey("expired")]: frame({ capturedAt: 1000, url: "https://d" }),
      [frameKey("invalid")]: { dataUrl: "nope" },
      unrelated: { keep: true },
    });
    const service = createPendingFrameService({
      captureVisibleTab: vi.fn(),
      getTab: vi.fn(),
      storage: store,
      now: () => 25_200,
      ttlMs: 10_000,
      maxEntries: 2,
      log: vi.fn(),
    });

    await service.prune();

    expect(Object.keys(read()).sort()).toEqual(
      ["unrelated", frameKey("fresh-1"), frameKey("fresh-2")].sort(),
    );
  });

  test("classifies capture failures", () => {
    expect(classifyPendingFrameError(new Error("quota exceeded"))).toBe("quota");
    expect(classifyPendingFrameError(new Error("Cannot access a chrome:// URL"))).toBe(
      "restricted-page",
    );
    expect(classifyPendingFrameError(new Error("The tab is not active"))).toBe("tab-inactive");
    expect(classifyPendingFrameError(new Error("something else"))).toBe("unknown");
  });
});
