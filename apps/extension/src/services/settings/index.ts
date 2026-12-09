import { browser } from "wxt/browser";

import {
  getSettingsFactory,
  updateSettingsFactory,
  watchSettingsFactory,
} from "./settings.service";

export const getSettings = getSettingsFactory(browser.storage.local);
export const updateSettings = updateSettingsFactory(browser.storage.local, getSettings);
export const watchSettings = watchSettingsFactory(browser.storage.onChanged);

export type { GetSettings, UpdateSettings, WatchSettings } from "./settings.service";
