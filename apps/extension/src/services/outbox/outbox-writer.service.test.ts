import { beforeEach, describe, expect, test, vi } from "vitest";

import { CliqRelayEvents } from "@repo/data-commons";

import { createOutboxWriter } from "./outbox-writer.service";
import type {
  CaptureBridgeMessage,
  LocalSession,
  LocalStep,
  RecordingLifecycleStore,
  ScreenshotFrame,
} from "@/models";
import type { OutboxRepository } from "@/services/outbox/outbox.repository";

const NOW = "2026-11-24T10:00:00.000Z";
const TAB_ID = 5;
const TAB_URL = "https://angular.dev";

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

const createFrame = (): ScreenshotFrame => ({
  dataUrl: "data:image/png;base64,abc123",
  capturedAt: Date.parse(NOW),
  blob: new Blob(["frame"]),
});

const deferred = () => {
  let resolve!: () => void;
  const promise = new Promise<void>((resolvePromise) => {
    resolve = resolvePromise;
  });
  return { promise, resolve };
};

const setup = (status: "idle" | "recording" | "paused" | "stopped" = "recording") => {
  const lifecycleStore = {
    get: vi.fn().mockResolvedValue({ status, isSignedOut: false, sessionId: session.id }),
    set: vi.fn(),
    patch: vi.fn(),
  } as unknown as RecordingLifecycleStore;

  let stepCounter = 0;
  const repository = {
    getSession: vi.fn().mockResolvedValue(session),
    getLastStep: vi.fn().mockResolvedValue(undefined),
    listSteps: vi.fn().mockResolvedValue([]),
    appendStep: vi.fn().mockImplementation(async (input: { kind: string }) =>
      createStep({
        id: `step-${++stepCounter}`,
        kind: input.kind === "navigation" ? "navigation" : "interaction",
      }),
    ),
    appendStepWithBlobs: vi.fn().mockResolvedValue(createStep()),
    upsertTypingStep: vi.fn().mockResolvedValue(createStep({ action: "input" })),
    deleteTypingStep: vi.fn().mockResolvedValue(true),
    attachStepBlobs: vi.fn().mockResolvedValue(1),
    markScreenshotUnavailable: vi.fn().mockResolvedValue(1),
    updateNavigationStepUrl: vi.fn().mockResolvedValue(undefined),
  } as unknown as OutboxRepository;

  const screenshotBuffer = {
    take: vi.fn().mockResolvedValue(createFrame()),
    captureNavigation: vi.fn().mockResolvedValue(createFrame()),
  };

  const processScreenshot = vi.fn().mockResolvedValue({
    screenshotBlob: new Blob(["screenshot"]),
    thumbnailBlob: new Blob(["thumbnail"]),
    width: 100,
    height: 50,
  });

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
    test("writes rows before the screenshot settles and enriches them afterwards", async () => {
      const { writer, repository, processScreenshot } = setup();
      const gate = deferred();
      processScreenshot.mockImplementation(async () => {
        await gate.promise;
        return {
          screenshotBlob: new Blob(["screenshot"]),
          thumbnailBlob: new Blob(["thumbnail"]),
          width: 100,
          height: 50,
        };
      });

      const pending = writer.writeCapture(createMessage({}), TAB_ID, TAB_URL);

      await vi.waitFor(() => expect(repository.appendStep).toHaveBeenCalledTimes(2));
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();

      gate.resolve();
      await pending;

      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["step-1", "step-2"], {
        screenshot: expect.any(Blob),
        thumbnail: expect.any(Blob),
      });
    });

    test("writes the interaction step even when no screenshot frame is available", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      screenshotBuffer.take.mockResolvedValue(null);

      await writer.writeCapture(createMessage({}), TAB_ID, TAB_URL);

      expect(repository.appendStep).toHaveBeenCalledTimes(2);
      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["step-1", "step-2"]);
      expect(repository.attachStepBlobs).not.toHaveBeenCalled();
    });

    test("shares one capture between the initial navigation and the interaction", async () => {
      const { writer, repository, screenshotBuffer, processScreenshot } = setup();

      await writer.writeCapture(createMessage({}), TAB_ID, TAB_URL);

      expect(screenshotBuffer.take).toHaveBeenCalledWith(TAB_ID, NOW, TAB_URL);
      expect(processScreenshot).toHaveBeenCalledTimes(1);
      expect(repository.attachStepBlobs).toHaveBeenCalledTimes(1);
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(
        ["step-1", "step-2"],
        expect.anything(),
      );
    });

    test("does not add an initial navigation when steps already exist", async () => {
      const { writer, repository } = setup();
      vi.mocked(repository.getLastStep).mockResolvedValue(createStep({ id: "existing" }));

      await writer.writeCapture(createMessage({}), TAB_ID, TAB_URL);

      expect(repository.appendStep).toHaveBeenCalledTimes(1);
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["step-1"], expect.anything());
    });

    test("uses a fresh capture for change events", async () => {
      const { writer, screenshotBuffer } = setup();

      await writer.writeCapture(
        createMessage({ action: "input", targetElement: { tagName: "SELECT" } }),
        TAB_ID,
        TAB_URL,
      );

      expect(screenshotBuffer.captureNavigation).toHaveBeenCalledWith(TAB_ID, TAB_URL);
      expect(screenshotBuffer.take).not.toHaveBeenCalled();
    });

    test("does not write when recording is not active", async () => {
      const { writer, repository, screenshotBuffer } = setup("paused");

      await writer.writeCapture(createMessage({}), TAB_ID, TAB_URL);

      expect(repository.getSession).not.toHaveBeenCalled();
      expect(screenshotBuffer.take).not.toHaveBeenCalled();
    });
  });

  describe("writeTyping", () => {
    test("upserts one local step per typing session without a screenshot", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      vi.mocked(repository.getLastStep).mockResolvedValue(createStep());
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID, TAB_URL);

      expect(screenshotBuffer.take).not.toHaveBeenCalled();
      expect(repository.upsertTypingStep).toHaveBeenCalledWith(
        expect.objectContaining({
          action: "input",
          actionText: 'Type "helo"',
          typingSessionId: "typing-1",
          screenshotState: "none",
        }),
      );
    });

    test("enriches only the initial navigation row", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      vi.mocked(repository.getLastStep).mockResolvedValue(undefined);
      const message = createMessage({
        action: "input",
        typedText: "helo",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID, TAB_URL);

      expect(screenshotBuffer.take).toHaveBeenCalledWith(TAB_ID, NOW, TAB_URL);
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["step-1"], expect.anything());
      expect(repository.attachStepBlobs).not.toHaveBeenCalledWith(
        expect.arrayContaining(["step-2"]),
        expect.anything(),
      );
    });

    test("deletes the typing step when the field becomes empty", async () => {
      const { writer, repository } = setup();
      const message = createMessage({
        action: "input",
        typedText: "",
        typingSessionId: "typing-1",
      });

      await writer.writeTyping(message, TAB_ID, TAB_URL);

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
    });

    test("writes a row-only navigation step marked screenshot pending", async () => {
      const { writer, repository, screenshotBuffer } = setup();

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
    });

    test("collapses a redirect by updating the provisional row", async () => {
      const { writer, repository } = setup();

      await writer.updateNavigationUrl("step-1", "https://angular.dev/final");

      expect(repository.updateNavigationStepUrl).toHaveBeenCalledWith(
        "step-1",
        "https://angular.dev/final",
        'Navigate to "https://angular.dev/final"',
      );
    });
  });

  describe("enrichNavigationScreenshot", () => {
    test("captures the destination page and attaches the screenshot", async () => {
      const { writer, repository, screenshotBuffer } = setup();

      await writer.enrichNavigationScreenshot("step-1", TAB_ID, "https://angular.dev/guide");

      expect(screenshotBuffer.captureNavigation).toHaveBeenCalledWith(
        TAB_ID,
        "https://angular.dev/guide",
      );
      expect(repository.attachStepBlobs).toHaveBeenCalledWith(["step-1"], expect.anything());
    });

    test("marks the navigation screenshot unavailable when the capture fails", async () => {
      const { writer, repository, screenshotBuffer } = setup();
      screenshotBuffer.captureNavigation.mockResolvedValue(null);

      await writer.enrichNavigationScreenshot("step-1", TAB_ID, "https://angular.dev/guide");

      expect(repository.markScreenshotUnavailable).toHaveBeenCalledWith(["step-1"]);
    });
  });
});
