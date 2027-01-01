import { debounce } from "es-toolkit";

import { CliqRelayEvents } from "@repo/data-commons";

import type {
  BoundingBox,
  CaptureEventPayload,
  CaptureService,
  CaptureServiceDependencies,
} from "@/models";
import { buildKeyCombo } from "@/utils/action-text";
import {
  POINTER_CLICK_FALLBACK_DELAY_MS,
  POINTER_CLICK_LATE_CLICK_GUARD_MS,
  POINTER_CLICK_TAP_SLOP_PX,
  TYPING_DEBOUNCE_MS,
} from "@/utils/constants";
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

type PointerGesture = {
  pointerId: number;
  skipSensitiveField: boolean;
  startX: number;
  startY: number;
  movedBeyondTapSlop: boolean;
};

type PendingPointerClickFallback = {
  pointerId: number;
  target: Element;
  url: string;
  capturedAt: string;
  clientX: number;
  clientY: number;
  viewportWidth: number;
  viewportHeight: number;
  boundingBox?: BoundingBox;
  timer: ReturnType<typeof setTimeout> | null;
};

type LateFallbackClickGuard = {
  clientX: number;
  clientY: number;
  timer: ReturnType<typeof setTimeout> | null;
};

const buildPayloadWithAction = (
  event: Event,
  url: string,
  capturedAt: string,
  action: CaptureEventPayload["action"],
): CaptureEventPayload => {
  const payload: CaptureEventPayload = {
    action,
    url,
    capturedAt,
    targetElement: getEventTargetElement(event.target),
  };

  if (event instanceof MouseEvent) {
    payload.targetElement = {
      ...payload.targetElement,
      clickX: event.clientX,
      clickY: event.clientY,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight,
    };
  }

  if (event instanceof KeyboardEvent && action === "keypress") {
    payload.keyCombo = buildKeyCombo(event);
  }

  return payload;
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

  return buildPayloadWithAction(event, url, capturedAt, action);
};

const shouldPrimeKeydown = (event: KeyboardEvent): boolean =>
  event.key === "Enter" || event.ctrlKey || event.altKey || event.metaKey;

