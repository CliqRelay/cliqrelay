import { findPiiMatches } from "./pii-patterns";
import type {
  CreateIntersectionObserver,
  IntersectionObserverLike,
} from "./smart-blur-redaction-registry.service";
import type { SmartBlurPresetKey, SmartBlurRedactionRegistry, SmartBlurScanner } from "@/models";
import { HIGHLIGHT_HOST_ID, SMART_BLUR_MASK_HOST_ID } from "@/models";
import {
  SMART_BLUR_MUTATION_DEBOUNCE_MS,
  SMART_BLUR_MUTATION_QUEUE_COLLAPSE_THRESHOLD,
  SMART_BLUR_OBSERVER_ROOT_MARGIN,
  SMART_BLUR_PRE_CAPTURE_SCAN_BUDGET_MS,
  SMART_BLUR_SCAN_CHUNK_SIZE,
  SMART_BLUR_VIEWPORT_MARGIN_PX,
} from "@/utils/constants";

export type SmartBlurScannerDependencies = {
  registry: SmartBlurRedactionRegistry;
  getEnabledPresets: () => Iterable<SmartBlurPresetKey>;
  root?: Document;
  createIntersectionObserver?: CreateIntersectionObserver;
};

const SKIPPED_TAG_NAMES = new Set(["SCRIPT", "STYLE", "NOSCRIPT"]);
const NON_TEXT_INPUT_TYPES = new Set([
  "button",
  "checkbox",
  "color",
  "file",
  "hidden",
  "image",
  "password",
  "radio",
  "range",
  "reset",
  "submit",
]);

type IdleHandle = number;

const isSkippedElement = (root: Document, element: Element): boolean => {
  if (element.id === HIGHLIGHT_HOST_ID || element.id === SMART_BLUR_MASK_HOST_ID) {
    return true;
  }
  let current: Element | null = element;
  while (current) {
    if (SKIPPED_TAG_NAMES.has(current.tagName)) {
      return true;
    }
    if (current.id === HIGHLIGHT_HOST_ID || current.id === SMART_BLUR_MASK_HOST_ID) {
      return true;
    }
    current = current.parentElement;
  }
  void root;
  return false;
};

const isFormTextElement = (element: Element): boolean => {
  if (element instanceof HTMLTextAreaElement) {
    return true;
  }
  if (element instanceof HTMLInputElement) {
    return !NON_TEXT_INPUT_TYPES.has(element.type);
  }
  return false;
};

const getLiveFormValue = (element: Element): string => {
  if (element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement) {
    return element.value ?? "";
  }
  return "";
};

const getDirectText = (element: Element): string => {
  const parts: string[] = [];
  for (const child of element.childNodes) {
    if (child.nodeType === 3) {
      parts.push(child.textContent ?? "");
    }
  }
  return parts.join("");
};

