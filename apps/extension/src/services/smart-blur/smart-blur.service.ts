import type { SmartBlurSettings } from "@/models";
import { defaultSmartBlurSettings, isAutomaticSmartBlurActive } from "@/models";
import type { GetSettings, WatchSettings } from "@/services/settings/settings.service";

export type SmartBlurState = {
  getSnapshot: () => SmartBlurSettings;
  isActive: () => boolean;
  watch: (listener: (settings: SmartBlurSettings) => void) => () => void;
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
  const listeners = new Set<(settings: SmartBlurSettings) => void>();

  const notify = () => {
    for (const listener of listeners) {
      listener(snapshot);
    }
  };

  const unwatch = watchSettings((settings) => {
    if (isDisposed) {
      return;
    }
    hasObserved = true;
    snapshot = settings.smartBlur;
    notify();
  });

  void getSettings()
    .then((settings) => {
      if (!isDisposed && !hasObserved) {
        snapshot = settings.smartBlur;
        notify();
      }
    })
    .catch(() => {});

  return {
    getSnapshot: () => snapshot,
    isActive: () => isAutomaticSmartBlurActive(snapshot),
    watch: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    dispose: () => {
      isDisposed = true;
      listeners.clear();
      unwatch();
    },
  };
};
