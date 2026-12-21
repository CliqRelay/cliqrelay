// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createSmartBlurMask } from "./smart-blur-mask.service";
import {
  createSmartBlurRedactionRegistry,
  type CreateIntersectionObserver,
  type IntersectionObserverLike,
} from "./smart-blur-redaction-registry.service";
import { createSmartBlurScanner } from "./smart-blur-scanner.service";
import type { SmartBlurMask, SmartBlurRedactionRegistry, SmartBlurScanner } from "@/models";
import { SMART_BLUR_ID_ATTRIBUTE } from "@/models";

const flushIdle = async () => {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await new Promise((resolve) => setTimeout(resolve, 0));
};

describe("smart blur scanner", () => {
  let mask: SmartBlurMask;
  let registry: SmartBlurRedactionRegistry;
  let scanner: SmartBlurScanner;
  let attachShadowSpy: ReturnType<typeof vi.spyOn>;

  const createScanner = (
    presets: Array<"emailAddresses" | "phoneNumbers" | "apiKeys">,
    createIntersectionObserver?: CreateIntersectionObserver,
  ) => {
    scanner = createSmartBlurScanner({
      registry,
      root: document,
      getEnabledPresets: () => presets,
      createIntersectionObserver,
    });
    return scanner;
  };

  const createFakeFormObserver = () => {
    const observed = new Set<Element>();
    let callback:
      | ((entries: Array<{ target: Element; isIntersecting: boolean }>) => void)
      | undefined;
    const createIntersectionObserver: CreateIntersectionObserver = (nextCallback) => {
      callback = nextCallback;
      const instance: IntersectionObserverLike = {
        observe: (target) => observed.add(target),
        unobserve: (target) => observed.delete(target),
        disconnect: () => observed.clear(),
      };
      return instance;
    };
    const trigger = (target: Element, isIntersecting: boolean) => {
      callback?.([{ target, isIntersecting }]);
    };
    return { createIntersectionObserver, observed, trigger };
  };

  beforeEach(() => {
    attachShadowSpy = vi.spyOn(HTMLElement.prototype, "attachShadow");
    document.body.innerHTML = "";
    mask = createSmartBlurMask(document);
    registry = createSmartBlurRedactionRegistry({ mask, root: document });
  });

  afterEach(() => {
    scanner?.dispose();
    registry.dispose();
    mask.dispose();
    attachShadowSpy.mockRestore();
    vi.restoreAllMocks();
    document.body.innerHTML = "";
  });

  test("masks the smallest element that directly owns a matching text node", async () => {
    document.body.innerHTML = `<p><span id="nested">john.doe@example.com</span> plain</p>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    const nested = document.getElementById("nested") as Element;
    expect(nested.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(document.querySelector("p")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("does not mask script, style or extension host subtrees", async () => {
    document.body.innerHTML = `
      <script>john.doe@example.com</script>
      <style>john.doe@example.com</style>
      <div id="cliqrelay-highlight-host"><span>john.doe@example.com</span></div>
      <span id="ok">john.doe@example.com</span>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    expect(document.getElementById("ok")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(
      document
        .querySelector("#cliqrelay-highlight-host span")
        ?.getAttribute(SMART_BLUR_ID_ATTRIBUTE),
    ).toBeNull();
  });

  test("scans live values of non-password inputs and textareas", async () => {
    document.body.innerHTML = `
      <input id="email" type="text" value="john.doe@example.com" />
      <input id="password" type="password" value="john.doe@example.com" />
      <textarea id="notes">john.doe@example.com</textarea>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    expect(document.getElementById("email")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(document.getElementById("notes")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(document.getElementById("password")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("picks up dynamically inserted nodes and text changes through the mutation observer", async () => {
    document.body.innerHTML = `<span id="slot">nothing here</span>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    const slot = document.getElementById("slot") as Element;
    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    slot.textContent = "john.doe@example.com";
    await new Promise((resolve) => setTimeout(resolve, 250));
    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    slot.textContent = "nothing again";
    await new Promise((resolve) => setTimeout(resolve, 250));
    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("flushMutations drains queued mutations immediately", async () => {
    document.body.innerHTML = `<span id="slot">nothing</span>`;
    const instance = createScanner(["emailAddresses"]);
    instance.start();
    await flushIdle();

    const slot = document.getElementById("slot") as Element;
    slot.textContent = "john.doe@example.com";
    await new Promise((resolve) => setTimeout(resolve, 20));
    instance.flushMutations();

    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("enqueueReentry recomputes a single element as a unit", async () => {
    document.body.innerHTML = `<span id="slot">nothing here</span>`;
    const instance = createScanner(["emailAddresses"]);
    instance.start();
    await flushIdle();

    const slot = document.getElementById("slot") as Element;
    slot.textContent = "john.doe@example.com";
    instance.enqueueReentry(slot);
    instance.flushReentry();

    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("descendants of a dismissed entry are skipped until restored", async () => {
    document.body.innerHTML = `<div id="parent">hello <span id="child"></span></div>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    const parent = document.getElementById("parent") as Element;
    const child = document.getElementById("child") as Element;
    registry.register(parent, { kind: "manual" }, { forceVisible: true });
    registry.toggle(parent);

    child.textContent = "john.doe@example.com";
    await new Promise((resolve) => setTimeout(resolve, 250));

    expect(registry.getByElement(child)).toBeNull();
    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(registry.getByElement(parent)?.state).toBe("dismissed");
  });

  test("focusout blurs a typed field, but typing alone does not", async () => {
    document.body.innerHTML = `<input id="email" type="text" value="" />`;
    const instance = createScanner(["emailAddresses"]);
    instance.start();
    await flushIdle();

    const input = document.getElementById("email") as HTMLInputElement;
    input.value = "john.doe@example.com";
    instance.flushReentry();
    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    input.dispatchEvent(new FocusEvent("focusout", { bubbles: true }));
    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    instance.flushReentry();
    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("focusout on a dismissed field stays unblurred", async () => {
    document.body.innerHTML = `<input id="email" type="text" value="john.doe@example.com" />`;
    const instance = createScanner(["emailAddresses"]);
    instance.start();
    await flushIdle();

    const input = document.getElementById("email") as HTMLInputElement;
    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    registry.toggle(input);

    input.value = "jane.doe@example.com";
    input.dispatchEvent(new FocusEvent("focusout", { bubbles: true }));
    instance.flushReentry();

    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(registry.getByElement(input)?.state).toBe("dismissed");
  });

  test("focusout does nothing after the scanner stops", async () => {
    document.body.innerHTML = `<input id="email" type="text" value="" />`;
    const instance = createScanner(["emailAddresses"]);
    instance.start();
    await flushIdle();
    instance.stop();

    const input = document.getElementById("email") as HTMLInputElement;
    input.value = "john.doe@example.com";
    input.dispatchEvent(new FocusEvent("focusout", { bubbles: true }));
    instance.flushReentry();

    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("re-entry recomputes a form field from its live value", async () => {
    const fakeObserver = createFakeFormObserver();
    document.body.innerHTML = `<input id="email" type="text" value="" />`;
    const instance = createScanner(["emailAddresses"], fakeObserver.createIntersectionObserver);
    instance.start();
    await flushIdle();

    const input = document.getElementById("email") as HTMLInputElement;
    expect(fakeObserver.observed.has(input)).toBe(true);

    input.value = "john.doe@example.com";
    fakeObserver.trigger(input, true);
    instance.flushReentry();

    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("re-entry recompute replaces sources when entry text changed", async () => {
    document.body.innerHTML = `<span id="slot">john.doe@example.com</span>`;
    const instance = createScanner(["emailAddresses"]);
    instance.start();
    await flushIdle();

    const slot = document.getElementById("slot") as Element;
    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    slot.textContent = "nothing here";
    instance.enqueueReentry(slot);
    instance.flushReentry();

    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(registry.getByElement(slot)).toBeNull();
  });

  test("does not skip the text node at a scan chunk boundary", async () => {
    const spans = Array.from({ length: 501 }, (_, index) =>
      index === 500 ? `<span>john.doe@example.com</span>` : `<span>text ${index}</span>`,
    ).join("");
    document.body.innerHTML = spans;
    createScanner(["emailAddresses"]).start();

    const last = document.querySelectorAll("span")[500] as Element;
    await vi.waitFor(() => expect(last.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy());
  });

  test("removing the only matching text node unblurs the element", async () => {
    document.body.innerHTML = `<span id="slot">john.doe@example.com</span>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    const slot = document.getElementById("slot") as Element;
    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    slot.firstChild?.remove();
    await new Promise((resolve) => setTimeout(resolve, 250));

    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(registry.getByElement(slot)).toBeNull();
  });

  test("descendants are scanned when recomputation removes the ancestor entry", async () => {
    document.body.innerHTML = `<div id="parent">john.doe@example.com<span id="child">jane.doe@example.com</span></div>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    const parent = document.getElementById("parent") as Element;
    const child = document.getElementById("child") as Element;
    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(child.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    (parent.firstChild as Text).data = "public";
    await new Promise((resolve) => setTimeout(resolve, 250));

    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(child.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("re-entry recomputation hands coverage off to descendants when the ancestor entry is removed", async () => {
    document.body.innerHTML = `<div id="parent">john.doe@example.com<span id="child">jane.doe@example.com</span></div>`;
    const instance = createScanner(["emailAddresses"]);
    instance.start();
    await flushIdle();

    const parent = document.getElementById("parent") as Element;
    const child = document.getElementById("child") as Element;
    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(child.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    (parent.firstChild as Text).data = "public";
    instance.enqueueReentry(parent);
    instance.flushReentry();

    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(child.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });
});
