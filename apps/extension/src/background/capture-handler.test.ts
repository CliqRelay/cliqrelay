import { describe, expect, test, vi } from "vitest";

import { CliqRelayEvents } from "@repo/data-commons";

import { createCaptureHandler } from "./capture-handler";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { OutboxLifecycle, RecordingStateMachine } from "@/models";
import { createRecordingStateMachine } from "@/services/recording/recording.service";

const TAB_ID = 5;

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

type SetupOptions = {
  recording?: RecordingStateMachine;
  lifecycle?: OutboxLifecycle;
  isPinnedTabActive?: (tabId: number) => Promise<boolean>;
};

const setup = ({
  recording = createRecordingStateMachine("recording"),
  lifecycle = { status: "recording", isSignedOut: false, sessionId: "session-1", tabId: TAB_ID },
  isPinnedTabActive = async () => true,
}: SetupOptions = {}) => {
  const writer = {
    writeCapture: vi.fn().mockResolvedValue(null),
    writeTyping: vi.fn().mockResolvedValue(null),
    writeNavigation: vi.fn().mockResolvedValue(null),
    updateNavigationUrl: vi.fn().mockResolvedValue(undefined),
    enrichNavigationScreenshot: vi.fn().mockResolvedValue(undefined),
    abandonNavigationScreenshot: vi.fn().mockResolvedValue(0),
  };
  const screenshotBuffer = { prime: vi.fn().mockResolvedValue(undefined) };
  const lifecycleStore = { get: vi.fn().mockResolvedValue(lifecycle) };
  const onStateChanged = vi.fn().mockResolvedValue(undefined);

  const { handleCapture } = createCaptureHandler({
    writer,
    recording,
    lifecycleStore,
    screenshotBuffer,
    isPinnedTabActive,
    onStateChanged,
  });

  return { handleCapture, writer, screenshotBuffer, lifecycleStore, onStateChanged };
};

const sender = (tabId = TAB_ID) => ({ tab: { id: tabId, url: "https://angular.dev" } }) as never;

describe("capture handler", () => {
  describe("handleCapture", () => {
    test("writes a click through the local outbox writer with the tab URL", async () => {
      const { handleCapture, writer, onStateChanged } = setup();

      await handleCapture(clickMessage, sender());

      expect(writer.writeCapture).toHaveBeenCalledTimes(1);
      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, TAB_ID, "https://angular.dev");
      expect(writer.writeTyping).not.toHaveBeenCalled();
      await vi.waitFor(() => expect(onStateChanged).toHaveBeenCalledTimes(1), { timeout: 2000 });
    });

    test("writes free typing through the typing upsert path", async () => {
      const { handleCapture, writer } = setup();

      await handleCapture(typingMessage, sender());

      expect(writer.writeTyping).toHaveBeenCalledWith(typingMessage, TAB_ID, "https://angular.dev");
      expect(writer.writeCapture).not.toHaveBeenCalled();
    });

    test("ignores captures from tabs other than the pinned tab", async () => {
      const { handleCapture, writer } = setup();

      await handleCapture(clickMessage, sender(6));

      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(writer.writeTyping).not.toHaveBeenCalled();
    });

    test("does not write when recording is paused", async () => {
      const { handleCapture, writer } = setup({
        recording: createRecordingStateMachine("paused"),
      });

      await handleCapture(clickMessage, sender());

      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(writer.writeTyping).not.toHaveBeenCalled();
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

    test("coalesces a burst of writes into one state change", async () => {
      const { handleCapture, writer, onStateChanged } = setup();

      await Promise.all([
        handleCapture(clickMessage, sender()),
        handleCapture(clickMessage, sender()),
        handleCapture(clickMessage, sender()),
      ]);

      expect(writer.writeCapture).toHaveBeenCalledTimes(3);

      await vi.waitFor(() => expect(onStateChanged).toHaveBeenCalledTimes(1), { timeout: 2000 });
    });
  });

  describe("prime screenshot", () => {
    test("primes the screenshot buffer without touching the writer", async () => {
      const { handleCapture, writer, screenshotBuffer } = setup();

      const handled = await handleCapture(
        { type: RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT },
        sender(),
      );

      expect(handled).toBe(true);
      expect(screenshotBuffer.prime).toHaveBeenCalledWith(TAB_ID);
      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(writer.writeTyping).not.toHaveBeenCalled();
    });

    test("ignores a prime from another tab", async () => {
      const { handleCapture, screenshotBuffer } = setup();

      await handleCapture({ type: RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT }, sender(6));

      expect(screenshotBuffer.prime).not.toHaveBeenCalled();
    });

    test("ignores a prime while the pinned tab is not active", async () => {
      const { handleCapture, screenshotBuffer } = setup({
        isPinnedTabActive: async () => false,
      });

      await handleCapture({ type: RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT }, sender());

      expect(screenshotBuffer.prime).not.toHaveBeenCalled();
    });
  });
});
