// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import {
  createSmartBlurRedactionRegistry,
  type IntersectionObserverLike,
} from "./smart-blur-redaction-registry.service";
import type { SmartBlurMask, SmartBlurRedactionRegistry } from "@/models";

const createFakeMask = (): SmartBlurMask => ({
  mask: vi.fn(),
  unmask: vi.fn(),
  suppress: vi.fn(async () => {}),
  restore: vi.fn(),
  setOutlinesVisible: vi.fn(),
  dispose: vi.fn(),
});

const setup = (options?: {
  maxAutoEntries?: number;
  maxDeferredCandidates?: number;
  onVisible?: (element: Element) => void;
  isActive?: () => boolean;
}) => {
  const mask = createFakeMask();
  let idCounter = 0;
  let currentTime = 1000;
  const observed = new Set<Element>();
  let capturedCallback:
    | ((entries: Array<{ target: Element; isIntersecting: boolean }>) => void)
    | undefined;
  let capturedOptions: { rootMargin?: string } | undefined;

  const createIntersectionObserver = (
    callback: (entries: Array<{ target: Element; isIntersecting: boolean }>) => void,
    observerOptions?: { rootMargin?: string },
  ): IntersectionObserverLike => {
    capturedCallback = callback;
    capturedOptions = observerOptions;
    return {
      observe: (target) => observed.add(target),
      unobserve: (target) => observed.delete(target),
      disconnect: () => observed.clear(),
    };
  };

  const registry: SmartBlurRedactionRegistry = createSmartBlurRedactionRegistry({
    mask,
    root: document,
    createId: () => `id-${++idCounter}`,
    createIntersectionObserver,
    now: () => currentTime,
    maxAutoEntries: options?.maxAutoEntries,
    maxDeferredCandidates: options?.maxDeferredCandidates,
    onVisible: options?.onVisible,
    isActive: options?.isActive,
  });

  const trigger = (target: Element, isIntersecting: boolean) => {
    capturedCallback?.([{ target, isIntersecting }]);
  };

  const advanceTime = (ms: number) => {
    currentTime += ms;
  };

  return { mask, registry, observed, trigger, advanceTime, getOptions: () => capturedOptions };
};

const makeElement = (id: string, offscreen = false): HTMLSpanElement => {
  const element = document.createElement("span");
  element.id = id;
  element.textContent = id;
  document.body.append(element);
  vi.spyOn(element, "getBoundingClientRect").mockReturnValue({
    x: 0,
    y: offscreen ? 5000 : 10,
    width: 100,
    height: 20,
    top: offscreen ? 5000 : 10,
    left: 0,
    right: 100,
    bottom: offscreen ? 5020 : 30,
    toJSON: () => ({}),
  } as DOMRect);
  return element;
};

