import { beforeEach, describe, expect, test, vi } from "vitest";

import { CliqRelayEvents } from "@repo/data-commons";

import { createOutboxWriter } from "./outbox-writer.service";
import type {
  CaptureBridgeMessage,
  LocalSession,
  LocalStep,
  PendingFrame,
  RecordingLifecycleStore,
} from "@/models";
import type { OutboxRepository } from "@/services/outbox/outbox.repository";

const NOW = "2026-11-24T10:00:00.000Z";
const TAB_ID = 5;

const session: LocalSession = {
  id: "session-1",
  userId: "user-1",
  guideId: "guide-1",
  clientGuideId: "client-1",
  startedAt: NOW,
  lastActivityAt: NOW,
  nextStepIndex: 0,
};

const createMessage = (
  payload: Partial<CaptureBridgeMessage["payload"]>,
): CaptureBridgeMessage => ({
  source: "content-script",
  type: CliqRelayEvents.CAPTURE_EVENT,
  payload: {
    action: "click",
    url: "https://angular.dev",
    capturedAt: NOW,
    ...payload,
  },
});

const createStep = (overrides: Partial<LocalStep> = {}): LocalStep => ({
  id: "step-1",
  sessionId: session.id,
  guideId: session.guideId,
  stepIndex: 0,
  kind: "interaction",
  action: "click",
  url: "https://angular.dev",
  capturedAt: NOW,
  syncStatus: "pending",
  retryCount: 0,
  createdAt: NOW,
  updatedAt: NOW,
  ...overrides,
});

const pendingFrame: PendingFrame = {
  dataUrl: "data:image/jpeg;base64,abc123",
  tabId: TAB_ID,
  url: "https://angular.dev",
  capturedAt: Date.parse(NOW),
};

const createDeferred = <T>() => {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
};

const blobs = {
  screenshotBlob: new Blob(["screenshot"]),
  thumbnailBlob: new Blob(["thumbnail"]),
  width: 100,
  height: 50,
};

const setup = (status: "idle" | "recording" | "paused" | "stopped" = "recording") => {
  const lifecycleStore = {
    get: vi.fn().mockResolvedValue({ status, isSignedOut: false, sessionId: session.id }),
    set: vi.fn(),
    patch: vi.fn(),
  } as unknown as RecordingLifecycleStore;

  const repository = {
    getSession: vi.fn().mockResolvedValue(session),
    getLastStep: vi.fn().mockResolvedValue(undefined),
    appendStep: vi.fn().mockResolvedValue(createStep()),
    upsertTypingStep: vi.fn().mockResolvedValue(createStep({ action: "input" })),
    deleteTypingStep: vi.fn().mockResolvedValue(true),
    attachStepBlobs: vi.fn().mockResolvedValue(2),
    markScreenshotUnavailable: vi.fn().mockResolvedValue(2),
  } as unknown as OutboxRepository;

  const frameSource = {
    captureInteraction: vi.fn().mockResolvedValue(pendingFrame),
    captureNavigation: vi.fn().mockResolvedValue({
      dataUrl: "data:image/png;base64,nav123",
      capturedAt: Date.now(),
    }),
    isStreamActive: vi.fn().mockReturnValue(false),
  };

  const processScreenshot = vi.fn().mockResolvedValue(blobs);

  const writer = createOutboxWriter({
    repository,
    lifecycleStore,
    frameSource,
    processScreenshot,
  });

  return { writer, repository, lifecycleStore, frameSource, processScreenshot };
};

