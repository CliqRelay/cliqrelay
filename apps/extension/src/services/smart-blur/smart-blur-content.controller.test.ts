// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createSmartBlurContentController } from "./smart-blur-content.controller";
import type { SmartBlurState } from "./smart-blur.service";
import type {
  RecordingStatus,
  RecordingStatusStore,
  SmartBlurContentController,
  SmartBlurSettings,
} from "@/models";
import { SMART_BLUR_ID_ATTRIBUTE } from "@/models";

const settingsWith = (
  overrides: { enabled?: boolean; presets?: Partial<SmartBlurSettings["presets"]> } = {},
): SmartBlurSettings => ({
  enabled: overrides.enabled ?? true,
  presets: {
    emailAddresses: true,
    phoneNumbers: true,
    apiKeys: true,
    ...overrides.presets,
  },
});

const createFakeState = (initial: SmartBlurSettings) => {
  let snapshot = initial;
  const listeners = new Set<(settings: SmartBlurSettings) => void>();
  const state: SmartBlurState = {
    getSnapshot: () => snapshot,
    isActive: () => snapshot.enabled && Object.values(snapshot.presets).some(Boolean),
    watch: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    dispose: vi.fn(),
  };
  const setSettings = (next: SmartBlurSettings) => {
    snapshot = next;
    for (const listener of listeners) {
      listener(next);
    }
  };
  return { state, setSettings };
};

