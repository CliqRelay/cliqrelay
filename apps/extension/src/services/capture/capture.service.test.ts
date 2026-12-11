// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createCaptureService } from "./capture.service";
import type { CaptureEventPayload } from "@/models";

const createHarness = (
  options: {
    primeScreenshot?: (captureId: string, url: string) => void;
    shouldPrime?: () => boolean;
    capturePreferences?: () => { captureClicks: boolean; captureInput: boolean };
  } = {},
) => {
  const sink = vi.fn();
  const primeScreenshot = vi.fn(options.primeScreenshot);
  const service = createCaptureService({
    sink,
    primeScreenshot,
    shouldPrime: options.shouldPrime,
    capturePreferences: options.capturePreferences,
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

    const [first, finalize, next] = typingPayloads();
    expect(first?.typingSessionId).toEqual(expect.any(String));
    expect(finalize?.typingComplete).toBe(true);
    expect(next?.typingSessionId).toEqual(expect.any(String));
    expect(next?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("starts a new typing session after Enter", () => {
    const { input, typingPayloads, type } = createHarness();

    type("a");
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    vi.advanceTimersByTime(500);
    type("b");

    const [first, finalize, afterEnter] = typingPayloads();
    expect(finalize?.typingComplete).toBe(true);
    expect(afterEnter?.typedText).toBe("b");
    expect(afterEnter?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("starts a new typing session after clicking away", () => {
    const { typingPayloads, type } = createHarness();

    type("a");
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
    type("b");

    const [first, finalize, second] = typingPayloads();
    expect(finalize?.typingComplete).toBe(true);
    expect(second?.typingSessionId).not.toBe(first?.typingSessionId);
  });

  test("starts a new typing session after navigation", () => {
    const { typingPayloads, type } = createHarness();

    type("a");
    window.dispatchEvent(new Event("pagehide"));
    type("b");

    const [first, finalize, second] = typingPayloads();
    expect(finalize?.typingComplete).toBe(true);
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
    expect(first?.typingComplete).toBe(true);
  });

  test("emits a finalize message on blur without a second input capture", () => {
    const { input, payloads, type } = createHarness();

    type("h");
    input.dispatchEvent(new FocusEvent("blur", { bubbles: true }));

    const [update, finalize] = payloads();
    expect(update).toMatchObject({ typedText: "h" });
    expect(finalize).toMatchObject({ typedText: "h", typingComplete: true });
    expect(payloads().every((payload) => payload.typedText != null)).toBe(true);
  });

  test("emits nothing on blur without typing", () => {
    const { input, payloads } = createHarness();

    input.dispatchEvent(new FocusEvent("blur", { bubbles: true }));
    vi.advanceTimersByTime(500);

    expect(payloads()).toHaveLength(0);
  });

  test("clears the buffer across an Enter boundary", () => {
    const { input, typingPayloads, type } = createHarness();

    type("o");
    type("l");
    type("d");
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    vi.advanceTimersByTime(500);
    type("n");

    const afterEnter = typingPayloads().at(-1);
    expect(afterEnter?.typedText).toBe("n");
  });

  test("ignores the keyboard activation click that Enter synthesizes", () => {
    const { input, payloads, type } = createHarness();

    type("a");
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 0 }));

    expect(payloads().some((payload) => payload.action === "click")).toBe(false);
  });

  test("captures a pointer click after Enter", () => {
    const { payloads, type } = createHarness();

    type("a");
    document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    document.body.dispatchEvent(
      new MouseEvent("pointerdown", { button: 0, bubbles: true, cancelable: true }),
    );
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(1);
  });

  test("captures the keyboard activation click of a button without typed text", () => {
    const { input, payloads } = createHarness();

    input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 0 }));

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(1);
  });
});

