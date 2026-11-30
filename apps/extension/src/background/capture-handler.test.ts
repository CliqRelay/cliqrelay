import { describe, expect, test, vi } from "vitest";

import { CliqRelayEvents } from "@repo/data-commons";

import { createCaptureHandler } from "./capture-handler";
import type { OutboxLifecycle, RecordingStateMachine } from "@/models";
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

type SetupOptions = {
  recording?: RecordingStateMachine;
  lifecycle?: OutboxLifecycle;
};

const setup = ({
  recording = createRecordingStateMachine("recording"),
  lifecycle = { status: "recording", isSignedOut: false, sessionId: "session-1", tabId: TAB_ID },
}: SetupOptions = {}) => {
  const writer = {
    writeCapture: vi.fn().mockResolvedValue(null),
    writeTyping: vi.fn().mockResolvedValue(null),
    writeNavigation: vi.fn().mockResolvedValue(null),
  };
  const lifecycleStore = { get: vi.fn().mockResolvedValue(lifecycle) };
  const onStateChanged = vi.fn().mockResolvedValue(undefined);

  const { handleCapture } = createCaptureHandler({
    writer,
    recording,
    lifecycleStore,
    onStateChanged,
  });

  return { handleCapture, writer, lifecycleStore, onStateChanged };
};

const sender = (tabId = TAB_ID) => ({ tab: { id: tabId, url: TAB_URL } }) as never;

describe("capture handler", () => {
  describe("handleCapture", () => {
    test("writes a click with the tab URL and waits for the write", async () => {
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

      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, TAB_ID, TAB_URL);
      expect(writer.writeTyping).not.toHaveBeenCalled();
      expect(onStateChanged).toHaveBeenCalled();
    });

    test("writes free typing through the typing upsert path", async () => {
      const { handleCapture, writer } = setup();

      await handleCapture(typingMessage, sender());

      expect(writer.writeTyping).toHaveBeenCalledWith(typingMessage, TAB_ID, TAB_URL);
      expect(writer.writeCapture).not.toHaveBeenCalled();
    });

    test("does not write when recording is paused", async () => {
      const { handleCapture, writer } = setup({
        recording: createRecordingStateMachine("paused"),
      });

      await handleCapture(clickMessage, sender());

      expect(writer.writeCapture).not.toHaveBeenCalled();
      expect(writer.writeTyping).not.toHaveBeenCalled();
    });

    test("drops a capture from a tab other than the pinned tab", async () => {
      const { handleCapture, writer } = setup();

      await handleCapture(clickMessage, sender(TAB_ID + 1));

      expect(writer.writeCapture).not.toHaveBeenCalled();
    });

    test("allows a legacy capture when no tab is pinned", async () => {
      const { handleCapture, writer } = setup({
        lifecycle: { status: "recording", isSignedOut: false, sessionId: "session-1" },
      });

      await handleCapture(clickMessage, sender());

      expect(writer.writeCapture).toHaveBeenCalledWith(clickMessage, TAB_ID, TAB_URL);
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
});
