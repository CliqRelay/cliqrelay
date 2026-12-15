import type { SmartBlurPicker } from "@/models";
import { HIGHLIGHT_HOST_ID } from "@/models";
import { SMART_BLUR_RADIUS_PX } from "@/utils/constants";

const BLURRED_ATTRIBUTE = "data-cliqrelay-blurred";

type StoredStyle = { value: string; priority: string };

const getStyle = (element: Element): CSSStyleDeclaration | undefined =>
  (element as HTMLElement).style;

const readInlineStyle = (style: CSSStyleDeclaration, property: string): StoredStyle => ({
  value: style.getPropertyValue(property),
  priority: style.getPropertyPriority(property),
});

const restoreInlineStyle = (style: CSSStyleDeclaration, property: string, stored: StoredStyle) => {
  if (!stored.value) {
    style.removeProperty(property);
    return;
  }
  if (stored.priority) {
    style.setProperty(property, stored.value, stored.priority);
  } else {
    style.setProperty(property, stored.value);
  }
};

export const createSmartBlurPicker = (root: Document = document): SmartBlurPicker => {
  const win = root.defaultView ?? window;
  const blurred = new Map<Element, StoredStyle>();
  let enabled = false;
  let disposed = false;
  let previousCursor: StoredStyle | null = null;

  const blurElement = (element: Element) => {
    const style = getStyle(element);
    if (!style || blurred.has(element)) {
      return;
    }
    const previous = readInlineStyle(style, "filter");
    blurred.set(element, previous);
    const existing = previous.value.trim();
    const base = existing && existing !== "none" ? `${existing} ` : "";
    style.setProperty("filter", `${base}blur(${SMART_BLUR_RADIUS_PX}px)`, "important");
    element.setAttribute(BLURRED_ATTRIBUTE, "true");
  };

  const unblurElement = (element: Element) => {
    const previous = blurred.get(element);
    if (!previous) {
      return;
    }
    blurred.delete(element);
    const style = getStyle(element);
    if (style) {
      restoreInlineStyle(style, "filter", previous);
    }
    element.removeAttribute(BLURRED_ATTRIBUTE);
  };

  const clear = () => {
    for (const element of blurred.keys()) {
      unblurElement(element);
    }
  };

  const isExtensionHost = (element: Element): boolean => {
    if (element.id === HIGHLIGHT_HOST_ID) {
      return true;
    }
    const host = root.getElementById(HIGHLIGHT_HOST_ID);
    return Boolean(host?.contains(element));
  };

  const resolveTarget = (event: Event): Element | undefined => {
    const path = typeof event.composedPath === "function" ? event.composedPath() : [];
    const first = path.find((item) => item instanceof Element);
    if (!(first instanceof Element)) {
      return undefined;
    }
    if (first === root.documentElement || first === root.body || isExtensionHost(first)) {
      return undefined;
    }
    return first;
  };

  const findBlurredAncestor = (element: Element): Element | undefined => {
    let current: Element | null = element;
    while (current) {
      if (blurred.has(current)) {
        return current;
      }
      current = current.parentElement;
    }
    return undefined;
  };

  const toggleElement = (element: Element) => {
    const blurredAncestor = findBlurredAncestor(element);
    if (blurredAncestor) {
      unblurElement(blurredAncestor);
      return;
    }
    blurElement(element);
  };

  const handlePointerDown = (event: Event) => {
    event.stopImmediatePropagation();
  };

  const handlePointerUp = (event: Event) => {
    event.stopImmediatePropagation();
  };

  const handleMouseDown = (event: Event) => {
    event.preventDefault();
    event.stopImmediatePropagation();
  };

  const handleMouseUp = (event: Event) => {
    event.stopImmediatePropagation();
  };

  const handleClick = (event: MouseEvent) => {
    event.preventDefault();
    event.stopImmediatePropagation();
    if (event.detail > 1) {
      return;
    }
    const target = resolveTarget(event);
    if (target) {
      toggleElement(target);
    }
  };

  const handleAuxClick = (event: Event) => {
    event.preventDefault();
    event.stopImmediatePropagation();
  };

  const applyCursor = () => {
    const element = root.documentElement;
    if (!element) {
      return;
    }
    const style = getStyle(element as Element);
    if (!style) {
      return;
    }
    previousCursor = readInlineStyle(style, "cursor");
    style.setProperty("cursor", "crosshair", "important");
  };

  const restoreCursor = () => {
    if (!previousCursor) {
      return;
    }
    const element = root.documentElement;
    const style = element ? getStyle(element as Element) : undefined;
    if (style) {
      restoreInlineStyle(style, "cursor", previousCursor);
    }
    previousCursor = null;
  };

  const enable = () => {
    if (enabled || disposed) {
      return;
    }
    enabled = true;
    applyCursor();
    win.addEventListener("pointerdown", handlePointerDown, true);
    win.addEventListener("pointerup", handlePointerUp, true);
    win.addEventListener("mousedown", handleMouseDown, true);
    win.addEventListener("mouseup", handleMouseUp, true);
    win.addEventListener("click", handleClick, true);
    win.addEventListener("auxclick", handleAuxClick, true);
  };

  const disable = () => {
    if (!enabled) {
      return;
    }
    enabled = false;
    win.removeEventListener("pointerdown", handlePointerDown, true);
    win.removeEventListener("pointerup", handlePointerUp, true);
    win.removeEventListener("mousedown", handleMouseDown, true);
    win.removeEventListener("mouseup", handleMouseUp, true);
    win.removeEventListener("click", handleClick, true);
    win.removeEventListener("auxclick", handleAuxClick, true);
    restoreCursor();
  };

  const dispose = () => {
    disable();
    clear();
    disposed = true;
  };

  return {
    enable,
    disable,
    isEnabled: () => enabled,
    clear,
    dispose,
  };
};
