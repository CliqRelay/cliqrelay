import type {
  SmartBlurMask,
  SmartBlurPresetKey,
  SmartBlurRedactionEntry,
  SmartBlurRedactionRegistry,
  SmartBlurRedactionSource,
  SmartBlurRegisterOptions,
} from "@/models";
import { SMART_BLUR_MANUAL_SOURCE, smartBlurAutoSourceKey, smartBlurSourceKey } from "@/models";
import {
  SMART_BLUR_MAX_AUTO_ENTRIES,
  SMART_BLUR_MAX_DEFERRED_CANDIDATES,
  SMART_BLUR_OBSERVER_ROOT_MARGIN,
  SMART_BLUR_VIEWPORT_MARGIN_PX,
} from "@/utils/constants";
import { createId } from "@/utils/id";

type InternalEntry = {
  id: string;
  element: Element;
  sources: Set<string>;
  state: "masked" | "dismissed";
  visible: boolean;
  lastVisibleAt: number;
  subsumedBy?: string;
};

type IntersectionObserverCallbackLike = (
  entries: Array<{ target: Element; isIntersecting: boolean }>,
) => void;

export type IntersectionObserverLike = {
  observe: (target: Element) => void;
  unobserve: (target: Element) => void;
  disconnect: () => void;
};

export type CreateIntersectionObserver = (
  callback: IntersectionObserverCallbackLike,
  options?: { rootMargin?: string },
) => IntersectionObserverLike;

export type SmartBlurRedactionRegistryDependencies = {
  mask: SmartBlurMask;
  root?: Document;
  createId?: () => string;
  createIntersectionObserver?: CreateIntersectionObserver;
  maxAutoEntries?: number;
  maxDeferredCandidates?: number;
  now?: () => number;
  onVisible?: (element: Element) => void;
  isActive?: () => boolean;
};

const isAutoSource = (source: string): boolean => source.startsWith("auto:");

