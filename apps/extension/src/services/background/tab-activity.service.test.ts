import { beforeEach, describe, expect, test, vi } from "vitest";

import { getActiveTab, isTabActiveInWindow } from "./tab-activity.service";

const { browserMock } = vi.hoisted(() => ({
  browserMock: {
    tabs: {
      get: vi.fn(),
      query: vi.fn(),
    },
  },
}));

vi.mock("wxt/browser", () => ({ browser: browserMock }));

describe("tab activity", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe("getActiveTab", () => {
    test("returns the active tab in the last focused window", async () => {
      browserMock.tabs.query.mockResolvedValue([
        { id: 7, windowId: 1, title: "Angular", url: "https://angular.dev" },
      ]);

      await expect(getActiveTab()).resolves.toEqual({
        tabId: 7,
        windowId: 1,
        title: "Angular",
        url: "https://angular.dev",
      });
      expect(browserMock.tabs.query).toHaveBeenCalledWith({
        active: true,
        lastFocusedWindow: true,
      });
    });

    test("returns undefined when the active tab has no id or window", async () => {
      browserMock.tabs.query.mockResolvedValueOnce([{ windowId: 1 }]);
      await expect(getActiveTab()).resolves.toBeUndefined();

      browserMock.tabs.query.mockResolvedValueOnce([{ id: 7 }]);
      await expect(getActiveTab()).resolves.toBeUndefined();
    });

    test("returns undefined when the query fails", async () => {
      browserMock.tabs.query.mockRejectedValue(new Error("no window"));

      await expect(getActiveTab()).resolves.toBeUndefined();
    });
  });

  describe("isTabActiveInWindow", () => {
    test("uses the given window without reading the tab", async () => {
      browserMock.tabs.query.mockResolvedValue([{ id: 7 }]);

      await expect(isTabActiveInWindow(7, 2)).resolves.toBe(true);
      expect(browserMock.tabs.get).not.toHaveBeenCalled();
      expect(browserMock.tabs.query).toHaveBeenCalledWith({ active: true, windowId: 2 });
    });

    test("resolves the tab window when it is not given", async () => {
      browserMock.tabs.get.mockResolvedValue({ id: 7, windowId: 0 });
      browserMock.tabs.query.mockResolvedValue([]);

      await expect(isTabActiveInWindow(7)).resolves.toBe(false);
      expect(browserMock.tabs.get).toHaveBeenCalledWith(7);
      expect(browserMock.tabs.query).toHaveBeenCalledWith({ active: true, windowId: 0 });
    });

    test("returns false when the tab cannot be read", async () => {
      browserMock.tabs.get.mockRejectedValue(new Error("closed"));

      await expect(isTabActiveInWindow(7)).resolves.toBe(false);
    });
  });
});
