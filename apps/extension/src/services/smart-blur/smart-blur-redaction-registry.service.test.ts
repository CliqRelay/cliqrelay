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

const createFakeIntersectionObserver = () => {
  const observed = new Set<Element>();
  let callback:
    | ((entries: Array<{ target: Element; isIntersecting: boolean }>) => void)
    | undefined;
  let options: { rootMargin?: string } | undefined;

  const createIntersectionObserver = (
    nextCallback: (entries: Array<{ target: Element; isIntersecting: boolean }>) => void,
    nextOptions?: { rootMargin?: string },
  ): IntersectionObserverLike => {
    callback = nextCallback;
    options = nextOptions;
    return {
      observe: (target) => observed.add(target),
      unobserve: (target) => observed.delete(target),
      disconnect: () => observed.clear(),
    };
  };

  const trigger = (target: Element, isIntersecting: boolean) => {
    callback?.([{ target, isIntersecting }]);
  };

  return { createIntersectionObserver, observed, trigger, getOptions: () => options };
};

const createRect = (overrides: Partial<DOMRect> = {}): DOMRect =>
  ({
    x: 0,
    y: 10,
    width: 100,
    height: 20,
    top: 10,
    left: 0,
    right: 100,
    bottom: 30,
    toJSON: () => ({}),
    ...overrides,
  }) as DOMRect;

const setup = (options?: {
  maxAutoEntries?: number;
  maxDeferredCandidates?: number;
  onVisible?: (element: Element) => void;
  isActive?: () => boolean;
}) => {
  const mask = createFakeMask();
  const fakeObserver = createFakeIntersectionObserver();
  let idCounter = 0;
  let currentTime = 1000;

  const registry: SmartBlurRedactionRegistry = createSmartBlurRedactionRegistry({
    mask,
    root: document,
    createId: () => `id-${++idCounter}`,
    createIntersectionObserver: fakeObserver.createIntersectionObserver,
    now: () => currentTime,
    maxAutoEntries: options?.maxAutoEntries,
    maxDeferredCandidates: options?.maxDeferredCandidates,
    onVisible: options?.onVisible,
    isActive: options?.isActive,
  });

  const advanceTime = (ms: number) => {
    currentTime += ms;
  };

  return { mask, registry, ...fakeObserver, advanceTime };
};

const makeElement = (id: string, offscreen = false): HTMLSpanElement => {
  const element = document.createElement("span");
  element.id = id;
  element.textContent = id;
  document.body.append(element);
  vi.spyOn(element, "getBoundingClientRect").mockReturnValue(
    offscreen ? createRect({ y: 5000, top: 5000, bottom: 5020 }) : createRect(),
  );
  return element;
};

const makeParentWithChild = () => {
  const parent = document.createElement("div");
  const child = document.createElement("span");
  parent.append(child);
  document.body.append(parent);
  vi.spyOn(parent, "getBoundingClientRect").mockReturnValue(createRect({ top: 0, bottom: 20 }));
  vi.spyOn(child, "getBoundingClientRect").mockReturnValue(
    createRect({ width: 10, height: 10, top: 0, right: 10, bottom: 10 }),
  );
  return { parent, child };
};

