import type { SmartBlurMask } from "@/models";
import { HIGHLIGHT_HOST_ID, SMART_BLUR_ID_ATTRIBUTE, SMART_BLUR_MASK_HOST_ID } from "@/models";
import { HIGHLIGHT_RESTORE_FALLBACK_MS, SMART_BLUR_RADIUS_PX } from "@/utils/constants";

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

export const isSmartBlurExtensionHostElement = (root: Document, element: Element): boolean => {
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

export const createSmartBlurMask = (root: Document = document): SmartBlurMask => {
  const win = root.defaultView ?? window;
  const masked = new Map<Element, StoredStyle>();
  const boxes = new Map<Element, HTMLDivElement>();
  let host: HTMLDivElement | null = null;
  let shadowRoot: ShadowRoot | null = null;
  let outlinesVisible = false;
  let disposed = false;
  let suppressed = false;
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
    const visible = outlinesVisible && !suppressed && !disposed;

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
      for (const element of masked.keys()) {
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

  const restore = () => {
    clearTimeout(suppressFallback);
    suppressed = false;
    if (outlinesVisible) {
      scheduleRender();
    }
  };

  const suppress = (): Promise<void> => {
    if (disposed) {
      return Promise.resolve();
    }

    const wasVisible = [...boxes.values()].some((box) => box.style.display === "block");
    suppressed = true;
    for (const box of boxes.values()) {
      box.style.display = "none";
    }

    clearTimeout(suppressFallback);
    suppressFallback = setTimeout(restore, HIGHLIGHT_RESTORE_FALLBACK_MS);

    if (!wasVisible || root.hidden) {
      return Promise.resolve();
    }

    return new Promise<void>((resolve) => {
      win.requestAnimationFrame(() => win.requestAnimationFrame(() => resolve()));
    });
  };

  const mask = (element: Element, id: string) => {
    if (disposed) {
      return;
    }
    const style = getStyle(element);
    if (!style) {
      return;
    }

    if (!masked.has(element)) {
      const previous = readInlineStyle(style, "filter");
      masked.set(element, previous);

      const box = root.createElement("div");
      ensureHost().append(box);
      boxes.set(element, box);
      resizeObserver?.observe(element);
    }

    const stored = masked.get(element) as StoredStyle;
    const existing = stored.value.trim();
    const base = existing && existing !== "none" ? `${existing} ` : "";
    const blurredFilter = `${base}blur(${SMART_BLUR_RADIUS_PX}px)`;
    if (style.getPropertyValue("filter") !== blurredFilter) {
      style.setProperty("filter", blurredFilter, "important");
    }

    element.setAttribute(SMART_BLUR_ID_ATTRIBUTE, id);
    scheduleRender();
  };

  const unmask = (element: Element) => {
    const previous = masked.get(element);
    const hasAttribute = element.hasAttribute(SMART_BLUR_ID_ATTRIBUTE);
    if (!previous && !hasAttribute) {
      return;
    }
    if (previous) {
      masked.delete(element);
      const style = getStyle(element);
      if (style) {
        restoreInlineStyle(style, "filter", previous);
      }
    }
    element.removeAttribute(SMART_BLUR_ID_ATTRIBUTE);

    boxes.get(element)?.remove();
    boxes.delete(element);
    resizeObserver?.unobserve(element);
    removeHostIfEmpty();
  };

  const clear = () => {
    for (const element of masked.keys()) {
      unmask(element);
    }
  };

  const setOutlinesVisible = (visible: boolean) => {
    if (visible) {
      if (disposed) {
        return;
      }
      if (!outlinesVisible) {
        win.addEventListener("scroll", scheduleRender, SCROLL_LISTENER_OPTIONS);
        win.addEventListener("resize", scheduleRender, { passive: true });
        ensureObservers();
      }
      outlinesVisible = true;
      scheduleRender();
      return;
    }
    outlinesVisible = false;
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
  };

  const dispose = () => {
    setOutlinesVisible(false);
    clear();
    disposed = true;
    teardownObservers();
  };

  return {
    mask,
    unmask,
    suppress,
    restore,
    setOutlinesVisible,
    dispose,
  };
};
