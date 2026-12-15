// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createSmartBlurPicker } from "./smart-blur-picker.service";
import type { SmartBlurPicker } from "@/models";
import { SMART_BLUR_RADIUS_PX } from "@/utils/constants";

const dispatch = (target: Element, type: string, detail = 1): MouseEvent => {
  const event = new MouseEvent(type, { bubbles: true, cancelable: true, detail });
  target.dispatchEvent(event);
  return event;
};

const click = (target: Element, detail = 1): MouseEvent => dispatch(target, "click", detail);

describe("smart blur picker", () => {
  let picker: SmartBlurPicker;
  let panel: HTMLDivElement;
  let secret: HTMLSpanElement;

  beforeEach(() => {
    document.body.innerHTML = `
      <div id="panel"><span id="secret">secret</span></div>
      <button id="other" type="button">Other</button>
    `;
    panel = document.getElementById("panel") as HTMLDivElement;
    secret = document.getElementById("secret") as HTMLSpanElement;
    picker = createSmartBlurPicker(document);
  });

  afterEach(() => {
    picker.dispose();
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
    expect(secret.getAttribute("data-cliqrelay-blurred")).toBe("true");
    expect(secret.style.getPropertyValue("filter")).toBe(`blur(${SMART_BLUR_RADIUS_PX}px)`);
    expect(picker.isEnabled()).toBe(true);
  });

  test("second click unblurs the element", () => {
    picker.enable();
    click(secret);
    click(secret);

    expect(secret.getAttribute("data-cliqrelay-blurred")).toBeNull();
    expect(secret.style.getPropertyValue("filter")).toBe("");
  });

  test("clicking a child unblurs the blurred ancestor", () => {
    picker.enable();
    click(panel);
    expect(panel.getAttribute("data-cliqrelay-blurred")).toBe("true");

    click(secret);

    expect(panel.getAttribute("data-cliqrelay-blurred")).toBeNull();
    expect(secret.getAttribute("data-cliqrelay-blurred")).toBeNull();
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

    expect(picker.isEnabled()).toBe(false);
    expect(secret.getAttribute("data-cliqrelay-blurred")).toBe("true");

    const onClick = vi.fn();
    secret.addEventListener("click", onClick);
    const event = click(secret);
    expect(event.defaultPrevented).toBe(false);
    expect(onClick).toHaveBeenCalledTimes(1);
    expect(secret.getAttribute("data-cliqrelay-blurred")).toBe("true");
  });

  test("clear restores every blurred element", () => {
    picker.enable();
    click(secret);
    click(panel.querySelector("#other") ?? (document.getElementById("other") as Element));

    picker.clear();

    expect(secret.getAttribute("data-cliqrelay-blurred")).toBeNull();
    expect(secret.style.getPropertyValue("filter")).toBe("");
  });

  test("ignores multi-clicks and root clicks", () => {
    picker.enable();

    click(secret, 2);
    expect(secret.getAttribute("data-cliqrelay-blurred")).toBeNull();

    click(document.body);
    expect(document.body.getAttribute("data-cliqrelay-blurred")).toBeNull();

    click(document.documentElement);
    expect(document.documentElement.getAttribute("data-cliqrelay-blurred")).toBeNull();
  });

  test("supports SVG elements", () => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    const rect = document.createElementNS("http://www.w3.org/2000/svg", "rect");
    svg.appendChild(rect);
    document.body.appendChild(svg);
    picker.enable();

    click(rect as unknown as Element);

    expect(rect.getAttribute("data-cliqrelay-blurred")).toBe("true");
  });

  test("sets and restores the document cursor", () => {
    document.documentElement.style.setProperty("cursor", "default");
    picker.enable();
    expect(document.documentElement.style.getPropertyValue("cursor")).toBe("crosshair");

    picker.disable();
    expect(document.documentElement.style.getPropertyValue("cursor")).toBe("default");
  });

  test("dispose disables interception and restores blurs", () => {
    picker.enable();
    click(secret);

    picker.dispose();

    expect(picker.isEnabled()).toBe(false);
    expect(secret.getAttribute("data-cliqrelay-blurred")).toBeNull();
    expect(secret.style.getPropertyValue("filter")).toBe("");

    const onClick = vi.fn();
    secret.addEventListener("click", onClick);
    click(secret);
    expect(onClick).toHaveBeenCalledTimes(1);
  });
});
