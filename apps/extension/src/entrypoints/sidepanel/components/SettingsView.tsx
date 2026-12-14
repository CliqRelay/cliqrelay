import { LocalSyncSection, type LocalSyncSectionProps } from "./LocalSyncSection";
import { SmartBlurSettingsForm } from "./SmartBlurSettingsForm";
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
    <div className="flex flex-col gap-4">
      <SmartBlurSettingsForm
        settings={settings?.smartBlur}
        isLoading={isSettingsLoading}
        loadError={settingsLoadError}
        onRetryLoad={onRetrySettingsLoad}
        onUpdate={handleSmartBlurUpdate}
      />
      <LocalSyncSection {...localSync} />
    </div>
  );
}
