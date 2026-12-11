import { browser } from "wxt/browser";

import { BridgeMessageTypes, bridgeRequestSchema } from "@repo/data-commons";

import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import {
  defaultMaskCategories,
  type ExtensionSettings,
  type MaskCategories,
  type MaskMode,
  type RecordingStatus,
} from "@/models";
import { createCaptureService } from "@/services/capture";
import { createHighlightOverlay } from "@/services/highlight";
import { collectMaskConfig } from "@/services/masking";
import { recordingStatusStore } from "@/services/recording";
import { getSettings, watchSettings } from "@/services/settings";
import { isAllowedOrigin } from "@/utils/http";
import { isMessageOfType } from "@/utils/message";

export default defineContentScript({
  matches: ["<all_urls>"],
  main: (ctx) => {
    document.documentElement.dataset.cliqrelayExtension = "true";

    let isRecording = false;
    let maskingEnabled = false;
    let maskMode: MaskMode = "blur";
    let maskCategories: MaskCategories = defaultMaskCategories;
    let capturePreferences = { captureClicks: true, captureInput: true };

    const captureService = createCaptureService({
      sink: browser.runtime.sendMessage,
      primeScreenshot: (captureId, url) =>
        browser.runtime.sendMessage({
          type: RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT,
          captureId,
          url,
        }),
      shouldPrime: () => isRecording,
      capturePreferences: () => capturePreferences,
      collectMasks: () =>
        maskingEnabled
          ? collectMaskConfig(
              document,
              { width: window.innerWidth, height: window.innerHeight },
              maskMode,
              maskCategories,
            )
          : undefined,
    });
    const stopCapture = captureService.start();

    const highlightOverlay = createHighlightOverlay();
    let hasObservedStatus = false;
    const applyRecordingStatus = (status: RecordingStatus) => {
      hasObservedStatus = true;
      isRecording = status === "recording";
      if (isRecording) {
        highlightOverlay.enable();
      } else {
        highlightOverlay.disable();
      }
    };
    const unwatchRecordingStatus = recordingStatusStore.watch(applyRecordingStatus);
    void recordingStatusStore.get().then((status) => {
      if (!hasObservedStatus) {
        applyRecordingStatus(status);
      }
    });

    let hasObservedSettings = false;
    const applySettings = (settings: ExtensionSettings) => {
      hasObservedSettings = true;
      maskingEnabled = settings.masking.enabled;
      maskMode = settings.masking.mode;
      maskCategories = settings.masking.categories;
      capturePreferences = settings.capturePreferences;
    };
    const unwatchSettings = watchSettings(applySettings);
    void getSettings().then((settings) => {
      if (!hasObservedSettings) {
        applySettings(settings);
      }
    });

    ctx.onInvalidated(() => {
      unwatchRecordingStatus();
      unwatchSettings();
      highlightOverlay.disable();
      stopCapture();
    });

    browser.runtime.onMessage.addListener((message) => {
      if (isMessageOfType(message, "get_viewport")) {
        return Promise.resolve({
          viewportWidth: window.innerWidth,
          viewportHeight: window.innerHeight,
        });
      }

      if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.HIGHLIGHT_SUPPRESS)) {
        return highlightOverlay.suppress();
      }

      if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.HIGHLIGHT_RESTORE)) {
        highlightOverlay.restore();
        return Promise.resolve();
      }
    });

    window.addEventListener("message", async (event) => {
      const result = bridgeRequestSchema.safeParse(event.data);
      if (!result.success) {
        return;
      }

      if (!isAllowedOrigin(event.origin)) {
        console.warn("[cliqrelay] Ignoring postMessage from disallowed origin:", event.origin);
        return;
      }

      const { messageId, payload } = result.data;

      try {
        const response = await browser.runtime.sendMessage(payload);
        window.postMessage(
          { type: BridgeMessageTypes.RESPONSE, messageId, payload: response },
          event.origin,
        );
      } catch (error) {
        window.postMessage(
          {
            type: BridgeMessageTypes.RESPONSE,
            messageId,
            payload: { success: false, error },
          },
          event.origin,
        );
      }
    });
  },
});
