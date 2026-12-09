import type { StepAction } from "@repo/api-client";

import type { TargetElement } from "@/models";

const escapeAttributeValue = (value: string) =>
  value.replaceAll("\\", "\\\\").replaceAll('"', '\\"');

const SENSITIVE_AUTOCOMPLETE_TOKENS = new Set([
  "current-password",
  "new-password",
  "one-time-code",
  "cc-name",
  "cc-given-name",
  "cc-additional-name",
  "cc-family-name",
  "cc-number",
  "cc-exp",
  "cc-exp-month",
  "cc-exp-year",
  "cc-csc",
  "cc-type",
]);

const SENSITIVE_HINTS = [
  "password",
  "passwd",
  "pwd",
  "passcode",
  "passphrase",
  "secret",
  "otp",
  "one time code",
  "pin",
  "ssn",
  "social security",
  "credit card",
  "card number",
  "cvv",
  "cvc",
  "security code",
  "api key",
];

const normalizeFieldHint = (value: string): string =>
  value
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[^a-zA-Z0-9]+/g, " ")
    .trim()
    .toLowerCase();

const NON_TEXT_INPUT_TYPES = new Set([
  "button",
  "checkbox",
  "color",
  "file",
  "hidden",
  "image",
  "radio",
  "range",
  "reset",
  "submit",
]);

const isTextEntryField = (element: Element): boolean => {
  if (element instanceof HTMLInputElement) {
    return !NON_TEXT_INPUT_TYPES.has(element.type);
  }

  if (element instanceof HTMLTextAreaElement) {
    return true;
  }

  return element instanceof HTMLElement && element.isContentEditable === true;
};

export const isSensitiveField = (element: Element | null): boolean => {
  if (!element) {
    return false;
  }

  if (element instanceof HTMLInputElement && element.type === "password") {
    return true;
  }

  const autocompleteTokens = (element.getAttribute("autocomplete") ?? "")
    .split(/\s+/)
    .filter(Boolean)
    .map((token) => token.toLowerCase());

  if (autocompleteTokens.some((token) => SENSITIVE_AUTOCOMPLETE_TOKENS.has(token))) {
    return true;
  }

  const hintPhrase = ` ${["name", "id", "placeholder", "aria-label"]
    .map((attribute) => element.getAttribute(attribute))
    .filter((value): value is string => Boolean(value))
    .map(normalizeFieldHint)
    .filter(Boolean)
    .join(" ")} `;

  return SENSITIVE_HINTS.some((hint) => hintPhrase.includes(` ${hint} `));
};

export const isSensitiveTextField = (element: Element | null): boolean =>
  element !== null && isTextEntryField(element) && isSensitiveField(element);

export const EXPLICIT_SENSITIVE_SELECTOR = [
  'input[type="password"]',
  'input[type="email"]',
  'input[autocomplete*="cc-"]',
  'input[autocomplete*="one-time-code"]',
  'input[autocomplete*="current-password"]',
  'input[autocomplete*="new-password"]',
  'input[autocomplete="email"]',
  'input[name*="cvv" i]',
  'input[name*="cvc" i]',
  'input[name*="card" i]',
  'input[name*="otp" i]',
  'input[name*="ssn" i]',
  'input[name*="email" i]',
  '[data-mask="true"]',
  "[data-sensitive]",
  ".private-data",
].join(",");

export const isSensitiveElement = (element: Element | null): boolean => {
  if (!element) {
    return false;
  }

  return (
    isSensitiveField(element) ||
    element.matches(EXPLICIT_SENSITIVE_SELECTOR) ||
    element.closest(EXPLICIT_SENSITIVE_SELECTOR) != null
  );
};

export const getSelector = (element: Element) => {
  const dataTestId = element.getAttribute("data-testid");
  if (dataTestId) {
    return `${element.tagName.toLowerCase()}[data-testid="${escapeAttributeValue(dataTestId)}"]`;
  }

  const id = element.getAttribute("id");
  if (id) {
    return `${element.tagName.toLowerCase()}[id="${escapeAttributeValue(id)}"]`;
  }

  const name = element.getAttribute("name");
  if (name) {
    return `${element.tagName.toLowerCase()}[name="${escapeAttributeValue(name)}"]`;
  }

  return element.tagName.toLowerCase();
};

