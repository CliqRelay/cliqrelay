import { describe, expect, test, vi } from "vitest";

import { createSmartBlurPickModeStore } from "./smart-blur-pick-mode.service";
import type { StorageChangeListener } from "@/models";
import { STORAGE_KEY_SMART_BLUR_PICK_MODE } from "@/utils/constants";

const createOnChanged = () => {
  let listener: StorageChangeListener | undefined;
  return {
    addListener: vi.fn((next: StorageChangeListener) => {
      listener = next;
    }),
    removeListener: vi.fn(),
    emit: (changes: Record<string, { newValue?: unknown }>, area = "session") =>
      listener?.(changes, area),
  };
};

const createStorage = (items: Record<string, unknown> = {}) => ({
  get: vi.fn().mockResolvedValue(items),
  set: vi.fn().mockResolvedValue(undefined),
});

describe("smart blur pick mode store", () => {
  test("returns the stored armed value", async () => {
    const store = createSmartBlurPickModeStore(
      createStorage({ [STORAGE_KEY_SMART_BLUR_PICK_MODE]: true }),
      createOnChanged(),
    );

    await expect(store.get()).resolves.toBe(true);
  });

  test("defaults to false when the value is missing or invalid", async () => {
    const missing = createSmartBlurPickModeStore(createStorage(), createOnChanged());
    const invalid = createSmartBlurPickModeStore(
      createStorage({ [STORAGE_KEY_SMART_BLUR_PICK_MODE]: "yes" }),
      createOnChanged(),
    );

    await expect(missing.get()).resolves.toBe(false);
    await expect(invalid.get()).resolves.toBe(false);
  });

  test("defaults to false when storage fails", async () => {
    const storage = createStorage();
    storage.get.mockRejectedValue(new Error("unavailable"));

    const store = createSmartBlurPickModeStore(storage, createOnChanged());

    await expect(store.get()).resolves.toBe(false);
  });

  test("writes the armed value under its key", async () => {
    const storage = createStorage();

    await createSmartBlurPickModeStore(storage, createOnChanged()).set(true);

    expect(storage.set).toHaveBeenCalledWith({
      [STORAGE_KEY_SMART_BLUR_PICK_MODE]: true,
    });
  });

  test("notifies watchers of session changes to the pick mode key only", () => {
    const onChanged = createOnChanged();
    const listener = vi.fn();
    createSmartBlurPickModeStore(createStorage(), onChanged).watch(listener);

    onChanged.emit({ other: { newValue: true } });
    onChanged.emit({ [STORAGE_KEY_SMART_BLUR_PICK_MODE]: { newValue: true } }, "local");
    onChanged.emit({ [STORAGE_KEY_SMART_BLUR_PICK_MODE]: { newValue: true } });
    onChanged.emit({ [STORAGE_KEY_SMART_BLUR_PICK_MODE]: { newValue: undefined } });

    expect(listener).toHaveBeenCalledTimes(2);
    expect(listener).toHaveBeenNthCalledWith(1, true);
    expect(listener).toHaveBeenNthCalledWith(2, false);
  });

  test("unsubscribes the watcher", () => {
    const onChanged = createOnChanged();
    const unwatch = createSmartBlurPickModeStore(createStorage(), onChanged).watch(vi.fn());

    unwatch();

    expect(onChanged.removeListener).toHaveBeenCalledWith(onChanged.addListener.mock.calls[0]?.[0]);
  });
});
