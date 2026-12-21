// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createSmartBlurMask } from "./smart-blur-mask.service";
import { createSmartBlurPicker } from "./smart-blur-picker.service";
import { createSmartBlurRedactionRegistry } from "./smart-blur-redaction-registry.service";
import type { SmartBlurPicker } from "@/models";
import { SMART_BLUR_ID_ATTRIBUTE, SMART_BLUR_MASK_HOST_ID } from "@/models";
import { SMART_BLUR_RADIUS_PX } from "@/utils/constants";

const dispatch = (target: Element, type: string, detail = 1): MouseEvent => {
  const event = new MouseEvent(type, { bubbles: true, cancelable: true, detail });
  target.dispatchEvent(event);
  return event;
};

const click = (target: Element, detail = 1): MouseEvent => dispatch(target, "click", detail);

describe("smart blur picker", () => {
  let attachShadowSpy: ReturnType<typeof vi.spyOn>;
  let picker: SmartBlurPicker;
  let panel: HTMLDivElement;
  let secret: HTMLSpanElement;

  const getMaskShadowRoot = (): ShadowRoot =>
    attachShadowSpy.mock.results.at(-1)?.value as ShadowRoot;

  const getMaskBoxes = (): HTMLDivElement[] => [...getMaskShadowRoot().querySelectorAll("div")];

  const stubSecretRect = () => {
    vi.spyOn(secret, "getBoundingClientRect").mockReturnValue({
      x: 10,
      y: 20,
      width: 100,
      height: 40,
      top: 20,
      left: 10,
      right: 110,
      bottom: 60,
      toJSON: () => ({}),
    } as DOMRect);
  };

  beforeEach(() => {
    attachShadowSpy = vi.spyOn(HTMLElement.prototype, "attachShadow");
    document.body.innerHTML = `
      <div id="panel"><span id="secret">secret</span></div>
      <button id="other" type="button">Other</button>
    `;
    panel = document.getElementById("panel") as HTMLDivElement;
    secret = document.getElementById("secret") as HTMLSpanElement;
    picker = createSmartBlurPicker(document, { isTrustedEvent: () => true });
  });

  afterEach(() => {
    picker.dispose();
    attachShadowSpy.mockRestore();
    vi.restoreAllMocks();
    document.documentElement.style.removeProperty("cursor");
    document.body.innerHTML = "";
  });

  test("click blurs the element, cancels the event and stops page handlers", () => {
    const onClick = vi.fn();
    secret.addEventListener("click", onClick);
    picker.enable();

    const event = click(secret);

    expect(event.defaultPrevented).toBe(true);
    expect(onClick).not.toHaveBeenCalled();
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(secret.style.getPropertyValue("filter")).toBe(`blur(${SMART_BLUR_RADIUS_PX}px)`);
  });

  test("synthetic clicks are intercepted but do not toggle", () => {
    const onClick = vi.fn();
    secret.addEventListener("click", onClick);
    const defaultPicker = createSmartBlurPicker(document);
    defaultPicker.enable();

    const event = new MouseEvent("click", { bubbles: true, cancelable: true, detail: 1 });
    secret.dispatchEvent(event);

    expect(event.isTrusted).toBe(false);
    expect(event.defaultPrevented).toBe(true);
    expect(onClick).not.toHaveBeenCalled();
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    defaultPicker.dispose();
  });

  test("second click unblurs the element", () => {
    picker.enable();
    click(secret);
    click(secret);

    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(secret.style.getPropertyValue("filter")).toBe("");
  });

  test("clicking a child unblurs the blurred ancestor", () => {
    picker.enable();
    click(panel);
    expect(panel.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    click(secret);

    expect(panel.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("restores an existing inline filter and its priority", () => {
    secret.style.setProperty("filter", "brightness(1.2)", "important");
    picker.enable();

    click(secret);
    expect(secret.style.getPropertyValue("filter")).toContain("brightness(1.2)");
    expect(secret.style.getPropertyValue("filter")).toContain(`blur(${SMART_BLUR_RADIUS_PX}px)`);
    expect(secret.style.getPropertyPriority("filter")).toBe("important");

    click(secret);
    expect(secret.style.getPropertyValue("filter")).toBe("brightness(1.2)");
    expect(secret.style.getPropertyPriority("filter")).toBe("important");
  });

  test("treats an existing none filter as empty", () => {
    secret.style.filter = "none";
    picker.enable();

    click(secret);
    expect(secret.style.getPropertyValue("filter")).toBe(`blur(${SMART_BLUR_RADIUS_PX}px)`);

    click(secret);
    expect(secret.style.getPropertyValue("filter")).toBe("none");
  });

  test("intercepts pointer and mouse events without preventing pointerdown", () => {
    const onPointerDown = vi.fn();
    const onMouseDown = vi.fn();
    secret.addEventListener("pointerdown", onPointerDown);
    secret.addEventListener("mousedown", onMouseDown);
    picker.enable();

    const pointerEvent = dispatch(secret, "pointerdown");
    const mouseEvent = dispatch(secret, "mousedown");

    expect(pointerEvent.defaultPrevented).toBe(false);
    expect(onPointerDown).not.toHaveBeenCalled();
    expect(mouseEvent.defaultPrevented).toBe(true);
    expect(onMouseDown).not.toHaveBeenCalled();
  });

  test("disable stops interception but keeps blurs", () => {
    picker.enable();
    click(secret);
    picker.disable();

    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    const onClick = vi.fn();
    secret.addEventListener("click", onClick);
    const event = click(secret);
    expect(event.defaultPrevented).toBe(false);
    expect(onClick).toHaveBeenCalledTimes(1);
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("dispose restores every blurred element", () => {
    picker.enable();
    click(secret);
    click(panel.querySelector("#other") ?? (document.getElementById("other") as Element));

    picker.dispose();

    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(secret.style.getPropertyValue("filter")).toBe("");
  });

  test("ignores multi-clicks and root clicks", () => {
    picker.enable();

    click(secret, 2);
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    click(document.body);
    expect(document.body.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    click(document.documentElement);
    expect(document.documentElement.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("supports SVG elements", () => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    const rect = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    svg.appendChild(rect);
    document.body.appendChild(svg);
    picker.enable();

    click(rect as unknown as Element);

    expect(rect.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("sets and restores the document cursor", () => {
    document.documentElement.style.setProperty("cursor", "default");
    picker.enable();
    expect(document.documentElement.style.getPropertyValue("cursor")).toBe("crosshair");

    picker.disable();
    expect(document.documentElement.style.getPropertyValue("cursor")).toBe("default");
  });

  test("shows a dashed outline box over the blurred element", async () => {
    stubSecretRect();
    picker.enable();

    click(secret);

    expect(document.getElementById(SMART_BLUR_MASK_HOST_ID)).not.toBeNull();
    expect(getMaskShadowRoot().querySelector("style")?.textContent).toContain(
      "border: 1px dashed #f87171",
    );
    await vi.waitFor(() => expect(getMaskBoxes()[0]?.style.display).toBe("block"));
    expect(getMaskBoxes()).toHaveLength(1);
    expect(getMaskBoxes()[0]?.style.width).toBe("100px");
    expect(getMaskBoxes()[0]?.style.height).toBe("40px");
    expect(getMaskBoxes()[0]?.style.transform).toBe("translate3d(10px, 20px, 0px)");
  });

  test("removes the outline box and host when the element is unblurred", () => {
    picker.enable();
    click(secret);
    expect(getMaskBoxes()).toHaveLength(1);

    click(secret);

    expect(document.getElementById(SMART_BLUR_MASK_HOST_ID)).toBeNull();
  });

  test("hides outlines while disabled and shows them again on enable", async () => {
    stubSecretRect();
    picker.enable();
    click(secret);
    await vi.waitFor(() => expect(getMaskBoxes()[0]?.style.display).toBe("block"));

    picker.disable();
    expect(getMaskBoxes()[0]?.style.display).toBe("none");
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    picker.enable();
    await vi.waitFor(() => expect(getMaskBoxes()[0]?.style.display).toBe("block"));
  });

  test("automatic and manual entries share outlines, ids and toggle behaviour", async () => {
    stubSecretRect();
    const sharedMask = createSmartBlurMask(document);
    const sharedRegistry = createSmartBlurRedactionRegistry({ mask: sharedMask, root: document });
    const sharedPicker = createSmartBlurPicker(document, {
      mask: sharedMask,
      registry: sharedRegistry,
      isTrustedEvent: () => true,
    });
    sharedRegistry.register(secret, { kind: "auto", presetKey: "emailAddresses" });
    sharedPicker.enable();

    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    await vi.waitFor(() => expect(getMaskBoxes()[0]?.style.display).toBe("block"));

    click(secret);
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(sharedRegistry.getByElement(secret)?.state).toBe("dismissed");

    click(secret);
    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(sharedRegistry.getByElement(secret)?.sources.has("auto:emailAddresses")).toBe(true);

    sharedPicker.dispose();
    sharedRegistry.dispose();
    sharedMask.dispose();
  });

  test("dispose disables interception and restores blurs", () => {
    picker.enable();
    click(secret);

    picker.dispose();

    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(secret.style.getPropertyValue("filter")).toBe("");
    expect(document.getElementById(SMART_BLUR_MASK_HOST_ID)).toBeNull();

    const onClick = vi.fn();
    secret.addEventListener("click", onClick);
    click(secret);
    expect(onClick).toHaveBeenCalledTimes(1);
  });
});
