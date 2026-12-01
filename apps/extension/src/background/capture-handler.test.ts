import { describe, expect, test, vi } from "vitest";

import { CliqRelayEvents } from "@repo/data-commons";

import { createCaptureHandler } from "./capture-handler";
import type { PrefetchedFrame } from "./capture-prefetch";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type {
  OutboxLifecycle,
  PendingFrame,
  PendingFrameService,
  RecordingStateMachine,
  ScreenshotFrame,
} from "@/models";
import { createRecordingStateMachine } from "@/services/recording/recording.service";

const TAB_ID = 5;
const TAB_URL = "https://angular.dev/guide";

const clickMessage = {
  source: "content-script" as const,
  type: CliqRelayEvents.CAPTURE_EVENT,
  payload: {
    action: "click" as const,
    url: "https://angular.dev",
    capturedAt: "2026-09-28T12:00:00.000Z",
  },
};

const typingMessage = {
  source: "content-script" as const,
  type: CliqRelayEvents.CAPTURE_EVENT,
  payload: {
    action: "input" as const,
    url: "https://angular.dev",
    capturedAt: "2026-09-28T12:00:00.000Z",
    typedText: "hello",
    typingSessionId: "typing-1",
  },
};

const resolvedFrame: PendingFrame = {
  dataUrl: "data:image/jpeg;base64,abc123",
  tabId: TAB_ID,
  url: "https://angular.dev",
  capturedAt: Date.parse("2026-09-28T12:00:00.000Z"),
};

const prefetchedFrame = (
  frame: Promise<ScreenshotFrame | null> = Promise.resolve(resolvedFrame),
  captureId?: string,
): PrefetchedFrame => ({
  ...(captureId !== undefined ? { captureId } : {}),
  frame,
});

type SetupOptions = {
  recording?: RecordingStateMachine;
  lifecycle?: OutboxLifecycle;
  isPinnedTabActive?: (tabId: number) => Promise<boolean>;
  isStreamActive?: () => boolean;
  pendingFrame?: Partial<Pick<PendingFrameService, "discard">>;
};

const setup = ({
  recording = createRecordingStateMachine("recording"),
  lifecycle = { status: "recording", isSignedOut: false, sessionId: "session-1", tabId: TAB_ID },
  isPinnedTabActive = async () => true,
  isStreamActive = () => false,
  pendingFrame: overrides,
}: SetupOptions = {}) => {
  const writer = {
    writeCapture: vi.fn().mockResolvedValue(null),
    writeTyping: vi.fn().mockResolvedValue(null),
    writeNavigation: vi.fn().mockResolvedValue(null),
    updateNavigationUrl: vi.fn().mockResolvedValue(undefined),
    enrichNavigationScreenshot: vi.fn().mockResolvedValue(undefined),
    abandonNavigationScreenshot: vi.fn().mockResolvedValue(0),
  };
  const pendingFrame: Pick<PendingFrameService, "discard"> = {
    discard: vi.fn<PendingFrameService["discard"]>().mockResolvedValue(undefined),
    ...overrides,
  };
  const lifecycleStore = { get: vi.fn().mockResolvedValue(lifecycle) };
  const onStateChanged = vi.fn().mockResolvedValue(undefined);

  const { handleCapture } = createCaptureHandler({
    writer,
    recording,
    lifecycleStore,
    pendingFrame,
    isPinnedTabActive,
    isStreamActive,
    onStateChanged,
  });

  return { handleCapture, writer, pendingFrame, lifecycleStore, onStateChanged };
};

const sender = (tabId = TAB_ID) => ({ tab: { id: tabId, url: TAB_URL } }) as never;

