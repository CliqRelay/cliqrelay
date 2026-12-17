import { isSmartBlurExtensionHostElement } from "./smart-blur-mask.service";
import { createSmartBlurMask } from "./smart-blur-mask.service";
import { createSmartBlurRedactionRegistry } from "./smart-blur-redaction-registry.service";
import type { SmartBlurMask, SmartBlurPicker, SmartBlurRedactionRegistry } from "@/models";

export type SmartBlurPickerDependencies = {
  mask?: SmartBlurMask;
  registry?: SmartBlurRedactionRegistry;
};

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

export const createSmartBlurPicker = (
  root: Document = document,
  dependencies: SmartBlurPickerDependencies = {},
): SmartBlurPicker => {
  const win = root.defaultView ?? window;
  const ownsMask = !dependencies.mask;
  const ownsRegistry = !dependencies.registry;
  const mask = dependencies.mask ?? createSmartBlurMask(root);
  const registry = dependencies.registry ?? createSmartBlurRedactionRegistry({ mask, root });

  let enabled = false;
  let disposed = false;
  let previousCursor: StoredStyle | null = null;

  const resolveTarget = (event: Event): Element | undefined => {
    const path = typeof event.composedPath === "function" ? event.composedPath() : [];
    const first = path.find((item) => item instanceof Element);
    if (!(first instanceof Element)) {
      return undefined;
    }
    if (
      first === root.documentElement ||
      first === root.body ||
      isSmartBlurExtensionHostElement(root, first)
    ) {
      return undefined;
    }
    return first;
  };

  const toggleElement = (element: Element) => {
    registry.toggle(element);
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
    mask.setOutlinesVisible(true);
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
    mask.setOutlinesVisible(false);
    restoreCursor();
  };

  const clear = () => {
    registry.clear();
    if (ownsMask && !dependencies.registry) {
      mask.clear();
    }
  };

  const dispose = () => {
    disable();
    if (ownsRegistry) {
      registry.dispose();
    } else {
      registry.clear();
    }
    if (ownsMask) {
      mask.dispose();
    }
    disposed = true;
  };

  return {
    enable,
    disable,
    isEnabled: () => enabled,
    clear,
    dispose,
    suppressOutlines: () => mask.suppress(),
    restoreOutlines: () => mask.restore(),
  };
};
