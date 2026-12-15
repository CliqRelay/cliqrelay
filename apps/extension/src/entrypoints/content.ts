import { browser } from "wxt/browser";

import { BridgeMessageTypes, bridgeRequestSchema } from "@repo/data-commons";

import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { RecordingStatus } from "@/models";
import { createCaptureService } from "@/services/capture";
import { createHighlightOverlay } from "@/services/highlight";
import { recordingStatusStore } from "@/services/recording";
import { createContentSmartBlurController } from "@/services/smart-blur";
import { isAllowedOrigin } from "@/utils/http";
import { isMessageOfType } from "@/utils/message";

export default defineContentScript({
  matches: ["<all_urls>"],
  main: (ctx) => {
    document.documentElement.dataset.cliqrelayExtension = "true";

    let isRecording = false;

    const captureService = createCaptureService({
      sink: browser.runtime.sendMessage,
      primeScreenshot: (captureId, url) =>
        browser.runtime.sendMessage({
          type: RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT,
          captureId,
          url,
        }),
      shouldPrime: () => isRecording,
    });
    const stopCapture = captureService.start();

    const smartBlurController = createContentSmartBlurController();
    let hasObservedArmed = false;

    const applyArmed = (next: boolean) => {
      hasObservedArmed = true;
      smartBlurController.setPickModeEnabled(next);
    };
    void Promise.resolve()
      .then(() =>
        browser.runtime.sendMessage({ type: RUNTIME_MESSAGE_TYPES.GET_SMART_BLUR_PICK_MODE }),
      )
      .then((next) => {
        if (typeof next === "boolean" && !hasObservedArmed) {
          applyArmed(next);
        }
      })
      .catch(() => {});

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

    ctx.onInvalidated(() => {
      smartBlurController.dispose();
      unwatchRecordingStatus();
      highlightOverlay.disable();
      stopCapture();
    });

    browser.runtime.onMessage.addListener((message) => {
      if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.SMART_BLUR_PICK_MODE_CHANGED)) {
        const pickMode = (message as { pickMode?: unknown }).pickMode;
        if (typeof pickMode === "boolean") {
          applyArmed(pickMode);
        }
        return Promise.resolve();
      }

      if (isMessageOfType(message, "get_viewport")) {
        return Promise.resolve({
          viewportWidth: window.innerWidth,
          viewportHeight: window.innerHeight,
        });
      }

      if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.HIGHLIGHT_SUPPRESS)) {
        return Promise.all([highlightOverlay.suppress(), smartBlurController.suppressOutlines()]);
      }

      if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.HIGHLIGHT_RESTORE)) {
        highlightOverlay.restore();
        smartBlurController.restoreOutlines();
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
