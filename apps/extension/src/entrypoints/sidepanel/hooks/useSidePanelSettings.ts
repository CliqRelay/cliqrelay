import { useEffect, useState } from "react";

import { useSidePanelStore } from "../stores/sidepanel-store";
import { sidePanelCommands } from "./useSidePanelCommands";
import { watchSettings } from "@/services/settings";

export const useSidePanelSettings = () => {
  const settings = useSidePanelStore((state) => state.settings);
  const setSettings = useSidePanelStore((state) => state.setSettings);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let isDisposed = false;
    let hasObserved = false;

    const unwatch = watchSettings((next) => {
      hasObserved = true;
      setLoadError(null);
      setSettings(next);
    });

    void sidePanelCommands
      .getSettings()
      .then((next) => {
        if (isDisposed || hasObserved) {
          return;
        }
        if (next) {
          setSettings(next);
        } else {
          setLoadError("Failed to load settings.");
        }
      })
      .catch(() => {
        if (!isDisposed && !hasObserved) {
          setLoadError("Failed to load settings.");
        }
      });

    return () => {
      isDisposed = true;
      unwatch();
    };
  }, [reloadKey, setSettings]);

  const retryLoad = () => {
    setLoadError(null);
    setReloadKey((key) => key + 1);
  };

  return {
    settings,
    updateSettings: sidePanelCommands.updateSettings,
    isLoading: settings === undefined && !loadError,
    loadError,
    retryLoad,
  };
};
