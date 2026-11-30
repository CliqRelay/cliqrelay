// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createCaptureService } from "./capture.service";
import type { CaptureEventPayload } from "@/models";

const createHarness = (
  options: { primeScreenshot?: () => void; shouldPrime?: () => boolean } = {},
) => {
  const sink = vi.fn();
  const primeScreenshot = vi.fn(options.primeScreenshot);
  const service = createCaptureService({
    sink,
    primeScreenshot,
    shouldPrime: options.shouldPrime,
  });
  const stop = service.start(document);

  const input = document.createElement("input");
  document.body.append(input);

  const payloads = (): CaptureEventPayload[] =>
    sink.mock.calls.map(([message]) => message.payload as CaptureEventPayload);

  const typingPayloads = (): CaptureEventPayload[] =>
    payloads().filter((payload) => payload.typedText != null);

  const type = (key: string) => {
    input.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
    vi.advanceTimersByTime(500);
  };

  return { sink, primeScreenshot, stop, input, payloads, typingPayloads, type };
};

describe("capture service typing session", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.body.innerHTML = "";
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  test("reuses one typing session id within a typing burst", () => {
    const { typingPayloads, type } = createHarness();

    type("a");
    type("b");

    const [first, second] = typingPayloads();
    expect(first?.typedText).toBe("a");
    expect(second?.typedText).toBe("ab");
    expect(first?.typingSessionId).toEqual(expect.any(String));
    expect(second?.typingSessionId).toBe(first?.typingSessionId);
  });

  test("starts a new typing session after the field blurs", () => {
    const { input, typingPayloads, type } = createHarness();

    type("a");
    input.dispatchEvent(new FocusEvent("blur", { bubbles: true }));
    type("b");

    const [first, second] = typingPayloads();
    expect(first?.typingSessionId).toEqual(expect.any(String));
    expect(second?.typingSessionId).toEqual(expect.any(String));
    expect(second?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("starts a new typing session after Enter", () => {
    const { input, typingPayloads, type } = createHarness();

    type("a");
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    vi.advanceTimersByTime(500);
    type("b");

    const [first, , afterEnter] = typingPayloads();
    expect(afterEnter?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("starts a new typing session after clicking away", () => {
    const { typingPayloads, type } = createHarness();

    type("a");
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
    type("b");

    const [first, second] = typingPayloads();
    expect(second?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("starts a new typing session after navigation", () => {
    const { typingPayloads, type } = createHarness();

    type("a");
    window.dispatchEvent(new Event("pagehide"));
    type("b");

    const [first, second] = typingPayloads();
    expect(second?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("ends the typing session when the field becomes empty", () => {
    const { input, typingPayloads, type } = createHarness();

    type("a");
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Backspace", bubbles: true }));
    vi.advanceTimersByTime(500);
    type("b");

    const [first, cleared, next] = typingPayloads();
    expect(cleared?.typedText).toBe("");
    expect(cleared?.typingSessionId).toBe(first?.typingSessionId);
    expect(next?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("flushes and ends the session when the content script is invalidated", () => {
    const { input, stop, typingPayloads } = createHarness();

    input.dispatchEvent(new KeyboardEvent("keydown", { key: "x", bubbles: true }));
    expect(typingPayloads()).toHaveLength(0);

    stop();

    const [first] = typingPayloads();
    expect(first?.typedText).toBe("x");
    expect(first?.typingSessionId).toEqual(expect.any(String));
  });
});

describe("capture service screenshot priming", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.body.innerHTML = "";
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const pointerDown = (button = 0) =>
    document.body.dispatchEvent(
      new MouseEvent("pointerdown", { button, bubbles: true, cancelable: true }),
    );

  test("primes on a primary pointerdown", () => {
    const { primeScreenshot } = createHarness();

    pointerDown();

    expect(primeScreenshot).toHaveBeenCalledTimes(1);
  });

  test("does not prime on a secondary pointerdown", () => {
    const { primeScreenshot } = createHarness();

    pointerDown(2);

    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("primes for Enter and modifier keydowns", () => {
    const { primeScreenshot } = createHarness();

    document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    vi.advanceTimersByTime(600);
    document.body.dispatchEvent(
      new KeyboardEvent("keydown", { key: "k", ctrlKey: true, bubbles: true }),
    );

    expect(primeScreenshot).toHaveBeenCalledTimes(2);
  });

  test("does not prime on Space or ordinary typing", () => {
    const { primeScreenshot } = createHarness();

    document.body.dispatchEvent(new KeyboardEvent("keydown", { key: " ", bubbles: true }));
    document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "a", bubbles: true }));

    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("throttles prime messages", () => {
    const { primeScreenshot } = createHarness();

    pointerDown();
    pointerDown();
    vi.advanceTimersByTime(100);
    pointerDown();

    expect(primeScreenshot).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(500);
    pointerDown();

    expect(primeScreenshot).toHaveBeenCalledTimes(2);
  });

  test("does not prime while not recording", () => {
    const { primeScreenshot } = createHarness({ shouldPrime: () => false });

    pointerDown();

    expect(primeScreenshot).not.toHaveBeenCalled();
  });
});
