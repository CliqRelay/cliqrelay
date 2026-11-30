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

const setup = (status: "idle" | "recording" | "paused" | "stopped" = "recording") => {
  const capture = vi.fn().mockResolvedValue(null);
  const recording = {
    getSnapshot: () => ({ status }),
  } as Pick<RecordingStateMachine, "getSnapshot">;

  const prefetch = createCapturePrefetch({ recording, pendingFrame: { capture } });
  return { prefetch, capture };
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

  test("captures an interaction that has no capture id", () => {
    const { prefetch, capture } = setup();

    const result = prefetch(captureMessage(), sender());

    expect(result?.captureId).toEqual(expect.any(String));
    expect(capture).toHaveBeenCalledWith({
      tabId: TAB_ID,
      windowId: WINDOW_ID,
      captureId: result?.captureId,
      url: "https://angular.dev",
    });
  });

  test("does not capture an interaction that is already primed", () => {
    const { prefetch, capture } = setup();

    prefetch(captureMessage({ captureId: "capture-1" }), sender());

    expect(capture).not.toHaveBeenCalled();
  });

  test("does not capture a typing update", () => {
    const { prefetch, capture } = setup();

    prefetch(
      captureMessage({
        action: "input",
        typedText: "hello",
        typingSessionId: "typing-1",
      }),
      sender(),
    );

    expect(capture).not.toHaveBeenCalled();
  });

  test("captures a prime while the worker has not restored recording state", () => {
    const { prefetch, capture } = setup("idle");

    prefetch(primeMessage, sender());

    expect(capture).toHaveBeenCalledTimes(1);
  });

  test("does not capture an interaction while not recording", () => {
    const { prefetch, capture } = setup("paused");

    prefetch(captureMessage(), sender());

    expect(capture).not.toHaveBeenCalled();
  });

  test("does not capture without a tab id or window id", () => {
    const { prefetch, capture } = setup();

    prefetch(primeMessage, sender({ windowId: WINDOW_ID }));
    prefetch(primeMessage, sender({ id: TAB_ID }));
    prefetch(primeMessage, { tab: undefined } as never);

    expect(capture).not.toHaveBeenCalled();
  });

  test("ignores unrelated messages", () => {
    const { prefetch, capture } = setup();

    prefetch({ type: "something-else" }, sender());

    expect(capture).not.toHaveBeenCalled();
  });
});