const createFakeRecordingStore = (initial: RecordingStatus) => {
  let status = initial;
  const listeners = new Set<(status: RecordingStatus) => void>();
  const store: RecordingStatusStore = {
    get: async () => status,
    set: async (next) => {
      status = next;
    },
    watch: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
  const setStatus = (next: RecordingStatus) => {
    status = next;
    for (const listener of listeners) {
      listener(next);
    }
  };
  return { store, setStatus };
};

const flush = async () => {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await new Promise((resolve) => setTimeout(resolve, 0));
};

describe("smart blur content controller", () => {
  let attachShadowSpy: ReturnType<typeof vi.spyOn>;
  let controller: SmartBlurContentController | undefined;

  const setup = (initialStatus: RecordingStatus = "recording") => {
    document.body.innerHTML = `<span id="contact">john.doe@example.com</span>`;
    const fakeState = createFakeState(settingsWith());
    const fakeRecording = createFakeRecordingStore(initialStatus);
    controller = createSmartBlurContentController({
      smartBlurState: fakeState.state,
      recordingStatusStore: fakeRecording.store,
      root: document,
    });
    return { fakeState, fakeRecording };
  };

  beforeEach(() => {
    attachShadowSpy = vi.spyOn(HTMLElement.prototype, "attachShadow");
    document.body.innerHTML = "";
  });

  afterEach(() => {
    controller?.dispose();
    controller = undefined;
    attachShadowSpy.mockRestore();
    vi.restoreAllMocks();
    document.body.innerHTML = "";
  });

  test("scans and masks visible PII only while recording", async () => {
    setup("idle");
    await flush();
    const contact = document.getElementById("contact") as Element;
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("starts scanning when recording begins and stops when it stops", async () => {
    const { fakeRecording } = setup("idle");
    await flush();
    const contact = document.getElementById("contact") as Element;

    fakeRecording.setStatus("recording");
    await flush();
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    fakeRecording.setStatus("stopped");
    await flush();
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("pausing keeps masks but stops scanning new content", async () => {
    const { fakeRecording } = setup("recording");
    await flush();
    const contact = document.getElementById("contact") as Element;
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    fakeRecording.setStatus("paused");
    await flush();
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    document.body.insertAdjacentHTML("beforeend", `<span id="late">john.doe@example.com</span>`);
    await new Promise((resolve) => setTimeout(resolve, 250));
    expect(document.getElementById("late")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("turning a preset off unblurs its automatic entries", async () => {
    const { fakeState } = setup("recording");
    await flush();
    const contact = document.getElementById("contact") as Element;
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    fakeState.setSettings(settingsWith({ presets: { emailAddresses: false } }));
    await flush();

    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("disabling Smart Blur removes automatic sources and stops scanning", async () => {
    const { fakeState } = setup("recording");
    await flush();
    const contact = document.getElementById("contact") as Element;
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    fakeState.setSettings(settingsWith({ enabled: false }));
    await flush();

    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("becoming hidden stops scanning while keeping masks, becoming visible resumes", async () => {
    setup("recording");
    await flush();
    const contact = document.getElementById("contact") as Element;
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    Object.defineProperty(document, "visibilityState", {
      value: "hidden",
      configurable: true,
    });
    document.dispatchEvent(new Event("visibilitychange"));
    await flush();
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    document.body.insertAdjacentHTML(
      "beforeend",
      `<span id="hidden-late">john.doe@example.com</span>`,
    );
    await new Promise((resolve) => setTimeout(resolve, 250));
    expect(
      document.getElementById("hidden-late")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE),
    ).toBeNull();

    Object.defineProperty(document, "visibilityState", {
      value: "visible",
      configurable: true,
    });
    document.dispatchEvent(new Event("visibilitychange"));
    await flush();
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(
      document.getElementById("hidden-late")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE),
    ).toBeTruthy();
  });

  test("exiting a typed field blurs it while recording, but not while paused", async () => {
    const { fakeRecording } = setup("recording");
    await flush();
    document.body.insertAdjacentHTML("beforeend", `<input id="email" type="text" value="" />`);
    await flush();

    const input = document.getElementById("email") as HTMLInputElement;
    input.value = "john.doe@example.com";
    input.dispatchEvent(new FocusEvent("focusout", { bubbles: true }));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    input.value = "";
    input.dispatchEvent(new FocusEvent("focusout", { bubbles: true }));
    await new Promise((resolve) => setTimeout(resolve, 20));

    fakeRecording.setStatus("paused");
    input.value = "jane.doe@example.com";
    input.dispatchEvent(new FocusEvent("focusout", { bubbles: true }));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(input.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });

  test("a stale initial status read does not override a newer watcher notification", async () => {
    document.body.innerHTML = `<span id="contact">john.doe@example.com</span>`;
    const fakeState = createFakeState(settingsWith());
    let resolveGet: ((status: RecordingStatus) => void) | undefined;
    const listeners = new Set<(status: RecordingStatus) => void>();
    const store: RecordingStatusStore = {
      get: () =>
        new Promise<RecordingStatus>((resolve) => {
          resolveGet = resolve;
        }),
      set: vi.fn(async () => {}),
      watch: (listener) => {
        listeners.add(listener);
        return () => listeners.delete(listener);
      },
    };
    controller = createSmartBlurContentController({
      smartBlurState: fakeState.state,
      recordingStatusStore: store,
      root: document,
    });

    for (const listener of listeners) {
      listener("recording");
    }
    await flush();
    const contact = document.getElementById("contact") as Element;
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    resolveGet?.("idle");
    await flush();

    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("turning off the ancestor preset rescans descendants for remaining presets", async () => {
    document.body.innerHTML = `<div id="parent">john.doe@example.com<span id="child">+1 415 555 0132</span></div>`;
    const fakeState = createFakeState(settingsWith());
    const fakeRecording = createFakeRecordingStore("recording");
    controller = createSmartBlurContentController({
      smartBlurState: fakeState.state,
      recordingStatusStore: fakeRecording.store,
      root: document,
    });
    await flush();

    const parent = document.getElementById("parent") as Element;
    const child = document.getElementById("child") as Element;
    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(child.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    fakeState.setSettings(settingsWith({ presets: { emailAddresses: false } }));
    expect(
      child.getAttribute(SMART_BLUR_ID_ATTRIBUTE),
      "descendant is re-masked synchronously by the preset-off viewport scan",
    ).toBeTruthy();
    await flush();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(parent.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(child.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("suppressOutlines flushes a bounded viewport scan before hiding outlines", async () => {
    setup("recording");
    await flush();
    document.body.insertAdjacentHTML("beforeend", `<span id="late">john.doe@example.com</span>`);

    await controller?.suppressOutlines();

    expect(document.getElementById("late")?.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("dispose clears masks and ignores later status changes", async () => {
    const { fakeRecording } = setup("recording");
    await flush();
    const contact = document.getElementById("contact") as Element;
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();

    controller?.dispose();
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    fakeRecording.setStatus("stopped");
    fakeRecording.setStatus("recording");
    await flush();
    expect(contact.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
  });
});
