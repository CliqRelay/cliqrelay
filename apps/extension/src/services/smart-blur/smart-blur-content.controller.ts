import { createSmartBlurMask } from "./smart-blur-mask.service";
import { createSmartBlurPicker } from "./smart-blur-picker.service";
import { createSmartBlurRedactionRegistry } from "./smart-blur-redaction-registry.service";
import { createSmartBlurScanner } from "./smart-blur-scanner.service";
import type { SmartBlurState } from "./smart-blur.service";
import type {
  RecordingStatus,
  RecordingStatusStore,
  SmartBlurContentController,
  SmartBlurSettings,
} from "@/models";
import {
  enabledSmartBlurPresetKeys,
  isAutomaticSmartBlurActive,
  smartBlurPresetKeys,
} from "@/models";

export type SmartBlurContentControllerDependencies = {
  smartBlurState: SmartBlurState;
  recordingStatusStore: RecordingStatusStore;
  root?: Document;
};

export const createSmartBlurContentController = (
  dependencies: SmartBlurContentControllerDependencies,
): SmartBlurContentController => {
  const root = dependencies.root ?? document;
  const smartBlurState = dependencies.smartBlurState;
  const recordingStatusStore = dependencies.recordingStatusStore;

  const mask = createSmartBlurMask(root);
  let scanningActive = false;
  const reentryHandler: { current?: (element: Element) => void } = {};
  const registry = createSmartBlurRedactionRegistry({
    mask,
    root,
    onVisible: (element) => reentryHandler.current?.(element),
    isActive: () => scanningActive,
  });
  const scanner = createSmartBlurScanner({
    registry,
    root,
    getEnabledPresets: () => enabledSmartBlurPresetKeys(smartBlurState.getSnapshot()),
  });
  reentryHandler.current = (element) => scanner.enqueueReentry(element);
  const picker = createSmartBlurPicker(root, { mask, registry });

  let recordingStatus: RecordingStatus = "idle";
  let pickModeEnabled = false;
  let isDocumentVisible = root.visibilityState === "visible";
  let disposed = false;
  let previousSettings: SmartBlurSettings = smartBlurState.getSnapshot();

  const isScanningActive = (): boolean =>
    !disposed &&
    recordingStatus === "recording" &&
    isDocumentVisible &&
    isAutomaticSmartBlurActive(smartBlurState.getSnapshot());

  const syncPicker = () => {
    if (pickModeEnabled && recordingStatus === "recording" && isDocumentVisible && !disposed) {
      picker.enable();
    } else {
      picker.disable();
    }
  };

  const syncScanner = () => {
    scanningActive = isScanningActive();
    if (scanningActive) {
      scanner.start();
    } else {
      scanner.stop();
    }
  };

  const sync = () => {
    syncScanner();
    syncPicker();
  };

  const handleSettingsChange = (settings: SmartBlurSettings) => {
    if (disposed) {
      return;
    }
    const previous = previousSettings;
    previousSettings = settings;

    if (!settings.enabled) {
      registry.removeAllAutoSources();
    } else {
      for (const presetKey of smartBlurPresetKeys) {
        if (previous.presets[presetKey] && !settings.presets[presetKey]) {
          registry.removeAutoSourcesForPreset(presetKey);
        }
      }
    }

    const becameActive =
      isAutomaticSmartBlurActive(settings) &&
      (!isAutomaticSmartBlurActive(previous) ||
        smartBlurPresetKeys.some((key) => !previous.presets[key] && settings.presets[key]));
    const presetTurnedOff = smartBlurPresetKeys.some(
      (key) => previous.presets[key] && !settings.presets[key],
    );

    syncScanner();
    if (presetTurnedOff && isScanningActive()) {
      scanner.scanViewportSync();
    }
    if ((becameActive || presetTurnedOff) && isScanningActive()) {
      scanner.scanDocument();
    }
    syncPicker();
  };

  const unwatchSettings = smartBlurState.watch(handleSettingsChange);

  let hasObservedStatus = false;

  const applyRecordingStatus = (status: RecordingStatus) => {
    if (disposed) {
      return;
    }
    hasObservedStatus = true;
    const previousStatus = recordingStatus;
    recordingStatus = status;

    if ((status === "stopped" || status === "idle") && previousStatus !== status) {
      scanner.stop();
      picker.disable();
      registry.clear();
      return;
    }
    sync();
  };

  const unwatchRecordingStatus = recordingStatusStore.watch(applyRecordingStatus);

  const handleVisibilityChange = () => {
    isDocumentVisible = root.visibilityState === "visible";
    sync();
  };
  root.addEventListener("visibilitychange", handleVisibilityChange);

  void recordingStatusStore
    .get()
    .then((status) => {
      if (!disposed && !hasObservedStatus) {
        applyRecordingStatus(status);
      }
    })
    .catch(() => {});

  sync();

  return {
    setPickModeEnabled: (enabled) => {
      pickModeEnabled = enabled;
      syncPicker();
    },
    suppressOutlines: async () => {
      if (disposed) {
        return;
      }
      scanner.flushMutations();
      scanner.flushReentry();
      if (recordingStatus === "recording" && isDocumentVisible) {
        scanner.scanViewportSync();
      }
      await mask.suppress();
    },
    restoreOutlines: () => {
      mask.restore();
    },
    dispose: () => {
      if (disposed) {
        return;
      }
      disposed = true;
      unwatchSettings();
      unwatchRecordingStatus();
      root.removeEventListener("visibilitychange", handleVisibilityChange);
      scanner.dispose();
      picker.dispose();
      registry.dispose();
      mask.dispose();
    },
  };
};
