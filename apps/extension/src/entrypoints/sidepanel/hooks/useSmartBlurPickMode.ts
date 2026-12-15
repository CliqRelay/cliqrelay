import { useEffect, useState } from "react";

import { sidePanelCommands } from "./useSidePanelCommands";
import type { ExtensionSettings, RecordingStatus } from "@/models";
import { isSmartBlurActive } from "@/models";
import { smartBlurPickModeStore } from "@/services/smart-blur";

export type UseSmartBlurPickModeOptions = {
  status: RecordingStatus | undefined;
  settings: ExtensionSettings | undefined;
};

export const useSmartBlurPickMode = ({ status, settings }: UseSmartBlurPickModeOptions) => {
  const [pickMode, setPickMode] = useState(false);
  const [isPending, setIsPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let isDisposed = false;
    let hasObserved = false;

    const unwatch = smartBlurPickModeStore.watch((next) => {
      hasObserved = true;
      if (!isDisposed) {
        setPickMode(next);
      }
    });

    void smartBlurPickModeStore
      .get()
      .then((next) => {
        if (!isDisposed && !hasObserved) {
          setPickMode(next);
        }
      })
      .catch(() => {});

    return () => {
      isDisposed = true;
      unwatch();
    };
  }, []);

  const smartBlurActive = settings ? isSmartBlurActive(settings.smartBlur) : false;
  const canToggle = smartBlurActive && (status === "recording" || status === "paused");

  const hint = (() => {
    if (settings && !smartBlurActive) {
      return "Enable Smart Blur in settings first.";
    }
    if (status === "paused") {
      return "Picking resumes when recording resumes.";
    }
    if (status !== "recording") {
      return "Blur picking is available during a recording.";
    }
    return null;
  })();

  const statusMessage = pickMode
    ? status === "paused"
      ? "Pick mode is armed and resumes when recording resumes."
      : "Pick mode on — click elements to blur or unblur them."
    : null;

  const togglePickMode = async (enabled?: boolean) => {
    if (isPending) {
      return;
    }
    const next = enabled ?? !pickMode;
    setIsPending(true);
    setError(null);
    try {
      const result = await sidePanelCommands.setPickMode(next);
      if (typeof result !== "boolean") {
        setError("Failed to update pick mode.");
        return;
      }
      setPickMode(result);
    } catch {
      setError("Failed to update pick mode.");
    } finally {
      setIsPending(false);
    }
  };

  return {
    pickMode,
    armed: pickMode,
    isPending,
    error,
    canToggle,
    hint,
    statusMessage,
    togglePickMode,
    onToggle: togglePickMode,
  };
};

export type SmartBlurPickModeState = ReturnType<typeof useSmartBlurPickMode>;
