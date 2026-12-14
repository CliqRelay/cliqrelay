import { useState } from "react";

import { AlertCircle } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import type { SmartBlurPresetKey, SmartBlurSettings } from "@/models";
import { defaultSmartBlurSettings, isSmartBlurActive, smartBlurPresets } from "@/models";

export type SmartBlurSettingsFormProps = {
  settings: SmartBlurSettings | undefined;
  isLoading?: boolean;
  loadError?: string | null;
  onRetryLoad?: () => void;
  onUpdate: (smartBlur: SmartBlurSettings) => Promise<unknown>;
};

export function SmartBlurSettingsForm({
  settings,
  isLoading = false,
  loadError = null,
  onRetryLoad,
  onUpdate,
}: SmartBlurSettingsFormProps) {
  const [draft, setDraft] = useState<SmartBlurSettings | undefined>(settings);
  const [lastSeedSettings, setLastSeedSettings] = useState(settings);
  const [isPending, setIsPending] = useState(false);
  const [updateError, setUpdateError] = useState<string | null>(null);
  const [failedSnapshot, setFailedSnapshot] = useState<SmartBlurSettings | null>(null);

  if (!isPending && settings && settings !== lastSeedSettings) {
    setLastSeedSettings(settings);
    setDraft(settings);
  }

  const effective: SmartBlurSettings = draft ?? settings ?? defaultSmartBlurSettings;
  const active = isSmartBlurActive(effective);
  const hasAnyPreset = smartBlurPresets.some(({ key }) => effective.presets[key]);
  const showWarning = effective.enabled && !hasAnyPreset;
  const isLoadingState = isLoading || (settings === undefined && !loadError);
  const switchesDisabled = isPending || isLoadingState || (settings === undefined && !!loadError);

  const submit = async (next: SmartBlurSettings) => {
    setUpdateError(null);
    setFailedSnapshot(null);
    setDraft(next);
    setIsPending(true);
    try {
      await onUpdate(next);
    } catch (error) {
      setDraft(settings);
      setFailedSnapshot(next);
      setUpdateError(
        error instanceof Error ? error.message : "Failed to save Smart Blur settings.",
      );
    } finally {
      setIsPending(false);
    }
  };

  const handleToggleMaster = (checked: boolean) => {
    void submit({ ...effective, enabled: checked });
  };

  const handleTogglePreset = (key: SmartBlurPresetKey, checked: boolean) => {
    void submit({ ...effective, presets: { ...effective.presets, [key]: checked } });
  };

  const handleRetry = () => {
    if (failedSnapshot) {
      void submit(failedSnapshot);
    }
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-0.5">
        <span className="text-[13px] font-semibold text-foreground/80">Smart Blur</span>
        <p className="text-[11px] leading-relaxed text-muted-foreground">
          Configure Smart Blur presets
        </p>
      </div>

      <div aria-live="polite">{active && <Badge>Active</Badge>}</div>

      {isLoadingState && (
        <p className="text-[11px] leading-relaxed text-muted-foreground">Loading settings…</p>
      )}

      {loadError && settings === undefined && (
        <div role="alert" className="flex flex-col gap-2">
          <p className="flex items-start gap-1.5 text-[11px] leading-relaxed text-destructive">
            <AlertCircle className="mt-px size-3.5 shrink-0" />
            {loadError}
          </p>
          {onRetryLoad && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="self-start"
              onClick={onRetryLoad}
            >
              Retry
            </Button>
          )}
        </div>
      )}

      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-foreground/80">Smart Blur</span>
        <Switch
          aria-label="Smart Blur"
          checked={effective.enabled}
          disabled={switchesDisabled}
          onCheckedChange={handleToggleMaster}
        />
      </div>

      <div className={cn("flex flex-col gap-2", !effective.enabled && "opacity-60")}>
        {smartBlurPresets.map(({ key, label }) => (
          <div key={key} className="flex items-center justify-between gap-2">
            <span className="text-xs text-foreground/70">{label}</span>
            <Switch
              aria-label={label}
              checked={effective.presets[key]}
              disabled={switchesDisabled}
              onCheckedChange={(checked) => handleTogglePreset(key, checked)}
            />
          </div>
        ))}
      </div>

      {showWarning && (
        <p className="text-[11px] leading-relaxed text-amber-600">
          Enabled with no presets — Smart Blur won&apos;t be active.
        </p>
      )}

      {updateError && (
        <div role="alert" className="flex flex-col gap-2">
          <p className="flex items-start gap-1.5 text-[11px] leading-relaxed text-destructive">
            <AlertCircle className="mt-px size-3.5 shrink-0" />
            {updateError}
          </p>
          {failedSnapshot && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="self-start"
              onClick={handleRetry}
              disabled={isPending}
            >
              Retry
            </Button>
          )}
        </div>
      )}
    </div>
  );
}
