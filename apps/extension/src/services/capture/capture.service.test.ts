// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createCaptureService } from "./capture.service";
import type { CaptureEventPayload } from "@/models";
import {
  POINTER_CLICK_FALLBACK_DELAY_MS,
  POINTER_CLICK_LATE_CLICK_GUARD_MS,
} from "@/utils/constants";

const createHarness = (
  options: {
    primeScreenshot?: (captureId: string, url: string) => void;
    shouldPrime?: () => boolean;
  } = {},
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

  test("keeps only tagName on the click target element", () => {
    const { payloads } = createHarness();
    const button = document.createElement("button");
    document.body.append(button);

    button.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    const [click] = payloads().filter((payload) => payload.action === "click");
    expect(click?.targetElement?.tagName).toBe("BUTTON");
    expect(
      Object.keys(click?.targetElement ?? {}).filter((key) => key.toLowerCase().includes("tag")),
    ).toEqual(["tagName"]);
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

describe("capture service pointerup click fallback", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.body.innerHTML = "";
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  const dispatchPointer = (
    target: Element,
    type: string,
    init: { button?: number; pointerId?: number; clientX?: number; clientY?: number } = {},
  ) => {
    const event = new MouseEvent(type, {
      bubbles: true,
      cancelable: true,
      button: init.button ?? 0,
      clientX: init.clientX ?? 0,
      clientY: init.clientY ?? 0,
    });
    Object.defineProperty(event, "pointerId", { value: init.pointerId ?? 1 });
    target.dispatchEvent(event);
  };

  const createButton = (text = "Save") => {
    const button = document.createElement("button");
    button.textContent = text;
    document.body.append(button);
    return button;
  };

  test("emits one click after the fallback delay when the pointerup target disconnects with no click, with the primed capture id", () => {
    const { payloads, primeScreenshot } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown", { clientX: 12, clientY: 34 });
    const captureId = primeScreenshot.mock.calls[0]?.[0] as string | undefined;
    expect(captureId).toEqual(expect.any(String));

    dispatchPointer(button, "pointerup", { clientX: 12, clientY: 34 });
    button.remove();
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);

    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);

    const clicks = payloads().filter((payload) => payload.action === "click");
    expect(clicks).toHaveLength(1);
    expect(clicks[0]?.captureId).toBe(captureId);
    expect(clicks[0]?.targetElement).toMatchObject({
      clickX: 12,
      clickY: 34,
      innerText: "Save",
      tagName: "BUTTON",
    });

    vi.advanceTimersByTime(1000);
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(1);
  });

  test("emits only the native click when pointerup is followed by click", () => {
    const { payloads, primeScreenshot } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    button.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
    vi.advanceTimersByTime(1000);

    const clicks = payloads().filter((payload) => payload.action === "click");
    expect(clicks).toHaveLength(1);
    expect(clicks[0]?.captureId).toBe(primeScreenshot.mock.calls[0]?.[0]);
  });

  test("does not emit a fallback click for a secondary button", () => {
    const { payloads, primeScreenshot } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown", { button: 2 });
    dispatchPointer(button, "pointerup", { button: 2 });
    vi.advanceTimersByTime(1000);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("does not emit a fallback click for a sensitive text field", () => {
    const { input, payloads, primeScreenshot } = createHarness();
    input.type = "password";

    dispatchPointer(input, "pointerdown");
    dispatchPointer(input, "pointerup");
    vi.advanceTimersByTime(1000);

    expect(payloads()).toHaveLength(0);
    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("does not emit a fallback click after pointercancel", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    dispatchPointer(button, "pointercancel");
    vi.advanceTimersByTime(1000);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
  });

  test("does not emit a fallback click after a navigation reset", () => {
    for (const eventName of ["popstate", "hashchange", "pagehide"]) {
      const { payloads, stop } = createHarness();
      const button = createButton();

      dispatchPointer(button, "pointerdown");
      dispatchPointer(button, "pointerup");
      window.dispatchEvent(new Event(eventName));
      vi.advanceTimersByTime(1000);

      expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
      stop();
    }
  });

  test("does not emit a fallback click after stop", () => {
    const { payloads, stop } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    stop();
    vi.advanceTimersByTime(1000);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
  });

  test("finishes the typing session when the fallback click fires", () => {
    const { payloads, type, typingPayloads } = createHarness();
    const button = createButton();

    type("a");
    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    button.remove();
    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(1);
    expect(typingPayloads().at(-1)).toMatchObject({ typedText: "a", typingComplete: true });
  });

  test("does not emit a fallback click for a drag whose target stays connected", () => {
    const { payloads, primeScreenshot } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup", { clientX: 40, clientY: 40 });
    vi.advanceTimersByTime(1000);

    expect(button.isConnected).toBe(true);
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);

    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    const [click] = payloads().filter((payload) => payload.action === "click");
    expect(click?.captureId).toBe(primeScreenshot.mock.calls[0]?.[0]);
  });

  test("keeps the primed capture id for a delayed native click when the target stays connected", () => {
    const { payloads, primeScreenshot } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown", { clientX: 10, clientY: 10 });
    dispatchPointer(button, "pointerup", { clientX: 10, clientY: 10 });
    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);

    expect(button.isConnected).toBe(true);
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);

    button.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    const clicks = payloads().filter((payload) => payload.action === "click");
    expect(clicks).toHaveLength(1);
    expect(clicks[0]?.captureId).toBe(primeScreenshot.mock.calls[0]?.[0]);
  });

  test("does not emit a fallback click for a dragged gesture whose target disconnects", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown", { clientX: 0, clientY: 0 });
    dispatchPointer(button, "pointermove", { clientX: 40, clientY: 0 });
    dispatchPointer(button, "pointerup", { clientX: 40, clientY: 0 });
    button.remove();
    vi.advanceTimersByTime(1000);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
  });

  test("does not emit a fallback click when the pointerup target is not an Element", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    const event = new MouseEvent("pointerup", { bubbles: true, cancelable: true, button: 0 });
    Object.defineProperty(event, "pointerId", { value: 1 });
    document.dispatchEvent(event);
    button.remove();
    vi.advanceTimersByTime(1000);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
  });

  test("does not emit a fallback click when the pointerup pointer id does not match", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown", { pointerId: 1 });
    dispatchPointer(button, "pointerup", { pointerId: 2 });
    button.remove();
    vi.advanceTimersByTime(1000);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
  });

  test("emits a fallback click without a capture id when shouldPrime is false", () => {
    const { payloads, primeScreenshot } = createHarness({ shouldPrime: () => false });
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    button.remove();
    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);

    const clicks = payloads().filter((payload) => payload.action === "click");
    expect(clicks).toHaveLength(1);
    expect(clicks[0]?.captureId).toBeUndefined();
    expect(primeScreenshot).not.toHaveBeenCalled();
  });

  test("swallows a late native click arriving shortly after the fallback click", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    button.remove();
    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(1);

    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(1);
  });

  test("does not swallow an unrelated click at different coordinates, but swallows the matching late click", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown", { clientX: 12, clientY: 34 });
    dispatchPointer(button, "pointerup", { clientX: 12, clientY: 34 });
    button.remove();
    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(1);

    document.body.dispatchEvent(
      new MouseEvent("click", { bubbles: true, detail: 1, clientX: 200, clientY: 200 }),
    );
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(2);

    document.body.dispatchEvent(
      new MouseEvent("click", { bubbles: true, detail: 1, clientX: 12, clientY: 34 }),
    );
    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(2);
  });

  test("does not swallow a click after the late-click guard window expires", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    button.remove();
    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);
    vi.advanceTimersByTime(POINTER_CLICK_LATE_CLICK_GUARD_MS + 1);

    document.body.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(2);
  });

  test("a new pointerdown clears the late-click guard", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointerup");
    button.remove();
    vi.advanceTimersByTime(POINTER_CLICK_FALLBACK_DELAY_MS);

    const next = createButton("Next");
    dispatchPointer(next, "pointerdown");
    next.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(2);
  });

  test("clears the primed capture id when the primed pointer is cancelled", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(button, "pointercancel");
    button.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    const [click] = payloads().filter((payload) => payload.action === "click");
    expect(click?.captureId).toBeUndefined();
  });

  test("clears the primed capture id when pointerup lands on a sensitive field", () => {
    const { input, payloads } = createHarness();
    input.type = "password";
    const button = createButton();

    dispatchPointer(button, "pointerdown");
    dispatchPointer(input, "pointerup");
    button.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));

    const [click] = payloads().filter((payload) => payload.action === "click");
    expect(click?.captureId).toBeUndefined();
  });

  test("a secondary-button pointerup clears the gesture so a later primary pointerup emits no fallback", () => {
    const { payloads } = createHarness();
    const button = createButton();

    dispatchPointer(button, "pointerdown", { pointerId: 1 });
    dispatchPointer(button, "pointerup", { button: 2, pointerId: 1 });
    dispatchPointer(button, "pointerup", { button: 0, pointerId: 1 });
    button.remove();
    vi.advanceTimersByTime(1000);

    expect(payloads().filter((payload) => payload.action === "click")).toHaveLength(0);
  });

  test("ignores change on a concealed native select but captures a visible select", () => {
    const { payloads } = createHarness();
    const concealed = document.createElement("select");
    concealed.setAttribute("aria-hidden", "true");
    concealed.setAttribute("tabindex", "-1");
    document.body.append(concealed);

    concealed.dispatchEvent(new Event("change", { bubbles: true }));

    expect(payloads()).toHaveLength(0);

    const visible = document.createElement("select");
    document.body.append(visible);
    visible.dispatchEvent(new Event("change", { bubbles: true }));

    expect(payloads().filter((payload) => payload.action === "input")).toHaveLength(1);
  });
});