export const createSmartBlurScanner = (
  dependencies: SmartBlurScannerDependencies,
): SmartBlurScanner => {
  const root = dependencies.root ?? document;
  const win = root.defaultView ?? window;
  const registry = dependencies.registry;
  const getEnabledPresets = dependencies.getEnabledPresets;

  let running = false;
  let disposed = false;
  let mutationObserver: MutationObserver | null = null;
  let mutationTimer: ReturnType<typeof setTimeout> | undefined;
  let idleHandle: IdleHandle | undefined;
  let idleTimer: ReturnType<typeof setTimeout> | undefined;
  let scanRunId = 0;
  const mutationQueue = new Set<Element>();
  const reentryQueue = new Set<Element>();
  let reentryIdleHandle: number | undefined;
  let reentryTimer: ReturnType<typeof setTimeout> | undefined;
  let formObserver: IntersectionObserverLike | null = null;
  const observedFormFields = new Set<Element>();

  const isInViewport = (element: Element): boolean => {
    if (typeof element.getBoundingClientRect !== "function") {
      return true;
    }
    const rect = element.getBoundingClientRect();
    const viewportWidth = win.innerWidth || root.documentElement?.clientWidth || 0;
    const viewportHeight = win.innerHeight || root.documentElement?.clientHeight || 0;
    if (viewportWidth === 0 || viewportHeight === 0) {
      return true;
    }
    return !(
      rect.bottom < -SMART_BLUR_VIEWPORT_MARGIN_PX ||
      rect.top > viewportHeight + SMART_BLUR_VIEWPORT_MARGIN_PX ||
      rect.right < 0 ||
      rect.left > viewportWidth
    );
  };

  const isExcludedOwner = (element: Element): boolean => {
    if (element === root.documentElement || element === root.body) {
      return true;
    }
    if (!element.isConnected) {
      return true;
    }
    if (isSkippedElement(root, element)) {
      return true;
    }
    return false;
  };

  const recomputeElement = (element: Element, forceVisible?: boolean) => {
    if (disposed) {
      return;
    }
    if (isExcludedOwner(element)) {
      return;
    }
    if (!registry.getByElement(element) && registry.findAncestorEntry(element)) {
      return;
    }

    const presets = [...getEnabledPresets()];
    if (presets.length === 0) {
      return;
    }

    const text = isFormTextElement(element) ? getLiveFormValue(element) : getDirectText(element);
    const presetKeys = [...new Set(findPiiMatches(text, presets).map((match) => match.presetKey))];

    if (registry.getByElement(element)) {
      registry.replaceAutoSources(element, presetKeys);
      return;
    }

    if (presetKeys.length === 0) {
      registry.clearPending(element);
      return;
    }

    const visible = forceVisible ?? isInViewport(element);
    if (visible) {
      registry.registerAutoSources(element, presetKeys, { forceVisible: true });
    } else {
      registry.registerAutoSources(element, presetKeys);
    }
  };

  const cancelReentryScheduling = () => {
    if (reentryIdleHandle !== undefined && typeof win.cancelIdleCallback === "function") {
      win.cancelIdleCallback(reentryIdleHandle);
    }
    reentryIdleHandle = undefined;
    if (reentryTimer) {
      clearTimeout(reentryTimer);
      reentryTimer = undefined;
    }
  };

  const drainReentryChunk = () => {
    reentryIdleHandle = undefined;
    reentryTimer = undefined;
    if (disposed || !running) {
      reentryQueue.clear();
      return;
    }
    let processed = 0;
    for (const element of reentryQueue) {
      if (processed >= SMART_BLUR_SCAN_CHUNK_SIZE) {
        break;
      }
      reentryQueue.delete(element);
      processed += 1;
      if (!element.isConnected) {
        observedFormFields.delete(element);
        continue;
      }
      recomputeElement(element, true);
    }
    if (reentryQueue.size > 0) {
      scheduleReentryDrain();
    }
  };

  const scheduleReentryDrain = () => {
    if (reentryIdleHandle !== undefined || reentryTimer) {
      return;
    }
    if (typeof win.requestIdleCallback === "function") {
      reentryIdleHandle = win.requestIdleCallback(drainReentryChunk, { timeout: 1000 });
    } else {
      reentryTimer = setTimeout(drainReentryChunk, 0);
    }
  };

  const enqueueReentry = (element: Element) => {
    if (disposed || !running) {
      return;
    }
    reentryQueue.add(element);
    scheduleReentryDrain();
  };

  const flushReentry = () => {
    cancelReentryScheduling();
    if (disposed || !running) {
      reentryQueue.clear();
      return;
    }
    for (const element of reentryQueue) {
      reentryQueue.delete(element);
      if (!element.isConnected) {
        observedFormFields.delete(element);
        continue;
      }
      recomputeElement(element, true);
    }
  };

  const handleFormIntersection = (entries: Array<{ target: Element; isIntersecting: boolean }>) => {
    for (const entry of entries) {
      if (entry.isIntersecting) {
        enqueueReentry(entry.target);
      }
    }
  };

  const ensureFormObserver = (): IntersectionObserverLike | null => {
    if (formObserver || disposed) {
      return formObserver;
    }
    if (dependencies.createIntersectionObserver) {
      formObserver = dependencies.createIntersectionObserver(handleFormIntersection, {
        rootMargin: SMART_BLUR_OBSERVER_ROOT_MARGIN,
      });
      return formObserver;
    }
    const ObserverCtor = (win as unknown as { IntersectionObserver?: typeof IntersectionObserver })
      .IntersectionObserver;
    if (typeof ObserverCtor !== "function") {
      return null;
    }
    formObserver = new ObserverCtor(
      handleFormIntersection as unknown as IntersectionObserverCallback,
      { rootMargin: SMART_BLUR_OBSERVER_ROOT_MARGIN },
    );
    return formObserver;
  };

  const observeFormField = (element: Element) => {
    if (disposed || observedFormFields.has(element)) {
      return;
    }
    const observer = ensureFormObserver();
    if (!observer) {
      return;
    }
    observedFormFields.add(element);
    observer.observe(element);
  };

  const handleFocusOut = (event: Event) => {
    const target = (event as FocusEvent).target;
    if (target instanceof Element && isFormTextElement(target)) {
      enqueueReentry(target);
    }
  };

  const collectOwnersFromNode = (node: Node, owners: Set<Element>) => {
    if (node.nodeType === 3) {
      const parent = (node as Text).parentElement;
      if (parent) {
        owners.add(parent);
      }
      return;
    }
    if (!(node instanceof Element)) {
      return;
    }
    if (isFormTextElement(node)) {
      owners.add(node);
    }
    node.querySelectorAll?.("input, textarea").forEach((field) => {
      if (isFormTextElement(field)) {
        owners.add(field);
      }
    });
    const walker = root.createTreeWalker(node, NodeFilter.SHOW_TEXT, {
      acceptNode: (candidate) => {
        const parent = (candidate as Text).parentElement;
        if (!parent || isSkippedElement(root, parent)) {
          return NodeFilter.FILTER_REJECT;
        }
        return NodeFilter.FILTER_ACCEPT;
      },
    });
    let textNode = walker.nextNode() as Text | null;
    while (textNode) {
      if (textNode.parentElement) {
        owners.add(textNode.parentElement);
      }
      textNode = walker.nextNode() as Text | null;
    }
  };

  const recomputeRoot = (rootElement: Element) => {
    if (isExcludedOwner(rootElement) && rootElement !== root.body) {
      if (!isFormTextElement(rootElement)) {
        return;
      }
    }
    const owners = new Set<Element>();
    if (registry.getByElement(rootElement)) {
      recomputeElement(rootElement);
      if (registry.getByElement(rootElement)) {
        return;
      }
    }
    collectOwnersFromNode(rootElement, owners);
    owners.add(rootElement);
    for (const owner of owners) {
      if (isFormTextElement(owner)) {
        observeFormField(owner);
      }
      recomputeElement(owner);
    }
  };

  const drainMutations = () => {
    mutationTimer = undefined;
    if (disposed || !running) {
      mutationQueue.clear();
      return;
    }
    registry.pruneDisconnected();
    for (const field of observedFormFields) {
      if (!field.isConnected) {
        observedFormFields.delete(field);
        formObserver?.unobserve(field);
      }
    }
    const queued = [...mutationQueue];
    mutationQueue.clear();
    if (queued.length === 0) {
      return;
    }

    const roots =
      queued.length > SMART_BLUR_MUTATION_QUEUE_COLLAPSE_THRESHOLD && root.body
        ? [root.body]
        : queued.sort((a, b) => {
            if (a === b) return 0;
            const position = a.compareDocumentPosition(b);
            if (position & Node.DOCUMENT_POSITION_FOLLOWING) return -1;
            if (position & Node.DOCUMENT_POSITION_PRECEDING) return 1;
            return 0;
          });

    const processed: Element[] = [];
    for (const rootElement of roots) {
      if (processed.some((candidate) => candidate.contains(rootElement))) {
        continue;
      }
      processed.push(rootElement);
      if (rootElement === root.body) {
        scanDocument();
      } else {
        recomputeRoot(rootElement);
      }
    }
  };

  const scheduleMutationDrain = () => {
    if (mutationTimer) {
      return;
    }
    mutationTimer = setTimeout(drainMutations, SMART_BLUR_MUTATION_DEBOUNCE_MS);
  };

  const handleMutations = (records: MutationRecord[]) => {
    for (const record of records) {
      if (record.type === "characterData") {
        const parent = (record.target as Text).parentElement;
        if (parent) {
          mutationQueue.add(parent);
        }
        continue;
      }
      for (const addedNode of record.addedNodes) {
        if (addedNode.nodeType === 3) {
          const parent = (addedNode as Text).parentElement;
          if (parent) {
            mutationQueue.add(parent);
          }
        } else if (addedNode instanceof Element) {
          mutationQueue.add(addedNode);
        }
      }
      if (record.removedNodes.length > 0 && record.target instanceof Element) {
        mutationQueue.add(record.target);
      }
    }
    if (mutationQueue.size > 0) {
      scheduleMutationDrain();
    }
  };

  const cancelIdle = () => {
    if (idleHandle !== undefined && typeof win.cancelIdleCallback === "function") {
      win.cancelIdleCallback(idleHandle);
    }
    idleHandle = undefined;
    if (idleTimer) {
      clearTimeout(idleTimer);
      idleTimer = undefined;
    }
  };

  const scheduleIdle = (callback: () => void) => {
    if (typeof win.requestIdleCallback === "function") {
      idleHandle = win.requestIdleCallback(callback, { timeout: 1000 });
    } else {
      idleTimer = setTimeout(callback, 0);
    }
  };

  const scanDocument = () => {
    if (disposed || !running) {
      return;
    }
    const runId = ++scanRunId;
    cancelIdle();

    const scanRoot: Element | null = root.body ?? root.documentElement;
    if (!scanRoot) {
      return;
    }

    const walker = root.createTreeWalker(scanRoot, NodeFilter.SHOW_TEXT, {
      acceptNode: (candidate) => {
        const parent = (candidate as Text).parentElement;
        if (!parent || isSkippedElement(root, parent)) {
          return NodeFilter.FILTER_REJECT;
        }
        if (!parent.isConnected) {
          return NodeFilter.FILTER_REJECT;
        }
        return NodeFilter.FILTER_ACCEPT;
      },
    });

    const owners = new Set<Element>();
    let formFieldsQueued = false;

    const processChunk = () => {
      if (disposed || !running || runId !== scanRunId) {
        return;
      }
      let processed = 0;
      let exhausted = false;
      while (processed < SMART_BLUR_SCAN_CHUNK_SIZE) {
        const node = walker.nextNode() as Text | null;
        if (!node) {
          exhausted = true;
          break;
        }
        if (node.parentElement) {
          owners.add(node.parentElement);
        }
        processed += 1;
      }

      if (!formFieldsQueued) {
        formFieldsQueued = true;
        scanRoot.querySelectorAll("input, textarea").forEach((field) => {
          if (isFormTextElement(field)) {
            owners.add(field);
            observeFormField(field);
          }
        });
      }

      const chunkOwners = [...owners];
      owners.clear();
      const visibleOwners: Element[] = [];
      const offscreenOwners: Element[] = [];
      for (const owner of chunkOwners) {
        if (isInViewport(owner)) {
          visibleOwners.push(owner);
        } else {
          offscreenOwners.push(owner);
        }
      }
      for (const owner of visibleOwners) {
        recomputeElement(owner, true);
      }
      for (const owner of offscreenOwners) {
        recomputeElement(owner, false);
      }

      if (!exhausted) {
        scheduleIdle(processChunk);
      }
    };

    scheduleIdle(processChunk);
  };

  const scanViewportSync = (budgetMs = SMART_BLUR_PRE_CAPTURE_SCAN_BUDGET_MS): number => {
    if (disposed) {
      return 0;
    }
    const deadline = Date.now() + budgetMs;
    const scanRoot: Element | null = root.body ?? root.documentElement;
    if (!scanRoot) {
      return 0;
    }
    const owners = new Set<Element>();
    const walker = root.createTreeWalker(scanRoot, NodeFilter.SHOW_TEXT, {
      acceptNode: (candidate) => {
        const parent = (candidate as Text).parentElement;
        if (!parent || isSkippedElement(root, parent) || !parent.isConnected) {
          return NodeFilter.FILTER_REJECT;
        }
        return NodeFilter.FILTER_ACCEPT;
      },
    });
    let count = 0;
    let node = walker.nextNode() as Text | null;
    while (node) {
      if (node.parentElement) {
        owners.add(node.parentElement);
      }
      count += 1;
      if (count % 50 === 0 && Date.now() > deadline) {
        break;
      }
      node = walker.nextNode() as Text | null;
    }
    scanRoot.querySelectorAll("input, textarea").forEach((field) => {
      if (isFormTextElement(field)) {
        owners.add(field);
      }
    });

    let processed = 0;
    for (const owner of owners) {
      if (Date.now() > deadline && processed > 0) {
        break;
      }
      if (!isInViewport(owner)) {
        continue;
      }
      recomputeElement(owner, true);
      processed += 1;
    }
    return processed;
  };

  const flushMutations = () => {
    if (mutationTimer) {
      clearTimeout(mutationTimer);
      mutationTimer = undefined;
    }
    drainMutations();
  };

  const start = () => {
    if (running || disposed) {
      return;
    }
    running = true;
    win.addEventListener("focusout", handleFocusOut, true);
    if (!mutationObserver && root.documentElement) {
      mutationObserver = new MutationObserver(handleMutations);
      mutationObserver.observe(root.documentElement, {
        childList: true,
        subtree: true,
        characterData: true,
      });
    }
    scanDocument();
  };

  const stop = () => {
    running = false;
    scanRunId += 1;
    cancelIdle();
    cancelReentryScheduling();
    win.removeEventListener("focusout", handleFocusOut, true);
    if (mutationTimer) {
      clearTimeout(mutationTimer);
      mutationTimer = undefined;
    }
    mutationQueue.clear();
    reentryQueue.clear();
    formObserver?.disconnect();
    formObserver = null;
    observedFormFields.clear();
    mutationObserver?.disconnect();
    mutationObserver = null;
  };

  const dispose = () => {
    stop();
    disposed = true;
  };

  return {
    start,
    stop,
    dispose,
    scanDocument,
    scanViewportSync,
    flushMutations,
    enqueueReentry,
    flushReentry,
  };
};
