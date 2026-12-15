import { createFileRoute, Link } from "@tanstack/react-router";

import { ArrowLeft } from "lucide-react";

import { SettingsView } from "../../components";
import { useAuthSession } from "../../hooks/useAuthSession";
import { useLocalSyncOverview } from "../../hooks/useLocalSyncOverview";
import { useSidePanelCommands } from "../../hooks/useSidePanelCommands";
import { useSidePanelSettings } from "../../hooks/useSidePanelSettings";
import { Button } from "@/components/ui/button";

export const Route = createFileRoute("/settings/")({
  component: Settings,
});

function Settings() {
  const { user } = useAuthSession();
  const {
    settings,
    updateSettings,
    isLoading: isSettingsLoading,
    loadError: settingsLoadError,
    retryLoad: retrySettingsLoad,
  } = useSidePanelSettings();
  const { overview, isLoading } = useLocalSyncOverview(user?.id);
  const commands = useSidePanelCommands();

  return (
    <div className="flex flex-col gap-4 p-2">
      <div className="flex items-center gap-2 px-1 pt-1">
        <Button variant="ghost" size="icon-xs" asChild>
          <Link to="/" className="text-muted-foreground transition-colors hover:text-foreground">
            <ArrowLeft className="size-4" />
          </Link>
        </Button>
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-sm font-semibold">Settings</span>
          <p className="text-[11px] leading-relaxed text-muted-foreground">
            Privacy and local storage for this browser.
          </p>
        </div>
      </div>
      <SettingsView
        settings={settings}
        onUpdate={updateSettings}
        isSettingsLoading={isSettingsLoading}
        settingsLoadError={settingsLoadError}
        onRetrySettingsLoad={retrySettingsLoad}
        localSync={{
          counts: overview.counts,
          sessions: overview.sessions,
          otherSessions: overview.otherSessions,
          isPending: isLoading,
          onRetryFailed: (sessionId) => {
            void commands.retryFailed(sessionId);
          },
          onDiscardSession: (sessionId) => {
            void commands.discardSession(sessionId);
          },
          onDiscardUserData: () => {
            void commands.discardUserData();
          },
        }}
      />
    </div>
  );
}
