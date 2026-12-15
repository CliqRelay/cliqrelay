import type { SmartBlurSettings } from "@/models";
import { defaultSmartBlurSettings, isSmartBlurActive } from "@/models";
import type { GetSettings, WatchSettings } from "@/services/settings/settings.service";

export type SmartBlurState = {
  getSnapshot: () => SmartBlurSettings;
  isActive: () => boolean;
  dispose: () => void;
};

type SmartBlurStateDependencies = {
  getSettings: GetSettings;
  watchSettings: WatchSettings;
};

export const createSmartBlurState = ({
  getSettings,
  watchSettings,
}: SmartBlurStateDependencies): SmartBlurState => {
  let snapshot: SmartBlurSettings = {
    enabled: defaultSmartBlurSettings.enabled,
    presets: { ...defaultSmartBlurSettings.presets },
  };
  let hasObserved = false;
  let isDisposed = false;

  const unwatch = watchSettings((settings) => {
    if (isDisposed) {
      return;
    }
    hasObserved = true;
    snapshot = settings.smartBlur;
  });

  void getSettings()
    .then((settings) => {
      if (!isDisposed && !hasObserved) {
        snapshot = settings.smartBlur;
      }
    })
    .catch(() => {});

  return {
    getSnapshot: () => snapshot,
    isActive: () => isSmartBlurActive(snapshot),
    dispose: () => {
      isDisposed = true;
      unwatch();
    },
  };
};
