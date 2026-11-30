import { browser } from "wxt/browser";

import type { PinnedTab } from "@/models";

export type ActiveTab = Pick<PinnedTab, "tabId" | "title" | "url" | "windowId">;

export const getActiveTab = async (): Promise<ActiveTab | undefined> => {
  try {
    const [tab] = await browser.tabs.query({ active: true, lastFocusedWindow: true });
    if (tab?.id == null || tab.windowId == null) {
      return undefined;
    }

    return {
      tabId: tab.id,
      title: tab.title ?? "",
      url: tab.url ?? "",
      windowId: tab.windowId,
    };
  } catch {
    return undefined;
  }
};

export const isTabActiveInWindow = async (tabId: number, windowId?: number): Promise<boolean> => {
  try {
    let targetWindowId = windowId;

    if (targetWindowId == null) {
      const tab = await browser.tabs.get(tabId);
      targetWindowId = tab.windowId;
    }

    if (targetWindowId == null) {
      return false;
    }

    const tabs = await browser.tabs.query({ active: true, windowId: targetWindowId });
    return tabs.some((tab) => tab.id === tabId);
  } catch {
    return false;
  }
};