describe("outbox writer", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe("writeCapture", () => {
    test("persists the rows before the screenshot is enriched", async () => {
      const { writer, repository, processScreenshot } = setup();
      const enrichment = createDeferred<typeof blobs>();
      processScreenshot.mockReturnValue(enrichment.promise);
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(
          createStep({ id: "nav-1", kind: "navigation", action: "navigation" }),
        )
        .mockResolvedValueOnce(createStep({ id: "click-1" }));

      const write = writer.writeCapture(
        createMessage({ targetElement: { tagName: "BUTTON", innerText: "Sign in" } }),
        { tabId: TAB_ID, frame: Promise.resolve(pendingFrame) },
      );

      await vi.waitFor(() => expect(repository.appendStep).toHaveBeenCalledTimes(2));
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();

      expect(vi.mocked(repository.appendStep).mock.calls[0]?.[0]).toEqual({
        sessionId: session.id,
        guideId: session.guideId,
        kind: "navigation",
        action: "navigation",
        actionText: 'Navigate to "https://angular.dev"',
        url: "https://angular.dev",
        capturedAt: NOW,
        screenshotState: "pending",
      });
      expect(vi.mocked(repository.appendStep).mock.calls[1]?.[0]).toEqual(
        expect.objectContaining({
          sessionId: session.id,
          guideId: session.guideId,
          kind: "interaction",
          action: "click",
          actionText: 'Click "Sign in"',
          url: "https://angular.dev",
          capturedAt: NOW,
          targetElement: { tagName: "BUTTON", innerText: "Sign in" },
          screenshotState: "pending",
        }),
      );

      enrichment.resolve(blobs);

      await expect(write).resolves.toMatchObject({ id: "click-1" });
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["nav-1", "click-1"], {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
    });

    test("shares the first interaction frame with the initial navigation only once", async () => {
      const { writer, repository, frameSource, processScreenshot } = setup();
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(
          createStep({ id: "nav-1", kind: "navigation", action: "navigation" }),
        )
        .mockResolvedValueOnce(createStep({ id: "click-1" }));

      await writer.writeCapture(createMessage({}), { tabId: TAB_ID });

      expect(frameSource.captureInteraction).toHaveBeenCalledTimes(1);
      expect(frameSource.captureNavigation).not.toHaveBeenCalled();
      expect(processScreenshot).toHaveBeenCalledTimes(1);
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["nav-1", "click-1"], {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
    });

    test("does not attach a screenshot to an existing navigation step", async () => {
      const { writer, repository } = setup();
      vi.mocked(repository.getLastStep).mockResolvedValue(
        createStep({ id: "nav-1", kind: "navigation", action: "navigation" }),
      );
      vi.mocked(repository.appendStep).mockResolvedValue(createStep({ id: "click-2" }));

      await writer.writeCapture(createMessage({}), { tabId: TAB_ID });

      expect(repository.appendStep).toHaveBeenCalledTimes(1);
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["click-2"], {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
    });

    test("attaches the resolved interaction frame without URL heuristics", async () => {
      const { writer, frameSource } = setup();
      const message = createMessage({ captureId: "capture-1" });

      await writer.writeCapture(message, { tabId: TAB_ID });

      expect(frameSource.captureInteraction).toHaveBeenCalledWith(
        TAB_ID,
        message.payload.capturedAt,
        "capture-1",
      );
      expect(frameSource.captureNavigation).not.toHaveBeenCalled();
    });

    test("captures input change events through the navigation source", async () => {
      const { writer, frameSource } = setup();

      await writer.writeCapture(createMessage({ action: "input" }), { tabId: TAB_ID });

      expect(frameSource.captureNavigation).toHaveBeenCalledWith(TAB_ID, "https://angular.dev");
      expect(frameSource.captureInteraction).not.toHaveBeenCalled();
    });

    test("prefers a prefetched stream frame for input change events", async () => {
      const { writer, frameSource } = setup();

      await writer.writeCapture(createMessage({ action: "input" }), {
        tabId: TAB_ID,
        frame: Promise.resolve(pendingFrame),
      });

      expect(frameSource.captureNavigation).not.toHaveBeenCalled();
      expect(frameSource.captureInteraction).not.toHaveBeenCalled();
    });

    test("marks the initial navigation and interaction rows unavailable when no frame is available", async () => {
      const { writer, repository, frameSource } = setup();
      frameSource.captureInteraction.mockResolvedValue(null);
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockResolvedValueOnce(createStep({ id: "click-1" }));

      await expect(
        writer.writeCapture(createMessage({}), { tabId: TAB_ID }),
      ).resolves.toMatchObject({
        id: "click-1",
      });

      expect(frameSource.captureInteraction).toHaveBeenCalledWith(TAB_ID, NOW, undefined);
      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1", "click-1"]);
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();
    });

    test("marks the initial navigation unavailable when the interaction row fails", async () => {
      const { writer, repository, frameSource } = setup();
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockRejectedValueOnce(new Error("dexie down"));

      await expect(
        writer.writeCapture(createMessage({}), {
          tabId: TAB_ID,
          frame: Promise.resolve(pendingFrame),
        }),
      ).rejects.toThrow("dexie down");

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1"]);
      expect(frameSource.captureInteraction).not.toHaveBeenCalled();
    });

    test("rethrows the row failure when marking the initial navigation unavailable also fails", async () => {
      const { writer, repository } = setup();
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockRejectedValueOnce(new Error("dexie down"));
      vi.mocked(repository.markScreenshotUnavailable).mockRejectedValue(new Error("cleanup down"));

      await expect(
        writer.writeCapture(createMessage({}), {
          tabId: TAB_ID,
          frame: Promise.resolve(pendingFrame),
        }),
      ).rejects.toThrow("dexie down");

      expect(warn).toHaveBeenCalledWith(
        "[background] Failed to mark the initial navigation screenshot unavailable:",
        expect.any(Error),
      );
      warn.mockRestore();
    });

    test("marks both rows unavailable when the interaction capture rejects", async () => {
      const { writer, repository, frameSource } = setup();
      frameSource.captureInteraction.mockRejectedValue(new Error("stream exploded"));
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockResolvedValueOnce(createStep({ id: "click-1" }));

      await expect(
        writer.writeCapture(createMessage({}), { tabId: TAB_ID }),
      ).resolves.toMatchObject({ id: "click-1" });

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1", "click-1"]);
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();
    });

    test("marks both rows unavailable when the prefetched frame rejects", async () => {
      const { writer, repository } = setup();
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockResolvedValueOnce(createStep({ id: "click-1" }));

      await expect(
        writer.writeCapture(createMessage({}), {
          tabId: TAB_ID,
          frame: Promise.reject(new Error("prime exploded")),
        }),
      ).resolves.toMatchObject({ id: "click-1" });

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1", "click-1"]);
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();
    });

    test("does not write when recording is not active", async () => {
      const { writer, repository } = setup("paused");

      await writer.writeCapture(createMessage({}), { tabId: TAB_ID });

      expect(repository.getSession).not.toHaveBeenCalled();
      expect(repository.appendStep).not.toHaveBeenCalled();
    });
  });

  describe("writeTyping", () => {
    test("upserts one row per typing session with no screenshot", async () => {
      const { writer, repository, frameSource } = setup();
      vi.mocked(repository.getLastStep).mockResolvedValue(createStep());
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message);

      expect(repository.upsertTypingStep).toHaveBeenCalledWith({
        sessionId: session.id,
        guideId: session.guideId,
        kind: "interaction",
        action: "input",
        actionText: 'Type "helo"',
        url: "https://angular.dev",
        capturedAt: NOW,
        typingSessionId: "typing-1",
        typingActive: true,
        screenshotState: "none",
      });
      expect(frameSource.captureInteraction).not.toHaveBeenCalled();
      expect(frameSource.captureNavigation).not.toHaveBeenCalled();
    });

    test("creates the initial navigation row with a screenshot for first typing", async () => {
      const { writer, repository, frameSource, processScreenshot } = setup();
      vi.mocked(repository.appendStep).mockResolvedValue(
        createStep({ id: "nav-1", kind: "navigation" }),
      );
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID);

      expect(repository.appendStep).toHaveBeenCalledWith({
        sessionId: session.id,
        guideId: session.guideId,
        kind: "navigation",
        action: "navigation",
        actionText: 'Navigate to "https://angular.dev"',
        url: "https://angular.dev",
        capturedAt: NOW,
        screenshotState: "pending",
      });
      expect(frameSource.captureInteraction).not.toHaveBeenCalled();
      expect(frameSource.captureNavigation).toHaveBeenCalledWith(TAB_ID, "https://angular.dev");
      expect(processScreenshot).toHaveBeenCalledTimes(1);
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["nav-1"], {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
      expect(repository.markScreenshotUnavailable).not.toHaveBeenCalled();
    });

    test("marks the initial navigation unavailable when the first typing capture fails", async () => {
      const { writer, repository, frameSource } = setup();
      vi.mocked(repository.appendStep).mockResolvedValue(
        createStep({ id: "nav-1", kind: "navigation" }),
      );
      frameSource.captureNavigation.mockResolvedValue(null);
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID);

      expect(repository.upsertTypingStep).toHaveBeenCalled();
      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1"]);
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();
    });

    test("rethrows the typing row failure when marking the initial navigation unavailable also fails", async () => {
      const { writer, repository } = setup();
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      vi.mocked(repository.appendStep).mockResolvedValue(
        createStep({ id: "nav-1", kind: "navigation" }),
      );
      vi.mocked(repository.upsertTypingStep).mockRejectedValue(new Error("dexie down"));
      vi.mocked(repository.markScreenshotUnavailable).mockRejectedValue(new Error("cleanup down"));
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await expect(writer.writeTyping(message, TAB_ID)).rejects.toThrow("dexie down");

      expect(warn).toHaveBeenCalledWith(
        "[background] Failed to mark the initial navigation screenshot unavailable:",
        expect.any(Error),
      );
      warn.mockRestore();
    });

    test("marks the initial navigation unavailable when first typing has no tab", async () => {
      const { writer, repository, frameSource } = setup();
      vi.mocked(repository.appendStep).mockResolvedValue(
        createStep({ id: "nav-1", kind: "navigation" }),
      );
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message);

      expect(frameSource.captureNavigation).not.toHaveBeenCalled();
      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1"]);
    });

    test("marks a finalized typing update as inactive", async () => {
      const { writer, repository } = setup();
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
        typingComplete: true,
      });

      await writer.writeTyping(message);

      expect(repository.upsertTypingStep).toHaveBeenCalledWith(
        expect.objectContaining({
          typingSessionId: "typing-1",
          typingActive: false,
          actionText: 'Type "helo"',
        }),
      );
    });

    test("deletes the typing row when the field becomes empty", async () => {
      const { writer, repository } = setup();
      const message = createMessage({
        action: "input",
        typedText: "",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message);

      expect(repository.deleteTypingStep).toHaveBeenCalledWith(session.id, "typing-1");
      expect(repository.upsertTypingStep).not.toHaveBeenCalled();
    });

    test("drops an input capture without a typing session id", async () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      const { writer, repository } = setup();

      await writer.writeTyping(createMessage({ action: "input", typedText: "hello" }));

      expect(repository.upsertTypingStep).not.toHaveBeenCalled();
      expect(warn).toHaveBeenCalledWith(
        "[background] Dropped typing capture without a typing session id",
      );
      warn.mockRestore();
    });
  });

  describe("writeNavigation", () => {
    test("skips a consecutive navigation to the same URL", async () => {
      const { writer, repository } = setup();
      vi.mocked(repository.getLastStep).mockResolvedValue(
        createStep({ kind: "navigation", action: "navigation" }),
      );

      await writer.writeNavigation({ url: "https://angular.dev", capturedAt: NOW });

      expect(repository.appendStep).not.toHaveBeenCalled();
      expect(repository.markScreenshotUnavailable).not.toHaveBeenCalled();
    });

    test("writes a row-only navigation step marked screenshot pending", async () => {
      const { writer, repository, frameSource } = setup();
      vi.mocked(repository.appendStep).mockResolvedValue(
        createStep({ id: "nav-1", kind: "navigation", action: "navigation" }),
      );

      await writer.writeNavigation({ url: "https://angular.dev/guide", capturedAt: NOW });

      expect(repository.appendStep).toHaveBeenCalledWith({
        sessionId: session.id,
        guideId: session.guideId,
        kind: "navigation",
        action: "navigation",
        actionText: 'Navigate to "https://angular.dev/guide"',
        url: "https://angular.dev/guide",
        capturedAt: NOW,
        screenshotState: "pending",
      });
      expect(frameSource.captureNavigation).not.toHaveBeenCalled();
      expect(repository.markScreenshotUnavailable).not.toHaveBeenCalled();
    });
  });

  describe("enrichNavigationScreenshot", () => {
    test("captures the destination page and attaches the screenshot", async () => {
      const { writer, repository, frameSource } = setup();

      await writer.enrichNavigationScreenshot("nav-1", TAB_ID, "https://angular.dev/guide");

      expect(frameSource.captureNavigation).toHaveBeenCalledWith(
        TAB_ID,
        "https://angular.dev/guide",
      );
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["nav-1"], {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
    });

    test("marks the navigation screenshot unavailable when the capture fails", async () => {
      const { writer, repository, frameSource } = setup();
      frameSource.captureNavigation.mockResolvedValue(null);

      await writer.enrichNavigationScreenshot("nav-1", TAB_ID, "https://angular.dev/guide");

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1"]);
    });

    test("marks the navigation screenshot unavailable when the capture throws", async () => {
      const { writer, repository, frameSource } = setup();
      frameSource.captureNavigation.mockRejectedValue(new Error("capture exploded"));

      await expect(
        writer.enrichNavigationScreenshot("nav-1", TAB_ID, "https://angular.dev/guide"),
      ).resolves.toBeUndefined();

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1"]);
    });
  });

  describe("abandonNavigationScreenshot", () => {
    test("marks the navigation screenshot unavailable", async () => {
      const { writer, repository } = setup();

      await expect(writer.abandonNavigationScreenshot("nav-1")).resolves.toBe(2);

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["nav-1"]);
    });
  });
});