describe("capture service sensitive fields", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.body.innerHTML = "";
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const dispatchAll = (input: HTMLInputElement) => {
    input.dispatchEvent(
      new MouseEvent("pointerdown", { button: 0, bubbles: true, cancelable: true }),
    );
    input.dispatchEvent(new KeyboardEvent("keydown", { key: "a", bubbles: true }));
    vi.advanceTimersByTime(500);
    input.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
    input.dispatchEvent(new FocusEvent("blur", { bubbles: true }));
    vi.advanceTimersByTime(500);
  };

  test("password fields emit nothing and do not prime", () => {
    const { input, payloads, primeScreenshot } = createHarness();
    input.type = "password";

    dispatchAll(input);

    expect(payloads()).toHaveLength(0);
    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("sensitive autocomplete fields emit nothing and do not prime", () => {
    const { input, payloads, primeScreenshot } = createHarness();
    input.setAttribute("autocomplete", "new-password");

    dispatchAll(input);

    expect(payloads()).toHaveLength(0);
    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("sensitive keyword fields emit nothing and do not prime", () => {
    const { input, payloads, primeScreenshot } = createHarness();
    input.name = "cardNumber";

    dispatchAll(input);

    expect(payloads()).toHaveLength(0);
    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("clears the primed capture id when a sensitive pointerdown is skipped", () => {
    const { input, payloads } = createHarness();
    input.type = "password";

    document.body.dispatchEvent(
      new MouseEvent("pointerdown", { button: 0, bubbles: true, cancelable: true }),
    );
    input.dispatchEvent(
      new MouseEvent("pointerdown", { button: 0, bubbles: true, cancelable: true }),
    );
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    const [click] = payloads().filter((payload) => payload.action === "click");
    expect(click?.captureId).toBeUndefined();
  });

  test("clears the primed capture id when a click produces no payload", () => {
    const { input, payloads } = createHarness();
    input.type = "password";

    document.body.dispatchEvent(
      new MouseEvent("pointerdown", { button: 0, bubbles: true, cancelable: true }),
    );
    input.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    const [click] = payloads().filter((payload) => payload.action === "click");
    expect(click?.captureId).toBeUndefined();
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

  const click = () =>
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

  test("primes on a primary pointerdown with a capture id and URL", () => {
    const { primeScreenshot } = createHarness();

    pointerDown();

    expect(primeScreenshot).toHaveBeenCalledWith(expect.any(String), window.location.href);
  });

  test("primes every rapid pointerdown with a distinct id", () => {
    const { primeScreenshot } = createHarness();

    pointerDown();
    pointerDown();

    expect(primeScreenshot).toHaveBeenCalledTimes(2);
    const ids = primeScreenshot.mock.calls.map(([captureId]) => captureId);
    expect(new Set(ids).size).toBe(2);
  });

  test("does not prime on a secondary pointerdown", () => {
    const { primeScreenshot } = createHarness();

    pointerDown(2);

    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("attaches the primed id to a modifier keypress and clears it", () => {
    const { primeScreenshot, payloads } = createHarness();

    document.body.dispatchEvent(
      new KeyboardEvent("keydown", { key: "k", ctrlKey: true, bubbles: true }),
    );

    const captureId = primeScreenshot.mock.calls[0]?.[0];
    const keypress = payloads().find((payload) => payload.action === "keypress");
    expect(keypress?.captureId).toBe(captureId);

    click();
    expect(payloads().find((payload) => payload.action === "click")?.captureId).toBeUndefined();
  });

  test("attaches the last prime id to the next click and clears it", () => {
    const { primeScreenshot, payloads } = createHarness();

    pointerDown();
    const captureId = primeScreenshot.mock.calls[0]?.[0];

    click();
    click();

    const clicks = payloads().filter((payload) => payload.action === "click");
    expect(clicks[0]?.captureId).toBe(captureId);
    expect(clicks[1]?.captureId).toBeUndefined();
  });

  test("clears the primed capture id on navigation events", () => {
    for (const eventName of ["popstate", "hashchange", "pagehide"]) {
      const { primeScreenshot, payloads, stop } = createHarness();

      pointerDown();
      window.dispatchEvent(new Event(eventName));
      click();

      const [firstClick] = payloads().filter((payload) => payload.action === "click");
      expect(firstClick?.captureId).toBeUndefined();
      expect(primeScreenshot).toHaveBeenCalledTimes(1);
      stop();
    }
  });

  test("primes for Enter and modifier keydowns without a throttle", () => {
    const { primeScreenshot } = createHarness();

    document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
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

  test("does not prime while not recording", () => {
    const { primeScreenshot } = createHarness({ shouldPrime: () => false });

    pointerDown();

    expect(primeScreenshot).not.toHaveBeenCalled();
  });
});

describe("capture service preferences", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.body.innerHTML = "";
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const pointerDown = () =>
    document.body.dispatchEvent(
      new MouseEvent("pointerdown", { button: 0, bubbles: true, cancelable: true }),
    );
  const click = () =>
    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

  test("captures clicks by default", () => {
    const { payloads } = createHarness();

    click();

    expect(payloads().some((payload) => payload.action === "click")).toBe(true);
  });

  test("skips clicks and priming when capture clicks is off", () => {
    const { payloads, primeScreenshot } = createHarness({
      capturePreferences: () => ({ captureClicks: false, captureInput: true }),
    });

    pointerDown();
    click();

    expect(primeScreenshot).not.toHaveBeenCalled();
    expect(payloads().some((payload) => payload.action === "click")).toBe(false);
  });

  test("skips typing when capture input is off", () => {
    const { type, typingPayloads } = createHarness({
      capturePreferences: () => ({ captureClicks: true, captureInput: false }),
    });

    type("a");

    expect(typingPayloads()).toHaveLength(0);
  });

  test("skips change captures when capture input is off", () => {
    const { payloads } = createHarness({
      capturePreferences: () => ({ captureClicks: true, captureInput: false }),
    });
    const select = document.createElement("select");
    document.body.append(select);

    select.dispatchEvent(new Event("change", { bubbles: true }));

    expect(payloads().some((payload) => payload.action === "input")).toBe(false);
  });
});