describe("smart blur redaction registry", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
  });

  afterEach(() => {
    vi.restoreAllMocks();
    document.body.innerHTML = "";
  });

  describe("registration and sources", () => {
    test("deduplicates repeated registration of the same source", () => {
      const { registry, mask } = setup();
      const element = makeElement("a");

      const first = registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
      const second = registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

      expect(second?.id, "re-registering the same source keeps the same entry").toBe(first?.id);
      expect([...(registry.getByElement(element)?.sources ?? [])]).toEqual(["auto:emailAddresses"]);
      expect(mask.mask).toHaveBeenCalledTimes(2);
    });

    test("merges different sources into one entry", () => {
      const { registry, mask } = setup();
      const element = makeElement("a");

      const first = registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
      const third = registry.register(element, { kind: "auto", presetKey: "apiKeys" });

      expect(third?.id, "a second preset joins the existing entry").toBe(first?.id);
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

    test("replaceAutoSources replaces the automatic sources of an entry", () => {
      const { registry } = setup();
      const element = makeElement("a");
      registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

      registry.replaceAutoSources(element, ["apiKeys"]);

      expect([...(registry.getByElement(element)?.sources ?? [])]).toEqual(["auto:apiKeys"]);
    });

    test("replaceAutoSources drops an entry left with no sources", () => {
      const { registry } = setup();
      const element = makeElement("a");
      registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

      registry.replaceAutoSources(element, []);

      expect(registry.getByElement(element)).toBeNull();
    });
  });

  describe("dismissal and toggle", () => {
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
      vi.mocked(mask.mask).mockClear();

      registry.register(element, { kind: "auto", presetKey: "apiKeys" });

      expect(registry.getByElement(element)?.state).toBe("dismissed");
      expect([...(registry.getByElement(element)?.sources ?? [])]).toContain("auto:apiKeys");
      expect(mask.mask).not.toHaveBeenCalled();
    });

    test("dismissal survives eviction and toggle restores it as a manual entry", () => {
      const { registry } = setup({ maxAutoEntries: 1 });
      const dismissedElement = makeElement("dismissed");
      const other = makeElement("other");
      registry.register(dismissedElement, { kind: "auto", presetKey: "emailAddresses" });
      registry.toggle(dismissedElement);

      registry.register(other, { kind: "auto", presetKey: "emailAddresses" });
      expect(
        registry.getByElement(dismissedElement),
        "the dismissed entry is evicted under capacity pressure",
      ).toBeNull();

      const reregistered = registry.register(dismissedElement, {
        kind: "auto",
        presetKey: "emailAddresses",
      });
      expect(reregistered, "the tombstone suppresses re-registration").toBeNull();
      expect(registry.getByElement(dismissedElement)).toBeNull();

      registry.toggle(dismissedElement);
      expect([...(registry.getByElement(dismissedElement)?.sources ?? [])]).toEqual(["manual"]);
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
  });

  describe("visibility and pending candidates", () => {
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

    test("notifies onVisible when a masked entry re-enters the viewport", () => {
      const onVisible = vi.fn();
      const { registry, trigger } = setup({ onVisible });
      const element = makeElement("a");
      registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

      trigger(element, false);
      expect(onVisible, "leaving the viewport does not notify").not.toHaveBeenCalled();

      trigger(element, true);
      expect(onVisible).toHaveBeenCalledWith(element);
    });

    test("does not notify onVisible for a dismissed entry re-entering", () => {
      const onVisible = vi.fn();
      const { registry, trigger } = setup({ onVisible });
      const element = makeElement("a");
      registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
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

    test("pending candidates are not applied while inactive", () => {
      let active = false;
      const { registry, trigger } = setup({ isActive: () => active });
      const element = makeElement("far", true);
      registry.register(element, { kind: "auto", presetKey: "emailAddresses" });

      trigger(element, true);
      expect(
        registry.getByElement(element),
        "inactive registry keeps the candidate pending",
      ).toBeNull();

      active = true;
      trigger(element, true);
      expect(registry.getByElement(element)).not.toBeNull();
    });
  });

  describe("eviction and capacity", () => {
    test("evicts dismissed entries before other automatic entries", () => {
      const { registry, mask } = setup({ maxAutoEntries: 1 });
      const dismissed = makeElement("dismissed");
      const added = makeElement("added");
      registry.register(dismissed, { kind: "auto", presetKey: "emailAddresses" });
      registry.toggle(dismissed);

      registry.register(added, { kind: "auto", presetKey: "emailAddresses" });

      expect(registry.getByElement(dismissed), "dismissed entry evicted first").toBeNull();
      expect(registry.getByElement(added)).not.toBeNull();
      expect(mask.unmask).toHaveBeenCalledWith(dismissed);
    });

    test("evicts the least-recently-visible offscreen entry, never manual or visible entries", () => {
      const { registry, trigger, advanceTime } = setup({ maxAutoEntries: 2 });
      const manual = makeElement("manual");
      const offscreen = makeElement("offscreen");
      const visible = makeElement("visible");

      registry.register(manual, { kind: "manual" }, { forceVisible: true });
      registry.register(offscreen, { kind: "auto", presetKey: "emailAddresses" });
      advanceTime(1000);
      trigger(offscreen, false);
      registry.register(visible, { kind: "auto", presetKey: "emailAddresses" });
      const added = makeElement("added");
      advanceTime(1000);
      registry.register(added, { kind: "auto", presetKey: "emailAddresses" });

      expect(
        registry.getByElement(offscreen),
        "least-recently-visible offscreen entry evicted",
      ).toBeNull();
      expect(registry.getByElement(manual), "manual entry is never evicted").not.toBeNull();
      expect(registry.getByElement(visible), "visible entry is never evicted").not.toBeNull();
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
      vi.spyOn(deferred, "getBoundingClientRect").mockImplementation(() =>
        createRect({ y: top, top, bottom: top + 20 }),
      );
      registry.register(deferred, { kind: "auto", presetKey: "phoneNumbers" });

      registry.removeAutoSourcesForPreset("emailAddresses");
      expect(
        registry.getByElement(deferred),
        "offscreen candidate stays deferred after capacity frees",
      ).toBeNull();

      top = 10;
      trigger(deferred, true);
      expect(registry.getByElement(deferred)).not.toBeNull();
    });
  });

  describe("ancestor and descendant coverage", () => {
    test("descendants resolve to an ancestor entry when toggled", () => {
      const { registry } = setup();
      const { parent, child } = makeParentWithChild();
      registry.register(parent, { kind: "manual" }, { forceVisible: true });

      registry.toggle(child);

      expect(registry.getByElement(parent)?.state).toBe("dismissed");
    });

    test("a manual descendant stays covered by an automatic ancestor and is restored when it is removed", () => {
      const { registry, mask } = setup();
      const { parent, child } = makeParentWithChild();
      const childEntry = registry.register(child, { kind: "manual" }, { forceVisible: true });

      registry.register(
        parent,
        { kind: "auto", presetKey: "emailAddresses" },
        { forceVisible: true },
      );

      expect(
        [...(registry.getByElement(child)?.sources ?? [])],
        "manual intent is retained while covered",
      ).toEqual(["manual"]);
      expect(mask.unmask).toHaveBeenCalledWith(child);

      vi.mocked(mask.mask).mockClear();
      registry.replaceAutoSources(parent, []);

      expect(registry.getByElement(parent)).toBeNull();
      expect(mask.mask).toHaveBeenCalledWith(child, childEntry?.id);
    });

    test("dismissing an ancestor reveals a covered manual descendant without remasking it", () => {
      const { registry, mask } = setup();
      const { parent, child } = makeParentWithChild();
      const childEntry = registry.register(child, { kind: "manual" }, { forceVisible: true });
      const parentEntry = registry.register(
        parent,
        { kind: "auto", presetKey: "emailAddresses" },
        { forceVisible: true },
      );

      vi.mocked(mask.mask).mockClear();
      registry.toggle(parent);

      expect(registry.getByElement(parent)?.state).toBe("dismissed");
      expect(mask.mask).not.toHaveBeenCalledWith(child, childEntry?.id);

      registry.toggle(parent);
      expect(mask.mask).toHaveBeenCalledWith(parent, parentEntry?.id);
      expect(mask.mask).not.toHaveBeenCalledWith(child, childEntry?.id);
    });

    test("a dismissed descendant stays dismissed when an ancestor mask is removed", () => {
      const { registry, mask } = setup();
      const { parent, child } = makeParentWithChild();
      registry.register(child, { kind: "auto", presetKey: "emailAddresses" });
      registry.toggle(child);
      registry.register(
        parent,
        { kind: "auto", presetKey: "emailAddresses" },
        { forceVisible: true },
      );

      expect(registry.getByElement(child)?.state).toBe("dismissed");

      vi.mocked(mask.mask).mockClear();
      registry.replaceAutoSources(parent, []);

      expect(registry.getByElement(child)?.state).toBe("dismissed");
      expect(mask.mask).not.toHaveBeenCalledWith(child, expect.anything());
    });

    test("dismissing an ancestor covers a child moved under it after registration", () => {
      const { registry, mask } = setup();
      const parent = document.createElement("div");
      const child = document.createElement("span");
      document.body.append(parent, child);
      vi.spyOn(parent, "getBoundingClientRect").mockReturnValue(createRect({ top: 0, bottom: 20 }));
      vi.spyOn(child, "getBoundingClientRect").mockReturnValue(
        createRect({ width: 10, height: 10, top: 0, right: 10, bottom: 10 }),
      );
      const parentEntry = registry.register(
        parent,
        { kind: "auto", presetKey: "emailAddresses" },
        { forceVisible: true },
      );
      const childEntry = registry.register(child, { kind: "auto", presetKey: "emailAddresses" });
      parent.append(child);

      vi.mocked(mask.mask).mockClear();
      vi.mocked(mask.unmask).mockClear();
      registry.toggle(parent);

      expect(registry.getByElement(parent)?.state).toBe("dismissed");
      expect(mask.unmask).toHaveBeenCalledWith(child);

      registry.toggle(parent);
      expect(mask.mask).toHaveBeenCalledWith(parent, parentEntry?.id);
      expect(mask.mask).not.toHaveBeenCalledWith(child, childEntry?.id);

      vi.mocked(mask.mask).mockClear();
      registry.replaceAutoSources(parent, []);
      expect(mask.mask).toHaveBeenCalledWith(child, childEntry?.id);
    });

    test("restoring an entry with no remaining sources gives it a manual source", () => {
      const { registry } = setup();
      const element = makeElement("a");
      registry.register(element, { kind: "auto", presetKey: "emailAddresses" });
      registry.toggle(element);
      registry.replaceAutoSources(element, []);
      expect(registry.getByElement(element)?.state).toBe("dismissed");

      registry.toggle(element);

      expect([...(registry.getByElement(element)?.sources ?? [])]).toEqual(["manual"]);

      registry.replaceAutoSources(element, []);
      expect(registry.getByElement(element)).not.toBeNull();
    });

    test("pending promotion merged into a dismissed ancestor unobserves the descendant", () => {
      const { registry, observed, trigger } = setup();
      const { parent, child } = makeParentWithChild();
      vi.spyOn(child, "getBoundingClientRect").mockReturnValue(
        createRect({ y: 5000, top: 5000, bottom: 5020 }),
      );
      registry.register(child, { kind: "auto", presetKey: "emailAddresses" });
      expect(observed.has(child), "pending candidate is observed").toBe(true);

      registry.register(parent, { kind: "manual" }, { forceVisible: true });
      registry.toggle(parent);
      trigger(child, true);

      expect(observed.has(child), "merged pending candidate is unobserved").toBe(false);
      expect(registry.getByElement(child)).toBeNull();
      expect([...(registry.getByElement(parent)?.sources ?? [])]).toContain("auto:emailAddresses");
    });

    test("an ancestor mask subsumes existing descendant entries", () => {
      const { registry, mask } = setup();
      const { parent, child } = makeParentWithChild();

      registry.register(child, { kind: "auto", presetKey: "emailAddresses" });
      registry.register(parent, { kind: "manual" }, { forceVisible: true });

      expect(registry.getByElement(child), "descendant entry subsumed by the ancestor").toBeNull();
      expect(mask.unmask).toHaveBeenCalledWith(child);

      registry.toggle(parent);
      expect(registry.getByElement(parent)?.state).toBe("dismissed");
      expect(registry.getByElement(child)).toBeNull();
    });
  });

  describe("cleanup and detachment", () => {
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

    test("clear unobserves deferred-only targets", () => {
      const { registry, observed } = setup({ maxAutoEntries: 1 });
      const filling = makeElement("filling");
      const deferred = makeElement("deferred");
      registry.register(filling, { kind: "auto", presetKey: "emailAddresses" });
      registry.register(deferred, { kind: "auto", presetKey: "phoneNumbers" });
      expect(observed.has(deferred)).toBe(true);

      registry.clear();

      expect(observed.has(deferred), "deferred-only target unobserved on clear").toBe(false);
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
      expect(observed.has(filling), "live entry stays observed").toBe(true);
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
});
