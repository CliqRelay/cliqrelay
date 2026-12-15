// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createSmartBlurMask } from "./smart-blur-mask.service";
import { createSmartBlurRedactionRegistry } from "./smart-blur-redaction-registry.service";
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

  const createScanner = (presets: Array<"emailAddresses" | "phoneNumbers" | "apiKeys">) => {
    scanner = createSmartBlurScanner({
      registry,
      root: document,
      getEnabledPresets: () => presets,
    });
    return scanner;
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
    expect(registry.entries()).toHaveLength(1);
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

  test("scanElement recomputes a single element as a unit", () => {
    document.body.innerHTML = `<span id="slot">john.doe@example.com</span>`;
    const instance = createScanner(["emailAddresses"]);
    const slot = document.getElementById("slot") as Element;

    instance.scanElement(slot);

    expect(slot.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("descendants of a dismissed entry are skipped until restored", async () => {
    document.body.innerHTML = `<div id="parent">hello <span id="child"></span></div>`;
    createScanner(["emailAddresses"]).start();
    await flushIdle();

    const parent = document.getElementById("parent") as Element;
    const child = document.getElementById("child") as Element;
    registry.register(parent, { kind: "manual" }, { forceVisible: true });
    registry.dismiss(parent);

    child.textContent = "john.doe@example.com";
    await new Promise((resolve) => setTimeout(resolve, 250));

    expect(registry.getByElement(child)).toBeNull();
    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(registry.getByElement(parent)?.state).toBe("dismissed");
  });
});