describe("smart blur redaction registry", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
  });

  afterEach(() => {
    vi.restoreAllMocks();
    document.body.innerHTML = "";
  });

  test("registers, dedupes and merges multiple sources into one entry", () => {
    const { registry, mask } = setup();
    const element = makeElement("a");

    const first = registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
    const second = registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
    const third = registry.register(element, { kind: "auto", presetKey: "apiKeys" });

    expect(first?.id).toBe(second?.id);
    expect(third?.id).toBe(first?.id);
    expect([...(registry.getByElement(element)?.sources ?? [])].sort()).toEqual([
      "auto:apiKeys",
      "auto:emailAddresses",
    ]);
    expect(mask.mask).toHaveBeenCalledWith(element, first?.id);
  });

  test("creates the observer with the viewport root margin", () => {
    const { registry, getOptions } = setup();
    registry.register(makeElement("a"), { kind: "auto", presetKey: "emailAddresses" });
    expect(getOptions()?.rootMargin).toBe("150px 0px");
  });

  test("toggle dismisses the entry but keeps it, and toggling again remasks with the same id", () => {
    const { registry, mask } = setup();
    const element = makeElement("a");
    const entry = registry.register(element, { kind: "manual" }, { forceVisible: true });

    registry.toggle(element);

    expect(registry.getByElement(element)?.state).toBe("dismissed");
    expect(mask.unmask).toHaveBeenCalledWith(element);

    registry.toggle(element);

    expect(registry.getByElement(element)?.state).toBe("masked");
    expect(mask.mask).toHaveBeenCalledWith(element, entry?.id);
  });

  test("new sources appearing while dismissed stay dismissed", () => {
    const { registry, mask } = setup();
    const element = makeElement("a");
    registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
    registry.toggle(element);
    vi.clearAllMocks();

    registry.register(element, { kind: "auto", presetKey: "apiKeys" });

    expect(registry.getByElement(element)?.state).toBe("dismissed");
    expect([...(registry.getByElement(element)?.sources ?? [])]).toContain("auto:apiKeys");
    expect(mask.mask).not.toHaveBeenCalled();
  });

  test("removing a preset source drops the entry unless a manual source remains", () => {
    const { registry } = setup();
    const manual = makeElement("manual");
    const automatic = makeElement("auto");
    registry.register(manual, { kind: "manual" }, { forceVisible: true });
    registry.register(manual, { kind: "auto", presetKey: "emailAddresses" });
    registry.register(automatic, { kind: "auto", presetKey: "emailAddresses" });

    registry.removeAutoSourcesForPreset("emailAddresses");

    expect(registry.getByElement(manual)).not.toBeNull();
    expect([...(registry.getByElement(manual)?.sources ?? [])]).toEqual(["manual"]);
    expect(registry.getByElement(automatic)).toBeNull();
  });

  test("replaceAutoSources replaces automatic sources and drops empty non-dismissed entries", () => {
    const { registry } = setup();
    const element = makeElement("a");
    registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

    registry.replaceAutoSources(element, ["apiKeys"]);
    expect([...(registry.getByElement(element)?.sources ?? [])]).toEqual(["auto:apiKeys"]);

    registry.replaceAutoSources(element, []);
    expect(registry.getByElement(element)).toBeNull();
  });

  test("descendants resolve to an ancestor entry for toggle and dismissal checks", () => {
    const { registry } = setup();
    const parent = document.createElement("div");
    const child = document.createElement("span");
    parent.append(child);
    document.body.append(parent);
    vi.spyOn(parent, "getBoundingClientRect").mockReturnValue({
      x: 0,
      y: 0,
      width: 100,
      height: 20,
      top: 0,
      left: 0,
      right: 100,
      bottom: 20,
      toJSON: () => ({}),
    } as DOMRect);
    registry.register(parent, { kind: "manual" }, { forceVisible: true });

    registry.toggle(child);

    expect(registry.getByElement(parent)?.state).toBe("dismissed");
  });

  test("offscreen candidates stay pending until the observer reports them visible", () => {
    const { registry, mask, trigger } = setup();
    const element = makeElement("far", true);

    const result = registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

    expect(result).toBeNull();
    expect(registry.getByElement(element)).toBeNull();
    expect(mask.mask).not.toHaveBeenCalled();

    trigger(element, true);

    expect(registry.getByElement(element)).not.toBeNull();
    expect(mask.mask).toHaveBeenCalled();
  });

  test("evicts dismissed entries first, then least-recently-visible offscreen entries, never manual or visible", () => {
    const { registry, mask, trigger, advanceTime } = setup({ maxAutoEntries: 3 });
    const dismissed = makeElement("dismissed");
    const manual = makeElement("manual");
    const offscreen = makeElement("offscreen");
    const visible = makeElement("visible");

    registry.register(dismissed, { kind: "auto", presetKey: "emailAddresses" });
    registry.toggle(dismissed);
    registry.register(manual, { kind: "manual" }, { forceVisible: true });
    registry.register(offscreen, { kind: "auto", presetKey: "emailAddresses" });
    advanceTime(1000);
    trigger(offscreen, false);
    registry.register(visible, { kind: "auto", presetKey: "emailAddresses" });

    const added = makeElement("added");
    advanceTime(1000);
    registry.register(added, { kind: "auto", presetKey: "emailAddresses" });

    expect(registry.getByElement(dismissed)).toBeNull();
    expect(registry.getByElement(manual)).not.toBeNull();
    expect(mask.unmask).toHaveBeenCalledWith(dismissed);

    const added2 = makeElement("added2");
    registry.register(added2, { kind: "auto", presetKey: "emailAddresses" });

    expect(registry.getByElement(offscreen)).toBeNull();
    expect(registry.getByElement(visible)).not.toBeNull();
  });

  test("prunes disconnected entries and pending candidates", () => {
    const { registry, mask } = setup();
    const connected = makeElement("connected");
    const removed = makeElement("removed");
    registry.register(connected, { kind: "auto", presetKey: "emailAddresses" });
    registry.register(removed, { kind: "auto", presetKey: "emailAddresses" });
    removed.remove();

    registry.pruneDisconnected();

    expect(registry.getByElement(removed)).toBeNull();
    expect(registry.getByElement(connected)).not.toBeNull();
    expect(mask.unmask).toHaveBeenCalledWith(removed);
  });

  test("notifies onVisible when a masked entry re-enters, but not when it leaves or is dismissed", () => {
    const onVisible = vi.fn();
    const { registry, trigger } = setup({ onVisible });
    const element = makeElement("a");
    registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

    trigger(element, false);
    expect(onVisible).not.toHaveBeenCalled();

    trigger(element, true);
    expect(onVisible).toHaveBeenCalledWith(element);

    onVisible.mockClear();
    registry.toggle(element);
    trigger(element, true);
    expect(onVisible).not.toHaveBeenCalled();
  });

  test("clearPending drops a pending offscreen candidate so it does not register later", () => {
    const { registry, mask, trigger } = setup();
    const element = makeElement("far", true);
    registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

    registry.clearPending(element);
    trigger(element, true);

    expect(registry.getByElement(element)).toBeNull();
    expect(mask.mask).not.toHaveBeenCalled();
  });

  test("retries a deferred candidate after a preset removal frees capacity", () => {
    const { registry } = setup({ maxAutoEntries: 1 });
    const email = makeElement("email");
    const phone = makeElement("phone");
    registry.register(email, { kind: "auto", presetKey: "emailAddresses" });

    const deferredResult = registry.register(phone, { kind: "auto", presetKey: "phoneNumbers" });
    expect(deferredResult).toBeNull();

    registry.removeAutoSourcesForPreset("emailAddresses");

    expect(registry.getByElement(email)).toBeNull();
    expect([...(registry.getByElement(phone)?.sources ?? [])]).toEqual(["auto:phoneNumbers"]);
  });

  test("does not promote an offscreen deferred candidate when capacity frees", () => {
    const { registry, trigger } = setup({ maxAutoEntries: 1 });
    const filling = makeElement("filling");
    registry.register(filling, { kind: "auto", presetKey: "emailAddresses" });

    let top = 5000;
    const deferred = document.createElement("span");
    deferred.textContent = "deferred";
    document.body.append(deferred);
    vi.spyOn(deferred, "getBoundingClientRect").mockImplementation(
      () =>
        ({
          x: 0,
          y: top,
          width: 100,
          height: 20,
          top,
          left: 0,
          right: 100,
          bottom: top + 20,
          toJSON: () => ({}),
        }) as DOMRect,
    );
    registry.register(deferred, { kind: "auto", presetKey: "phoneNumbers" });

    registry.removeAutoSourcesForPreset("emailAddresses");
    expect(registry.getByElement(deferred)).toBeNull();

    top = 10;
    trigger(deferred, true);
    expect(registry.getByElement(deferred)).not.toBeNull();
  });

  test("dismissal survives eviction and toggle restores it as a manual entry", () => {
    const { registry } = setup({ maxAutoEntries: 1 });
    const dismissedElement = makeElement("dismissed");
    const other = makeElement("other");
    registry.register(dismissedElement, { kind: "auto", presetKey: "emailAddresses" });
    registry.toggle(dismissedElement);

    registry.register(other, { kind: "auto", presetKey: "emailAddresses" });
    expect(registry.getByElement(dismissedElement)).toBeNull();

    const reregistered = registry.register(dismissedElement, {
      kind: "auto",
      presetKey: "emailAddresses",
    });
    expect(reregistered).toBeNull();
    expect(registry.getByElement(dismissedElement)).toBeNull();

    registry.toggle(dismissedElement);
    expect([...(registry.getByElement(dismissedElement)?.sources ?? [])]).toEqual(["manual"]);
  });

  test("an ancestor mask subsumes existing descendant entries", () => {
    const { registry, mask } = setup();
    const parent = document.createElement("div");
    const child = document.createElement("span");
    parent.append(child);
    document.body.append(parent);
    vi.spyOn(child, "getBoundingClientRect").mockReturnValue({
      x: 0,
      y: 0,
      width: 10,
      height: 10,
      top: 0,
      left: 0,
      right: 10,
      bottom: 10,
      toJSON: () => ({}),
    } as DOMRect);

    registry.register(child, { kind: "auto", presetKey: "emailAddresses" });
    registry.register(parent, { kind: "manual" }, { forceVisible: true });

    expect(registry.getByElement(child)).toBeNull();
    expect(mask.unmask).toHaveBeenCalledWith(child);

    registry.toggle(parent);
    expect(registry.getByElement(parent)?.state).toBe("dismissed");
    expect(registry.getByElement(child)).toBeNull();
  });

  test("manual entries survive temporary detachment", () => {
    const { registry, mask } = setup();
    const element = makeElement("manual");
    registry.register(element, { kind: "manual" }, { forceVisible: true });

    element.remove();
    registry.pruneDisconnected();
    document.body.append(element);

    expect(registry.getByElement(element)).not.toBeNull();
    expect(mask.unmask).not.toHaveBeenCalledWith(element);
  });

  test("pending candidates are not applied while inactive", () => {
    let active = false;
    const { registry, trigger } = setup({ isActive: () => active });
    const element = makeElement("far", true);
    registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

    trigger(element, true);
    expect(registry.getByElement(element)).toBeNull();

    active = true;
    trigger(element, true);
    expect(registry.getByElement(element)).not.toBeNull();
  });

  test("dismissal tombstone survives temporary detachment", () => {
    const { registry } = setup();
    const element = makeElement("a");
    registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
    registry.toggle(element);

    element.remove();
    registry.pruneDisconnected();
    document.body.append(element);

    expect(registry.register(element, { kind: "auto", presetKey: "emailAddresses" })).toBeNull();
    expect(registry.getByElement(element)).toBeNull();
  });

  test("clear unobserves deferred-only targets", () => {
    const { registry, observed } = setup({ maxAutoEntries: 1 });
    const filling = makeElement("filling");
    const deferred = makeElement("deferred");
    registry.register(filling, { kind: "auto", presetKey: "emailAddresses" });
    registry.register(deferred, { kind: "auto", presetKey: "phoneNumbers" });
    expect(observed.has(deferred)).toBe(true);

    registry.clear();

    expect(observed.has(deferred)).toBe(false);
    expect(observed.has(filling)).toBe(false);
  });

  test("removing a deferred candidate's preset unobserves it but keeps entries observed", () => {
    const { registry, observed } = setup({ maxAutoEntries: 1 });
    const filling = makeElement("filling");
    const deferred = makeElement("deferred");
    registry.register(filling, { kind: "auto", presetKey: "emailAddresses" });
    registry.register(deferred, { kind: "auto", presetKey: "phoneNumbers" });

    registry.removeAutoSourcesForPreset("phoneNumbers");

    expect(observed.has(deferred)).toBe(false);
    expect(observed.has(filling)).toBe(true);
  });

  test("retry discards a disconnected deferred candidate and unobserves it", () => {
    const { registry, observed, trigger } = setup({ maxAutoEntries: 1 });
    const filling = makeElement("filling");
    const deferred = makeElement("deferred");
    registry.register(filling, { kind: "auto", presetKey: "emailAddresses" });
    registry.register(deferred, { kind: "auto", presetKey: "phoneNumbers" });

    deferred.remove();
    trigger(filling, true);

    expect(observed.has(deferred)).toBe(false);
    expect(registry.getByElement(deferred)).toBeNull();
  });

  test("clear unmasks everything and removes all entries and ids", () => {
    const { registry, mask } = setup();
    const element = makeElement("a");
    registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

    registry.clear();

    expect(registry.getByElement(element)).toBeNull();
    expect(mask.unmask).toHaveBeenCalledWith(element);
  });
});
