import { debounce } from "es-toolkit";

import { CliqRelayEvents } from "@repo/data-commons";

import type { CaptureEventPayload, CaptureService, CaptureServiceDependencies } from "@/models";
import { buildKeyCombo } from "@/utils/action-text";
import { TYPING_DEBOUNCE_MS } from "@/utils/constants";
import {
  getCaptureAction,
  getEventTargetElement,
  getNavigationAnchor,
  isSensitiveField,
  isSensitiveTextField,
} from "@/utils/dom";
import { createId } from "@/utils/id";

type BufferEntry = { kind: "char"; value: string } | { kind: "special"; label: string };

const CONTROL_KEYS = new Set([
  "Escape",
  "Enter",
  "Tab",
  "Backspace",
  "ArrowUp",
  "ArrowDown",
  "ArrowLeft",
  "ArrowRight",
  "Home",
  "End",
  "PageUp",
  "PageDown",
  "Delete",
]);

const BUFFER_KEY_LABELS: Record<string, string> = {
  Escape: "Esc",
  Enter: "Enter",
  Tab: "Tab",
  Backspace: "Backspace",
  ArrowUp: "Up",
  ArrowDown: "Down",
  ArrowLeft: "Left",
  ArrowRight: "Right",
  Delete: "Del",
  Home: "Home",
  End: "End",
  PageUp: "PgUp",
  PageDown: "PgDn",
};

const formatBuffer = (buffer: BufferEntry[]): string => {
  const parts: string[] = [];
  let word = "";
  for (const entry of buffer) {
    if (entry.kind === "char") {
      word += entry.value;
    } else {
      if (word) {
        parts.push(word);
        word = "";
      }
      parts.push(entry.label);
    }
  }
  if (word) parts.push(word);
  return parts.join(" ");
};

export const buildCaptureEventPayload = (
  event: Event,
  url: string,
  capturedAt = new Date().toISOString(),
): CaptureEventPayload | null => {
  const action = getCaptureAction(event, event.target as Element | null);
  if (!action) {
    return null;
  }

  const payload: CaptureEventPayload = {
    action,
    url,
    capturedAt,
    targetElement: getEventTargetElement(event.target, url),
  };

  if (event instanceof MouseEvent) {
    const target = event.target as Element | null;
    payload.targetElement = {
      ...payload.targetElement,
      clickX: event.clientX,
      clickY: event.clientY,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight,
      elementTag: target?.tagName?.toLowerCase() ?? null,
    };
  }

  if (event instanceof KeyboardEvent && action === "keypress") {
    payload.keyCombo = buildKeyCombo(event);
  }

  return payload;
};

const shouldPrimeKeydown = (event: KeyboardEvent): boolean =>
  event.key === "Enter" || event.ctrlKey || event.altKey || event.metaKey;