describe("capture handler", () => {
  describe("handleCapture", () => {
    test("writes a click once the write resolves", async () => {
      const { handleCapture, writer, onStateChanged } = setup();
      let resolveWrite!: () => void;
      writer.writeCapture.mockReturnValue(
        new Promise((resolve) => {
          resolveWrite = () => resolve(null);
        }),
      );

      const handling = handleCapture(clickMessage, sender());
      await vi.waitFor(() => expect(writer.writeCapture).toHaveBeenCalled());
      expect(onStateChanged).not.toHaveBeenCalled();

      resolveWrite();
      await expect(handling).resolves.toBe(true);

      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, { tabId: TAB_ID });
      expect(writer.writeTyping).not.toHaveBeenCalled();
      expect(onStateChanged).toHaveBeenCalled();
    });

    test("passes the prefetched interaction frame to the writer", async () => {
      const { handleCapture, writer } = setup();
      const prefetched = prefetchedFrame();

      await handleCapture(clickMessage, sender(), prefetched);

      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, {
        tabId: TAB_ID,
        frame: prefetched.frame,
      });
    });

    test("passes a failed prefetched frame through as null", async () => {
      const { handleCapture, writer } = setup();
      const prefetched = prefetchedFrame(Promise.resolve(null));

      await expect(handleCapture(clickMessage, sender(), prefetched)).resolves.toBe(true);

      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, {
        tabId: TAB_ID,
        frame: prefetched.frame,
      });
    });

    test("writes free typing through the typing upsert path", async () => {
      const { handleCapture, writer } = setup();

      await handleCapture(typingMessage, sender());

      expect(writer.writeTyping).toHaveBeenCalledWith(typingMessage);
      expect(writer.writeCapture).not.toHaveBeenCalled();
    });

    test("does not write when recording is paused and discards the prefetched frame", async () => {
      const { handleCapture, writer, pendingFrame } = setup({
        recording: createRecordingStateMachine("paused"),
      });

      await handleCapture(
        clickMessage,
        sender(),
        prefetchedFrame(Promise.resolve(resolvedFrame), "prefetched-1"),
      );

      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(writer.writeTyping).not.toHaveBeenCalled();
      expect(pendingFrame.discard).toHaveBeenCalledWith("prefetched-1");
    });

    test("drops a capture from another tab and discards the prefetched frame", async () => {
      const { handleCapture, writer, pendingFrame } = setup();

      await handleCapture(
        clickMessage,
        sender(TAB_ID + 1),
        prefetchedFrame(Promise.resolve(resolvedFrame), "prefetched-1"),
      );

      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(pendingFrame.discard).toHaveBeenCalledWith("prefetched-1");
    });

    test("allows a legacy capture when no tab is pinned", async () => {
      const { handleCapture, writer } = setup({
        lifecycle: { status: "recording", isSignedOut: false, sessionId: "session-1" },
      });

      await handleCapture(clickMessage, sender());

      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, { tabId: TAB_ID });
    });

    test("warns at most once when captures arrive without a recording session", async () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      const { handleCapture, writer } = setup({
        recording: createRecordingStateMachine("idle"),
      });

      await handleCapture(clickMessage, sender());
      await handleCapture(clickMessage, sender());

      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(warn).toHaveBeenCalledTimes(1);
      expect(warn).toHaveBeenCalledWith("[background] Dropped capture: status=idle action=click");

      warn.mockRestore();
    });

    test("keeps the handler alive when the writer fails", async () => {
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      const { handleCapture, writer, onStateChanged } = setup();
      writer.writeCapture.mockRejectedValue(new Error("dexie down"));

      await expect(handleCapture(clickMessage, sender())).resolves.toBe(true);

      expect(warn).toHaveBeenCalledWith(
        "[background] Local capture write failed:",
        expect.any(Error),
      );
      expect(onStateChanged).toHaveBeenCalled();
      warn.mockRestore();
    });

    test("ignores messages that are not captures", async () => {
      const { handleCapture, writer, lifecycleStore } = setup();

      await expect(handleCapture({ type: "something-else" }, sender())).resolves.toBe(false);

      expect(lifecycleStore.get).not.toHaveBeenCalled();
      expect(writer.writeCapture).not.toHaveBeenCalled();
    });
  });

  describe("prime screenshot", () => {
    const primeMessage = {
      type: RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT,
      captureId: "capture-1",
      url: "https://angular.dev",
    };

    test("keeps a valid prefetched frame without writing a step", async () => {
      const { handleCapture, writer, pendingFrame } = setup();
      const prefetched = prefetchedFrame(Promise.resolve(resolvedFrame), "capture-1");

      await expect(handleCapture(primeMessage, sender(), prefetched)).resolves.toBe(true);

      expect(pendingFrame.discard).not.toHaveBeenCalled();
      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(writer.writeTyping).not.toHaveBeenCalled();
    });

    test("ignores a prime while the stream is active", async () => {
      const { handleCapture, writer, pendingFrame } = setup({
        isStreamActive: () => true,
      });

      await expect(handleCapture(primeMessage, sender())).resolves.toBe(true);

      expect(pendingFrame.discard).not.toHaveBeenCalled();
      expect(writer.writeCapture).not.toHaveBeenCalled();
    });

    test("discards a prime from another tab", async () => {
      const { handleCapture, pendingFrame } = setup();

      await handleCapture(primeMessage, sender(TAB_ID + 1));

      expect(pendingFrame.discard).toHaveBeenCalledWith("capture-1");
    });

    test("discards a prime while the pinned tab is not active", async () => {
      const { handleCapture, pendingFrame } = setup({
        isPinnedTabActive: async () => false,
      });

      await handleCapture(primeMessage, sender());

      expect(pendingFrame.discard).toHaveBeenCalledWith("capture-1");
    });

    test("discards a prime while recording is paused", async () => {
      const { handleCapture, pendingFrame } = setup({
        recording: createRecordingStateMachine("paused"),
      });

      await handleCapture(primeMessage, sender());

      expect(pendingFrame.discard).toHaveBeenCalledWith("capture-1");
    });

    test("discards a prime when no tab is pinned", async () => {
      const { handleCapture, pendingFrame } = setup({
        lifecycle: { status: "recording", isSignedOut: false, sessionId: "session-1" },
      });

      await handleCapture(primeMessage, sender());

      expect(pendingFrame.discard).toHaveBeenCalledWith("capture-1");
    });

    test("does not lose the click when the prefetched frame is null", async () => {
      const { handleCapture, writer } = setup();
      const prefetched = prefetchedFrame(Promise.resolve(null), "capture-1");

      await handleCapture(primeMessage, sender(), prefetched);
      await handleCapture(clickMessage, sender());

      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, { tabId: TAB_ID });
    });
  });
});