export const createCaptureService = ({
  sink,
  primeScreenshot,
  shouldPrime = () => true,
}: CaptureServiceDependencies): CaptureService => {
  let typingBuffer: BufferEntry[] = [];
  let lastSentText = "";
  let typingSessionId: string | null = null;
  let lastPrimedCaptureId: string | null = null;
  let suppressKeyboardActivationClick = false;
  let pointerGesture: PointerGesture | null = null;
  let pendingPointerClickFallback: PendingPointerClickFallback | null = null;
  let lateFallbackClickGuard: LateFallbackClickGuard | null = null;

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

  const consumeCaptureId = (payload: CaptureEventPayload) => {
    if (lastPrimedCaptureId) {
      payload.captureId = lastPrimedCaptureId;
      lastPrimedCaptureId = null;
    }
  };

  const clearPendingPointerClickFallback = (pointerId?: number) => {
    if (!pendingPointerClickFallback) {
      return;
    }
    if (pointerId !== undefined && pendingPointerClickFallback.pointerId !== pointerId) {
      return;
    }
    if (pendingPointerClickFallback.timer !== null) {
      clearTimeout(pendingPointerClickFallback.timer);
    }
    pendingPointerClickFallback = null;
  };

  const clearLateFallbackClickGuard = () => {
    const timer = lateFallbackClickGuard?.timer;
    if (timer !== null && timer !== undefined) {
      clearTimeout(timer);
    }
    lateFallbackClickGuard = null;
  };

  const armLateFallbackClickGuard = (clientX: number, clientY: number) => {
    clearLateFallbackClickGuard();
    const guard: LateFallbackClickGuard = {
      clientX,
      clientY,
      timer: null,
    };
    guard.timer = setTimeout(() => {
      if (lateFallbackClickGuard === guard) {
        lateFallbackClickGuard = null;
      }
    }, POINTER_CLICK_LATE_CLICK_GUARD_MS);
    lateFallbackClickGuard = guard;
  };

  const consumeLateFallbackClickGuard = (event: Event): boolean => {
    if (!lateFallbackClickGuard) {
      return false;
    }
    if (!(event instanceof MouseEvent) || event.detail === 0) {
      return false;
    }
    const distance = Math.hypot(
      event.clientX - lateFallbackClickGuard.clientX,
      event.clientY - lateFallbackClickGuard.clientY,
    );
    if (distance > POINTER_CLICK_TAP_SLOP_PX) {
      return false;
    }
    clearLateFallbackClickGuard();
    return true;
  };

  const clearPointerClickFallbackState = () => {
    pointerGesture = null;
    clearPendingPointerClickFallback();
    clearLateFallbackClickGuard();
    lastPrimedCaptureId = null;
  };

  const handlePointerDown = (event: PointerEvent) => {
    suppressKeyboardActivationClick = false;
    if (event.button !== 0) {
      return;
    }
    clearPendingPointerClickFallback();
    clearLateFallbackClickGuard();
    const skipSensitiveField = isSensitiveTextField(event.target as Element | null);
    pointerGesture = {
      pointerId: event.pointerId,
      skipSensitiveField,
      startX: event.clientX,
      startY: event.clientY,
      movedBeyondTapSlop: false,
    };
    if (skipSensitiveField) {
      lastPrimedCaptureId = null;
      return;
    }
    prime();
  };

  const handlePointerMove = (event: PointerEvent) => {
    const gesture = pointerGesture;
    if (!gesture || gesture.pointerId !== event.pointerId) {
      return;
    }
    const distance = Math.hypot(event.clientX - gesture.startX, event.clientY - gesture.startY);
    if (distance > POINTER_CLICK_TAP_SLOP_PX) {
      gesture.movedBeyondTapSlop = true;
    }
  };

  const sendTypingUpdate = (text: string, typingComplete = false) => {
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

  const handlePointerUp = (event: PointerEvent) => {
    if (event.button !== 0) {
      if (pointerGesture?.pointerId === event.pointerId) {
        pointerGesture = null;
      }
      return;
    }

    const gesture = pointerGesture;
    if (!gesture || gesture.pointerId !== event.pointerId) {
      return;
    }
    pointerGesture = null;

    if (gesture.skipSensitiveField) {
      return;
    }

    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    if (isSensitiveTextField(target)) {
      lastPrimedCaptureId = null;
      return;
    }

    const upDistance = Math.hypot(event.clientX - gesture.startX, event.clientY - gesture.startY);
    if (gesture.movedBeyondTapSlop || upDistance > POINTER_CLICK_TAP_SLOP_PX) {
      return;
    }

    clearPendingPointerClickFallback();

    const rect = "getBoundingClientRect" in target ? target.getBoundingClientRect() : undefined;

    const pending: PendingPointerClickFallback = {
      pointerId: event.pointerId,
      target,
      url: window.location.href,
      capturedAt: new Date().toISOString(),
      clientX: event.clientX,
      clientY: event.clientY,
      viewportWidth: window.innerWidth,
      viewportHeight: window.innerHeight,
      boundingBox: rect
        ? { x: rect.x, y: rect.y, width: rect.width, height: rect.height }
        : undefined,
      timer: null,
    };
    pending.timer = setTimeout(() => {
      if (pendingPointerClickFallback !== pending) {
        return;
      }
      pendingPointerClickFallback = null;
      if (pending.target.isConnected) {
        return;
      }
      finishTypingSession();
      const extracted = getEventTargetElement(pending.target);
      const payload: CaptureEventPayload = {
        action: "click",
        url: pending.url,
        capturedAt: pending.capturedAt,
        targetElement: extracted
          ? {
              ...extracted,
              ...(pending.boundingBox ? { boundingBox: pending.boundingBox } : {}),
              clickX: pending.clientX,
              clickY: pending.clientY,
              viewportWidth: pending.viewportWidth,
              viewportHeight: pending.viewportHeight,
            }
          : undefined,
      };
      consumeCaptureId(payload);
      armLateFallbackClickGuard(pending.clientX, pending.clientY);
      send(payload);
    }, POINTER_CLICK_FALLBACK_DELAY_MS);
    pendingPointerClickFallback = pending;
  };

  const handlePointerCancel = (event: PointerEvent) => {
    const gestureMatches = pointerGesture?.pointerId === event.pointerId;
    const fallbackMatches = pendingPointerClickFallback?.pointerId === event.pointerId;
    if (gestureMatches) {
      pointerGesture = null;
    }
    if (gestureMatches || fallbackMatches) {
      lastPrimedCaptureId = null;
    }
    clearPendingPointerClickFallback(event.pointerId);
  };

  const resetForNavigation = () => {
    clearPointerClickFallbackState();
    suppressKeyboardActivationClick = false;
    finishTypingSession();
  };

  const handleKeydown = (event: KeyboardEvent) => {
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
          const payload = buildCaptureEventPayload(event, window.location.href);
          if (payload) {
            consumeCaptureId(payload);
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
        if (consumeLateFallbackClickGuard(event)) {
          return;
        }
        clearPendingPointerClickFallback();
        pointerGesture = null;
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

      const payload = buildCaptureEventPayload(event, window.location.href);
      if (!payload) {
        if (event.type === "click") {
          lastPrimedCaptureId = null;
        }
        return;
      }

      if (event.type === "click") {
        consumeCaptureId(payload);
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
      root.addEventListener("pointermove", handlePointerMove, { capture: true, passive: true });
      root.addEventListener("pointerup", handlePointerUp, { capture: true, passive: true });
      root.addEventListener("pointercancel", handlePointerCancel, { capture: true, passive: true });
      view.addEventListener("pagehide", resetForNavigation);
      view.addEventListener("popstate", resetForNavigation);
      view.addEventListener("hashchange", resetForNavigation);

      return () => {
        root.removeEventListener("click", handleEvent, true);
        root.removeEventListener("blur", handleEvent, true);
        root.removeEventListener("change", handleEvent, true);
        root.removeEventListener("keydown", handleEvent, true);
        root.removeEventListener("pointerdown", handlePointerDown, true);
        root.removeEventListener("pointermove", handlePointerMove, true);
        root.removeEventListener("pointerup", handlePointerUp, true);
        root.removeEventListener("pointercancel", handlePointerCancel, true);
        view.removeEventListener("pagehide", resetForNavigation);
        view.removeEventListener("popstate", resetForNavigation);
        view.removeEventListener("hashchange", resetForNavigation);
        clearPointerClickFallbackState();
        finishTypingSession();
      };
    },
  };
};
