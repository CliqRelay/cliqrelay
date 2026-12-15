import type { SmartBlurPicker } from "@/models";
import { HIGHLIGHT_HOST_ID, SMART_BLUR_MASK_HOST_ID } from "@/models";
import { HIGHLIGHT_RESTORE_FALLBACK_MS, SMART_BLUR_RADIUS_PX } from "@/utils/constants";

const BLURRED_ATTRIBUTE = "data-cliqrelay-blurred";
const MASK_OUTLINE_COLOR = "#f87171";

const HOST_STYLE = [
  "all: initial",
  "position: fixed",
  "top: 0",
  "left: 0",
  "width: 0",
  "height: 0",
  "z-index: 2147483647",
  "pointer-events: none",
]
  .map((declaration) => `${declaration} !important;`)
  .join("");

const SHADOW_STYLE = `
:host { all: initial; }
div {
	position: fixed;
	top: 0;
	left: 0;
	box-sizing: border-box;
	pointer-events: none;
	border: 1px dashed ${MASK_OUTLINE_COLOR};
	display: none;
}`;

type StoredStyle = { value: string; priority: string };

const SCROLL_LISTENER_OPTIONS = { capture: true, passive: true } as const;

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
  const boxes = new Map<Element, HTMLDivElement>();
  let host: HTMLDivElement | null = null;
  let shadowRoot: ShadowRoot | null = null;
  let enabled = false;
  let disposed = false;
  let suppressed = false;
  let previousCursor: StoredStyle | null = null;
  let frame = 0;
  let suppressFallback: ReturnType<typeof setTimeout> | undefined;
  let mutationObserver: MutationObserver | null = null;
  let resizeObserver: ResizeObserver | null = null;

  const ensureHost = (): ShadowRoot => {
    if (!host) {
      host = root.createElement("div");
      host.id = SMART_BLUR_MASK_HOST_ID;
      host.style.cssText = HOST_STYLE;
      shadowRoot = host.attachShadow({ mode: "closed" });
      const style = root.createElement("style");
      style.textContent = SHADOW_STYLE;
      shadowRoot.append(style);
    }

    if (!host.isConnected) {
      root.documentElement?.append(host);
    }

    return shadowRoot as ShadowRoot;
  };

  const removeHostIfEmpty = () => {
    if (boxes.size === 0 && host) {
      host.remove();
      host = null;
      shadowRoot = null;
    }
  };

  const render = () => {
    frame = 0;
    const visible = enabled && !suppressed && !disposed;

    for (const [element, box] of boxes) {
      const rect = visible && element.isConnected ? element.getBoundingClientRect() : null;
      if (!rect || (rect.width === 0 && rect.height === 0)) {
        box.style.display = "none";
        continue;
      }

      box.style.width = `${rect.width}px`;
      box.style.height = `${rect.height}px`;
      box.style.transform = `translate3d(${rect.left}px, ${rect.top}px, 0)`;
      box.style.display = "block";
    }
  };

  const scheduleRender = () => {
    if (!frame) {
      frame = win.requestAnimationFrame(render);
    }
  };

  const ensureObservers = () => {
    if (!mutationObserver && root.documentElement) {
      mutationObserver = new MutationObserver(scheduleRender);
      mutationObserver.observe(root.documentElement, { childList: true, subtree: true });
    }

    if (!resizeObserver && typeof win.ResizeObserver === "function") {
      resizeObserver = new win.ResizeObserver(scheduleRender);
      if (root.documentElement) {
        resizeObserver.observe(root.documentElement);
      }
      for (const element of blurred.keys()) {
        resizeObserver.observe(element);
      }
    }
  };

  const teardownObservers = () => {
    mutationObserver?.disconnect();
    mutationObserver = null;
    resizeObserver?.disconnect();
    resizeObserver = null;
  };

  const restoreOutlines = () => {
    clearTimeout(suppressFallback);
    suppressed = false;
    if (enabled) {
      scheduleRender();
    }
  };

  const suppressOutlines = (): Promise<void> => {
    if (disposed) {
      return Promise.resolve();
    }

    const wasVisible = [...boxes.values()].some((box) => box.style.display === "block");
    suppressed = true;
    for (const box of boxes.values()) {
      box.style.display = "none";
    }

    clearTimeout(suppressFallback);
    suppressFallback = setTimeout(restoreOutlines, HIGHLIGHT_RESTORE_FALLBACK_MS);

    if (!wasVisible || root.hidden) {
      return Promise.resolve();
    }

    return new Promise<void>((resolve) => {
      win.requestAnimationFrame(() => win.requestAnimationFrame(() => resolve()));
    });
  };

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

    const box = root.createElement("div");
    ensureHost().append(box);
    boxes.set(element, box);
    resizeObserver?.observe(element);
    scheduleRender();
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

    boxes.get(element)?.remove();
    boxes.delete(element);
    resizeObserver?.unobserve(element);
    removeHostIfEmpty();
  };

  const clear = () => {
    for (const element of blurred.keys()) {
      unblurElement(element);
    }
  };

  const isExtensionHost = (element: Element): boolean => {
    if (element.id === HIGHLIGHT_HOST_ID || element.id === SMART_BLUR_MASK_HOST_ID) {
      return true;
    }
    const highlightHost = root.getElementById(HIGHLIGHT_HOST_ID);
    if (highlightHost?.contains(element)) {
      return true;
    }
    const maskHost = root.getElementById(SMART_BLUR_MASK_HOST_ID);
    return Boolean(maskHost?.contains(element));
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
    win.addEventListener("scroll", scheduleRender, SCROLL_LISTENER_OPTIONS);
    win.addEventListener("resize", scheduleRender, { passive: true });
    ensureObservers();
    scheduleRender();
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
    win.removeEventListener("scroll", scheduleRender, true);
    win.removeEventListener("resize", scheduleRender);
    teardownObservers();
    if (frame) {
      win.cancelAnimationFrame(frame);
      frame = 0;
    }
    clearTimeout(suppressFallback);
    suppressed = false;
    for (const box of boxes.values()) {
      box.style.display = "none";
    }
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
    suppressOutlines,
    restoreOutlines,
  };
};
