import { beforeEach, describe, expect, test, vi } from "vitest";

import { CliqRelayEvents } from "@repo/data-commons";

import { createOutboxWriter } from "./outbox-writer.service";
import type {
  CaptureBridgeMessage,
  LocalSession,
  LocalStep,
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

  const screenshotBuffer = {
    take: vi.fn().mockResolvedValue({
      dataUrl: "data:image/png;base64,abc123",
      capturedAt: Date.now(),
    }),
    captureNavigation: vi.fn().mockResolvedValue({
      dataUrl: "data:image/png;base64,nav123",
      capturedAt: Date.now(),
    }),
  };

  const processScreenshot = vi.fn().mockResolvedValue(blobs);

  const writer = createOutboxWriter({
    repository,
    lifecycleStore,
    screenshotBuffer,
    processScreenshot,
  });

  return { writer, repository, lifecycleStore, screenshotBuffer, processScreenshot };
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
        TAB_ID,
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
        screenshotState: "none",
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
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["click-1"], {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
    });

    test("takes the primed frame for the captured tab URL", async () => {
      const { writer, screenshotBuffer, repository } = setup();
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockResolvedValueOnce(createStep({ id: "click-1" }));

      await writer.writeCapture(createMessage({}), TAB_ID, "https://angular.dev/guide");

      expect(screenshotBuffer.take).toHaveBeenCalledWith(TAB_ID, NOW, "https://angular.dev/guide");
      expect(screenshotBuffer.captureNavigation).not.toHaveBeenCalled();
    });

    test("captures a navigation frame for input change events", async () => {
      const { writer, screenshotBuffer } = setup();

      await writer.writeCapture(
        createMessage({ action: "input" }),
        TAB_ID,
        "https://angular.dev/guide",
      );

      expect(screenshotBuffer.captureNavigation).toHaveBeenCalledWith(
        TAB_ID,
        "https://angular.dev/guide",
      );
      expect(screenshotBuffer.take).not.toHaveBeenCalled();
    });

    test("marks only the interaction row unavailable when no frame is available", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockResolvedValueOnce(createStep({ id: "click-1" }));
      screenshotBuffer.take.mockResolvedValue(null);

      await expect(writer.writeCapture(createMessage({}), TAB_ID)).resolves.toMatchObject({
        id: "click-1",
      });

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["click-1"]);
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();
    });

    test("does not mark the initial navigation when the interaction row fails", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      vi.mocked(repository.appendStep)
        .mockResolvedValueOnce(createStep({ id: "nav-1", kind: "navigation" }))
        .mockRejectedValueOnce(new Error("dexie down"));

      await expect(writer.writeCapture(createMessage({}), TAB_ID)).rejects.toThrow("dexie down");

      expect(repository.markScreenshotUnavailable).not.toHaveBeenCalled();
      expect(screenshotBuffer.take).not.toHaveBeenCalled();
    });

    test("does not write when recording is not active", async () => {
      const { writer, repository, screenshotBuffer } = setup("paused");

      await writer.writeCapture(createMessage({}), TAB_ID);

      expect(repository.getSession).not.toHaveBeenCalled();
      expect(screenshotBuffer.take).not.toHaveBeenCalled();
    });
  });

  describe("writeTyping", () => {
    test("upserts one row per typing session with no screenshot", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      vi.mocked(repository.getLastStep).mockResolvedValue(createStep());
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID);

      expect(repository.upsertTypingStep).toHaveBeenCalledWith({
        sessionId: session.id,
        guideId: session.guideId,
        kind: "interaction",
        action: "input",
        actionText: 'Type "helo"',
        url: "https://angular.dev",
        capturedAt: NOW,
        typingSessionId: "typing-1",
        screenshotState: "none",
      });
      expect(screenshotBuffer.take).not.toHaveBeenCalled();
    });

    test("creates the initial navigation row without capturing a screenshot for first typing", async () => {
      const { writer, repository, screenshotBuffer, processScreenshot } = setup();
      vi.mocked(repository.appendStep).mockResolvedValue(
        createStep({ id: "nav-1", kind: "navigation" }),
      );
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID, "https://angular.dev/guide");

      expect(repository.appendStep).toHaveBeenCalledWith({
        sessionId: session.id,
        guideId: session.guideId,
        kind: "navigation",
        action: "navigation",
        actionText: 'Navigate to "https://angular.dev"',
        url: "https://angular.dev",
        capturedAt: NOW,
        screenshotState: "none",
      });
      expect(screenshotBuffer.take).not.toHaveBeenCalled();
      expect(processScreenshot).not.toHaveBeenCalled();
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();
      expect(repository.markScreenshotUnavailable).not.toHaveBeenCalled();
    });

    test("deletes the typing row when the field becomes empty", async () => {
      const { writer, repository } = setup();
      const message = createMessage({
        action: "input",
        typedText: "",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID);

      expect(repository.deleteTypingStep).toHaveBeenCalledWith(session.id, "typing-1");
      expect(repository.upsertTypingStep).not.toHaveBeenCalled();
    });

    test("drops an input capture without a typing session id", async () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      const { writer, repository } = setup();

      await writer.writeTyping(createMessage({ action: "input", typedText: "hello" }), TAB_ID);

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
      const { writer, repository, screenshotBuffer } = setup();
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
      expect(screenshotBuffer.captureNavigation).not.toHaveBeenCalled();
      expect(repository.markScreenshotUnavailable).not.toHaveBeenCalled();
    });
  });

  describe("enrichNavigationScreenshot", () => {
    test("captures the destination page and attaches the screenshot", async () => {
      const { writer, repository, screenshotBuffer } = setup();

      await writer.enrichNavigationScreenshot("nav-1", TAB_ID, "https://angular.dev/guide");

      expect(screenshotBuffer.captureNavigation).toHaveBeenCalledWith(
        TAB_ID,
        "https://angular.dev/guide",
      );
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["nav-1"], {
        screenshot: blobs.screenshotBlob,
        thumbnail: blobs.thumbnailBlob,
      });
    });

    test("marks the navigation screenshot unavailable when the capture fails", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      screenshotBuffer.captureNavigation.mockResolvedValue(null);

      await writer.enrichNavigationScreenshot("nav-1", TAB_ID, "https://angular.dev/guide");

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