export const createCaptureService = ({
  sink,
  primeScreenshot,
  shouldPrime = () => true,
  collectMasks,
  capturePreferences = () => ({ captureClicks: true, captureInput: true }),
}: CaptureServiceDependencies): CaptureService => {
  let typingBuffer: BufferEntry[] = [];
  let lastSentText = "";
  let typingSessionId: string | null = null;
  let lastPrimedCaptureId: string | null = null;
  let suppressKeyboardActivationClick = false;

  const shouldCaptureClicks = () => capturePreferences().captureClicks;
  const shouldCaptureInput = () => capturePreferences().captureInput;

  const ensureTypingSession = (): string => {
    typingSessionId ??= createId();
    return typingSessionId;
  };

  const endTypingSession = () => {
    typingSessionId = null;
  };

  const send = (payload: CaptureEventPayload) => {
    try {
      const result = sink({
        source: "content-script",
        type: CliqRelayEvents.CAPTURE_EVENT,
        payload,
      });
      if (result && typeof result === "object" && "catch" in result) {
        (result as Promise<void>).catch(() => {});
      }
    } catch {
      // sink failure is non-fatal
    }
  };

  const withMask = (payload: CaptureEventPayload | null): CaptureEventPayload | null => {
    if (!payload) {
      return payload;
    }
    const mask = collectMasks?.();
    if (mask) {
      payload.mask = mask;
    }
    return payload;
  };

  const prime = () => {
    if (!primeScreenshot || !shouldPrime()) {
      return;
    }

    const captureId = createId();
    lastPrimedCaptureId = captureId;

    try {
      const result = primeScreenshot(captureId, window.location.href);
      if (result && typeof result === "object" && "catch" in result) {
        (result as Promise<void>).catch(() => {});
      }
    } catch {
      // Priming is best-effort.
    }
  };

  const handlePointerDown = (event: PointerEvent) => {
    suppressKeyboardActivationClick = false;
    if (event.button !== 0) {
      return;
    }
    if (!shouldCaptureClicks()) {
      lastPrimedCaptureId = null;
      return;
    }
    if (isSensitiveTextField(event.target as Element | null)) {
      lastPrimedCaptureId = null;
      return;
    }
    prime();
  };

  const sendTypingUpdate = (text: string, typingComplete = false) => {
    if (!shouldCaptureInput()) return;
    const sessionId = typingSessionId;
    if (!sessionId) return;

    send({
      action: "input",
      url: window.location.href,
      capturedAt: new Date().toISOString(),
      typedText: text,
      typingSessionId: sessionId,
      ...(typingComplete ? { typingComplete: true } : {}),
    });
  };

  const debouncedUpdate = debounce(() => {
    if (typingBuffer.length === 0) return;
    const text = formatBuffer(typingBuffer);
    if (text === lastSentText) return;
    lastSentText = text;
    sendTypingUpdate(text);
  }, TYPING_DEBOUNCE_MS);

  const finishTypingSession = () => {
    debouncedUpdate.cancel();
    if (typingSessionId) {
      sendTypingUpdate(formatBuffer(typingBuffer), true);
    }
    typingBuffer = [];
    lastSentText = "";
    endTypingSession();
  };

  const resetForNavigation = () => {
    lastPrimedCaptureId = null;
    suppressKeyboardActivationClick = false;
    finishTypingSession();
  };

  const handleKeydown = (event: KeyboardEvent) => {
    if (!shouldCaptureInput()) return;
    ensureTypingSession();

    if (event.key === "Backspace") {
      typingBuffer.pop();
      if (typingBuffer.length === 0 && lastSentText !== "") {
        debouncedUpdate.cancel();
        sendTypingUpdate("");
        lastSentText = "";
        endTypingSession();
        return;
      }
    } else if (event.key === " ") {
      const last = typingBuffer[typingBuffer.length - 1];
      if (last?.kind === "char" && last.value === " ") return;
      typingBuffer.push({ kind: "char", value: " " });
    } else if (event.key.length === 1) {
      typingBuffer.push({ kind: "char", value: event.key });
    } else {
      const label = BUFFER_KEY_LABELS[event.key];
      if (!label) return;
      typingBuffer.push({ kind: "special", label });
    }
    debouncedUpdate();
  };

  const handleEvent = (event: Event) => {
    try {
      if (event.type === "keydown" && event instanceof KeyboardEvent) {
        if (isSensitiveField(event.target as Element | null)) {
          return;
        }

        suppressKeyboardActivationClick = false;

        if (shouldPrimeKeydown(event)) {
          prime();
        }

        const action = getCaptureAction(event, event.target as Element | null);
        if (!action) return;

        const isModifierCombo = event.ctrlKey || event.altKey || event.metaKey;

        if (action === "keypress" && isModifierCombo) {
          finishTypingSession();
          const payload = withMask(buildCaptureEventPayload(event, window.location.href));
          if (payload) {
            if (lastPrimedCaptureId) {
              payload.captureId = lastPrimedCaptureId;
              lastPrimedCaptureId = null;
            }
            send(payload);
          }
          return;
        }

        if (action === "keypress" && CONTROL_KEYS.has(event.key)) {
          if (typingBuffer.length > 0 || lastSentText !== "") {
            handleKeydown(event);
            if (event.key === "Enter") {
              suppressKeyboardActivationClick = true;
              finishTypingSession();
            }
          }
          return;
        }

        if (action === "input") {
          handleKeydown(event);
          return;
        }

        return;
      }

      if (event.type === "blur") {
        finishTypingSession();
        return;
      }

      if (event.type === "click") {
        const isKeyboardActivation =
          event instanceof MouseEvent &&
          event.detail === 0 &&
          (suppressKeyboardActivationClick || typingBuffer.length > 0);
        suppressKeyboardActivationClick = false;

        if (isKeyboardActivation) {
          return;
        }
      }

      finishTypingSession();

      const payload = withMask(buildCaptureEventPayload(event, window.location.href));
      if (!payload) {
        if (event.type === "click") {
          lastPrimedCaptureId = null;
        }
        return;
      }

      if (payload.action === "click" && !shouldCaptureClicks()) {
        lastPrimedCaptureId = null;
        return;
      }
      if (payload.action === "input" && !shouldCaptureInput()) {
        return;
      }

      if (event.type === "click" && lastPrimedCaptureId) {
        payload.captureId = lastPrimedCaptureId;
        lastPrimedCaptureId = null;
      }

      const navigationAnchor = getNavigationAnchor(event, event.target as Element | null);

      if (navigationAnchor) {
        payload.navigationUrl = navigationAnchor.href;
        send(payload);
        return;
      }

      send(payload);
    } catch (error) {
      console.warn("[capture] handleEvent failed:", error);
    }
  };

  return {
    start: (root: Document = document) => {
      const view = root.defaultView ?? window;

      root.addEventListener("click", handleEvent, true);
      root.addEventListener("blur", handleEvent, true);
      root.addEventListener("change", handleEvent, true);
      root.addEventListener("keydown", handleEvent, true);
      root.addEventListener("pointerdown", handlePointerDown, { capture: true, passive: true });
      view.addEventListener("pagehide", resetForNavigation);
      view.addEventListener("popstate", resetForNavigation);
      view.addEventListener("hashchange", resetForNavigation);

      return () => {
        root.removeEventListener("click", handleEvent, true);
        root.removeEventListener("blur", handleEvent, true);
        root.removeEventListener("change", handleEvent, true);
        root.removeEventListener("keydown", handleEvent, true);
        root.removeEventListener("pointerdown", handlePointerDown, true);
        view.removeEventListener("pagehide", resetForNavigation);
        view.removeEventListener("popstate", resetForNavigation);
        view.removeEventListener("hashchange", resetForNavigation);
        finishTypingSession();
      };
    },
  };
};
