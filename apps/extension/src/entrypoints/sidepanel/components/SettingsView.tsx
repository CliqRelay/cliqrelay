import { EyeOff } from "lucide-react";

import { LocalSyncSection, type LocalSyncSectionProps } from "./LocalSyncSection";
import { SmartBlurSettingsForm } from "./SmartBlurSettingsForm";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import type { ExtensionSettings, SmartBlurSettings } from "@/models";

type SettingsViewProps = {
  settings: ExtensionSettings | undefined;
  onUpdate: (payload: Partial<ExtensionSettings>) => Promise<unknown>;
  localSync: LocalSyncSectionProps;
  isSettingsLoading?: boolean;
  settingsLoadError?: string | null;
  onRetrySettingsLoad?: () => void;
};

export function SettingsView({
  settings,
  onUpdate,
  localSync,
  isSettingsLoading = false,
  settingsLoadError = null,
  onRetrySettingsLoad,
}: SettingsViewProps) {
  const handleSmartBlurUpdate = (smartBlur: SmartBlurSettings) => onUpdate({ smartBlur });

  return (
    <div className="flex flex-col gap-5">
      <section aria-label="Smart Blur settings" className="flex flex-col gap-2.5">
        <Card size="sm" className="border-border/60 shadow-sm">
          <CardHeader className="border-b border-border/50">
            <div className="flex items-center gap-2.5">
              <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary">
                <EyeOff className="size-4" />
              </span>
              <div className="flex min-w-0 flex-col gap-0.5">
                <CardTitle>Smart Blur</CardTitle>
                <CardDescription className="text-[11px] leading-relaxed">
                  Blur email addresses, phone numbers, and API keys on pages and in captures.
                </CardDescription>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <SmartBlurSettingsForm
              variant="settings"
              settings={settings?.smartBlur}
              isLoading={isSettingsLoading}
              loadError={settingsLoadError}
              onRetryLoad={onRetrySettingsLoad}
              onUpdate={handleSmartBlurUpdate}
            />
          </CardContent>
        </Card>
      </section>

      <LocalSyncSection {...localSync} />
    </div>
  );
}
