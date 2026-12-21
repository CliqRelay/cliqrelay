// @vitest-environment jsdom
import { beforeEach, describe, expect, test, vi } from "vitest";

const mocks = vi.hoisted(() => {
  const unwatchSettings = vi.fn();
  const watchSettings = vi.fn(() => unwatchSettings);
  const getSettings = vi.fn(async () => ({
    smartBlur: {
      enabled: false,
      presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
    },
  }));
  const recordingStatusStore = {
    get: vi.fn(async () => "idle" as const),
    set: vi.fn(async () => {}),
    watch: vi.fn(() => () => {}),
  };
  return { unwatchSettings, watchSettings, getSettings, recordingStatusStore };
});

vi.mock("wxt/browser", () => ({
  browser: {
    storage: {
      session: {
        get: vi.fn(async () => ({})),
        set: vi.fn(async () => {}),
      },
      onChanged: {
        addListener: vi.fn(),
        removeListener: vi.fn(),
      },
    },
  },
}));

vi.mock("@/services/settings", () => ({
  getSettings: mocks.getSettings,
  watchSettings: mocks.watchSettings,
}));

vi.mock("@/services/recording", () => ({
  recordingStatusStore: mocks.recordingStatusStore,
}));

import { createContentSmartBlurController } from "./index";

describe("content smart blur controller wrapper", () => {
  beforeEach(() => {
    mocks.unwatchSettings.mockClear();
    mocks.watchSettings.mockClear();
  });

  test("dispose also disposes the retained smart blur state, and is idempotent", () => {
    const controller = createContentSmartBlurController();

    controller.dispose();
    controller.dispose();

    expect(mocks.unwatchSettings).toHaveBeenCalledTimes(1);
  });
});
