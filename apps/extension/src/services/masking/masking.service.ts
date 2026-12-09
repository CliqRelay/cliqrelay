import {
  MASK_CATEGORY_SELECTORS,
  type MaskBox,
  type MaskCategories,
  type MaskConfig,
  type MaskMode,
} from "@/models";

const clamp01 = (value: number) => Math.min(1, Math.max(0, value));

const isVisible = (element: HTMLElement): boolean => {
  const rect = element.getBoundingClientRect();
  if (rect.width <= 0 || rect.height <= 0) {
    return false;
  }

  if (typeof element.checkVisibility === "function") {
    return element.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true });
  }

  const style = element.ownerDocument.defaultView?.getComputedStyle(element);
  return style != null && style.display !== "none" && style.visibility !== "hidden";
};

export const collectSensitiveElements = (
  root: Document,
  categories: MaskCategories,
): HTMLElement[] => {
  const selectors = Object.entries(MASK_CATEGORY_SELECTORS)
    .filter(([category]) => categories[category as keyof MaskCategories])
    .flatMap(([, values]) => values);

  if (selectors.length === 0) {
    return [];
  }

  const found = new Set<HTMLElement>();
  root.querySelectorAll(selectors.join(",")).forEach((element) => {
    if (element instanceof HTMLElement) {
      found.add(element);
    }
  });

  return [...found].filter(isVisible);
};

export const toMaskBox = (
  element: Element,
  viewport: { width: number; height: number },
): MaskBox | null => {
  if (viewport.width <= 0 || viewport.height <= 0) {
    return null;
  }

  const rect = element.getBoundingClientRect();
  const left = clamp01(Math.max(0, rect.left) / viewport.width);
  const top = clamp01(Math.max(0, rect.top) / viewport.height);
  const right = clamp01(Math.min(viewport.width, rect.right) / viewport.width);
  const bottom = clamp01(Math.min(viewport.height, rect.bottom) / viewport.height);

  const width = right - left;
  const height = bottom - top;
  if (width <= 0 || height <= 0) {
    return null;
  }

  return { x: left, y: top, width, height };
};

export const collectMaskConfig = (
  root: Document,
  viewport: { width: number; height: number },
  mode: MaskMode,
  categories: MaskCategories,
): MaskConfig | undefined => {
  const boxes = collectSensitiveElements(root, categories)
    .map((element) => toMaskBox(element, viewport))
    .filter((box): box is MaskBox => box != null);

  if (boxes.length === 0) {
    return undefined;
  }

  return { boxes, mode };
};
