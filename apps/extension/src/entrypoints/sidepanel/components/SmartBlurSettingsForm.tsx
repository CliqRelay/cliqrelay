import { useEffect, useRef, useState } from "react";

import { useForm, useSelector } from "@tanstack/react-form";

import { AlertCircle } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import type { SmartBlurSettings } from "@/models";
import {
  defaultSmartBlurSettings,
  isSmartBlurActive,
  smartBlurPresets,
  smartBlurSettingsSchema,
} from "@/models";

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
  const [updateError, setUpdateError] = useState<string | null>(null);
  const [failedSnapshot, setFailedSnapshot] = useState<SmartBlurSettings | null>(null);
  const seededSettingsRef = useRef(settings);

  const form = useForm({
    defaultValues: settings ?? defaultSmartBlurSettings,
    validators: {
      onChange: smartBlurSettingsSchema,
    },
    onSubmit: async ({ value, formApi }) => {
      setUpdateError(null);
      setFailedSnapshot(null);
      try {
        await onUpdate(value);
        formApi.reset(value);
      } catch (error) {
        formApi.reset(settings ?? defaultSmartBlurSettings);
        setFailedSnapshot(value);
        setUpdateError(
          error instanceof Error ? error.message : "Failed to save Smart Blur settings.",
        );
      }
    },
  });

  const values = useSelector(form.store, (state) => state.values);
  const isSubmitting = useSelector(form.store, (state) => state.isSubmitting);

  useEffect(() => {
    if (!isSubmitting && settings && settings !== seededSettingsRef.current) {
      seededSettingsRef.current = settings;
      form.reset(settings);
    }
  }, [settings, isSubmitting, form]);

  const active = isSmartBlurActive(values);
  const hasAnyPreset = smartBlurPresets.some(({ key }) => values.presets[key]);
  const showWarning = values.enabled && !hasAnyPreset;
  const isLoadingState = isLoading || (settings === undefined && !loadError);
  const switchesDisabled =
    isSubmitting || isLoadingState || (settings === undefined && !!loadError);

  const handleRetry = () => {
    if (failedSnapshot) {
      form.reset(failedSnapshot);
      void form.handleSubmit();
    }
  };

  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        event.stopPropagation();
        void form.handleSubmit();
      }}
    >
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

      <form.Field name="enabled">
        {(field) => (
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-medium text-foreground/80">Smart Blur</span>
            <Switch
              aria-label="Smart Blur"
              checked={field.state.value}
              disabled={switchesDisabled}
              onBlur={field.handleBlur}
              onCheckedChange={(checked) => {
                field.handleChange(checked);
                void form.handleSubmit();
              }}
            />
          </div>
        )}
      </form.Field>

      <div className={cn("flex flex-col gap-2", !values.enabled && "opacity-60")}>
        {smartBlurPresets.map(({ key, label }) => (
          <form.Field key={key} name={`presets.${key}`}>
            {(field) => (
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs text-foreground/70">{label}</span>
                <Switch
                  aria-label={label}
                  checked={field.state.value}
                  disabled={switchesDisabled}
                  onBlur={field.handleBlur}
                  onCheckedChange={(checked) => {
                    field.handleChange(checked);
                    void form.handleSubmit();
                  }}
                />
              </div>
            )}
          </form.Field>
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
              disabled={isSubmitting}
            >
              Retry
            </Button>
          )}
        </div>
      )}
    </form>
  );
}