const getLabelText = (element: Element): string | undefined => {
  if (element.id) {
    const label = element.ownerDocument?.querySelector(`label[for="${element.id}"]`);
    if (label?.textContent) {
      return label.textContent.replace(/\s+/g, " ").trim();
    }
  }

  const parentLabel = element.closest("label");
  if (parentLabel?.textContent) {
    const labelText = parentLabel.textContent
      .replace(element.textContent ?? "", "")
      .replace(/\s+/g, " ")
      .trim();

    if (labelText) {
      return labelText;
    }
  }

  return undefined;
};

const getElementText = (element: Element): string => {
  // Faster path for HTMLElement — respects CSS visibility, excludes layout-hidden text
  if (element instanceof HTMLElement) {
    const text = element.innerText;
    if (text) {
      return text;
    }
  }
  // Fallback: walk the subtree collecting text, excluding <script> and <style>
  const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT, {
    acceptNode: (node) => {
      const { parentElement } = node as Text;
      if (parentElement?.tagName === "SCRIPT" || parentElement?.tagName === "STYLE") {
        return NodeFilter.FILTER_REJECT;
      }
      return NodeFilter.FILTER_ACCEPT;
    },
  });
  const results: string[] = [];
  let node = walker.nextNode() as Text | null;
  while (node) {
    results.push(node.textContent ?? "");
    node = walker.nextNode() as Text | null;
  }
  return results.join("");
};

export const getCaptureAction = (
  event: Event,
  targetElement: Element | null,
): StepAction | null => {
  if (event.type === "click") {
    return isSensitiveTextField(targetElement) ? null : "click";
  }

  if (isSensitiveField(targetElement)) {
    return null;
  }

  if (event.type === "change" && targetElement instanceof HTMLSelectElement) {
    return "input";
  }

  if (event.type === "keydown" && event instanceof KeyboardEvent) {
    if (["Control", "Shift", "Alt", "Meta"].includes(event.key)) return null;

    if (event.ctrlKey || event.altKey || event.metaKey) return "keypress";

    const controlKeys = new Set([
      "Escape",
      "Enter",
      "Tab",
      "F1",
      "F2",
      "F3",
      "F4",
      "F5",
      "F6",
      "F7",
      "F8",
      "F9",
      "F10",
      "F11",
      "F12",
      "ArrowUp",
      "ArrowDown",
      "ArrowLeft",
      "ArrowRight",
      "Home",
      "End",
      "PageUp",
      "PageDown",
      "Delete",
      "Backspace",
    ]);
    if (controlKeys.has(event.key)) return "keypress";

    if (event.key.length === 1) return "input";

    return null;
  }

  return null;
};

export const getEventTargetElement = (
  target: EventTarget | null,
  url: string,
): TargetElement | undefined => {
  if (!(target instanceof Element)) {
    return undefined;
  }

  const selector = getSelector(target);
  const boundingBox =
    "getBoundingClientRect" in target ? target.getBoundingClientRect() : undefined;

  const tagName = target.tagName;
  const isInput = target instanceof HTMLInputElement;
  const isTextarea = target instanceof HTMLTextAreaElement;

  return {
    selector,
    boundingBox: boundingBox
      ? {
          x: boundingBox.x,
          y: boundingBox.y,
          width: boundingBox.width,
          height: boundingBox.height,
        }
      : undefined,
    innerText: isSensitiveElement(target)
      ? undefined
      : getElementText(target).replace(/\s+/g, " ").trim() || undefined,
    tagName,
    elementType: isInput ? target.type : undefined,
    ariaLabel: target.getAttribute("aria-label") || undefined,
    placeholder:
      isInput || isTextarea
        ? (target as HTMLInputElement | HTMLTextAreaElement).placeholder || undefined
        : undefined,
    name: target.getAttribute("name") || undefined,
    role: target.getAttribute("role") || undefined,
    labelText: getLabelText(target),
    alt: target instanceof HTMLImageElement ? target.alt || undefined : undefined,
    value: isInput && !isSensitiveField(target) ? target.value || undefined : undefined,
    checked:
      isInput && (target.type === "checkbox" || target.type === "radio")
        ? target.checked
        : undefined,
    url,
  };
};

export const getNavigationAnchor = (
  event: Event,
  target: Element | null,
): HTMLAnchorElement | null => {
  if (event.type !== "click" || !(event instanceof MouseEvent)) return null;
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey) return null;

  let el: Element | null = target;
  while (el) {
    if (el instanceof HTMLAnchorElement && el.href) {
      try {
        const href = new URL(el.href);
        if (href.href !== window.location.href) return el;
      } catch {
        // invalid URL — skip
      }
    }
    el = el.parentElement;
  }
  return null;
};
