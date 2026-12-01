import { describe, expect, test, vi } from "vitest";

import { CliqRelayEvents } from "@repo/data-commons";

import { createCapturePrefetch } from "./capture-prefetch";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { RecordingStateMachine } from "@/models";

const TAB_ID = 5;
const WINDOW_ID = 2;

const sender = (
  tab: { id?: number; windowId?: number } | undefined = {
    id: TAB_ID,
    windowId: WINDOW_ID,
  },
) => ({ tab }) as never;

const primeMessage = {
  type: RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT,
  captureId: "capture-1",
  url: "https://angular.dev",
};

const captureMessage = (payload: Record<string, unknown> = {}) => ({
  source: "content-script" as const,
  type: CliqRelayEvents.CAPTURE_EVENT,
  payload: {
    action: "click" as const,
    url: "https://angular.dev",
    capturedAt: "2026-09-28T12:00:00.000Z",
    ...payload,
  },
});

const setup = (
  status: "idle" | "recording" | "paused" | "stopped" = "recording",
  streamActive = false,
  pinnedTabId?: number,
) => {
  const capture = vi.fn().mockResolvedValue(null);
  const captureInteraction = vi.fn().mockResolvedValue(null);
  const recording = {
    getSnapshot: () => ({ status }),
  } as Pick<RecordingStateMachine, "getSnapshot">;

  const prefetch = createCapturePrefetch({
    recording,
    pendingFrame: { capture },
    frameSource: {
      captureInteraction,
      isStreamActive: () => streamActive,
    },
    getPinnedTabId: () => pinnedTabId,
  });
  return { prefetch, capture, captureInteraction };
};

describe("capture prefetch", () => {
  test("captures a prime synchronously in the message turn", () => {
    const { prefetch, capture } = setup();
    const order: string[] = [];
    capture.mockImplementation(() => {
      order.push("capture");
      return Promise.resolve(null);
    });

    const result = prefetch(primeMessage, sender());
    order.push("after-call");

    expect(result?.captureId).toBe("capture-1");
    expect(order).toEqual(["capture", "after-call"]);
    expect(capture).toHaveBeenCalledWith({
      tabId: TAB_ID,
      windowId: WINDOW_ID,
      captureId: "capture-1",
      url: "https://angular.dev",
    });
  });

  test("skips a prime while the stream is active", () => {
    const { prefetch, capture } = setup("recording", true);

    expect(prefetch(primeMessage, sender())).toBeNull();
    expect(capture).not.toHaveBeenCalled();
  });

  test("starts an interaction frame synchronously", () => {
    const { prefetch, captureInteraction } = setup();
    const order: string[] = [];
    captureInteraction.mockImplementation(() => {
      order.push("capture");
      return Promise.resolve(null);
    });

    const result = prefetch(captureMessage({ captureId: "capture-1" }), sender());
    order.push("after-call");

    expect(order).toEqual(["capture", "after-call"]);
    expect(result?.frame).toBeInstanceOf(Promise);
    expect(captureInteraction).toHaveBeenCalledWith(
      TAB_ID,
      "2026-09-28T12:00:00.000Z",
      "capture-1",
    );
  });

  test("does not capture a typing update", () => {
    const { prefetch, capture, captureInteraction } = setup();

    prefetch(
      captureMessage({
        action: "input",
        typedText: "hello",
        typingSessionId: "typing-1",
      }),
      sender(),
    );

    expect(capture).not.toHaveBeenCalled();
    expect(captureInteraction).not.toHaveBeenCalled();
  });

  test("captures a prime while the worker has not restored recording state", () => {
    const { prefetch, capture } = setup("idle");

    prefetch(primeMessage, sender());

    expect(capture).toHaveBeenCalledTimes(1);
  });

  test("prefetches a cold-worker interaction that has a capture id", () => {
    const { prefetch, captureInteraction } = setup("idle");

    const result = prefetch(captureMessage({ captureId: "capture-1" }), sender());

    expect(result?.frame).toBeInstanceOf(Promise);
    expect(captureInteraction).toHaveBeenCalledWith(
      TAB_ID,
      "2026-09-28T12:00:00.000Z",
      "capture-1",
    );
  });

  test("does not capture an interaction without a capture id while not recording", () => {
    const { prefetch, capture, captureInteraction } = setup("paused");

    prefetch(captureMessage(), sender());

    expect(capture).not.toHaveBeenCalled();
    expect(captureInteraction).not.toHaveBeenCalled();
  });

  test("does not capture without a tab id or window id", () => {
    const { prefetch, capture, captureInteraction } = setup();

    prefetch(primeMessage, sender({ windowId: WINDOW_ID }));
    prefetch(primeMessage, sender({ id: TAB_ID }));
    prefetch(primeMessage, { tab: undefined } as never);

    expect(capture).not.toHaveBeenCalled();
    expect(captureInteraction).not.toHaveBeenCalled();
  });

  test("does not capture a prime or click from another tab", () => {
    const { prefetch, capture, captureInteraction } = setup("recording", false, TAB_ID + 1);

    expect(prefetch(primeMessage, sender())).toBeNull();
    expect(prefetch(captureMessage(), sender())).toBeNull();
    expect(capture).not.toHaveBeenCalled();
    expect(captureInteraction).not.toHaveBeenCalled();
  });

  test("ignores unrelated messages", () => {
    const { prefetch, capture, captureInteraction } = setup();

    prefetch({ type: "something-else" }, sender());

    expect(capture).not.toHaveBeenCalled();
    expect(captureInteraction).not.toHaveBeenCalled();
  });
});