export const createSmartBlurRedactionRegistry = (
  dependencies: SmartBlurRedactionRegistryDependencies,
): SmartBlurRedactionRegistry => {
  const root = dependencies.root ?? document;
  const win = root.defaultView ?? window;
  const mask = dependencies.mask;
  const generateId = dependencies.createId ?? createId;
  const now = dependencies.now ?? Date.now;
  const maxAutoEntries = dependencies.maxAutoEntries ?? SMART_BLUR_MAX_AUTO_ENTRIES;
  const maxDeferredCandidates =
    dependencies.maxDeferredCandidates ?? SMART_BLUR_MAX_DEFERRED_CANDIDATES;

  const entriesById = new Map<string, InternalEntry>();
  const idByElement = new Map<Element, string>();
  const elementById = new Map<string, Element>();
  const pendingByElement = new Map<Element, Set<string>>();
  const deferredByElement = new Map<Element, Set<string>>();
  const dismissedElements = new Set<Element>();
  let observer: IntersectionObserverLike | null = null;
  let disposed = false;

  const toPublicEntry = (entry: InternalEntry): SmartBlurRedactionEntry => ({
    id: entry.id,
    element: entry.element,
    sources: new Set(entry.sources),
    state: entry.state,
    visible: entry.visible,
    lastVisibleAt: entry.lastVisibleAt,
  });

  const intersectsViewport = (element: Element): boolean => {
    if (typeof element.getBoundingClientRect !== "function") {
      return true;
    }
    const rect = element.getBoundingClientRect();
    const viewportWidth = win.innerWidth || root.documentElement?.clientWidth || 0;
    const viewportHeight = win.innerHeight || root.documentElement?.clientHeight || 0;
    if (viewportWidth === 0 || viewportHeight === 0) {
      return true;
    }
    if (
      rect.bottom < -SMART_BLUR_VIEWPORT_MARGIN_PX ||
      rect.top > viewportHeight + SMART_BLUR_VIEWPORT_MARGIN_PX ||
      rect.right < 0 ||
      rect.left > viewportWidth
    ) {
      return false;
    }
    if (observer && rect.width === 0 && rect.height === 0) {
      return false;
    }
    return true;
  };

  const createObserver = (
    callback: IntersectionObserverCallbackLike,
  ): IntersectionObserverLike | null => {
    if (dependencies.createIntersectionObserver) {
      return dependencies.createIntersectionObserver(callback, {
        rootMargin: SMART_BLUR_OBSERVER_ROOT_MARGIN,
      });
    }
    const ObserverCtor = (win as unknown as { IntersectionObserver?: typeof IntersectionObserver })
      .IntersectionObserver;
    if (typeof ObserverCtor !== "function") {
      return null;
    }
    return new ObserverCtor(callback as unknown as IntersectionObserverCallback, {
      rootMargin: SMART_BLUR_OBSERVER_ROOT_MARGIN,
    });
  };

  const ensureObserver = (): IntersectionObserverLike | null => {
    if (!observer && !disposed) {
      observer = createObserver(handleIntersection);
    }
    return observer;
  };

  const observeElement = (element: Element) => {
    ensureObserver()?.observe(element);
  };

  const unobserveElement = (element: Element) => {
    observer?.unobserve(element);
  };

  const unobserveIfUnused = (element: Element) => {
    const entryId = idByElement.get(element);
    if (
      !(entryId && entriesById.has(entryId)) &&
      !pendingByElement.has(element) &&
      !deferredByElement.has(element)
    ) {
      unobserveElement(element);
    }
  };

  const retryDeferred = () => {
    if (disposed || deferredByElement.size === 0 || dependencies.isActive?.() === false) {
      return;
    }
    for (const [element, sources] of Array.from(deferredByElement.entries())) {
      if (!element.isConnected) {
        deferredByElement.delete(element);
        pendingByElement.delete(element);
        unobserveIfUnused(element);
        continue;
      }
      if (!intersectsViewport(element)) {
        continue;
      }
      if (findEntryForElementInternal(element, true)) {
        deferredByElement.delete(element);
        unobserveIfUnused(element);
        continue;
      }
      deferredByElement.delete(element);
      const sourceList = [...sources].map(toSource);
      for (const source of sourceList) {
        registerInternal(element, source, { forceVisible: true }, true);
      }
      unobserveIfUnused(element);
      dependencies.onVisible?.(element);
    }
  };

  function handleIntersection(
    intersectionEntries: Array<{ target: Element; isIntersecting: boolean }>,
  ) {
    for (const intersectionEntry of intersectionEntries) {
      const element = intersectionEntry.target;
      const intersecting = intersectionEntry.isIntersecting;
      const entry = getEntryByElement(element);
      if (entry && entry.state === "dismissed") {
        continue;
      }
      if (entry) {
        entry.visible = intersecting;
        if (intersecting) {
          entry.lastVisibleAt = now();
          dependencies.onVisible?.(element);
        }
        continue;
      }
      const pendingSources = pendingByElement.get(element);
      if (!pendingSources || !intersecting || dependencies.isActive?.() === false) {
        continue;
      }
      pendingByElement.delete(element);
      const sourceList = [...pendingSources].map(toSource);
      for (const source of sourceList) {
        registerInternal(element, source, { forceVisible: true }, true);
      }
      unobserveIfUnused(element);
      dependencies.onVisible?.(element);
    }
    retryDeferred();
  }

  const toSource = (key: string): SmartBlurRedactionSource =>
    key === SMART_BLUR_MANUAL_SOURCE
      ? { kind: "manual" }
      : { kind: "auto", presetKey: key.slice("auto:".length) as SmartBlurPresetKey };

  const getEntryByElement = (element: Element): InternalEntry | undefined => {
    const id = idByElement.get(element);
    return id ? entriesById.get(id) : undefined;
  };

  function findEntryForElementInternal(
    element: Element,
    strictAncestorOnly: boolean,
  ): InternalEntry | undefined {
    let current: Element | null = strictAncestorOnly ? element.parentElement : element;
    while (current) {
      const entry = getEntryByElement(current);
      if (entry) {
        return entry;
      }
      current = current.parentElement;
    }
    return undefined;
  }

  const findDismissedSelfOrAncestor = (element: Element): Element | undefined => {
    let current: Element | null = element;
    while (current) {
      if (dismissedElements.has(current)) {
        return current;
      }
      current = current.parentElement;
    }
    return undefined;
  };

  const removeEntry = (entry: InternalEntry) => {
    entriesById.delete(entry.id);
    idByElement.delete(entry.element);
    elementById.delete(entry.id);
    pendingByElement.delete(entry.element);
    deferredByElement.delete(entry.element);
    unobserveElement(entry.element);
    mask.unmask(entry.element);
    for (const covered of entriesById.values()) {
      if (covered.subsumedBy === entry.id) {
        covered.subsumedBy = undefined;
        if (covered.state === "masked") {
          mask.mask(covered.element, covered.id);
        }
      }
    }
  };

  const coverDescendantEntries = (ancestor: InternalEntry, removeAutoEntries: boolean) => {
    for (const descendant of Array.from(entriesById.values())) {
      if (
        descendant === ancestor ||
        descendant.subsumedBy ||
        !ancestor.element.contains(descendant.element)
      ) {
        continue;
      }
      const keepCovered =
        descendant.state === "dismissed" ||
        descendant.sources.has(SMART_BLUR_MANUAL_SOURCE) ||
        !removeAutoEntries;
      if (keepCovered) {
        descendant.subsumedBy = ancestor.id;
        mask.unmask(descendant.element);
      } else {
        removeEntry(descendant);
      }
    }
  };

  const autoEntryCount = (): number => {
    let count = 0;
    for (const entry of entriesById.values()) {
      if (!entry.sources.has(SMART_BLUR_MANUAL_SOURCE)) {
        count += 1;
      }
    }
    return count;
  };

  const evictOne = (): boolean => {
    const candidates = [...entriesById.values()].filter(
      (entry) => !entry.sources.has(SMART_BLUR_MANUAL_SOURCE),
    );
    const dismissed = candidates.filter((entry) => entry.state === "dismissed");
    if (dismissed.length > 0) {
      removeEntry(dismissed[0] as InternalEntry);
      return true;
    }
    const offscreen = candidates
      .filter((entry) => !entry.visible)
      .sort((a, b) => a.lastVisibleAt - b.lastVisibleAt);
    if (offscreen.length > 0) {
      removeEntry(offscreen[0] as InternalEntry);
      return true;
    }
    return false;
  };

  const deferCandidate = (element: Element, sourceKey: string): boolean => {
    const existing = deferredByElement.get(element);
    if (existing) {
      existing.add(sourceKey);
      return true;
    }
    if (deferredByElement.size >= maxDeferredCandidates) {
      return false;
    }
    deferredByElement.set(element, new Set([sourceKey]));
    observeElement(element);
    return true;
  };

  const registerInternal = (
    element: Element,
    source: SmartBlurRedactionSource,
    options: SmartBlurRegisterOptions | undefined,
    isDeferredRetry: boolean,
  ): SmartBlurRedactionEntry | null => {
    if (disposed || !element.isConnected) {
      return null;
    }
    const sourceKey = smartBlurSourceKey(source);

    const exactEntry = getEntryByElement(element);
    if (exactEntry) {
      exactEntry.sources.add(sourceKey);
      if (exactEntry.state === "masked" && !exactEntry.subsumedBy) {
        mask.mask(element, exactEntry.id);
      }
      return toPublicEntry(exactEntry);
    }

    const ancestorEntry = findEntryForElementInternal(element, true);
    if (ancestorEntry) {
      ancestorEntry.sources.add(sourceKey);
      return toPublicEntry(ancestorEntry);
    }

    if (findDismissedSelfOrAncestor(element)) {
      return null;
    }

    const isManual = source.kind === "manual";
    if (!isManual) {
      while (autoEntryCount() >= maxAutoEntries) {
        if (!evictOne()) {
          break;
        }
      }
      if (autoEntryCount() >= maxAutoEntries) {
        if (deferCandidate(element, sourceKey)) {
          observeElement(element);
        }
        return null;
      }
    }

    const visible = options?.forceVisible ?? (isDeferredRetry ? true : intersectsViewport(element));

    if (!visible) {
      const pendingSources = pendingByElement.get(element) ?? new Set<string>();
      pendingSources.add(sourceKey);
      pendingByElement.set(element, pendingSources);
      observeElement(element);
      return null;
    }

    const entry: InternalEntry = {
      id: generateId(),
      element,
      sources: new Set([sourceKey]),
      state: "masked",
      visible: true,
      lastVisibleAt: now(),
    };
    entriesById.set(entry.id, entry);
    idByElement.set(element, entry.id);
    elementById.set(entry.id, element);
    pendingByElement.delete(element);
    deferredByElement.delete(element);
    mask.mask(element, entry.id);
    observeElement(element);
    coverDescendantEntries(entry, true);
    return toPublicEntry(entry);
  };

  const register: SmartBlurRedactionRegistry["register"] = (element, source, options) =>
    registerInternal(element, source, options, false);

  const registerAutoSources: SmartBlurRedactionRegistry["registerAutoSources"] = (
    element,
    presetKeys,
    options,
  ) => {
    let result: SmartBlurRedactionEntry | null = null;
    for (const presetKey of presetKeys) {
      result = register(element, { kind: "auto", presetKey }, options) ?? result;
    }
    return result;
  };

  const dropEntryIfEmpty = (entry: InternalEntry) => {
    if (entry.sources.size === 0 && entry.state !== "dismissed") {
      removeEntry(entry);
    }
  };

  const replaceAutoSources: SmartBlurRedactionRegistry["replaceAutoSources"] = (
    element,
    presetKeys,
  ) => {
    const nextAutoSources = new Set([...presetKeys].map(smartBlurAutoSourceKey));
    const exactEntry = getEntryByElement(element);

    if (!exactEntry) {
      const ancestorEntry = findEntryForElementInternal(element, true);
      if (ancestorEntry || nextAutoSources.size === 0) {
        return ancestorEntry ? toPublicEntry(ancestorEntry) : null;
      }
      let result: SmartBlurRedactionEntry | null = null;
      for (const sourceKey of nextAutoSources) {
        result = register(element, toSource(sourceKey), undefined) ?? result;
      }
      return result;
    }

    for (const source of exactEntry.sources) {
      if (isAutoSource(source)) {
        exactEntry.sources.delete(source);
      }
    }
    for (const sourceKey of nextAutoSources) {
      exactEntry.sources.add(sourceKey);
    }
    if (exactEntry.sources.size === 0 && exactEntry.state !== "dismissed") {
      removeEntry(exactEntry);
      retryDeferred();
      return null;
    }
    if (exactEntry.state === "masked" && !exactEntry.subsumedBy) {
      mask.mask(element, exactEntry.id);
    }
    return toPublicEntry(exactEntry);
  };

  const removeAutoSourcesForPreset: SmartBlurRedactionRegistry["removeAutoSourcesForPreset"] = (
    presetKey,
  ) => {
    const sourceKey = smartBlurAutoSourceKey(presetKey);
    for (const entry of entriesById.values()) {
      if (entry.sources.delete(sourceKey)) {
        dropEntryIfEmpty(entry);
      }
    }
    for (const [element, sources] of pendingByElement.entries()) {
      sources.delete(sourceKey);
      if (sources.size === 0) {
        pendingByElement.delete(element);
        unobserveIfUnused(element);
      }
    }
    for (const [element, sources] of deferredByElement.entries()) {
      sources.delete(sourceKey);
      if (sources.size === 0) {
        deferredByElement.delete(element);
        unobserveIfUnused(element);
      }
    }
    retryDeferred();
  };

  const removeAllAutoSources: SmartBlurRedactionRegistry["removeAllAutoSources"] = () => {
    for (const entry of entriesById.values()) {
      for (const source of entry.sources) {
        if (isAutoSource(source)) {
          entry.sources.delete(source);
        }
      }
      dropEntryIfEmpty(entry);
    }
    for (const element of pendingByElement.keys()) {
      unobserveElement(element);
    }
    const deferredElements = [...deferredByElement.keys()];
    pendingByElement.clear();
    deferredByElement.clear();
    for (const element of deferredElements) {
      unobserveIfUnused(element);
    }
  };

  const resolveEntry = (elementOrId: Element | string): InternalEntry | undefined =>
    typeof elementOrId === "string" ? entriesById.get(elementOrId) : getEntryByElement(elementOrId);

  const dismiss = (elementOrId: Element | string) => {
    const entry = resolveEntry(elementOrId);
    if (!entry || entry.state === "dismissed") {
      return;
    }
    entry.state = "dismissed";
    dismissedElements.add(entry.element);
    mask.unmask(entry.element);
    unobserveElement(entry.element);
    coverDescendantEntries(entry, false);
  };

  const restore = (elementOrId: Element | string) => {
    const entry = resolveEntry(elementOrId);
    if (!entry || entry.state === "masked") {
      return;
    }
    entry.state = "masked";
    dismissedElements.delete(entry.element);
    if (entry.sources.size === 0) {
      entry.sources.add(SMART_BLUR_MANUAL_SOURCE);
    }
    entry.visible = intersectsViewport(entry.element);
    if (entry.visible) {
      entry.lastVisibleAt = now();
    }
    mask.mask(entry.element, entry.id);
    observeElement(entry.element);
  };

  const toggle: SmartBlurRedactionRegistry["toggle"] = (element) => {
    const entry = findEntryForElementInternal(element, false);
    if (!entry) {
      const dismissedElement = findDismissedSelfOrAncestor(element);
      if (dismissedElement) {
        dismissedElements.delete(dismissedElement);
        return register(dismissedElement, { kind: "manual" }, { forceVisible: true });
      }
      return register(element, { kind: "manual" }, { forceVisible: true });
    }
    if (entry.state === "masked") {
      dismiss(entry.element);
    } else {
      restore(entry.element);
    }
    return toPublicEntry(entry);
  };

  const clearPending: SmartBlurRedactionRegistry["clearPending"] = (element) => {
    pendingByElement.delete(element);
    deferredByElement.delete(element);
    if (!getEntryByElement(element)) {
      unobserveElement(element);
    }
  };

  const pruneDisconnected: SmartBlurRedactionRegistry["pruneDisconnected"] = () => {
    for (const entry of entriesById.values()) {
      if (!entry.element.isConnected) {
        if (entry.sources.has(SMART_BLUR_MANUAL_SOURCE)) {
          continue;
        }
        removeEntry(entry);
      }
    }
    for (const element of pendingByElement.keys()) {
      if (!element.isConnected) {
        pendingByElement.delete(element);
        unobserveElement(element);
      }
    }
    for (const element of deferredByElement.keys()) {
      if (!element.isConnected) {
        deferredByElement.delete(element);
        unobserveElement(element);
      }
    }
    retryDeferred();
  };

  const clear: SmartBlurRedactionRegistry["clear"] = () => {
    for (const entry of entriesById.values()) {
      mask.unmask(entry.element);
      unobserveElement(entry.element);
    }
    entriesById.clear();
    idByElement.clear();
    elementById.clear();
    for (const element of pendingByElement.keys()) {
      unobserveElement(element);
    }
    for (const element of deferredByElement.keys()) {
      unobserveElement(element);
    }
    pendingByElement.clear();
    deferredByElement.clear();
    dismissedElements.clear();
  };

  const dispose: SmartBlurRedactionRegistry["dispose"] = () => {
    clear();
    observer?.disconnect();
    observer = null;
    disposed = true;
  };

  return {
    register,
    registerAutoSources,
    replaceAutoSources,
    removeAutoSourcesForPreset,
    removeAllAutoSources,
    toggle,
    getByElement: (element) => {
      const entry = getEntryByElement(element);
      return entry ? toPublicEntry(entry) : null;
    },
    findAncestorEntry: (element) => {
      const entry = findEntryForElementInternal(element, true);
      return entry ? toPublicEntry(entry) : null;
    },
    clearPending,
    pruneDisconnected,
    clear,
    dispose,
  };
};
